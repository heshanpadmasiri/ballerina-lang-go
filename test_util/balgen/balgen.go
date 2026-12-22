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

// Package balgen generates Ballerina programs for fuzzing. Each grammar rule is a decision: a Source picks one of
// the rule's options. Programs follow the grammar and mostly refer to names in scope, but are not type checked, so
// many of them are rejected by the compiler; the compiler must reject them with diagnostics, never crash.
package balgen

import (
	"fmt"
	"strings"
)

// Source makes every random decision of the generator.
type Source interface {
	// Intn returns a number in [0, n). An exhausted source returns 0.
	Intn(n int) int
}

// Tape is a Source read from bytes, such as a fuzz input. Once the bytes run out every decision is 0, which is
// always the simplest option, so a short tape gives a small program and generation always ends.
type Tape struct {
	data []byte
	next int
}

// NewTape returns a Source that reads its decisions from data.
func NewTape(data []byte) *Tape {
	return &Tape{data: data}
}

// Intn implements Source.
func (t *Tape) Intn(n int) int {
	if n <= 1 || t.next >= len(t.data) {
		return 0
	}
	v := int(t.data[t.next]) % n
	t.next++
	return v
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

type gen struct {
	src     Source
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
}

// Module generates one Ballerina module from src.
func Module(src Source) string {
	g := &gen{src: src, budget: nodeBudget}
	g.module()
	return g.out.String()
}

func (g *gen) intn(n int) int {
	if g.budget <= 0 {
		return 0
	}
	g.budget--
	return g.src.Intn(n)
}

func (g *gen) flip() bool { return g.intn(2) == 1 }

func (g *gen) fresh(prefix string) string {
	g.nextID++
	return fmt.Sprintf("%s%d", prefix, g.nextID)
}

func (g *gen) w(s string) { g.out.WriteString(s) }

func (g *gen) line(s string) {
	g.out.WriteString(strings.Repeat("    ", g.indent))
	g.out.WriteString(s)
	g.out.WriteString("\n")
}

func (g *gen) pick(names []string) string { return names[g.intn(len(names))] }

func (g *gen) declare(name string) {
	g.scopes[len(g.scopes)-1] = append(g.scopes[len(g.scopes)-1], name)
}

func (g *gen) visible() []string {
	var names []string
	for _, scope := range g.scopes {
		names = append(names, scope...)
	}
	return names
}

func (g *gen) module() {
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

func (g *gen) typeDefn(name string) {
	switch g.intn(3) {
	case 0:
		g.line(fmt.Sprintf("type %s %s;", name, g.typeDesc(0)))
	case 1:
		g.line(fmt.Sprintf("type %s distinct error;", name))
	default:
		g.line(fmt.Sprintf("type %s %s;", name, g.recordType(1)))
	}
}

func (g *gen) enumDecl(name string) {
	members := []string{}
	for range 1 + g.intn(3) {
		member := g.fresh("M")
		if g.intn(4) == 3 {
			member += " = " + g.stringLiteral()
		}
		members = append(members, member)
	}
	g.line(fmt.Sprintf("enum %s { %s }", name, strings.Join(members, ", ")))
}

func (g *gen) constDecl() {
	name := g.fresh("K")
	value := g.literal()
	if g.flip() {
		g.line(fmt.Sprintf("const %s = %s;", name, value))
	} else {
		g.line(fmt.Sprintf("const %s %s = %s;", g.basicType(), name, value))
	}
	g.consts = append(g.consts, name)
	g.declare(name)
}

func (g *gen) moduleVarDecl() {
	name := g.fresh("m")
	prefix := ""
	if g.intn(3) == 2 {
		prefix = "final "
	}
	g.line(fmt.Sprintf("%s%s %s = %s;", prefix, g.typeDesc(1), name, g.expr(1)))
	g.declare(name)
}

func (g *gen) classDefn(name string) {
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

func (g *gen) method(name string, params []string, ret string) {
	g.body(fmt.Sprintf("function %s", name), function{params: params, ret: ret}, "self")
}

func (g *gen) functionDefn(fn function) {
	prefix := ""
	if fn.name == "main" || g.intn(3) == 2 {
		prefix = "public "
	}
	g.body(prefix+"function "+fn.name, fn, "")
}

// body emits a function signature and its block. self, when not empty, is in scope in the body.
func (g *gen) body(head string, fn function, self string) {
	g.scopes = append(g.scopes, nil)
	if self != "" {
		g.declare(self)
	}
	var params []string
	defaultable := false
	for i, ty := range fn.params {
		name := g.fresh("p")
		param := ty + " " + name
		if i == len(fn.params)-1 && !defaultable && g.intn(4) == 3 {
			param = ty + "... " + name
		} else if defaultable || g.intn(4) == 3 {
			defaultable = true
			param += " = " + g.expr(1)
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
	if g.intn(6) == 5 {
		g.worker()
	}
	g.stmts(0)
	if fn.ret != "" && g.intn(4) != 3 {
		g.line("return " + g.expr(0) + ";")
	}
	g.indent--
	g.line("}")
	g.ret, g.inLoop = savedRet, savedLoop
	g.scopes = g.scopes[:len(g.scopes)-1]
}

func (g *gen) worker() {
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

func (g *gen) stmts(depth int) {
	for range g.intn(6) {
		g.stmt(depth)
	}
}

func (g *gen) block(depth int, head string, loop bool) {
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

func (g *gen) closeBlock(tail string) { g.line("}" + tail) }

func (g *gen) stmt(depth int) {
	if depth >= maxStmtDepth {
		g.simpleStmt()
		return
	}
	switch g.intn(14) {
	case 0, 1, 2, 3:
		g.simpleStmt()
	case 4:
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
	case 5:
		g.block(depth, "while "+g.expr(0), true)
		g.closeBlock("")
	case 6:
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
	case 7:
		g.matchStmt(depth)
	case 8:
		g.block(depth, "do", false)
		if g.flip() {
			g.closeBlock(" on fail error " + g.fresh("e") + " {")
			g.indent++
			g.stmts(depth + 1)
			g.indent--
		}
		g.closeBlock("")
	case 9:
		g.block(depth, "lock", false)
		g.closeBlock("")
	case 10:
		g.block(depth, "", false)
		g.closeBlock("")
	case 11:
		g.destructure()
	case 12:
		name := g.fresh("fn")
		g.line(fmt.Sprintf("%s %s = %s;", g.functionType(), name, g.anonFunction()))
		g.declare(name)
	default:
		g.controlStmt()
	}
}

func (g *gen) matchStmt(depth int) {
	g.line("match " + g.expr(1) + " {")
	g.indent++
	for range 1 + g.intn(3) {
		var pattern string
		switch g.intn(5) {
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
		if g.intn(4) == 3 {
			pattern += " | " + g.simpleLiteral()
		}
		if g.intn(4) == 3 {
			pattern += " if " + g.expr(1)
		}
		g.block(depth, pattern+" =>", false)
		g.closeBlock("")
	}
	g.indent--
	g.line("}")
}

func (g *gen) controlStmt() {
	switch g.intn(5) {
	case 0:
		if g.inLoop || g.intn(8) == 7 {
			g.line("break;")
		} else {
			g.simpleStmt()
		}
	case 1:
		if g.inLoop || g.intn(8) == 7 {
			g.line("continue;")
		} else {
			g.simpleStmt()
		}
	case 2:
		if g.ret == "" && g.intn(4) != 3 {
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

func (g *gen) destructure() {
	a, b := g.fresh("d"), g.fresh("d")
	if g.flip() {
		g.line(fmt.Sprintf("[%s, %s] [%s, %s] = %s;", g.typeDesc(1), g.typeDesc(1), a, b, g.expr(1)))
	} else {
		g.line(fmt.Sprintf("var {a: %s, b: %s} = %s;", a, b, g.expr(1)))
	}
	g.declare(a)
	g.declare(b)
}

func (g *gen) simpleStmt() {
	switch g.intn(7) {
	case 0, 1:
		name := g.fresh("v")
		prefix := ""
		if g.intn(4) == 3 {
			prefix = "final "
		}
		ty := "var"
		if g.intn(3) != 2 {
			ty = g.typeDesc(0)
		}
		if ty != "var" && g.intn(4) == 3 {
			g.line(fmt.Sprintf("%s%s %s;", prefix, ty, name))
		} else {
			g.line(fmt.Sprintf("%s%s %s = %s;", prefix, ty, name, g.expr(0)))
		}
		g.declare(name)
	case 2:
		g.line(fmt.Sprintf("%s = %s;", g.lvalue(), g.expr(0)))
	case 3:
		op := g.pick([]string{"+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "<<=", ">>=", ">>>="})
		g.line(fmt.Sprintf("%s %s %s;", g.lvalue(), op, g.expr(0)))
	case 4:
		g.line(g.call(0) + ";")
	case 5:
		g.line("_ = " + g.expr(0) + ";")
	default:
		g.line("io:println(" + g.expr(0) + ");")
	}
}

func (g *gen) lvalue() string {
	target := g.varRef()
	switch g.intn(4) {
	case 1:
		return target + ".a"
	case 2:
		return target + "[" + g.expr(maxExprDepth-1) + "]"
	default:
		return target
	}
}

func (g *gen) varRef() string {
	names := g.visible()
	if len(names) == 0 || g.intn(12) == 11 {
		return g.fresh("u")
	}
	return g.pick(names)
}

func (g *gen) typeDesc(depth int) string {
	if depth >= maxTypeDepth {
		return g.basicType()
	}
	switch g.intn(16) {
	case 0, 1, 2, 3:
		return g.basicType()
	case 4:
		if len(g.types) > 0 {
			return g.pick(g.types)
		}
		return "int"
	case 5:
		return g.typeDesc(depth+1) + "[]"
	case 6:
		return fmt.Sprintf("%s[%d]", g.typeDesc(depth+1), g.intn(4))
	case 7:
		return fmt.Sprintf("[%s, %s]", g.typeDesc(depth+1), g.typeDesc(depth+1))
	case 8:
		return "map<" + g.typeDesc(depth+1) + ">"
	case 9:
		return g.typeDesc(depth+1) + "|" + g.typeDesc(depth+1)
	case 10:
		return g.typeDesc(depth+1) + "?"
	case 11:
		return g.recordType(depth + 1)
	case 12:
		return "(" + g.functionTypeAt(depth+1) + ")"
	case 13:
		if len(g.classes) > 0 {
			return g.pick(g.classes)
		}
		return "object {}"
	case 14:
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

func (g *gen) basicType() string {
	return g.pick([]string{"int", "string", "boolean", "float", "decimal", "byte", "()", "any", "anydata", "json",
		"error"})
}

func (g *gen) recordType(depth int) string {
	var fields []string
	for i := range g.intn(4) {
		field := fmt.Sprintf("%s %c", g.typeDesc(depth+1), 'a'+i)
		switch g.intn(5) {
		case 3:
			field += "?"
		case 4:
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

func (g *gen) functionType() string { return g.functionTypeAt(1) }

func (g *gen) functionTypeAt(depth int) string {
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

func (g *gen) literal() string {
	switch g.intn(10) {
	case 0:
		return fmt.Sprint(g.intn(10))
	case 1:
		return g.pick([]string{"9223372036854775807", "-9223372036854775808", "0x7FFFFFFFFFFFFFFF", "0xff", "255",
			"256", "-1", "0", "127", "-128", "65535", "4294967296"})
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
	case 8:
		return g.pick([]string{"base16 `aabb`", "base64 `YWJj`"})
	default:
		return fmt.Sprint(g.intn(256))
	}
}

// simpleLiteral is a literal allowed in a match pattern.
func (g *gen) simpleLiteral() string {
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

func (g *gen) stringLiteral() string {
	return g.pick([]string{`"a"`, `""`, `"x"`, `"y"`, `"\u{1F600}"`, `"\t\n"`, `"\\"`, `"123"`, `"1.5"`})
}

func (g *gen) expr(depth int) string {
	if depth >= maxExprDepth {
		if g.flip() {
			return g.literal()
		}
		return g.varRef()
	}
	d := depth + 1
	switch g.intn(32) {
	case 0, 1, 2:
		return g.literal()
	case 3, 4, 5:
		return g.varRef()
	case 6, 7:
		op := g.pick([]string{"+", "-", "*", "/", "%", "==", "!=", "<", "<=", ">", ">=", "&&", "||", "&", "|", "^",
			"<<", ">>", ">>>", "===", "!==", "..<", "..."})
		return fmt.Sprintf("(%s %s %s)", g.expr(d), op, g.expr(d))
	case 8:
		return g.pick([]string{"-", "!", "~", "+"}) + g.expr(d)
	case 9:
		return fmt.Sprintf("(%s ? %s : %s)", g.expr(d), g.expr(d), g.expr(d))
	case 10:
		var items []string
		for range g.intn(4) {
			items = append(items, g.expr(d))
		}
		if g.intn(4) == 3 {
			items = append(items, "..."+g.expr(d))
		}
		return "[" + strings.Join(items, ", ") + "]"
	case 11:
		var fields []string
		for i := range g.intn(4) {
			switch g.intn(4) {
			case 0:
				fields = append(fields, fmt.Sprintf("[%s]: %s", g.expr(d), g.expr(d)))
			case 1:
				fields = append(fields, "..."+g.expr(d))
			default:
				fields = append(fields, fmt.Sprintf("%c: %s", 'a'+i, g.expr(d)))
			}
		}
		return "{" + strings.Join(fields, ", ") + "}"
	case 12:
		return g.expr(d) + g.pick([]string{".a", "?.a", ".b"})
	case 13:
		return fmt.Sprintf("%s[%s]", g.expr(d), g.expr(d))
	case 14, 15:
		return g.call(d)
	case 16:
		method := g.pick([]string{"length()", "toString()", "push(1)", "pop()", "cloneReadOnly()", "keys()",
			"toBalString()", "ensureType(int)", "cloneWithType()", "slice(0)", "indexOf(1)", "filter(x => true)",
			"map(x => x)", "reverse()", "sort()", "message()", "detail()", "cause()", "get(\"a\")", "hasKey(\"a\")",
			"toJsonString()", "abs()", "substring(0, 1)", "iterator()", "next()", "removeAll()", "entries()"})
		return fmt.Sprintf("%s.%s", g.expr(d), method)
	case 17:
		return fmt.Sprintf("<%s>%s", g.typeDesc(1), g.expr(d))
	case 18:
		return fmt.Sprintf("(%s is %s)", g.expr(d), g.typeDesc(1))
	case 19:
		return g.pick([]string{"check ", "checkpanic ", "trap "}) + g.expr(d)
	case 20:
		return "typeof " + g.expr(d)
	case 21:
		return fmt.Sprintf("string `a${%s}b${%s}`", g.expr(maxExprDepth), g.expr(maxExprDepth))
	case 22:
		return g.errorConstructor()
	case 23:
		return "(" + g.anonFunction() + ")"
	case 24:
		v := g.fresh("q")
		query := fmt.Sprintf("from var %s in %s", v, g.expr(d))
		g.scopes = append(g.scopes, []string{v})
		if g.flip() {
			query += " where " + g.expr(d)
		}
		if g.intn(4) == 3 {
			l := g.fresh("l")
			query += fmt.Sprintf(" let %s %s = %s", g.typeDesc(1), l, g.expr(d))
			g.declare(l)
		}
		if g.intn(4) == 3 {
			query += " order by " + g.expr(d)
		}
		if g.intn(4) == 3 {
			query += " limit " + g.expr(d)
		}
		query += " select " + g.expr(d)
		g.scopes = g.scopes[:len(g.scopes)-1]
		return "(" + query + ")"
	case 25:
		v := g.fresh("t")
		init := g.expr(d)
		g.scopes = append(g.scopes, []string{v})
		body := g.expr(d)
		g.scopes = g.scopes[:len(g.scopes)-1]
		return fmt.Sprintf("(let %s %s = %s in %s)", g.typeDesc(1), v, init, body)
	case 26:
		if len(g.classes) > 0 {
			var args []string
			for range g.intn(3) {
				args = append(args, g.expr(d))
			}
			return fmt.Sprintf("new %s(%s)", g.pick(g.classes), strings.Join(args, ", "))
		}
		return "new ()"
	case 27:
		return "object { int a = " + g.expr(d) + "; }"
	case 28:
		return fmt.Sprintf("%s ?: %s", g.expr(d), g.expr(d))
	case 29:
		return g.pick([]string{"int:MAX_VALUE", "int:MIN_VALUE", "float:NaN", "float:Infinity", "int:abs(-1)",
			"string:length(\"a\")", "xml `<a>x</a>`", "table [{a: 1}]", "re `a+`"})
	case 30:
		return "(" + g.expr(d) + ")"
	default:
		if len(g.enums) > 0 && g.flip() {
			return g.pick(g.enums)
		}
		return fmt.Sprintf("%s.%s", g.varRef(), g.pick([]string{"a", "b", "length()"}))
	}
}

func (g *gen) call(depth int) string {
	var name string
	nargs := g.intn(4)
	if len(g.funcs) > 0 && g.intn(4) != 3 {
		fn := g.funcs[g.intn(len(g.funcs))]
		name = fn.name
		if g.intn(4) != 3 {
			nargs = len(fn.params)
		}
	} else {
		name = g.varRef()
	}
	var args []string
	named := false
	for range nargs {
		if named || g.intn(6) == 5 {
			named = true
			args = append(args, fmt.Sprintf("a = %s", g.expr(depth+1)))
		} else {
			args = append(args, g.expr(depth+1))
		}
	}
	return fmt.Sprintf("%s(%s)", name, strings.Join(args, ", "))
}

func (g *gen) errorConstructor() string {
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

func (g *gen) anonFunction() string {
	if g.flip() {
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
