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

// The number of conditional expressions tells which `?` starts one, and that of optional types which one does not.
func TestConditional(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		expression             string
		conditionals, optional int
	}{
		{"b ? x is T : c", 1, 0},
		{"b ? x is int : c", 1, 0},
		{"b ? x is string : true", 1, 0},
		{"b ? x is T|U : c", 1, 0},
		{"b ? x is function () returns T : c", 1, 0},
		{"b ? x is T? : c", 1, 1},
		{"b ? x is int:Signed8 : c", 1, 0},
		{"b ? m:f(a) : m:g(a)", 1, 0},
		{"b ? a:c", 1, 0},
		{"b ? from var i in a select i : c", 1, 0},
		{"b ? from var i in a where i select i : c", 1, 0},
		{"b ? from var i in a collect i : c", 1, 0},
		{"b ? function () => a : c", 1, 0},
		{"b ? x is function : c", 1, 0},
		{"b ? x is T :c", 1, 0},
		{"b ? x is T: c", 1, 0},
		{"c ? m:map(a) : y", 1, 0},
		{"b ? x is isolated function|int : true", 1, 0},
	} {
		unit := parseInput(t, parserInput{test.expression, "function f() {\nvar r = " + test.expression + ";\n}\n"})
		if hasSyntaxError(unit) {
			t.Errorf("%s: syntax error", test.expression)
		}
		conditionals := countNodes(unit, unit.Root(), cst.CONDITIONAL_EXPRESSION)
		optional := countNodes(unit, unit.Root(), cst.OPTIONAL_TYPE_DESC)
		if conditionals != test.conditionals || optional != test.optional {
			t.Errorf("%s: %d conditional expressions and %d optional types, not %d and %d", test.expression, conditionals, optional,
				test.conditionals, test.optional)
		}
	}
}

func countNodes(unit *cst.Unit, node cst.Node, kind cst.SyntaxKind) int {
	if !node.IsPresent() || node.IsToken() {
		return 0
	}
	count := 0
	children := unit.Slots
	if node.IsList() {
		children = unit.Elements
	} else if node.Kind() == kind {
		count++
	}
	for child := range children(node) {
		count += countNodes(unit, child, kind)
	}
	return count
}
