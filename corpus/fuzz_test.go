// Copyright (c) 2026, WSO2 LLC. (http://www.wso2.com).
//
// WSO2 LLC. licenses this file to you under the Apache License,
// Version 2.0 (the "License"); you may not use this file except
// in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing,
// software distributed under the License is distributed on an
// "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
// KIND, either express or implied.  See the License for the
// specific language governing permissions and limitations
// under the License.

package corpus

import (
	"flag"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/ballerina-nutcracker/ballerina/projects"
	"github.com/ballerina-nutcracker/ballerina/test_util/balgen"
)

// Every input that made a fuzz target fail is kept under testdata/fuzz/<target>/, so a plain `go test` replays it as
// a regression test. Commit each new failing input the fuzzer writes there. A FuzzFrontendGen input is a tape whose
// program changes when the generator does, so also add the failing program as a FuzzFrontendText input.

// fuzzSeedStride picks every n-th corpus file as a fuzz seed. A plain `go test` replays every seed, so the sample
// stays small.
const fuzzSeedStride = 75

// fuzzMaxStack bounds goroutine stacks while fuzzing so runaway recursion fails fast instead of growing to 1 GB.
const fuzzMaxStack = 64 << 20

// fuzzMaxInputLen skips inputs much larger than any corpus file; they only slow the fuzzer down.
const fuzzMaxInputLen = 16 << 10

// FuzzFrontendText checks that compiling any source text the way `bal run` does neither panics, reports an internal
// error nor takes unreasonably long. Run it
// with `go test ./corpus -run='^$' -fuzz=FuzzFrontendText -fuzztime=10m`.
func FuzzFrontendText(f *testing.F) {
	for _, seed := range fuzzSeedFiles(f) {
		content, err := os.ReadFile(seed)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(string(content))
	}
	if isFuzzing() {
		previous := debug.SetMaxStack(fuzzMaxStack)
		f.Cleanup(func() { debug.SetMaxStack(previous) })
	}
	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > fuzzMaxInputLen {
			t.Skip("input too large")
		}
		checkFrontend(t, src)
	})
}

// FuzzFrontendGen compiles programs generated from the grammar, one decision per rule read from tape, and checks that
// the compiler rejects every invalid one with diagnostics rather than a crash. Run it with
// `go test ./corpus -run='^$' -fuzz=FuzzFrontendGen -fuzztime=10m`.
func FuzzFrontendGen(f *testing.F) {
	random := rand.New(rand.NewPCG(1, 2))
	for range 8 {
		tape := make([]byte, 64+random.IntN(1024))
		for i := range tape {
			tape[i] = byte(random.IntN(256))
		}
		f.Add(tape)
	}
	f.Fuzz(func(t *testing.T, tape []byte) {
		src := balgen.Module(balgen.NewTape(tape))
		ignored := ignoredFuzzBuckets()
		for _, failure := range compileLikeBalRun(t, src) {
			if !slices.Contains(ignored, failure.bucket) {
				t.Errorf("bucket: %s\n%s\nprogram:\n%s", failure.bucket, failure.message, src)
			}
		}
	})
}

func isFuzzing() bool {
	fuzz := flag.Lookup("test.fuzz")
	return fuzz != nil && fuzz.Value.String() != ""
}

func fuzzSeedFiles(f *testing.F) []string {
	var files []string
	err := filepath.WalkDir("bal", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && strings.HasSuffix(path, ".bal") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		f.Fatal(err)
	}
	slices.Sort(files)
	var seeds []string
	for i := 0; i < len(files); i += fuzzSeedStride {
		seeds = append(seeds, files[i])
	}
	return seeds
}

// fuzzSlowLimit is the longest compilation may take on one input. Every input is at most fuzzMaxInputLen bytes, so
// anything slower points at super-linear work.
const fuzzSlowLimit = 2 * time.Second

// fuzzIgnoreEnv names a comma-separated list of known failure buckets that FuzzFrontendText passes over, so a long
// run can look past bugs it already found. A bucket is printed with each failure.
const fuzzIgnoreEnv = "BAL_FUZZ_IGNORE"

func ignoredFuzzBuckets() []string {
	var buckets []string
	for bucket := range strings.SplitSeq(os.Getenv(fuzzIgnoreEnv), ",") {
		if bucket = strings.TrimSpace(bucket); bucket != "" {
			buckets = append(buckets, bucket)
		}
	}
	return buckets
}

// fuzzFailure is one property violation: bucket groups failures with the same cause.
type fuzzFailure struct {
	bucket  string
	message string
}

// checkFrontend compiles src the way `bal run` does and reports panics, internal error diagnostics and inputs slower
// than fuzzSlowLimit, except buckets listed in BAL_FUZZ_IGNORE.
func checkFrontend(t *testing.T, src string) {
	start := time.Now()
	failures := compileLikeBalRun(t, src)
	if elapsed := time.Since(start); elapsed > fuzzSlowLimit {
		failures = append(failures, fuzzFailure{"slow", fmt.Sprintf("compilation took %v, limit %v", elapsed, fuzzSlowLimit)})
	}
	ignored := ignoredFuzzBuckets()
	for _, failure := range failures {
		if !slices.Contains(ignored, failure.bucket) {
			t.Errorf("bucket: %s\n%s", failure.bucket, failure.message)
		}
	}
}

// compileLikeBalRun loads src as a single-file project and compiles it to BIR through the projects pipeline, as
// `bal run` does before it interprets.
func compileLikeBalRun(t *testing.T, src string) (failures []fuzzFailure) {
	const path = "fuzz.bal"
	defer func() {
		if r := recover(); r != nil {
			// The projects pipeline re-panics a module's panic from another goroutine, so the stack may not show
			// where it happened; the panic value names the failure instead.
			message := fmt.Sprint(r)
			failures = append(failures, fuzzFailure{"panic:" + message, fmt.Sprintf("panic: %s\n%s", message, debug.Stack())})
		}
	}()
	result, err := projects.Load(fstest.MapFS{path: {Data: []byte(src)}}, path, projects.ProjectLoadConfig{
		BallerinaEnvFs: fuzzBallerinaEnv(t),
	})
	if err != nil || result.Diagnostics().HasErrors() {
		return nil
	}
	compilation := result.Project().CurrentPackage().Compilation()
	diagnosticResult := compilation.DiagnosticResult()
	for _, diagnostic := range diagnosticResult.Diagnostics() {
		if diagnostic.DiagnosticInfo().Code() == "INTERNAL_ERROR" {
			bucket := "internal:" + diagnostic.DiagnosticInfo().MessageFormat()
			failures = append(failures, fuzzFailure{bucket, "internal error: " + diagnostic.String()})
		}
	}
	if !diagnosticResult.HasErrors() {
		projects.NewBallerinaBackend(compilation).BIRPackages()
	}
	return failures
}

func fuzzBallerinaEnv(t *testing.T) fs.FS {
	path, err := getBallerinaEnvPath()
	if err != nil {
		t.Fatal(err)
	}
	return os.DirFS(path)
}
