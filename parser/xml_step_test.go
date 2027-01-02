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

// TestXMLChildrenStep has one line for each form of an expression with `/` and `<`.
func TestXMLChildrenStep(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		expression string
		steps      int
		casts      int
	}{
		{"x/<a>", 1, 0},
		{"x/<*>", 1, 0},
		{"x/<a|p:b|p:*>", 1, 0},
		{"x/<p:a|b>", 1, 0},
		{"x/<p:a|p:b>/<c>", 2, 0},
		{"x/<'a|\\u{62}>", 1, 0},
		{"x/<a1|a2|a3|a4|a5|a6|a7|a8|a9|a10|a11|a12>", 1, 0},
		{"x/<a>[0].m(b)", 1, 0},
		{"x/<a>.<b>", 1, 0},
		{"x/<a> + b", 1, 0},
		{"x/<a> - b", 1, 0},
		{"x/<a> is T", 1, 0},
		{"x/<a> !is T", 1, 0},
		{"c ? x/<a> : b", 1, 0},
		{"[x/<a>, b]", 1, 0},
		{"from var y in x/<a> let int z = 1 select y", 1, 0},
		{"from var y in x/<a> from var z in y select z", 1, 0},
		{"from var y in xs where y == x/<a> group by y select y", 1, 0},
		{"from var y in xs where y == x/<a> collect y", 1, 0},
		{"x/<a> < b", 1, 0},
		{"x/<a|b> < m:c", 1, 0},
		{"a/<T>b", 0, 1},
		{"f(x/<a> < b, c > d)", 1, 0},
		{"from var y in ys let xml z = x/<a> let int w = 1 select y", 1, 0},
		{"from var y in ys order by x/<a> let int w = 1 select y", 1, 0},
		{"a/<T>int:abs(b)", 0, 1},
		{"a/<T>error(b).message()", 0, 1},
		{"a/<T>error E(b).message()", 0, 1},
		{"a/<T>table key(k) [{k: b}].length()", 0, 1},
		{"a/<T>error m:E(b).message()", 0, 1},
		{"a/<T>table [{k: b}].length()", 0, 1},
		{"c ? a/<T>null : b", 0, 1},
		{"a/<T><-1|1>b", 0, 2},
		{"a/<T><+1|2>b", 0, 2},
		{"a/<T><record {int n;}>b", 0, 2},
		{"a/<T><object {}>b", 0, 2},
		{"a/<T><record {| int n; |}>b", 0, 2},
		{"a/<T><map<stream<T, U>>>b", 0, 2},
		{"a/<T>string `1`.length()", 0, 1},
		{"a/<T><map<U>>b", 0, 2},
		{"a/<T><U[]>b", 0, 2},
		{"a / <T>b", 0, 1},
		{"a/<m:T>b", 0, 1},
		{"a/<T|U>b", 0, 1},
		{"a/<T & U>b", 0, 1},
		{"a/<T?>b", 0, 1},
		{"a/<map<T>>b", 0, 1},
		{"a/<int>b", 0, 1},
		{"a/<T>(b)", 0, 1},
		{"a/<T><U>b", 0, 2},
		{"a/<T>1", 0, 1},
		{"a/<T>check b", 0, 1},
		{"a/<T>~b", 0, 1},
		{"a / <T>-b", 0, 1},
		{"a / <T>[b]", 0, 1},
		{"a / <T>{b: 1}", 0, 1},
		{"a/ <T>let int b = 1 in b", 0, 1},
	} {
		unit := parseInput(t, parserInput{test.expression, "function f() {\nvar r = " + test.expression + ";\n}\n"})
		if hasSyntaxError(unit) {
			t.Errorf("%s: syntax error", test.expression)
		}
		steps := countNodes(unit, unit.Root(), cst.XML_STEP_EXPRESSION)
		casts := countNodes(unit, unit.Root(), cst.TYPE_CAST_EXPRESSION)
		if steps != test.steps || casts != test.casts {
			t.Errorf("%s: %d steps and %d type casts, not %d and %d", test.expression, steps, casts, test.steps, test.casts)
		}
	}
}

func TestDivisionInStatementHead(t *testing.T) {
	t.Parallel()
	const statement = "if y == a / <T>{b: 1}.b { }"
	unit := parseInput(t, parserInput{statement, "function f() {\n" + statement + "\n}\n"})
	if hasSyntaxError(unit) || countNodes(unit, unit.Root(), cst.TYPE_CAST_EXPRESSION) != 1 {
		t.Errorf("%s: a syntax error or no type cast", statement)
	}
}

// TestXMLStepBefore has the tokens that can start an expression, but not after the step before them.
func TestXMLStepBefore(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		statements  string
		diagnostics int
	}{
		{"foreach var y in x/<a> { }", 0},
		{"if y == x/<a> { }", 0},
		{"while y == x/<a> { }", 0},
		{"match x/<a> { _ => { } }", 0},
		{"if x/<a> < y { } if z > 3 { }", 0},
		// The only error is the one about the whitespace.
		{"foreach var y in x/ <a> { }", 1},
		{"if y == x/ <a> { }", 1},
		{"while y == x/ <a> { }", 1},
		{"match x/ <a> { _ => { } }", 1},
		{"var r = from var y in x/ <a> let int z = 1 select y;", 1},
		{"var r = from var y in x/ <a> from var z in y select z;", 1},
		{"var r = from var y in ys let var z = x/ <a> let int w = 1 select y;", 1},
		{"var r = from var y in ys order by x/ <a> let int w = 1 select y;", 1},
		{"var r = from var y in ys group by var z = x/ <a> let int w = 1 select y;", 1},
		// The only error is the one about the missing `;`.
		{"var r = x/<a>\nint y = 1;", 1},
		{"var r = x/<a>\nint[] y = z;", 1},
		{"var r = x/<a>\nxml y = z;", 1},
		{"var r = x/<a>\nmap<int> y = z;", 1},
		{"var r = x/<a>\nerror? y = z;", 1},
		{"var r = x/<a>\nerror y = z;", 1},
		{"var r = x/<a>\nerror<T> y = z;", 1},
		{"var r = x/<a>\ntransaction { check commit; }", 1},
		{"var r = x/<a>\ntable<T> y = z;", 1},
	} {
		unit := parseInput(t, parserInput{test.statements, "function f() {\n" + test.statements + "\n}\n"})
		got := 0
		for site := range unit.DiagnosticSites(unit.Root()) {
			got += len(site.Diagnostics)
		}
		if got != test.diagnostics {
			t.Errorf("%s: %d diagnostics, not %d", test.statements, got, test.diagnostics)
		}
		if countNodes(unit, unit.Root(), cst.XML_STEP_EXPRESSION) != 1 {
			t.Errorf("%s: not one step", test.statements)
		}
	}
}

// TestXMLStepPrecedence checks that a step is a part of the operand of an operator before it.
func TestXMLStepPrecedence(t *testing.T) {
	t.Parallel()
	for _, operator := range []string{"<T>", "check ", "-", "typeof ", "b * "} {
		for _, step := range []string{"/<a>", "/*", "/**/<a>"} {
			expression := operator + "x" + step
			unit := parseInput(t, parserInput{expression, "function f() {\nvar r = " + expression + ";\n}\n"})
			if hasSyntaxError(unit) {
				t.Errorf("%s: syntax error", expression)
			}
			if got := stepOperand(unit, unit.Root()); got != "x" {
				t.Errorf("%s: the operand of the step is %q, not x", expression, got)
			}
		}
	}
}

// stepOperand returns the text before the first step in node.
func stepOperand(unit *cst.Unit, node cst.Node) string {
	if !node.IsPresent() || node.IsToken() {
		return ""
	}
	children := unit.Slots
	if node.IsList() {
		children = unit.Elements
	}
	for child := range children(node) {
		if node.Kind() == cst.XML_STEP_EXPRESSION {
			return unit.SourceText(child)
		}
		if operand := stepOperand(unit, child); operand != "" {
			return operand
		}
	}
	return ""
}
