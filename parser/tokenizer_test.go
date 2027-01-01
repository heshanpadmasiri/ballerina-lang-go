// Copyright (c) 2027, WSO2 LLC. (http://www.wso2.com).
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

package parser

import (
	"strings"
	"testing"
)

// TestPeekUpToTheSizeOfTheRing is a Go test because it checks the exact limit, and the order of the tokens around the end
// of the ring.
func TestPeekUpToTheSizeOfTheRing(t *testing.T) {
	t.Parallel()
	const names = "abcdefghijklmnopqrstuvwxyz"
	reader := recoveryHandler(strings.Join(strings.Split(names, ""), " ")).tokenReader
	// Start in the middle of the ring, so that the tokens go around its end.
	for range 3 {
		reader.PeekN(2)
		reader.Read()
	}
	for n := 1; n <= ringSize; n++ {
		if got, want := reader.builder.Text(reader.PeekN(n)), names[2+n:3+n]; got != want {
			t.Errorf("PeekN(%d) is %q, not %q", n, got, want)
		}
	}
	if reader.ctx.HasErrors() {
		t.Error("an error is reported for a token that fits")
	}
	if got, want := reader.builder.Text(reader.Read()), "d"; got != want {
		t.Errorf("the next token is %q, not %q", got, want)
	}
	reader.PeekN(ringSize + 1)
	if !reader.ctx.HasErrors() {
		t.Error("no error is reported for a token that does not fit")
	}
}
