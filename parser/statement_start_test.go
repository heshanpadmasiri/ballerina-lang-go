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

package parser_test

import (
	"testing"

	"github.com/ballerina-nutcracker/ballerina/cst"
)

// Each statement is read as what it is, although its first tokens could also start something else.
func TestStatementStart(t *testing.T) {
	t.Parallel()
	for kind, statements := range map[cst.SyntaxKind][]string{
		cst.LOCAL_VAR_DECL: {
			"T[n] x = v;", "T[] x = v;", "T[*][] x = v;", "a:T[n] x = v;", "xml:Element[] x = v;", "T[n]? x = v;",
			"T[n]|U x = v;", "T[n] & U x = v;", "T[n] {a} = v;", "T[n] error(m) = v;", "T [a, b] = v;", "T [_] = v;",
			"T [...r] = v;", "T[n] [a, b] = v;", "T['a] 'b = v;", `T[] \u{61}b = v;`, "T[] é = v;",
			"T [[_, a]] = v;", "T [{a: _}] = v;", "T [error(m, ...r)] = v;", "@A T [a] = v;", "@A T[n] x = v;",
			"T[] [a] = v;", "T[*] [{a}] = v;", "T[2][] [a] = v;",
		},
		cst.ASSIGNMENT_STATEMENT: {
			"xs[1 + i] = v;", "xs[a ? b : c] = v;", "xs[let int a = 1 in a] = v;", "xs[0][1 + i].y = v;", "a:xs[1 + i] = v;",
			"t[k1, k2].x = v;", `t["a", 2] = v;`, `xs["]"] = v;`, "xs[string `]${\"]\"}`] = v;",
			"xs[i] = v;", `xs["a"][k1, k2] = v;`, `t[k1, k2]["a"] = v;`, "xs[1 + f(...natural { 1] a })] = v;",
			"xs[check natural { 1] a 2] ${b} }] = v;",
		},
		cst.COMPOUND_ASSIGNMENT_STATEMENT: {"xs[1 + i] += 1;", "xs[1 + i] |= 1;", "xs[1 + i] &= 1;", "xs[1 + i] >>>= 1;"},
		cst.CALL_STATEMENT: {
			"xs[-1].foo();",
		},
		cst.ACTION_STATEMENT: {
			"xs[1 + i]->foo();", "xs[1 + i]->>w;",
		},
	} {
		for _, statement := range statements {
			unit := parseInput(t, parserInput{statement, "function f() {\n" + statement + "\n}\n"})
			if hasSyntaxError(unit) {
				t.Errorf("%s: syntax error", statement)
			}
			if got := firstStatement(unit, unit.Root()); got != kind {
				t.Errorf("%s is read as %s, not %s", statement, got, kind)
			}
		}
	}
}

// firstStatement returns the kind of the first statement in a function body under node.
func firstStatement(unit *cst.Unit, node cst.Node) cst.SyntaxKind {
	children := unit.Slots
	if node.IsList() {
		children = unit.Elements
	}
	if node.IsToken() || !node.IsPresent() {
		return cst.NONE
	}
	for child := range children(node) {
		if node.Kind() == cst.FUNCTION_BODY_BLOCK && child.IsList() {
			for statement := range unit.Elements(child) {
				return statement.Kind()
			}
		}
		if kind := firstStatement(unit, child); kind != cst.NONE {
			return kind
		}
	}
	return cst.NONE
}
