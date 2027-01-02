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

// This file checks the properties every compilation must keep, whatever its source: it never crashes, never reports
// an internal error and always ends within a time and memory limit. A source may be rejected, but only with syntax,
// semantic or unimplemented-feature diagnostics.

package corpus

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/ballerina-nutcracker/ballerina/projects"
	"github.com/ballerina-nutcracker/ballerina/tools/diagnostics"
)

// fuzzFailure is one violation of a property.
type fuzzFailure struct {
	// Bucket names the cause of the failure rather than the source that showed it, so two sources that fail for the
	// same reason share a bucket.
	Bucket string `json:"bucket"`
	// Detail is the evidence: the diagnostic, or the panic message and its stack.
	Detail string `json:"detail"`
}

// fuzzResult is the outcome of checking one source.
type fuzzResult struct {
	Failures []fuzzFailure `json:"failures"`
	// Diagnostics are the diagnostics of the compilation, rendered.
	Diagnostics []string `json:"diagnostics"`
	// Elapsed is how long the compilation took.
	Elapsed time.Duration `json:"elapsed"`
}

func lineCount(src string) int {
	return strings.Count(src, "\n") + 1
}

const internalErrorCode = "INTERNAL_ERROR"

// fuzzBallerinaEnv returns the Ballerina environment to compile against.
func fuzzBallerinaEnv() (fs.FS, error) {
	path, err := getBallerinaEnvPath()
	if err != nil {
		return nil, err
	}
	return os.DirFS(path), nil
}

// fuzzCheck compiles src to BIR the way `bal run` compiles a single source file, without running it, and reports a
// panic it can recover and every internal error diagnostic. env is the Ballerina environment to compile against.
//
// fuzzCheck does not bound time or memory, and a panic on a goroutine the compiler started ends the process.
// fuzzRunWorker and fuzzCheckIsolated cover those.
func fuzzCheck(src string, env fs.FS) (result fuzzResult) {
	start := time.Now()
	defer func() {
		if recovered := recover(); recovered != nil {
			stack := debug.Stack()
			if modulePanic, ok := recovered.(*projects.ModulePanic); ok {
				stack = modulePanic.Stack
			}
			result.Failures = append(result.Failures, fuzzFailure{
				Bucket: "panic:" + strings.Join(inRepoFrames(firstGoroutine(string(stack)), 3), " < "),
				Detail: fmt.Sprintf("panic: %v\n\n%s", recovered, stack),
			})
		}
		result.Elapsed = time.Since(start)
	}()

	const path = "fuzz.bal"
	loaded, err := projects.Load(fstest.MapFS{path: {Data: []byte(src)}}, path, projects.ProjectLoadConfig{
		BallerinaEnvFs: env,
	})
	if err != nil {
		result.Failures = append(result.Failures,
			fuzzFailure{Bucket: "load:" + normalizeMessage(err.Error()), Detail: err.Error()})
		return result
	}
	for _, diagnostic := range loaded.Diagnostics().Diagnostics() {
		result.Diagnostics = append(result.Diagnostics, render(diagnostic))
	}
	if loaded.Diagnostics().HasErrors() {
		return result
	}
	compilation := loaded.Project().CurrentPackage().Compilation()
	diagnosticResult := compilation.DiagnosticResult()
	for _, diagnostic := range diagnosticResult.Diagnostics() {
		result.Diagnostics = append(result.Diagnostics, render(diagnostic))
		info := diagnostic.DiagnosticInfo()
		if info.Code() != internalErrorCode {
			continue
		}
		bucket := "internal:" + normalizeMessage(info.MessageFormat())
		if !slices.ContainsFunc(result.Failures, func(f fuzzFailure) bool { return f.Bucket == bucket }) {
			result.Failures = append(result.Failures, fuzzFailure{Bucket: bucket, Detail: render(diagnostic)})
		}
	}
	if !diagnosticResult.HasErrors() {
		projects.NewBallerinaBackend(compilation).BIRPackages()
	}
	return result
}

// render returns a diagnostic as text that starts with its code.
func render(diagnostic diagnostics.Diagnostic) string {
	return diagnostic.DiagnosticInfo().Code() + ": " + diagnostic.String()
}

var (
	quotedText = regexp.MustCompile(`'[^']*'`)
	digits     = regexp.MustCompile(`[0-9]+`)
)

// normalizeMessage removes from a message what comes from the source it is about, its quoted names and its numbers,
// so that the message names only the cause.
func normalizeMessage(message string) string {
	message = quotedText.ReplaceAllString(message, "'_'")
	return digits.ReplaceAllString(message, "N")
}

const modulePath = "github.com/ballerina-nutcracker/ballerina/"

// fuzzHarnessPackage starts the functions of this package in a stack trace. They are the checker, not the compiler.
const fuzzHarnessPackage = "corpus."

// firstGoroutine returns the first goroutine of a Go stack trace: the lines from its `goroutine N [state]:` header up
// to the blank line that ends it.
func firstGoroutine(trace string) string {
	goroutines := splitGoroutines(trace)
	if len(goroutines) == 0 {
		return ""
	}
	return goroutines[0]
}

// splitGoroutines returns the goroutines of a Go stack trace, each starting at its `goroutine N [state]:` header.
func splitGoroutines(trace string) []string {
	var goroutines []string
	for block := range strings.SplitSeq(trace, "\n\n") {
		if start := strings.Index(block, "goroutine "); start == 0 || start > 0 && block[start-1] == '\n' {
			goroutines = append(goroutines, block[start:])
		}
	}
	return goroutines
}

// inRepoFrames returns the innermost functions of this repository on a goroutine's stack, at most limit of them,
// without their arguments. When the stack was taken while a panic unwound, only the frames that panicked count.
func inRepoFrames(goroutine string, limit int) []string {
	var frames []string
	for line := range strings.SplitSeq(goroutine, "\n") {
		if strings.HasPrefix(line, "panic(") {
			// The frames above this one belong to the deferred call that took the stack.
			frames = frames[:0]
			continue
		}
		function, ok := strings.CutPrefix(line, modulePath)
		if !ok || strings.HasPrefix(function, fuzzHarnessPackage) {
			continue
		}
		if args := strings.LastIndex(function, "("); args >= 0 {
			function = function[:args]
		}
		frames = append(frames, function)
	}
	if len(frames) > limit {
		frames = frames[:limit]
	}
	return frames
}

const (
	// fuzzTimeout is the longest a compilation may take. A source that needs longer fails the bounded time property.
	fuzzTimeout = time.Minute

	// workerGrace is how long past fuzzTimeout fuzzCheckIsolated waits for a worker to report its own timeout.
	workerGrace = 10 * time.Second

	// maxStack bounds goroutine stacks in a worker, so runaway recursion ends the worker quickly instead of growing
	// the stack to the default limit of 1 GB.
	maxStack = 64 << 20

	memorySamplePeriod = 50 * time.Millisecond

	// resultPrefix starts the line of a worker's output that holds its fuzzResult.
	resultPrefix = "fuzz-result: "
)

// fuzzMemoryBudget returns how much heap compiling src may use: a fixed allowance plus an allowance for each line.
// The largest benchmark program, 265,026 lines, peaks at about 7.4 KB a line.
func fuzzMemoryBudget(src string) uint64 {
	return 512<<20 + uint64(lineCount(src))*16<<10
}

// fuzzRunWorker is the worker side of fuzzCheckIsolated. It reads one source from in, checks it against env and
// writes the result to out. A compilation that outlives fuzzTimeout or outgrows fuzzMemoryBudget is reported as a
// failure and left running, so the process must exit when fuzzRunWorker returns.
func fuzzRunWorker(in io.Reader, out io.Writer, env fs.FS) error {
	source, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	src := string(source)
	debug.SetMaxStack(maxStack)

	checked := make(chan fuzzResult, 1)
	go func() { checked <- fuzzCheck(src, env) }()

	result := fuzzAwaitCheck(checked, fuzzMemoryBudget(src), fuzzTimeout)
	encoded, err := json.Marshal(result)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "%s%s\n", resultPrefix, encoded)
	return err
}

// fuzzAwaitCheck waits for a check to finish and returns its result, or the failure of a check that takes longer than
// limit or grows the heap past budget bytes.
func fuzzAwaitCheck(checked <-chan fuzzResult, budget uint64, limit time.Duration) fuzzResult {
	start := time.Now()
	timeout := time.NewTimer(limit)
	defer timeout.Stop()
	sample := time.NewTicker(memorySamplePeriod)
	defer sample.Stop()
	heap := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	for {
		select {
		case result := <-checked:
			return result
		case <-timeout.C:
			stacks := allStacks()
			return fuzzResult{Elapsed: time.Since(start), Failures: []fuzzFailure{{
				Bucket: "hang:" + busyStage(stacks),
				Detail: fmt.Sprintf("still compiling after %v\n\n%s", limit, stacks),
			}}}
		case <-sample.C:
			metrics.Read(heap)
			if used := heap[0].Value.Uint64(); used > budget {
				stacks := allStacks()
				return fuzzResult{Elapsed: time.Since(start), Failures: []fuzzFailure{{
					Bucket: "oom:" + busyStage(stacks),
					Detail: fmt.Sprintf("heap grew to %d MB, over the budget of %d MB\n\n%s", used>>20, budget>>20, stacks),
				}}}
			}
		}
	}
}

func allStacks() string {
	buffer := make([]byte, 1<<20)
	for {
		if n := runtime.Stack(buffer, true); n < len(buffer) {
			return string(buffer[:n])
		}
		buffer = make([]byte, 2*len(buffer))
	}
}

// busyStage names the compiler stage a stack trace of every goroutine shows at work, on a goroutine that is executing
// or failing that on one that is blocked. The stage is the top-level package of the function package projects
// called, and not of the innermost function, which is often a helper that several stages share.
func busyStage(stacks string) string {
	goroutines := splitGoroutines(stacks)
	blockedStage := "unknown"
	for _, executingOnly := range []bool{true, false} {
		for _, goroutine := range goroutines {
			header, _, _ := strings.Cut(goroutine, "\n")
			executing := strings.Contains(header, "[running") || strings.Contains(header, "[runnable")
			if executingOnly && !executing {
				continue
			}
			stage, ok := goroutineStage(goroutine)
			if !ok {
				continue
			}
			if executingOnly || stage != driverPackage {
				return stage
			}
			// The driver waits for its stages, so it is the answer only when no goroutine is inside a stage.
			blockedStage = stage
		}
	}
	return blockedStage
}

func goroutineStage(goroutine string) (string, bool) {
	frames := inRepoFrames(goroutine, math.MaxInt)
	if len(frames) == 0 {
		return "", false
	}
	stage := topLevelPackage(frames[0])
	for _, frame := range frames[1:] {
		if stage == driverPackage || topLevelPackage(frame) == driverPackage {
			break
		}
		stage = topLevelPackage(frame)
	}
	return stage, true
}

// driverPackage is the package that runs the compiler's stages one after another.
const driverPackage = "projects"

func topLevelPackage(frame string) string {
	pkg, _, _ := strings.Cut(frame, ".")
	pkg, _, _ = strings.Cut(pkg, "/")
	return pkg
}

// fuzzCheckIsolated checks src in a worker process of its own, so that a compilation that ends the process or never
// finishes is reported as a failure like any other. worker is the command of fuzzWorker, not yet started.
func fuzzCheckIsolated(worker *exec.Cmd, src string) (fuzzResult, error) {
	return fuzzCheckIsolatedWithin(worker, src, fuzzTimeout+workerGrace)
}

// fuzzCheckIsolatedWithin is fuzzCheckIsolated with the time after which a worker that has not answered is killed.
func fuzzCheckIsolatedWithin(worker *exec.Cmd, src string, limit time.Duration) (fuzzResult, error) {
	var stdout, stderr bytes.Buffer
	worker.Stdin = strings.NewReader(src)
	worker.Stdout = &stdout
	worker.Stderr = &stderr

	start := time.Now()
	if err := worker.Start(); err != nil {
		return fuzzResult{}, err
	}
	var killed atomic.Bool
	kill := time.AfterFunc(limit, func() {
		killed.Store(true)
		_ = worker.Process.Kill()
	})
	waitErr := worker.Wait()
	kill.Stop()
	elapsed := time.Since(start)

	if result, ok := parseResult(stdout.String()); ok {
		return result, nil
	}
	if killed.Load() {
		return fuzzResult{Elapsed: elapsed, Failures: []fuzzFailure{{
			Bucket: "hang:unknown",
			Detail: fmt.Sprintf("the worker did not answer within %v", limit),
		}}}, nil
	}
	trace := stderr.String()
	var exit *exec.ExitError
	goroutine := firstGoroutine(trace)
	if !errors.As(waitErr, &exit) || goroutine == "" {
		return fuzzResult{}, fmt.Errorf("fuzz worker gave no result: %w\n%s", errOrNoOutput(waitErr), trace)
	}
	// A Go process that dies prints why, then the stack of the goroutine that brought it down.
	bucket := "fatal:" + strings.Join(inRepoFrames(goroutine, 1), "")
	if strings.Contains(trace[:strings.Index(trace, goroutine)], "panic: ") {
		bucket = "panic:" + strings.Join(inRepoFrames(goroutine, 3), " < ")
	}
	return fuzzResult{Elapsed: elapsed, Failures: []fuzzFailure{{Bucket: bucket, Detail: trace}}}, nil
}

func errOrNoOutput(err error) error {
	if err != nil {
		return err
	}
	return errors.New("it exited without writing one")
}

func parseResult(output string) (fuzzResult, bool) {
	for line := range strings.SplitSeq(output, "\n") {
		encoded, ok := strings.CutPrefix(line, resultPrefix)
		if !ok {
			continue
		}
		var result fuzzResult
		if err := json.Unmarshal([]byte(encoded), &result); err != nil {
			return fuzzResult{}, false
		}
		return result, true
	}
	return fuzzResult{}, false
}

func TestFuzzNormalizeMessage(t *testing.T) {
	t.Parallel()
	const want = "no field '_' in record with N fields"
	if got := normalizeMessage("no field 'v12' in record with 3 fields"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestFuzzMemoryBudget(t *testing.T) {
	t.Parallel()
	if got, want := fuzzMemoryBudget("int x = 1;"), uint64(512<<20+16<<10); got != want {
		t.Errorf("fuzzMemoryBudget of one line = %d, want %d", got, want)
	}
}

func TestFuzzCheckAcceptsValidOutcomes(t *testing.T) {
	t.Parallel()
	env, err := fuzzBallerinaEnv()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, src      string
		wantDiagnostic string
	}{
		{name: "compiles", src: "public function main() {\n    int x = 1;\n    _ = x;\n}\n"},
		{name: "syntax error", src: "public function main() {\n    int x = 1\n}\n", wantDiagnostic: "SYNTAX_ERROR"},
		{name: "semantic error", src: "public function main() {\n    int x = \"a\";\n}\n", wantDiagnostic: "SEMANTIC_ERROR"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			result := fuzzCheck(test.src, env)
			if len(result.Failures) != 0 {
				t.Errorf("failures: %+v", result.Failures)
			}
			reported := strings.Join(result.Diagnostics, "\n")
			if !strings.Contains(reported, test.wantDiagnostic) {
				t.Errorf("diagnostics %q do not include %q", reported, test.wantDiagnostic)
			}
			if result.Elapsed <= 0 {
				t.Errorf("elapsed %v", result.Elapsed)
			}
		})
	}
}

func TestFuzzAwaitCheckReportsHang(t *testing.T) {
	t.Parallel()
	result := fuzzAwaitCheck(make(chan fuzzResult), math.MaxUint64, 10*time.Millisecond)
	if len(result.Failures) != 1 || !strings.HasPrefix(result.Failures[0].Bucket, "hang:") {
		t.Errorf("failures %+v, want one hang", result.Failures)
	}
}

func TestFuzzAwaitCheckReportsMemory(t *testing.T) {
	t.Parallel()
	result := fuzzAwaitCheck(make(chan fuzzResult), 1, time.Minute)
	if len(result.Failures) != 1 || !strings.HasPrefix(result.Failures[0].Bucket, "oom:") {
		t.Errorf("failures %+v, want oom", result.Failures)
	}
}

// fuzzWorkerEnv makes this test binary, run again with only TestFuzzWorker, act as a worker in the way it names.
const fuzzWorkerEnv = "BAL_FUZZ_WORKER"

// TestFuzzWorker is the worker process of a fuzz check. It does nothing when run as a test. It is not parallel
// because, as a worker, it is the only test of its process.
func TestFuzzWorker(t *testing.T) {
	switch os.Getenv(fuzzWorkerEnv) {
	case "":
		t.Skip("runs only as the worker process of a fuzz check")
	case "check":
		env, err := fuzzBallerinaEnv()
		if err == nil {
			err = fuzzRunWorker(os.Stdin, os.Stdout, env)
		}
		if err != nil {
			t.Fatal(err)
		}
	case "panic-on-goroutine":
		_, _ = io.ReadAll(os.Stdin)
		go diesOnItsOwnGoroutine()
		time.Sleep(time.Minute)
	case "overflow":
		_, _ = io.ReadAll(os.Stdin)
		debug.SetMaxStack(maxStack)
		os.Exit(overflowsTheStack(1))
	case "stuck":
		time.Sleep(time.Minute)
	}
}

//go:noinline
func diesOnItsOwnGoroutine() {
	panic("boom")
}

//go:noinline
func overflowsTheStack(n int) int {
	if n < 0 {
		return 0
	}
	return overflowsTheStack(n+1) + n
}

// fuzzWorker returns the command of a worker process: this test binary, run again as TestFuzzWorker.
func fuzzWorker(tb testing.TB, mode string) *exec.Cmd {
	tb.Helper()
	executable, err := os.Executable()
	if err != nil {
		tb.Fatal(err)
	}
	worker := exec.Command(executable, "-test.run=^TestFuzzWorker$")
	worker.Env = append(os.Environ(), fuzzWorkerEnv+"="+mode)
	return worker
}

func TestFuzzCheckIsolated(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "js" {
		t.Skip("js/wasm cannot start a worker process")
	}
	t.Run("a worker's result comes back", func(t *testing.T) {
		t.Parallel()
		result, err := fuzzCheckIsolated(fuzzWorker(t, "check"), "public function main() {\n    int x = \"a\";\n}\n")
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Failures) != 0 || len(result.Diagnostics) == 0 {
			t.Errorf("got %+v, want diagnostics and no failures", result)
		}
	})
	// A worker in these tests fails in this package, whose frames never name a cause, so the buckets end at the colon.
	t.Run("a panic that ends the worker is a failure", func(t *testing.T) {
		t.Parallel()
		result, err := fuzzCheckIsolated(fuzzWorker(t, "panic-on-goroutine"), "")
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Failures) != 1 || result.Failures[0].Bucket != "panic:" ||
			!strings.Contains(result.Failures[0].Detail, "diesOnItsOwnGoroutine") {
			t.Errorf("got %+v, want a panic with its stack", result.Failures)
		}
	})
	t.Run("a stack overflow is a failure", func(t *testing.T) {
		t.Parallel()
		result, err := fuzzCheckIsolated(fuzzWorker(t, "overflow"), "")
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Failures) != 1 || result.Failures[0].Bucket != "fatal:" ||
			!strings.Contains(result.Failures[0].Detail, "stack overflow") {
			t.Errorf("got %+v, want a fatal error", result.Failures)
		}
	})
	t.Run("a worker that never answers is a hang", func(t *testing.T) {
		t.Parallel()
		result, err := fuzzCheckIsolatedWithin(fuzzWorker(t, "stuck"), "", 200*time.Millisecond)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Failures) != 1 || result.Failures[0].Bucket != "hang:unknown" {
			t.Errorf("got %+v, want hang:unknown", result.Failures)
		}
	})
	t.Run("a worker that exits without a result is an error, not a failure of the source", func(t *testing.T) {
		t.Parallel()
		if result, err := fuzzCheckIsolated(fuzzWorker(t, "silent"), ""); err == nil {
			t.Errorf("got %+v, want an error", result)
		}
	})
}
