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

// This file generates Ballerina modules from the grammar for TestFuzzFrontend. Every grammar rule is a decision among
// its options, each equally likely. Names mostly come from scope but nothing is type checked, so the compiler is
// expected to reject most modules.

package corpus

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// fuzzTape answers every decision of the generator from its bytes. Once the bytes
// run out every answer is 0, which is always the simplest option, so a short tape gives a small program and
// generation always ends.
type fuzzTape struct {
	data []byte
	next int
}

// intn returns a number in [0, n), each equally likely for random bytes. n is at most 256.
func (t *fuzzTape) intn(n int) int {
	if n <= 1 {
		return 0
	}
	// Bytes at or above the largest multiple of n would make the low numbers likelier, so they are passed over.
	limit := 256 - 256%n
	for t.next < len(t.data) {
		v := int(t.data[t.next])
		t.next++
		if v < limit {
			return v % n
		}
	}
	return 0
}

const (
	maxExprDepth = 4
	maxTypeDepth = 3
	maxStmtDepth = 3
	// nodeBudget bounds the total number of decisions after which only leaf options are taken.
	nodeBudget = 400
)

type function struct {
	name   string
	params []string
	ret    string
}

type fuzzGen struct {
	tape    fuzzTape
	out     strings.Builder
	indent  int
	budget  int
	nextID  int
	scopes  [][]string
	types   []string
	consts  []string
	funcs   []function
	classes []string
	enums   []string
	inLoop  bool
	ret     string
	// implementedOnly skips the options marked as not implemented by the compiler yet.
	implementedOnly bool
}

// fuzzModule generates one Ballerina module from tape. The same tape always gives the same module. With
// implementedOnly the generator skips the options marked as not implemented by the compiler yet, so that more of
// the module reaches the stages after the syntax tree.
func fuzzModule(tape []byte, implementedOnly bool) string {
	g := &fuzzGen{budget: nodeBudget, implementedOnly: implementedOnly}
	g.tape.data = tape
	g.module()
	return g.out.String()
}

func (g *fuzzGen) intn(n int) int {
	if g.budget <= 0 {
		return 0
	}
	g.budget--
	return g.tape.intn(n)
}

// choice is intn(n) without the options the compiler does not implement yet, which are given in ascending order.
func (g *fuzzGen) choice(n int, unimplemented ...int) int {
	if !g.implementedOnly {
		return g.intn(n)
	}
	option := g.intn(n - len(unimplemented))
	for _, skipped := range unimplemented {
		if option >= skipped {
			option++
		}
	}
	return option
}

func (g *fuzzGen) flip() bool { return g.intn(2) == 1 }

func (g *fuzzGen) fresh(prefix string) string {
	g.nextID++
	return fmt.Sprintf("%s%d", prefix, g.nextID)
}

func (g *fuzzGen) w(s string) { g.out.WriteString(s) }

func (g *fuzzGen) line(s string) {
	g.out.WriteString(strings.Repeat("    ", g.indent))
	g.out.WriteString(s)
	g.out.WriteString("\n")
}

func (g *fuzzGen) pick(names []string) string { return names[g.intn(len(names))] }

func (g *fuzzGen) declare(name string) {
	g.scopes[len(g.scopes)-1] = append(g.scopes[len(g.scopes)-1], name)
}

func (g *fuzzGen) visible() []string {
	var names []string
	for _, scope := range g.scopes {
		names = append(names, scope...)
	}
	return names
}

func (g *fuzzGen) module() {
	g.scopes = [][]string{nil}
	if g.flip() {
		g.line("import ballerina/io;")
	}
	// First pass: decide module-level names and signatures, so bodies can refer to any of them.
	for range g.intn(4) {
		g.types = append(g.types, g.fresh("T"))
	}
	for range g.intn(3) {
		g.funcs = append(g.funcs, function{name: g.fresh("f")})
	}
	for range g.intn(2) {
		g.classes = append(g.classes, g.fresh("C"))
	}
	for range g.intn(2) {
		g.enums = append(g.enums, g.fresh("E"))
	}
	for i := range g.funcs {
		for range g.intn(4) {
			g.funcs[i].params = append(g.funcs[i].params, g.typeDesc(1))
		}
		if g.flip() {
			g.funcs[i].ret = g.typeDesc(1)
		}
	}
	// Second pass: emit definitions.
	for _, name := range g.types {
		g.w("\n")
		g.typeDefn(name)
	}
	for _, name := range g.enums {
		g.w("\n")
		g.enumDecl(name)
	}
	for range g.intn(3) {
		g.w("\n")
		g.constDecl()
	}
	for range g.intn(3) {
		g.w("\n")
		g.moduleVarDecl()
	}
	for _, name := range g.classes {
		g.w("\n")
		g.classDefn(name)
	}
	for _, fn := range g.funcs {
		g.w("\n")
		g.functionDefn(fn)
	}
	g.w("\n")
	g.functionDefn(function{name: "main"})
}

func (g *fuzzGen) typeDefn(name string) {
	switch g.intn(3) {
	case 0:
		g.line(fmt.Sprintf("type %s %s;", name, g.typeDesc(0)))
	case 1:
		g.line(fmt.Sprintf("type %s distinct error;", name))
	default:
		g.line(fmt.Sprintf("type %s %s;", name, g.recordType(1)))
	}
}

func (g *fuzzGen) enumDecl(name string) {
	members := []string{}
	for range 1 + g.intn(3) {
		member := g.fresh("M")
		if g.flip() {
			member += " = " + g.stringLiteral()
		}
		members = append(members, member)
	}
	g.line(fmt.Sprintf("enum %s { %s }", name, strings.Join(members, ", ")))
}

func (g *fuzzGen) constDecl() {
	name := g.fresh("K")
	value := g.literal()
	if g.flip() {
		g.line(fmt.Sprintf("const %s %s = %s;", g.basicType(), name, value))
	} else {
		g.line(fmt.Sprintf("const %s = %s;", name, value))
	}
	g.consts = append(g.consts, name)
	g.declare(name)
}

func (g *fuzzGen) moduleVarDecl() {
	name := g.fresh("m")
	prefix := ""
	if g.flip() {
		prefix = "final "
	}
	g.line(fmt.Sprintf("%s%s %s = %s;", prefix, g.typeDesc(1), name, g.expr(1)))
	g.declare(name)
}

func (g *fuzzGen) classDefn(name string) {
	g.line(fmt.Sprintf("class %s {", name))
	g.indent++
	g.scopes = append(g.scopes, nil)
	for range g.intn(3) {
		field := g.fresh("x")
		g.line(fmt.Sprintf("%s %s = %s;", g.typeDesc(1), field, g.expr(1)))
	}
	if g.flip() {
		g.method("init", nil, "")
	}
	for range g.intn(3) {
		var params []string
		for range g.intn(3) {
			params = append(params, g.typeDesc(1))
		}
		ret := ""
		if g.flip() {
			ret = g.typeDesc(1)
		}
		g.method(g.fresh("op"), params, ret)
	}
	g.scopes = g.scopes[:len(g.scopes)-1]
	g.indent--
	g.line("}")
}

func (g *fuzzGen) method(name string, params []string, ret string) {
	g.body(fmt.Sprintf("function %s", name), function{params: params, ret: ret}, "self")
}

func (g *fuzzGen) functionDefn(fn function) {
	prefix := ""
	if fn.name == "main" || g.flip() {
		prefix = "public "
	}
	g.body(prefix+"function "+fn.name, fn, "")
}

// body emits a function signature and its block. self, when not empty, is in scope in the body.
func (g *fuzzGen) body(head string, fn function, self string) {
	g.scopes = append(g.scopes, nil)
	if self != "" {
		g.declare(self)
	}
	var params []string
	defaultable := false
	for i, ty := range fn.params {
		name := g.fresh("p")
		param := ty + " " + name
		// A parameter after a defaultable one has to be defaultable, and only the last one can be a rest parameter.
		kinds := 2
		if i == len(fn.params)-1 {
			kinds = 3
		}
		kind := 1
		if !defaultable {
			kind = g.intn(kinds)
		}
		switch kind {
		case 1:
			defaultable = true
			param += " = " + g.expr(1)
		case 2:
			param = ty + "... " + name
		}
		params = append(params, param)
		g.declare(name)
	}
	sig := fmt.Sprintf("%s(%s)", head, strings.Join(params, ", "))
	if fn.ret != "" {
		sig += " returns " + fn.ret
	}
	g.line(sig + " {")
	savedRet, savedLoop := g.ret, g.inLoop
	g.ret, g.inLoop = fn.ret, false
	g.indent++
	if g.flip() {
		g.worker()
	}
	g.stmts(0)
	if fn.ret != "" && g.flip() {
		g.line("return " + g.expr(0) + ";")
	}
	g.indent--
	g.line("}")
	g.ret, g.inLoop = savedRet, savedLoop
	g.scopes = g.scopes[:len(g.scopes)-1]
}

func (g *fuzzGen) worker() {
	name := g.fresh("w")
	ret := ""
	if g.flip() {
		ret = " returns " + g.typeDesc(0)
	}
	g.line(fmt.Sprintf("worker %s%s {", name, ret))
	g.indent++
	g.scopes = append(g.scopes, nil)
	g.stmts(1)
	if ret != "" {
		g.line("return " + g.expr(0) + ";")
	}
	g.scopes = g.scopes[:len(g.scopes)-1]
	g.indent--
	g.line("}")
	if g.flip() {
		g.line(fmt.Sprintf("var %s = wait %s;", g.fresh("r"), name))
	}
}

func (g *fuzzGen) stmts(depth int) {
	for range g.intn(6) {
		g.stmt(depth)
	}
}

func (g *fuzzGen) block(depth int, head string, loop bool) {
	g.line(head + " {")
	g.indent++
	g.scopes = append(g.scopes, nil)
	saved := g.inLoop
	g.inLoop = g.inLoop || loop
	g.stmts(depth + 1)
	g.inLoop = saved
	g.scopes = g.scopes[:len(g.scopes)-1]
	g.indent--
}

func (g *fuzzGen) closeBlock(tail string) { g.line("}" + tail) }

func (g *fuzzGen) stmt(depth int) {
	if depth >= maxStmtDepth {
		g.simpleStmt()
		return
	}
	switch g.choice(11, 5) {
	case 0:
		g.simpleStmt()
	case 1:
		g.block(depth, "if "+g.expr(0), false)
		switch g.intn(3) {
		case 1:
			g.closeBlock("")
			g.block(depth, "else", false)
		case 2:
			g.closeBlock("")
			g.block(depth, "else if "+g.expr(0), false)
		}
		g.closeBlock("")
	case 2:
		g.block(depth, "while "+g.expr(0), true)
		g.closeBlock("")
	case 3:
		v := g.fresh("i")
		var head string
		switch g.intn(3) {
		case 0:
			head = fmt.Sprintf("foreach int %s in 0 ..< %s", v, g.expr(1))
		case 1:
			head = fmt.Sprintf("foreach var %s in %s", v, g.expr(1))
		default:
			head = fmt.Sprintf("foreach %s %s in %s ... %s", g.typeDesc(1), v, g.expr(1), g.expr(1))
		}
		g.line(head + " {")
		g.indent++
		g.scopes = append(g.scopes, []string{v})
		saved := g.inLoop
		g.inLoop = true
		g.stmts(depth + 1)
		g.inLoop = saved
		g.scopes = g.scopes[:len(g.scopes)-1]
		g.indent--
		g.closeBlock("")
	case 4:
		g.matchStmt(depth)
	case 5:
		g.block(depth, "do", false)
		if g.flip() {
			g.closeBlock(" on fail error " + g.fresh("e") + " {")
			g.indent++
			g.stmts(depth + 1)
			g.indent--
		}
		g.closeBlock("")
	case 6:
		g.block(depth, "lock", false)
		g.closeBlock("")
	case 7:
		g.block(depth, "", false)
		g.closeBlock("")
	case 8:
		g.destructure()
	case 9:
		name := g.fresh("fn")
		g.line(fmt.Sprintf("%s %s = %s;", g.functionType(1), name, g.anonFunction()))
		g.declare(name)
	default:
		g.controlStmt()
	}
}

func (g *fuzzGen) matchStmt(depth int) {
	g.line("match " + g.expr(1) + " {")
	g.indent++
	for range 1 + g.intn(3) {
		var pattern string
		switch g.choice(5, 1, 3, 4) {
		case 0:
			pattern = g.simpleLiteral()
		case 1:
			pattern = "var " + g.fresh("b")
		case 2:
			pattern = "_"
		case 3:
			pattern = fmt.Sprintf("[%s, %s]", g.simpleLiteral(), "var "+g.fresh("b"))
		default:
			pattern = fmt.Sprintf("{a: %s}", g.simpleLiteral())
		}
		if g.flip() {
			pattern += " | " + g.simpleLiteral()
		}
		if g.flip() {
			pattern += " if " + g.expr(1)
		}
		g.block(depth, pattern+" =>", false)
		g.closeBlock("")
	}
	g.indent--
	g.line("}")
}

func (g *fuzzGen) controlStmt() {
	switch g.choice(5, 4) {
	case 0:
		if g.inLoop || !g.flip() {
			g.line("break;")
		} else {
			g.simpleStmt()
		}
	case 1:
		if g.inLoop || !g.flip() {
			g.line("continue;")
		} else {
			g.simpleStmt()
		}
	case 2:
		if g.ret == "" && !g.flip() {
			g.line("return;")
		} else {
			g.line("return " + g.expr(0) + ";")
		}
	case 3:
		g.line("panic " + g.errorConstructor() + ";")
	default:
		g.line("fail " + g.errorConstructor() + ";")
	}
}

func (g *fuzzGen) destructure() {
	a, b := g.fresh("d"), g.fresh("d")
	if g.flip() {
		g.line(fmt.Sprintf("[%s, %s] [%s, %s] = %s;", g.typeDesc(1), g.typeDesc(1), a, b, g.expr(1)))
	} else {
		g.line(fmt.Sprintf("var {a: %s, b: %s} = %s;", a, b, g.expr(1)))
	}
	g.declare(a)
	g.declare(b)
}

func (g *fuzzGen) simpleStmt() {
	switch g.intn(6) {
	case 0:
		name := g.fresh("v")
		prefix := ""
		if g.flip() {
			prefix = "final "
		}
		switch g.intn(3) {
		case 0:
			g.line(fmt.Sprintf("%svar %s = %s;", prefix, name, g.expr(0)))
		case 1:
			g.line(fmt.Sprintf("%s%s %s = %s;", prefix, g.typeDesc(0), name, g.expr(0)))
		default:
			g.line(fmt.Sprintf("%s%s %s;", prefix, g.typeDesc(0), name))
		}
		g.declare(name)
	case 1:
		g.line(fmt.Sprintf("%s = %s;", g.lvalue(), g.expr(0)))
	case 2:
		op := g.pick([]string{"+=", "-=", "*=", "/=", "&=", "|=", "^=", "<<=", ">>=", ">>>="})
		g.line(fmt.Sprintf("%s %s %s;", g.lvalue(), op, g.expr(0)))
	case 3:
		g.line(g.call(0) + ";")
	case 4:
		g.line("_ = " + g.expr(0) + ";")
	default:
		g.line("io:println(" + g.expr(0) + ");")
	}
}

func (g *fuzzGen) lvalue() string {
	target := g.varRef()
	switch g.intn(3) {
	case 1:
		return target + ".a"
	case 2:
		return target + "[" + g.expr(maxExprDepth-1) + "]"
	default:
		return target
	}
}

func (g *fuzzGen) varRef() string {
	names := g.visible()
	i := g.intn(len(names) + 1)
	if i == len(names) {
		return g.fresh("u")
	}
	return names[i]
}

func (g *fuzzGen) typeDesc(depth int) string {
	if depth >= maxTypeDepth {
		return g.basicType()
	}
	switch g.intn(13) {
	case 0:
		return g.basicType()
	case 1:
		if len(g.types) > 0 {
			return g.pick(g.types)
		}
		return "int"
	case 2:
		return g.typeDesc(depth+1) + "[]"
	case 3:
		return fmt.Sprintf("%s[%d]", g.typeDesc(depth+1), g.intn(4))
	case 4:
		return fmt.Sprintf("[%s, %s]", g.typeDesc(depth+1), g.typeDesc(depth+1))
	case 5:
		return "map<" + g.typeDesc(depth+1) + ">"
	case 6:
		return g.typeDesc(depth+1) + "|" + g.typeDesc(depth+1)
	case 7:
		return g.typeDesc(depth+1) + "?"
	case 8:
		return g.recordType(depth + 1)
	case 9:
		return "(" + g.functionType(depth+1) + ")"
	case 10:
		if len(g.classes) > 0 {
			return g.pick(g.classes)
		}
		return "object {}"
	case 11:
		if len(g.enums) > 0 {
			return g.pick(g.enums)
		}
		return "1|2|3"
	default:
		return g.pick([]string{"typedesc<int>", "readonly & int[]", "int:Signed8", "int:Unsigned8", "string:Char",
			"xml", "table<record {| int a; |}> key(a)", "stream<int>", "error<record { int a; }>", "\"x\"|\"y\"",
			"never", "readonly", "handle", "future<int>"})
	}
}

func (g *fuzzGen) basicType() string {
	return g.pick([]string{"int", "string", "boolean", "float", "decimal", "byte", "()", "any", "anydata", "json",
		"error"})
}

func (g *fuzzGen) recordType(depth int) string {
	var fields []string
	for i := range g.intn(4) {
		field := fmt.Sprintf("%s %c", g.typeDesc(depth+1), 'a'+i)
		switch g.intn(3) {
		case 1:
			field += "?"
		case 2:
			field += " = " + g.literal()
		}
		fields = append(fields, field+";")
	}
	body := strings.Join(fields, " ")
	switch g.intn(3) {
	case 0:
		return "record {| " + body + " |}"
	case 1:
		return "record { " + body + " }"
	default:
		return "record {| " + body + " " + g.basicType() + "...; |}"
	}
}

func (g *fuzzGen) functionType(depth int) string {
	var params []string
	for range g.intn(3) {
		params = append(params, g.typeDesc(depth+1))
	}
	ty := "function(" + strings.Join(params, ", ") + ")"
	if g.flip() {
		ty += " returns " + g.typeDesc(depth+1)
	}
	return ty
}

func (g *fuzzGen) literal() string {
	switch g.intn(9) {
	case 0:
		return fmt.Sprint(g.intn(256))
	case 1:
		return g.pick([]string{"9223372036854775807", "-9223372036854775808", "0x7FFFFFFFFFFFFFFF", "0xff", "256",
			"-1", "-128", "65535", "4294967296"})
	case 2:
		return g.pick([]string{"1.5", "0.0", "-0.0", "1e308", "1.7976931348623157E308", "4.9E-324", "0x1p3", "2f",
			"3.0e-5"})
	case 3:
		return g.pick([]string{"1.5d", "0d", "1e-6143d", "9.999999999999999999999999999999999E6144d", "10.0d"})
	case 4:
		return g.stringLiteral()
	case 5:
		return g.pick([]string{"true", "false"})
	case 6:
		return "()"
	case 7:
		return "null"
	default:
		return g.pick([]string{"base16 `aabb`", "base64 `YWJj`"})
	}
}

// simpleLiteral is a literal allowed in a match pattern.
func (g *fuzzGen) simpleLiteral() string {
	switch g.intn(4) {
	case 0:
		return fmt.Sprint(g.intn(10))
	case 1:
		return g.stringLiteral()
	case 2:
		return g.pick([]string{"true", "false"})
	default:
		return "()"
	}
}

func (g *fuzzGen) stringLiteral() string {
	return g.pick([]string{`"a"`, `""`, `"x"`, `"y"`, `"\u{1F600}"`, `"\t\n"`, `"\\"`, `"123"`, `"1.5"`})
}

func (g *fuzzGen) expr(depth int) string {
	if depth >= maxExprDepth {
		if g.flip() {
			return g.varRef()
		}
		return g.literal()
	}
	d := depth + 1
	switch g.choice(25, 14, 19, 21) {
	case 0:
		return g.literal()
	case 1:
		return g.varRef()
	case 2:
		op := g.pick([]string{"+", "-", "*", "/", "%", "==", "!=", "<", "<=", ">", ">=", "&&", "||", "&", "|", "^",
			"<<", ">>", ">>>", "===", "!==", "..<", "..."})
		return fmt.Sprintf("(%s %s %s)", g.expr(d), op, g.expr(d))
	case 3:
		return g.pick([]string{"-", "!", "~", "+"}) + g.expr(d)
	case 4:
		return fmt.Sprintf("(%s ? %s : %s)", g.expr(d), g.expr(d), g.expr(d))
	case 5:
		var items []string
		for range g.intn(4) {
			items = append(items, g.expr(d))
		}
		if g.flip() {
			items = append(items, "..."+g.expr(d))
		}
		return "[" + strings.Join(items, ", ") + "]"
	case 6:
		var fields []string
		for i := range g.intn(4) {
			switch g.intn(3) {
			case 0:
				fields = append(fields, fmt.Sprintf("%c: %s", 'a'+i, g.expr(d)))
			case 1:
				fields = append(fields, fmt.Sprintf("[%s]: %s", g.expr(d), g.expr(d)))
			default:
				fields = append(fields, "..."+g.expr(d))
			}
		}
		return "{" + strings.Join(fields, ", ") + "}"
	case 7:
		return g.expr(d) + g.pick([]string{".a", "?.a", ".b"})
	case 8:
		return fmt.Sprintf("%s[%s]", g.expr(d), g.expr(d))
	case 9:
		return g.call(d)
	case 10:
		method := g.pick([]string{"length()", "toString()", "push(1)", "pop()", "cloneReadOnly()", "keys()",
			"toBalString()", "ensureType(int)", "cloneWithType()", "slice(0)", "indexOf(1)", "filter(x => true)",
			"map(x => x)", "reverse()", "sort()", "message()", "detail()", "cause()", "get(\"a\")", "hasKey(\"a\")",
			"toJsonString()", "abs()", "substring(0, 1)", "iterator()", "next()", "removeAll()", "entries()"})
		return fmt.Sprintf("%s.%s", g.expr(d), method)
	case 11:
		return fmt.Sprintf("<%s>%s", g.typeDesc(1), g.expr(d))
	case 12:
		return fmt.Sprintf("(%s is %s)", g.expr(d), g.typeDesc(1))
	case 13:
		return g.pick([]string{"check ", "checkpanic ", "trap "}) + g.expr(d)
	case 14:
		return "typeof " + g.expr(d)
	case 15:
		return fmt.Sprintf("string `a${%s}b${%s}`", g.expr(maxExprDepth), g.expr(maxExprDepth))
	case 16:
		return g.errorConstructor()
	case 17:
		return "(" + g.anonFunction() + ")"
	case 18:
		v := g.fresh("q")
		query := fmt.Sprintf("from var %s in %s", v, g.expr(d))
		g.scopes = append(g.scopes, []string{v})
		if g.flip() {
			query += " where " + g.expr(d)
		}
		if g.flip() {
			l := g.fresh("l")
			query += fmt.Sprintf(" let %s %s = %s", g.typeDesc(1), l, g.expr(d))
			g.declare(l)
		}
		if g.flip() {
			query += " order by " + g.expr(d)
		}
		if g.flip() {
			query += " limit " + g.expr(d)
		}
		query += " select " + g.expr(d)
		g.scopes = g.scopes[:len(g.scopes)-1]
		return "(" + query + ")"
	case 19:
		v := g.fresh("t")
		init := g.expr(d)
		g.scopes = append(g.scopes, []string{v})
		body := g.expr(d)
		g.scopes = g.scopes[:len(g.scopes)-1]
		return fmt.Sprintf("(let %s %s = %s in %s)", g.typeDesc(1), v, init, body)
	case 20:
		if len(g.classes) > 0 {
			var args []string
			for range g.intn(3) {
				args = append(args, g.expr(d))
			}
			return fmt.Sprintf("new %s(%s)", g.pick(g.classes), strings.Join(args, ", "))
		}
		return "new ()"
	case 21:
		return "object { int a = " + g.expr(d) + "; }"
	case 22:
		return fmt.Sprintf("%s ?: %s", g.expr(d), g.expr(d))
	case 23:
		values := []string{"int:MAX_VALUE", "int:MIN_VALUE", "float:NaN", "float:Infinity", "int:abs(-1)",
			"string:length(\"a\")", "xml `<a>x</a>`", "table [{a: 1}]", "re `a+`"}
		if g.implementedOnly {
			values = values[:len(values)-1]
		}
		return g.pick(values)
	default:
		return "(" + g.expr(d) + ")"
	}
}

func (g *fuzzGen) call(depth int) string {
	var name string
	nargs := g.intn(4)
	if len(g.funcs) > 0 && g.flip() {
		fn := g.funcs[g.intn(len(g.funcs))]
		name = fn.name
		if g.flip() {
			nargs = len(fn.params)
		}
	} else {
		name = g.varRef()
	}
	var args []string
	named := false
	for range nargs {
		if named || g.flip() {
			named = true
			args = append(args, fmt.Sprintf("a = %s", g.expr(depth+1)))
		} else {
			args = append(args, g.expr(depth+1))
		}
	}
	return fmt.Sprintf("%s(%s)", name, strings.Join(args, ", "))
}

func (g *fuzzGen) errorConstructor() string {
	switch g.intn(4) {
	case 0:
		return "error(" + g.stringLiteral() + ")"
	case 1:
		return fmt.Sprintf("error(%s, %s)", g.stringLiteral(), g.expr(maxExprDepth-1))
	case 2:
		return fmt.Sprintf("error(%s, a = %s)", g.stringLiteral(), g.expr(maxExprDepth-1))
	default:
		if len(g.types) > 0 {
			return fmt.Sprintf("error %s(%s)", g.pick(g.types), g.stringLiteral())
		}
		return "error(\"e\")"
	}
}

func (g *fuzzGen) anonFunction() string {
	if !g.flip() {
		v := g.fresh("z")
		g.scopes = append(g.scopes, []string{v})
		body := g.expr(maxExprDepth - 1)
		g.scopes = g.scopes[:len(g.scopes)-1]
		return fmt.Sprintf("%s => %s", v, body)
	}
	p := g.fresh("z")
	ty := g.typeDesc(1)
	g.scopes = append(g.scopes, []string{p})
	body := g.expr(maxExprDepth - 1)
	g.scopes = g.scopes[:len(g.scopes)-1]
	return fmt.Sprintf("function(%s %s) returns %s { return %s; }", ty, p, g.typeDesc(1), body)
}

func randomTape(random *rand.Rand, size int) []byte {
	tape := make([]byte, size)
	for i := range tape {
		tape[i] = byte(random.IntN(256))
	}
	return tape
}

func TestFuzzEmptyTapeGivesSmallestModule(t *testing.T) {
	t.Parallel()
	const smallest = "\npublic function main() {\n}\n"
	if got := fuzzModule(nil, false); got != smallest {
		t.Errorf("fuzzModule(nil, false) = %q, want %q", got, smallest)
	}
}

func TestFuzzSameTapeGivesSameModule(t *testing.T) {
	t.Parallel()
	random := rand.New(rand.NewPCG(1, 2))
	for range 50 {
		tape := randomTape(random, random.IntN(2048))
		if first, second := fuzzModule(tape, false), fuzzModule(tape, false); first != second {
			t.Fatalf("tape %x gave two different modules:\n%s\n---\n%s", tape, first, second)
		}
	}
}

// TestFuzzModuleSizeIsBounded checks that the decision budget bounds a module however long its tape is.
func TestFuzzModuleSizeIsBounded(t *testing.T) {
	t.Parallel()
	const maxLines = 2000
	random := rand.New(rand.NewPCG(3, 4))
	for range 200 {
		tape := randomTape(random, 1<<16)
		if lines := strings.Count(fuzzModule(tape, false), "\n"); lines > maxLines {
			t.Fatalf("tape %x gave %d lines, want at most %d", tape[:32], lines, maxLines)
		}
	}
}

// TestFuzzShorterTapeGivesSmallerModule checks that decisions past the end of a tape take the simplest option, so a
// tape cut short gives a small module.
func TestFuzzShorterTapeGivesSmallerModule(t *testing.T) {
	t.Parallel()
	random := rand.New(rand.NewPCG(5, 6))
	tape := randomTape(random, 4096)
	full, short := fuzzModule(tape, false), fuzzModule(tape[:8], false)
	if len(short) >= len(full) {
		t.Errorf("8 decisions gave %d bytes, every decision %d", len(short), len(full))
	}
}

// TestFuzzChoicesAreEquallyLikely checks that a tape holding every byte once answers a choice with each option equally
// often, whatever the number of options.
func TestFuzzChoicesAreEquallyLikely(t *testing.T) {
	t.Parallel()
	everyByte := make([]byte, 256)
	for i := range everyByte {
		everyByte[i] = byte(i)
	}
	for n := 2; n <= 256; n++ {
		answers := &fuzzTape{data: everyByte}
		counts := make([]int, n)
		for range 256 / n * n {
			counts[answers.intn(n)]++
		}
		for option, count := range counts {
			if count != 256/n {
				t.Fatalf("of %d options, option %d was picked %d times, want %d", n, option, count, 256/n)
			}
		}
		if got := answers.intn(n); got != 0 {
			t.Errorf("of %d options, the exhausted tape picked %d, want 0", n, got)
		}
	}
}

// TestFuzzImplementedOnlyLeavesOutOptions checks that a choice among implemented options picks each of them equally
// often and never one that is left out.
func TestFuzzImplementedOnlyLeavesOutOptions(t *testing.T) {
	t.Parallel()
	everyByte := make([]byte, 256)
	for i := range everyByte {
		everyByte[i] = byte(i)
	}
	g := &fuzzGen{budget: len(everyByte), implementedOnly: true}
	g.tape.data = everyByte
	counts := make([]int, 6)
	for range len(everyByte) {
		counts[g.choice(6, 1, 4)]++
	}
	if want := []int{64, 0, 64, 64, 0, 64}; !slices.Equal(counts, want) {
		t.Errorf("options were picked %v times, want %v", counts, want)
	}
}
