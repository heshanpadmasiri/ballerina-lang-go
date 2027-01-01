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
		{"x is T ? a : b", 1, 0},
		{"x is T?[]", 0, 1},
		{"x is T?[n] && b", 0, 1},
		{"x is T ? [a] : [b]", 1, 0},
		{"x is int ? [a, b][0] : c is U?[] ? [1] : [2]", 2, 1},
		{"c ? x is T?[n] : y", 1, 1},
		{"c ? x is T ? [n] : y", 1, 1},
		{"c?x is T?[n]:y", 1, 1},
		{"c ? x is T ? [n] : [m] : y", 2, 0},
		{"c ? x is T?[n] : b ? d : e", 2, 1},
		{"c ? f(x is T ? [n] : [m]) : y", 2, 0},
		{"c ? d ? x is T?[n] : y : z", 2, 1},
		{"c ? d ? x is T ? [n] : y : z : w", 3, 0},
		{"x is T ? [a ? b : c] : [d]", 2, 0},
		{"x is T?[n] ? m:a : b", 1, 1},
		{"x is T?[n] || y is m:T", 0, 1},
		{"x is T ? {a: 1} : {b: 2}", 1, 0},
		{"x is T?[] && y == m:'type", 0, 1},
		{"x is T?[] && é:f(y)", 0, 1},
		{"x is T?[] || y.<m:*> == z", 0, 1},
		{"x is T ? [a]:true", 1, 0},
		{"c ? x is T ? [n]:true:false", 2, 0},
		{"c ? x is T ? [n] : 2:3", 2, 0},
		{"c ? x is T ? [a] : y is U[]? && b : d", 2, 1},
		{"x is T ? [1] + <U?>y : [2]", 1, 1},
		{"x is T ? [a] is record {| int a; |} : b", 1, 0},
		{"c ? x is T ? [n] : from U? i in xs select i : [m]", 2, 1},
		{"c ? x is T ? [n] : let U? d = 1, U? e = 2 in [d] : [m]", 2, 2},
		{"c ? x is T ? [n] : from var i in xs order by i, j select i : [m]", 2, 0},
		{"from var x in xs where x is T? let U y = x select y", 0, 1},
		{"from var x in xs where x is T? from var y in ys select y", 0, 1},
		{"from var x in xs where x is T ? let int a = 1 in b : c select x", 1, 0},
		{"from var x in xs where x is T?[] order by i, c ? a : b select x", 1, 1},
		{"from var x in xs where x is T? let U y = x order by y, c ? a : b select y", 1, 1},
		{"c ? x is T ? [n] : from var i in xs group by int? k = i, int? l = i select k : [m]", 2, 2},
		{"x is T?[] && y.join(z) ? a : b", 1, 1},
		{"from var x in xs let boolean y = x is T? let U z = 1 select y", 0, 1},
		{"from var x in xs where x is T? let U y = c ? a : b select y", 1, 1},
		{"from var x in xs where x is T? from U y in c ? a : b select y", 1, 1},
		{"c ? x is T ? [n] : from var i in xs join U? j in ys on i equals j select i : [m]", 2, 1},
		{"c ? x is T ? [n] : from var i in xs where i is U? select i : [m]", 2, 1},
		{"c ? (d ? x is T?[n] : y) : z", 2, 1},
		{"[x is T?[1], c ? a : b]", 1, 1},
		{"x is T?[1] && int:abs(1) == 1", 0, 1},
		{"x is T?[1] && error:message(e) == y", 0, 1},
		{"x is T?[1] && c ? error(\"a\") : z", 1, 1},
		{"x is T?[1] && c ? {a: 1} : z", 1, 1},
		{"x is T?[1] && c ? (a) : z", 1, 1},
		{"x is T?[1] && c ? -1 : z", 1, 1},
		{"x is T?[1] && c ? <int>a : z", 1, 1},
		{"x is T?[1] && c ? true : z", 1, 1},
		{"x is T?[1] && c ? \"a\" : z", 1, 1},
		{"x is T?[1] && m:\\u{61}b(y)", 0, 1},
		{"x is T ? [a] + b:2", 1, 0},
		{"x is T ? let int a = 1 in b : c", 1, 0},
		{"from var x in xs where x is T?[] order by c ? a : b select x", 1, 1},
		{"[from var x in xs where x is T?[] let int y = 1 select y, c ? a : b]", 1, 1},
		{"[from var x in xs where x is T?[] let int y = 1 collect y, c ? a : b]", 1, 1},
		{"[from var x in xs where x is T?[] order by x.length() collect x, c ? a : b]", 1, 1},
		{"from var x in xs where x is T?[] let int y = 1 group by y collect c ? a : b", 1, 1},
		{"c ? x is T ? [n] : from var i in xs order by i group by int? k = i select k : [m]", 2, 1},
		{"from var x in xs where x is T? collect x", 0, 1},
		{"from var x in xs where x is T? group by x select x", 0, 1},
		{"c ? x is T ? [n] : from var i in xs where i is U? collect i : [m]", 2, 1},
		{"from var x in xs where x is T ? group : b select x", 1, 0},
		{"c ? x is T ? [n] : from var i in xs let int a = i.collect(z), int k = a select k : [m]", 2, 0},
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

// TestMappingInCondition has the statements whose body can look like a mapping after a `?`.
func TestMappingInCondition(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		statement    string
		conditionals int
	}{
		{"if x is T? { }", 0},
		{"if x is T? { } else { }", 0},
		{"while x is T? { x = y; }", 0},
		{"match x is T? { _ => { } }", 0},
		{"if x is T ? {a: 1} : {b: 1} { }", 1},
		{"if x is T ? {a: 1}.a : false { }", 1},
		{"if x is T ? {a: 1} & y : false { }", 1},
		{"if x is T ? {a: 1} == y : false { }", 1},
		{"if x is T ? {a: 1} ? b : c : false { }", 2},
	} {
		unit := parseInput(t, parserInput{test.statement, "function f() {\n" + test.statement + "\ny = z;\n}\n"})
		if hasSyntaxError(unit) {
			t.Errorf("%s: syntax error", test.statement)
		}
		if got := countNodes(unit, unit.Root(), cst.CONDITIONAL_EXPRESSION); got != test.conditionals {
			t.Errorf("%s: %d conditional expressions, not %d", test.statement, got, test.conditionals)
		}
	}
}
