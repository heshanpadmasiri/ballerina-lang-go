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

import "testing"

// TestUnclosedDocBacktick has documentation that ends in a backtick expression. The parser did not return for some. Most
// end the file there or have other line ends, and a corpus program has neither.
func TestUnclosedDocBacktick(t *testing.T) {
	t.Parallel()
	for _, documentation := range []string{
		"# `", "# `a", "# `a.b", "# `a(", "# `\\u{61}", "# function `a", "# a `b c",
	} {
		for _, rest := range []string{"", "\n", "\r\n", "\nfunction f() {\n}\n", "\n# b\nfunction f() {\n}\n"} {
			unit := parseInput(t, parserInput{documentation, documentation + rest})
			if !hasSyntaxError(unit) {
				t.Errorf("%q: no error", documentation+rest)
			}
		}
	}
}
