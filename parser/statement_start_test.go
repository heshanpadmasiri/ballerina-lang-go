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
			"(T[]) x = v;", "(T[1]) x = v;", "(T)[] x = v;", "(T)[n][] x = v;", "(T)? x = v;", "(T|U) & V x = v;",
			"([T, U]) x = v;", "(function () returns int) x = v;", "(T) [a, b] = v;", "() x = v;", "(1|2) x = v;",
			"[(T)[]] x = v;", "[(T)[1]] x = v;", "[T, U...] x = v;", "[T][n] x = v;", "[T, U]? x = v;", "[T] [a] = v;",
			"[T, U] {a} = v;", "(function () returns [T, U]) [a, b] = v;", "([@A {b: [1]} [T, U]][]) [a, b] = v;",
			"([@m:A {b: 1} [T, U]][]) [a, b] = v;", "(T|0x1.Ap1)[1] [a] = v;",
			"[] x = v;", `["a", 2] x = v;`, "(-1|2) x = v;", `(map<T>|"a") x = v;`, "(int) [a] = v;",
			"(T|U)[n] [{a}] = v;", "@A (T) [a] = v;", "(record {| int a = b.c; |}[2]) [a, b] = v;",
			"(T[]|table<U> key(a)) x = v;", "(table<T> key<U>[]) x = v;", "(map<-1|2>|stream<T, U>) [a, b] = v;",
			"object { } x = v;", "object { int a; }[] x = v;", "client object { int a; }? x = v;",
			"-1? x = v;", "-1.5[] x = v;", "-0x1F[] x = v;", "+0x1.8p1? x = v;", "-1 & T[] x = v;",
			"-1[] x = a->f();", "-1[] x; a -> w;",
			"T|U [a] = v;", "T & U [a] = v;", "a:T|U [a] = v;", "1|T [a] = v;", `"a"|T [a] = v;`, "-1|T [a] = v;",
			"error:T|U [a] = v;", "object:T & U[n] [a] = v;", "int|T [a] = v;", `T|1|"a"|U [a] = v;`, "T|U[n] x = v;",
			"T|-1 [a] = v;", "T|a:U [a] = v;", "T|U[n] [a] = v;",
			"T|[int, U] [a] = v;", "T & [int, int] [a, b] = v;", "T|[A, B] [a, b] = v;", "T|[int...] [a, b] = v;",
			"T|[int, int][2] [a, b] = v;", "T|U|[int] [a] = v;", "T|[1, 2]|U [a] = v;",
			"T|int:Signed8 [a] = v;", "T|xml:Element[] [a] = v;", "T|error:U|V [a] = v;", "T|+1 [a] = v;",
			"T[n]|function () returns U x = v;", "T[n] & record { int a = 1; } x = v;", "T[n]|map<U> x = a->f();",
			"T[]|function () x = v;", "T[1]|function (int i) x = v;", "T[] & isolated function () x;", "T[]|T[]|function () x = v;",
			"T|-1|function () x = v;", "T|-1e-3|map<U>|function ()[] x;", "-1|function () x = v;", "T|(U[])|0x1.8p-3 x = v;",
			"T|[0x1P+3 & (T & U)] x = v;", "(T|0x1p-3) [a] = v;", "T[]|(U[]|U) x = v;", "T[]|[U?] x = v;", "T[]|[U?] [a, b] = v;", "int[]|function () x = v;", "int[]|(U[]) x = v;",
			"T|(U[]) x = v;", "T|(U[])[] x = v;", "T|[U?] x = v;", "T|[U, T?]? x = v;", "T|(U[]) [a] = v;", "T & (U?) {a} = v;",
			"T|(U) error(m) = v;", "T|(U[]) x;", "T|(U)|function () x = v;", "T|[U?] & a:T[1] x = v;", "T|-1|(U?) x = v;",
			"T|(U[]) & readonly x = v;", "T|(U[])|map<int> x = v;", "T|[U?]|function () x = v;", "T|[U?]|record {| int a; |} {a} = v;",
			"T|(U[])|error x;", "T|null|(U[]) x = v;", "T|true|[U?] x = v;", "T|1.5|(U[]) x = v;", "T|.5|(U[]) x = v;", "T|1.5e-3|0xe|1E+2f|(U[]) x = v;", "T|-.5 [a] = v;", "T|false|(U[]) x = v;", "T|(U[])|T[]|map<T> x = v;",
			"T|-1.5 [a] = v;",
			"T|[(T)[*]] x = v;", "T|[()[1]] x = v;", "T|[1.5e+3 & (T & U)] x = v;", `"a"[2]|(U[]) x = v;`, "1[2]|(U[]) x = v;",
			"error:T[2]|(U[]) x = v;", "-1[2]|(U[]) x = v;",
		},
		cst.ASSIGNMENT_STATEMENT: {
			"xs[1 + i] = v;", "xs[a ? b : c] = v;", "xs[let int a = 1 in a] = v;", "xs[0][1 + i].y = v;", "a:xs[1 + i] = v;",
			"t[k1, k2].x = v;", `t["a", 2] = v;`, `xs["]"] = v;`, "xs[string `]${\"]\"}`] = v;",
			"xs[i] = v;", `xs["a"][k1, k2] = v;`, `t[k1, k2]["a"] = v;`, "xs[1 + f(...natural { 1] a })] = v;",
			"xs[check natural { 1] a 2] ${b} }] = v;",
			"(a).b = v;", "(a).b[1 + 2] = v;", "(a)[1] = v;", `(a)["x"] = v;`, "(a.b)[c] = v;", "(a.b)[c()] = v;",
			`(a["x"])[b, c] = v;`, "(a[1 + i])[b, c] = v;", "[a, [b, c], ...d] = v;",
			"[_, {a, b: c}, error(m, c, d = e)] = v;", "[] = v;",
			"{a, b} = v;", "{a: b, c: {d}, ...e} = v;", "{} = v;",
			"error(m, c, a = b) = v;", "error T(m) = v;",
		},
		cst.COMPOUND_ASSIGNMENT_STATEMENT: {"xs[1 + i] += 1;", "xs[1 + i] |= 1;", "xs[1 + i] &= 1;", "xs[1 + i] >>>= 1;"},
		cst.CALL_STATEMENT: {
			"xs[-1].foo();",
			"(a).foo();", "(a + b).foo();", "(<T>a)[1].foo();", "(let int a = 1 in a).foo();", "[1, 2].foo();",
			"[a, b][0].foo();", "(natural { 1) a 2) b }).foo();", "(natural (m) { 1) ${b} }).foo();",
			"{a: 1}.foo();", "{a, b}.foo();", "{a: function () { b(); }}.foo();", "{[a]: 1}.foo();",
			"{a: let int b = 1 in b}.foo();", "{a: let int b = 1, int c = 2 in b}.foo();", "{...let T b = c in b}.foo();",
			"{a: from int b in c let int d = b select d}.foo();",
			`error("x").foo();`, `error T("x").foo();`, `error a:T("x").foo().bar();`, `error("x")[0].foo();`,
			"object { int a = 1; function f() { } }.f();", "isolated object { int a = 1; }.a.foo();",
			"object T { }.foo();", "object { function natural() { if a { } } }.f();",
		},
		cst.ACTION_STATEMENT: {
			"xs[1 + i]->foo();", "xs[1 + i]->>w;",
			"-1 & a -> w;", "-1 | xs[i] ->> w;", "-1 | a <= b -> w;", "-1 | a === b -> w;",
			"-1 & let int b = 1 in b -> w;",
			"a & b -> w;", "1 | a[i] ->> w;", "a | b->c();",
			"a | b[i] & c -> w;", "a | b[i] | c->f();", "a & [b] | c -> w;",
			"a[i] | b -> w;", "a[i] & b->f();", "a[i - 1] | b->f();", `a["s"] & b -> w;`, "a | b[i + 1] | c->f();", `a | b["s"] -> w;`,
			"a | (b + 1) -> w;", "a & [b + 1, 2] | c->f();", "a | (b) -> w;", "a[0] | b[i] | c -> w;",
			"a | (b[i]) -> w;", "a | (b) | f() -> w;", "a | f() -> w;", "a | -1 -> w;",
			"-1 | int:abs(-4) -> w;", "a | -b <= c[0] -> w;", "a | <map<int>>b -> w;", "a | -b == <map<int>>c -> w;",
			"a | -b is map<int> -> w;", "a[i] | -b !is map<int> -> w;", "a | <@A T>b -> w;", "a | xml `<a/>` -> w;", "a | -1 + b -> w;", "a[i] | -b !== c -> w;", "a[i] | let int b = 1 in b -> w;",
			"a[i] | f() -> w;", "(a) | f() -> w;", "[a] | f() -> w;", "(a) | (b[i]) -> w;", "(a[i]) | f() -> w;", "a[i] | -b -> w;",
			`a | -b -> w;`, "a | <int>b -> w;", "a | check f() -> w;", "a | new T() -> w;", `a | error("x") -> w;`, "a | ~b -> w;",
			`"s"[0] | f() -> w;`, "() | f() -> w;", "[a, 1] | a:f() -> w;", "a | let int b = 1 in b -> w;", "a[i] | b <= c -> w;", "a | (b ? 1 : 2) -> w;", "a | b.c->f();",
			"a & b[1].c -> w;",
			"(a)->foo();",
			"{a: 1}->foo();",
			"client object { }->f();", "client object a:T { }->f();",
		},
		cst.BLOCK_STATEMENT: {
			"{ }", "{ a:b? c = v; }", "{ a:b[] c = v; }", "{ a:b[1].foo(); }", "{ a:b|c d = v; }", "{ {a, b} = v; }",
			"{ if a { } }", "{ a:x = b; }", "{ foo(); } <- w;", "{ foo(); } [a, b] = v;", "{ { xs[1 + i] = v; } }",
			"{ a:x = let int b = 1, int c = 2 in b; }", "{ a:T|stream<map<int>, b> c = v; }",
			"{ if let int a = 1, int b = 2 in c { } foo(); }", "{ a:let_ = b; }", "{ 'let = b; }",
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
