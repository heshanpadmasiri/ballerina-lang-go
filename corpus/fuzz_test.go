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

// fuzzProgram returns the program of a seed. The seed decides a tape of random bytes, which the generator reads its
// choices from; tapes differ in length because a short one gives a small program.
func fuzzProgram(seed uint64) string {
	random := rand.New(rand.NewPCG(seed, 0))
	tape := make([]byte, random.IntN(fuzzMaxTapeLength+1))
	for i := range tape {
		tape[i] = byte(random.UintN(256))
	}
	return fuzzModule(tape)
}

// TestFuzzFrontend checks that the frontend keeps its properties on programs generated from the grammar: whatever
// the program, compiling it never crashes, never reports an internal error and ends within the time and memory
// limits. It writes each failure to standard error with the seed and the program, once for each bucket, and saves
// nothing. It runs only when asked to, with -fuzz-time or -fuzz-seed: see `make fuzz`.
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
		src := fuzzProgram(seed)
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
		next    atomic.Uint64
		checked atomic.Uint64
		mu      sync.Mutex
		seen    = map[string]bool{}
		wg      sync.WaitGroup
	)
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for time.Now().Before(deadline) && !t.Failed() {
				seed := first + next.Add(1) - 1
				src := fuzzProgram(seed)
				result, err := fuzzCheckIsolated(fuzzWorker(t, "check"), src)
				if err != nil {
					t.Errorf("seed %d: %v", seed, err)
					return
				}
				checked.Add(1)
				mu.Lock()
				fresh := false
				for _, failure := range result.Failures {
					if !seen[failure.Bucket] {
						seen[failure.Bucket] = true
						fresh = true
						fmt.Fprintf(os.Stderr, "seed: %d\nbucket: %s\n%s\n", seed, failure.Bucket, failure.Detail)
					}
				}
				if fresh {
					fmt.Fprintf(os.Stderr, "program of seed %d:\n%s\n", seed, src)
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	fmt.Fprintf(os.Stderr, "checked %d programs from seed %d on\n", checked.Load(), first)
	if len(seen) > 0 {
		t.Errorf("%d distinct failures, each written above with its seed and program", len(seen))
	}
}
