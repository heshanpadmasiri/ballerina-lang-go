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
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	// fuzzReduceChecks is how many smaller programs fuzzReduce tries at most.
	fuzzReduceChecks = 100
	// fuzzReduceBudget is the longest fuzzReduceFailing works on one program. A program with lines missing can
	// take the compiler far longer than the whole one.
	fuzzReduceBudget = time.Minute
)

// fuzzReduce returns src with lines deleted for as long as keeps still accepts it: first half of them at a time,
// then ever smaller runs, down to single lines, and again for as long as something goes. It works
// on lines and not on the syntax tree because the program may be one that the parser fails on.
func fuzzReduce(src string, keeps func(string) bool) string {
	lines := strings.Split(src, "\n")
	checks := 0
	for deleted := true; deleted; {
		deleted = false
		for size := len(lines) / 2; size >= 1; size /= 2 {
			for start := 0; start < len(lines); {
				if checks == fuzzReduceChecks {
					return strings.Join(lines, "\n")
				}
				checks++
				without := slices.Concat(lines[:start], lines[min(start+size, len(lines)):])
				if keeps(strings.Join(without, "\n")) {
					lines, deleted = without, true
				} else {
					start += size
				}
			}
		}
	}
	return strings.Join(lines, "\n")
}

// fuzzReduceFailing returns src with the lines deleted that it could delete within fuzzReduceBudget while the
// program still fails with every bucket in failures. It returns "" when one of them is a hang, since finding that a
// smaller program still hangs takes the whole timeout.
func fuzzReduceFailing(t *testing.T, src string, failures []fuzzFailure) string {
	for _, failure := range failures {
		if strings.HasPrefix(failure.Bucket, "hang:") {
			return ""
		}
	}
	deadline := time.Now().Add(fuzzReduceBudget)
	return fuzzReduce(src, func(smaller string) bool {
		left := time.Until(deadline)
		if left <= 0 {
			return false
		}
		result, err := fuzzCheckIsolatedWithin(fuzzWorker(t, "check"), smaller, left)
		if err != nil {
			return false
		}
		for _, failure := range failures {
			if !slices.ContainsFunc(result.Failures, func(f fuzzFailure) bool { return f.Bucket == failure.Bucket }) {
				return false
			}
		}
		return true
	})
}

func TestFuzzReduce(t *testing.T) {
	t.Parallel()
	src := "a\nb\nBUG 1\nc\nd\ne\nBUG 2\nf\ng"
	keeps := func(smaller string) bool {
		return strings.Contains(smaller, "BUG 1") && strings.Contains(smaller, "BUG 2")
	}
	if got, want := fuzzReduce(src, keeps), "BUG 1\nBUG 2"; got != want {
		t.Errorf("fuzzReduce kept %q, want %q", got, want)
	}
	if got := fuzzReduce(src, func(string) bool { return false }); got != src {
		t.Errorf("fuzzReduce changed a program it could not reduce: %q", got)
	}
	checks := 0
	fuzzReduce(strings.Repeat("a\n", 10*fuzzReduceChecks), func(string) bool {
		checks++
		return false
	})
	if checks != fuzzReduceChecks {
		t.Errorf("fuzzReduce tried %d programs, want %d", checks, fuzzReduceChecks)
	}
}
