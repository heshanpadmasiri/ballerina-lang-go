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

package parser_test

import (
	"testing"

	"github.com/ballerina-nutcracker/ballerina/parser"
)

// Only the first error of a source is reported, so that the corpus would need a file for each of these.
func TestCodePoints(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, source string
		start, end   int // both 0 for a valid source
	}{
		{"white space", "// \t\f\r\n", 0, 0},
		{"allowed next to disallowed ones", "// \x7f\u00a0\ufdcf\ufdf0\ufffd\U0001fffd", 0, 0},
		{"encoded surrogate", "// \xed\xa0\x80.", 3, 6},
		{"one byte", "// é\xffé\xff", 5, 6},
		{"incomplete character", "// \xc3", 3, 4},
		{"null", "// \x00\x00", 3, 4},
		{"vertical tab", "/\x0b", 1, 2},
		{"start of C1", "// \u0080", 3, 5},
		{"end of C1", "// \u009f", 3, 5},
		{"start of the block of non-characters", "// \ufdd0", 3, 6},
		{"end of the block of non-characters", "// \ufdef", 3, 6},
		{"end of plane 0", "// \ufffe", 3, 6},
		{"end of plane 1", "// \U0001ffff", 3, 7},
	} {
		ctx := newParserContext()
		if _, err := parser.GetSyntaxTree(ctx, "test.bal", test.source); err != nil {
			t.Fatal(err)
		}
		found := ctx.Diagnostics()
		if len(found) == 0 && test.end == 0 {
			continue
		}
		if len(found) != 1 {
			t.Errorf("%s: %d errors", test.name, len(found))
			continue
		}
		location := found[0].Location()
		if start, end := location.StartOffset(), location.EndOffset(); start != test.start || end != test.end {
			t.Errorf("%s: error at %d to %d, not %d to %d", test.name, start, end, test.start, test.end)
		}
	}
}
