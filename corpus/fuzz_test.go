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
	"math/rand/v2"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var (
	fuzzTime = flag.Duration("fuzz-time", 0, "how long TestFuzzFrontend generates and checks programs")
	fuzzSeed = flag.String("fuzz-seed", "", "the one seed TestFuzzFrontend checks, instead of fuzzing")
)

// fuzzMaxTapeLength is past what the generator reads for its largest program.
const fuzzMaxTapeLength = 1024

// fuzzKinds are the kinds of program, in the order seeds take them in turn.
var fuzzKinds = []string{
	"whole grammar", "implemented constructs only", "edited corpus programs", "typed programs",
	"typed programs with one mistake",
}

// fuzzKind returns the kind of the program of seed, as an index into fuzzKinds.
func fuzzKind(seed uint64) int {
	return int(seed % uint64(len(fuzzKinds)))
}

// fuzzProgram returns the program of a seed. For the first two kinds the seed decides a tape of random bytes, which
// the generator reads its choices from; tapes differ in length because a short one gives a small program. For the
// third kind the seed decides the corpus programs and the changes to them, so it gives the same program only while
// the corpus stays the same. For the last two kinds the seed decides the choices of the typed generator.
func fuzzProgram(seed uint64) (string, error) {
	random := rand.New(rand.NewPCG(seed, 0))
	kind := fuzzKind(seed)
	switch kind {
	case 2:
		return fuzzEditedProgram(random)
	case 3, 4:
		return fuzzTypedModule(seed, kind == 4), nil
	}
	tape := make([]byte, random.IntN(fuzzMaxTapeLength+1))
	for i := range tape {
		tape[i] = byte(random.UintN(256))
	}
	return fuzzModule(tape, kind == 1), nil
}

// fuzzStages are the places a compilation can stop at, in the order fuzzStage looks for them.
var fuzzStages = []string{"failure", "syntax error", "not implemented", "semantic error", "compiled"}

// fuzzStage returns where the compilation behind result stopped. It shows how much of the frontend the generated
// programs exercise.
func fuzzStage(result fuzzResult) string {
	if len(result.Failures) > 0 {
		return "failure"
	}
	stage := "compiled"
	for _, diagnostic := range result.Diagnostics {
		switch code, _, _ := strings.Cut(diagnostic, ":"); code {
		case "SYNTAX_ERROR":
			return "syntax error"
		case "UNIMPLEMENTED_ERROR":
			stage = "not implemented"
		case "WARNING":
		default:
			if stage == "compiled" {
				stage = "semantic error"
			}
		}
	}
	return stage
}

// TestFuzzFrontend checks that the frontend keeps its properties on generated programs: whatever
// the program, compiling it never crashes, never reports an internal error and ends within the time and memory
// limits. It writes each failure to standard error with the seed and the program, and saves nothing. When fuzzing
// it adds a reduced program: the program with lines deleted that still fails the same way. It runs only when asked
// to, with -fuzz-time or -fuzz-seed: see `make fuzz`.
func TestFuzzFrontend(t *testing.T) {
	t.Parallel()
	if *fuzzTime <= 0 && *fuzzSeed == "" {
		t.Skip("runs only with -fuzz-time or -fuzz-seed")
	}
	if runtime.GOOS == "js" {
		t.Skip("js/wasm cannot start a worker process")
	}
	if *fuzzSeed != "" {
		seed, err := strconv.ParseUint(*fuzzSeed, 10, 64)
		if err != nil {
			t.Fatalf("-fuzz-seed: %v", err)
		}
		src, err := fuzzProgram(seed)
		if err != nil {
			t.Fatal(err)
		}
		result, err := fuzzCheckIsolated(fuzzWorker(t, "check"), src)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(os.Stderr, "seed: %d\nprogram:\n%s\n", seed, src)
		for _, diagnostic := range result.Diagnostics {
			fmt.Fprintln(os.Stderr, diagnostic)
		}
		fmt.Fprintf(os.Stderr, "time: %v\n", result.Elapsed.Round(time.Millisecond))
		for _, failure := range result.Failures {
			t.Errorf("bucket: %s\n%s", failure.Bucket, failure.Detail)
		}
		return
	}

	first := rand.Uint64()
	deadline := time.Now().Add(*fuzzTime)
	var (
		next   atomic.Uint64
		mu     sync.Mutex
		failed int                   // programs that failed
		stages = map[[2]string]int{} // by kind of program and stage
		wg     sync.WaitGroup
	)
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for time.Now().Before(deadline) && !t.Failed() {
				seed := first + next.Add(1) - 1
				src, err := fuzzProgram(seed)
				var result fuzzResult
				if err == nil {
					result, err = fuzzCheckIsolated(fuzzWorker(t, "check"), src)
				}
				if err != nil {
					t.Errorf("seed %d: %v", seed, err)
					return
				}
				mu.Lock()
				stages[[2]string{fuzzKinds[fuzzKind(seed)], fuzzStage(result)}]++
				if len(result.Failures) > 0 {
					failed++
				}
				mu.Unlock()
				if len(result.Failures) == 0 {
					continue
				}
				// The reduction runs without the lock, and everything about the seed is written in one piece.
				var report strings.Builder
				for _, failure := range result.Failures {
					fmt.Fprintf(&report, "seed: %d\nbucket: %s\n%s\n", seed, failure.Bucket, failure.Detail)
				}
				if reduced := fuzzReduceFailing(t, src, result.Failures); reduced != "" {
					fmt.Fprintf(&report, "reduced program of seed %d:\n%s\n", seed, reduced)
				}
				fmt.Fprintf(&report, "program of seed %d:\n%s\n", seed, src)
				mu.Lock()
				fmt.Fprint(os.Stderr, report.String())
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if t.Failed() {
		return
	}
	fmt.Fprintf(os.Stderr, "checked the programs from seed %d on\n", first)
	for _, kind := range fuzzKinds {
		total := 0
		for _, stage := range fuzzStages {
			total += stages[[2]string{kind, stage}]
		}
		fmt.Fprintf(os.Stderr, "%s: %d programs", kind, total)
		for _, stage := range fuzzStages {
			if total > 0 {
				fmt.Fprintf(os.Stderr, ", %.1f%% %s", 100*float64(stages[[2]string{kind, stage}])/float64(total), stage)
			}
		}
		fmt.Fprintln(os.Stderr)
	}
	if failed > 0 {
		t.Errorf("%d programs failed, each written above with its seed", failed)
	}
}

func TestFuzzStage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		result fuzzResult
		want   string
	}{
		{name: "no diagnostics", want: "compiled"},
		{name: "warnings only", result: fuzzResult{Diagnostics: []string{"WARNING: unused variable"}}, want: "compiled"},
		{name: "semantic error", result: fuzzResult{Diagnostics: []string{"SEMANTIC_ERROR: x"}}, want: "semantic error"},
		{
			name:   "unimplemented construct beside a semantic error",
			result: fuzzResult{Diagnostics: []string{"SEMANTIC_ERROR: x", "UNIMPLEMENTED_ERROR: y"}},
			want:   "not implemented",
		},
		{
			name:   "syntax error beside an unimplemented construct",
			result: fuzzResult{Diagnostics: []string{"UNIMPLEMENTED_ERROR: y", "SYNTAX_ERROR: z"}},
			want:   "syntax error",
		},
		{
			name: "failure",
			result: fuzzResult{
				Failures:    []fuzzFailure{{Bucket: "internal:x"}},
				Diagnostics: []string{"SYNTAX_ERROR: z"},
			},
			want: "failure",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := fuzzStage(test.result); got != test.want {
				t.Errorf("fuzzStage = %q, want %q", got, test.want)
			}
		})
	}
}
