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

	"github.com/ballerina-nutcracker/ballerina/cst"
)

// TestNaturalInStatementHead checks where a prompt and where the body of the statement follows the word natural. A
// corpus program that runs cannot have a prompt, because only the parser supports natural expressions.
func TestNaturalInStatementHead(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		statement string
		prompts   int
	}{
		{"if natural {p} { }", 1},
		{"if natural(m) {a ( b} == x { }", 1},
		{"if natural {p}.a { }", 1},
		{"if natural {p} | x { }", 1},
		{"if natural {p} ? a : b { }", 1},
		{"while natural {p} { foo(); }", 1},
		{"foreach var a in natural {p} { }", 1},
		{"match natural {p} { 1 => { } }", 1},
		{"if a { } else if natural {p} { }", 1},
		{"if natural {p}[0] { }", 1},
		{"if natural {p} ... a { }", 1},
		{"if natural {a ${b({c: 1})} d} == x { }", 1},
		{"if natural { }", 0},
		{"if natural(a) { b = {c: 1}.d; }", 0},
		{"if natural(a) { record { }? b = (); }", 0},
		{"if natural(a) { if b { } { } }", 0},
		{"if natural(a) { foo({b: 1}); }", 0},
		{"if a { } else if natural(a) { foo({b: 1}); }", 0},
		{"while natural(a) { foo({b: 1}); }", 0},
		{"foreach var a in natural(a) { foo({b: 1}); }", 0},
		{"match natural(a) { 1 => { } }", 0},
		{"x = natural {p};", 1},
		{"x = natural(a);", 0},
	} {
		// The parentheses make the source scan read over the statement before the parser does. See TestSourceScan too.
		input := parserInput{test.statement, "function f() {\n(function () { " + test.statement + " }).call();\n}\n"}
		unit := parseInput(t, input)
		if hasSyntaxError(unit) {
			t.Errorf("%s: syntax error", test.statement)
		}
		prompts := 0
		for _, token := range appendTokens(nil, unit, unit.Root()) {
			if token.Kind() == cst.NATURAL_KEYWORD {
				prompts++
			}
		}
		if prompts != test.prompts {
			t.Errorf("%s: %d prompts, not %d", test.statement, prompts, test.prompts)
		}
	}
}
