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

package corpus

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// fuzzType is a Ballerina type the typed generator writes values of. kind is the spelling of a built-in type such
// as int, any or (), or one of "array", "fixed array", "map", "tuple", "union", "function", "record" and "alias".
type fuzzType struct {
	kind string
	// elems holds the member type of an array or map, the members of a tuple or union, the aliased type of an
	// alias, and for a function its return type followed by its parameter types.
	elems  []*fuzzType
	name   string // of a record or alias
	length int    // of a fixed array
	fields []fuzzField
}

// fuzzField is a field of a record type.
type fuzzField struct {
	name       string
	typ        *fuzzType
	optional   bool
	hasDefault bool
}

// fuzzVar is a variable, constant or parameter in scope.
type fuzzVar struct {
	name  string
	typ   *fuzzType
	final bool
}

// fuzzFunc is a function that generated code can call.
type fuzzFunc struct {
	name      string
	params    []*fuzzType
	defaulted int       // how many of the last params have a default
	rest      *fuzzType // member type of the rest parameter, or nil
	ret       *fuzzType
}

var (
	fuzzInt     = &fuzzType{kind: "int"}
	fuzzFloat   = &fuzzType{kind: "float"}
	fuzzDecimal = &fuzzType{kind: "decimal"}
	fuzzBoolean = &fuzzType{kind: "boolean"}
	fuzzString  = &fuzzType{kind: "string"}
	fuzzNil     = &fuzzType{kind: "()"}
	fuzzByte    = &fuzzType{kind: "byte"}
	fuzzAny     = &fuzzType{kind: "any"}
	fuzzAnydata = &fuzzType{kind: "anydata"}
	fuzzError   = &fuzzType{kind: "error"}
)

func fuzzArrayOf(member *fuzzType) *fuzzType {
	return &fuzzType{kind: "array", elems: []*fuzzType{member}}
}

func fuzzUnionOf(members ...*fuzzType) *fuzzType {
	return &fuzzType{kind: "union", elems: members}
}

// String returns the type descriptor of t.
func (t *fuzzType) String() string {
	switch t.kind {
	case "array":
		return t.elems[0].member() + "[]"
	case "fixed array":
		return fmt.Sprintf("%s[%d]", t.elems[0].member(), t.length)
	case "map":
		return "map<" + t.elems[0].String() + ">"
	case "tuple":
		return "[" + fuzzJoin(t.elems) + "]"
	case "record", "alias":
		return t.name
	case "union":
		members := make([]string, len(t.elems))
		for i, member := range t.elems {
			members[i] = member.String()
			if member.kind == "function" {
				members[i] = "(" + members[i] + ")"
			}
		}
		return strings.Join(members, "|")
	case "function":
		return "function (" + fuzzJoin(t.elems[1:]) + ") returns " + t.elems[0].parenthesized()
	}
	return t.kind
}

// parenthesized returns the type descriptor of t for a place where a union or function type needs parentheses.
func (t *fuzzType) parenthesized() string {
	if t.kind == "union" || t.kind == "function" {
		return "(" + t.String() + ")"
	}
	return t.String()
}

// member returns the type descriptor of t as the member type of an array. An array of arrays needs parentheses
// because the dimensions of T[1][2] read from the outside in.
func (t *fuzzType) member() string {
	if t.kind == "array" || t.kind == "fixed array" {
		return "(" + t.String() + ")"
	}
	return t.parenthesized()
}

// fuzzJoin returns the type descriptors of types as a comma-separated list.
func fuzzJoin(types []*fuzzType) string {
	descriptors := make([]string, len(types))
	for i, t := range types {
		descriptors[i] = t.String()
	}
	return strings.Join(descriptors, ", ")
}

// fuzzSubtype reports whether every value of a belongs to b. It knows a few rules only and says no for the rest.
func fuzzSubtype(a, b *fuzzType) bool {
	for a.kind == "alias" {
		a = a.elems[0]
	}
	for b.kind == "alias" {
		b = b.elems[0]
	}
	if a.String() == b.String() {
		return true
	}
	if a.kind == "union" {
		return !slices.ContainsFunc(a.elems, func(member *fuzzType) bool { return !fuzzSubtype(member, b) })
	}
	switch b.kind {
	case "any":
		return a.kind != "error"
	case "anydata":
		return slices.Contains([]string{"int", "float", "decimal", "boolean", "string", "()", "byte"}, a.kind)
	case "union":
		return slices.ContainsFunc(b.elems, func(member *fuzzType) bool { return fuzzSubtype(a, member) })
	case "int":
		return a.kind == "byte"
	case "array":
		return (a.kind == "array" || a.kind == "fixed array") && fuzzSubtype(a.elems[0], b.elems[0])
	case "map":
		return a.kind == "map" && fuzzSubtype(a.elems[0], b.elems[0])
	}
	return false
}

// fuzzMentions reports whether t is part of the structure of within.
func fuzzMentions(within, t *fuzzType) bool {
	return within == t || slices.ContainsFunc(within.elems, func(elem *fuzzType) bool { return fuzzMentions(elem, t) })
}

// fuzzTypedGen generates a module that aims to be well typed: for every place it writes an expression of the type
// the place asks for, so that more modules get through type checking to the stages after it. It knows only part
// of what the compiler checks, so many of its modules still have a semantic error.
type fuzzTypedGen struct {
	random  *rand.Rand
	out     strings.Builder
	indent  int
	names   int
	scopes  [][]fuzzVar
	records []*fuzzType
	aliases []*fuzzType
	funcs   []fuzzFunc
	ret     *fuzzType // return type of the function being written
	inLoop  bool
	// constOnly is set in the initializer of a constant, which must be a constant expression, and of a module
	// variable, which cannot call a function of the module. The generator keeps both to literals and operators.
	constOnly bool
	// mistakeAt is the number of the one expression that gets a type its place did not ask for, or 0 for none.
	mistakeAt int
	exprs     int
}

func (g *fuzzTypedGen) intn(n int) int { return g.random.IntN(n) }

func (g *fuzzTypedGen) flip() bool { return g.random.IntN(2) == 0 }

func (g *fuzzTypedGen) oneOf(options ...string) string { return options[g.intn(len(options))] }

func (g *fuzzTypedGen) fresh(prefix string) string {
	g.names++
	return fmt.Sprintf("%s%d", prefix, g.names)
}

func (g *fuzzTypedGen) line(text string) {
	g.out.WriteString(strings.Repeat("    ", g.indent) + text + "\n")
}

func (g *fuzzTypedGen) declare(v fuzzVar) {
	g.scopes[len(g.scopes)-1] = append(g.scopes[len(g.scopes)-1], v)
}

func (g *fuzzTypedGen) push(vars ...fuzzVar) { g.scopes = append(g.scopes, vars) }

func (g *fuzzTypedGen) pop() { g.scopes = g.scopes[:len(g.scopes)-1] }

// vars returns the variables in scope that keep accepts, innermost first. A name declared again hides the outer one.
func (g *fuzzTypedGen) vars(keep func(fuzzVar) bool) []fuzzVar {
	seen := map[string]bool{}
	var vars []fuzzVar
	for _, scope := range slices.Backward(g.scopes) {
		for _, v := range slices.Backward(scope) {
			if !seen[v.name] {
				seen[v.name] = true
				if keep(v) {
					vars = append(vars, v)
				}
			}
		}
	}
	return vars
}

func (g *fuzzTypedGen) basicType() *fuzzType {
	return []*fuzzType{fuzzInt, fuzzString, fuzzBoolean, fuzzFloat, fuzzDecimal, fuzzByte, fuzzNil}[g.intn(7)]
}

// orderedType returns a basic type whose values the relational operators compare.
func (g *fuzzTypedGen) orderedType() *fuzzType {
	return []*fuzzType{fuzzInt, fuzzString, fuzzBoolean, fuzzFloat, fuzzDecimal}[g.intn(5)]
}

// typ returns a type nested at most depth deep.
func (g *fuzzTypedGen) typ(depth int) *fuzzType {
	if depth <= 0 {
		return g.basicType()
	}
	options := 10
	if len(g.records) > 0 {
		options++
	}
	if len(g.aliases) > 0 {
		options++
	}
	switch option := g.intn(options); option {
	case 0:
		return g.basicType()
	case 1:
		return fuzzArrayOf(g.typ(depth - 1))
	case 2:
		return &fuzzType{kind: "fixed array", length: 1 + g.intn(3), elems: []*fuzzType{g.typ(depth - 1)}}
	case 3:
		return &fuzzType{kind: "map", elems: []*fuzzType{g.typ(depth - 1)}}
	case 4:
		tuple := &fuzzType{kind: "tuple"}
		for range 1 + g.intn(3) {
			tuple.elems = append(tuple.elems, g.typ(depth-1))
		}
		return tuple
	case 5:
		return g.unionType(depth)
	case 6:
		function := &fuzzType{kind: "function", elems: []*fuzzType{g.typ(depth - 1)}}
		for range g.intn(3) {
			function.elems = append(function.elems, g.typ(depth-1))
		}
		return function
	case 7:
		return fuzzAny
	case 8:
		return fuzzAnydata
	case 9:
		return fuzzError
	default:
		if option == 10 && len(g.records) > 0 {
			return g.records[g.intn(len(g.records))]
		}
		return g.aliases[g.intn(len(g.aliases))]
	}
}

// unionType returns a union of two or three types that share no value, or int when the types it draws do not make
// one, so that a type test on one member narrows the union to the others and a constructor has one member it can
// belong to. fuzzSubtype cannot tell for two structured types, so a union has at most one member that is not a basic
// type.
func (g *fuzzTypedGen) unionType(depth int) *fuzzType {
	union := fuzzUnionOf()
	for range 2 + g.intn(2) {
		member := g.typ(depth - 1)
		if slices.Contains([]string{"union", "function", "anydata"}, member.kind) {
			continue
		}
		structured := func(t *fuzzType) bool { return !fuzzSubtype(t, fuzzAnydata) }
		if !slices.ContainsFunc(union.elems, func(other *fuzzType) bool {
			return fuzzSubtype(other, member) || fuzzSubtype(member, other) || structured(other) && structured(member)
		}) {
			union.elems = append(union.elems, member)
		}
	}
	switch {
	case len(union.elems) == 0, len(union.elems) == 1 && fuzzSubtype(fuzzNil, union.elems[0]):
		return fuzzInt
	case len(union.elems) == 1:
		union.elems = append(union.elems, fuzzNil)
	}
	return union
}

// literal returns a literal of a basic type.
func (g *fuzzTypedGen) literal(t *fuzzType) string {
	switch t.kind {
	case "int":
		return g.oneOf("0", "1", "2", "3", "7", "-1", "255", "256", "9223372036854775807", "0xff", "4294967296")
	case "byte":
		return g.oneOf("0", "1", "255", "17")
	case "float":
		return g.oneOf("0.0", "1.5", "-2.0", "1e10", "0x1p3", "2f", "float:NaN", "float:Infinity")
	case "decimal":
		return g.oneOf("0d", "1.5d", "2d", "10.0d", "-3.25d")
	case "boolean":
		return g.oneOf("true", "false")
	case "string":
		return g.oneOf(`"a"`, `""`, `"b"`, `"hello"`, `"\u{1F600}"`, `"a\tb"`)
	}
	return "()"
}

// expr returns an expression of type t, nested at most depth deep where the type allows it.
func (g *fuzzTypedGen) expr(t *fuzzType, depth int) string {
	g.exprs++
	if g.exprs == g.mistakeAt {
		t = g.typ(2)
	}
	options := g.constructors(t, depth)
	if !g.constOnly {
		if vars := g.vars(func(v fuzzVar) bool { return fuzzSubtype(v.typ, t) }); len(vars) > 0 {
			options = append(options, func() string { return vars[g.intn(len(vars))].name })
		}
		if depth > 0 {
			options = append(options, g.wrappers(t, depth)...)
		}
	}
	return options[g.intn(len(options))]()
}

// constructors returns the ways to write a value of type t that depend on the kind of t.
func (g *fuzzTypedGen) constructors(t *fuzzType, depth int) []func() string {
	sub := func(t *fuzzType) string { return g.expr(t, depth-1) }
	literal := func() string { return g.literal(t) }
	nested, runtime := depth > 0, depth > 0 && !g.constOnly
	options := []func() string{literal}
	add := func(when bool, more ...func() string) {
		if when {
			options = append(options, more...)
		}
	}
	switch t.kind {
	case "int":
		add(nested, func() string {
			operator := g.oneOf("+", "-", "*", "/", "%", "&", "|", "^", "<<", ">>", ">>>")
			return fmt.Sprintf("(%s %s %s)", sub(fuzzInt), operator, sub(fuzzInt))
		}, func() string {
			return g.oneOf("-", "~", "+") + "(" + sub(fuzzInt) + ")"
		})
		add(runtime, func() string {
			return sub(fuzzArrayOf(g.typ(1))) + ".length()"
		}, func() string {
			return sub(fuzzString) + ".length()"
		})
	case "float", "decimal":
		add(nested, func() string {
			return "-(" + sub(t) + ")"
		}, func() string {
			return fmt.Sprintf("(%s %s %s)", sub(t), g.oneOf("+", "-", "*", "/", "%"), sub(t))
		})
	case "string":
		add(nested, func() string {
			return fmt.Sprintf("(%s + %s)", sub(fuzzString), sub(fuzzString))
		}, func() string {
			return fmt.Sprintf("string `x${%s}y${%s}`", sub(g.orderedType()), sub(g.orderedType()))
		})
		add(runtime, func() string {
			return sub(fuzzString) + "[" + sub(fuzzInt) + "]"
		})
	case "boolean":
		add(nested, func() string {
			operand := g.orderedType()
			return fmt.Sprintf("(%s %s %s)", sub(operand), g.oneOf("<", "<=", ">", ">="), sub(operand))
		}, func() string {
			// Both operands are cast because the compiler gives a literal the type of its one value, and values
			// of two types that share none cannot be compared.
			operand, operator := g.basicType(), g.oneOf("==", "!=", "===", "!==")
			return fmt.Sprintf("(<%s>%s %s <%s>%s)", operand, sub(operand), operator, operand, sub(operand))
		}, func() string {
			return fmt.Sprintf("(%s %s %s)", sub(fuzzBoolean), g.oneOf("&&", "||"), sub(fuzzBoolean))
		}, func() string {
			return "!(" + sub(fuzzBoolean) + ")"
		})
		add(runtime, func() string {
			tested := g.unionType(2)
			member := tested
			if tested.kind == "union" {
				member = tested.elems[g.intn(len(tested.elems))]
			}
			return fmt.Sprintf("(%s %s %s)", sub(tested), g.oneOf("is", "!is"), member)
		})
	case "array":
		options = []func() string{func() string {
			var members []string
			if depth >= -3 {
				for range g.intn(4) {
					members = append(members, sub(t.elems[0]))
				}
			}
			return "[" + strings.Join(members, ", ") + "]"
		}}
		add(nested, func() string {
			return "[..." + sub(t) + ", " + sub(t.elems[0]) + "]"
		})
		add(runtime, func() string { return g.query(t, depth) })
	case "fixed array", "tuple":
		options = []func() string{func() string {
			var members []string
			for i := range max(t.length, len(t.elems)) {
				members = append(members, sub(t.elems[min(i, len(t.elems)-1)]))
			}
			return "[" + strings.Join(members, ", ") + "]"
		}}
	case "map":
		options = []func() string{func() string {
			var fields []string
			if depth >= -3 {
				for i := range g.intn(4) {
					fields = append(fields, fmt.Sprintf("%c: %s", 'a'+i, sub(t.elems[0])))
				}
			}
			return "{" + strings.Join(fields, ", ") + "}"
		}}
		add(nested, func() string {
			return "{..." + sub(t) + "}"
		})
		add(runtime, func() string {
			return "{[" + sub(fuzzString) + "]: " + sub(t.elems[0]) + "}"
		})
	case "alias":
		return g.constructors(t.elems[0], depth)
	case "record":
		options = []func() string{func() string {
			var fields []string
			for _, field := range t.fields {
				if field.optional && (depth <= 0 || g.flip()) || field.hasDefault && !g.constOnly && (depth <= 0 || g.flip()) {
					continue
				}
				fields = append(fields, field.name+": "+sub(field.typ))
			}
			return "{" + strings.Join(fields, ", ") + "}"
		}}
	case "union":
		options = []func() string{func() string { return sub(t.elems[g.intn(len(t.elems))]) }}
	case "any", "anydata":
		options = []func() string{func() string { return sub(g.basicType()) }}
	case "error":
		options = []func() string{func() string { return "error(" + g.literal(fuzzString) + ")" }}
		add(nested, func() string {
			return "error(" + sub(fuzzString) + ", " + sub(fuzzError) + ")"
		}, func() string {
			return "error(" + g.literal(fuzzString) + ", k = " + sub(g.basicType()) + ")"
		})
	case "function":
		options = []func() string{func() string {
			params, body := g.lambda(t, depth)
			return fmt.Sprintf("(function (%s) returns %s => %s)", params, t.elems[0].parenthesized(), body)
		}, func() string {
			params, body := g.lambda(t, depth)
			return fmt.Sprintf("function (%s) returns %s { return %s; }", params, t.elems[0].parenthesized(), body)
		}}
	}
	return options
}

// lambda returns the parts of an anonymous function of type t: its parameters and the expression it returns.
func (g *fuzzTypedGen) lambda(t *fuzzType, depth int) (params, body string) {
	var vars []fuzzVar
	var paramList []string
	for _, param := range t.elems[1:] {
		v := fuzzVar{g.fresh("z"), param, true}
		vars = append(vars, v)
		paramList = append(paramList, param.String()+" "+v.name)
	}
	g.push(vars...)
	body = g.expr(t.elems[0], depth-1)
	g.pop()
	return strings.Join(paramList, ", "), body
}

// wrappers returns the ways to write a value of type t that work whatever t is.
func (g *fuzzTypedGen) wrappers(t *fuzzType, depth int) []func() string {
	sub := func(t *fuzzType) string { return g.expr(t, depth-1) }
	fits := func(candidate *fuzzType) bool { return fuzzSubtype(candidate, t) }
	options := []func() string{func() string {
		return fmt.Sprintf("(%s ? %s : %s)", sub(fuzzBoolean), sub(t), sub(t))
	}, func() string {
		return "(" + sub(t) + ")"
	}}
	add := func(when bool, option func() string) {
		if when {
			options = append(options, option)
		}
	}
	add(t != fuzzNil, func() string {
		optional := fuzzUnionOf(t, fuzzNil)
		if t.kind == "union" {
			optional = fuzzUnionOf(append(slices.Clone(t.elems), fuzzNil)...)
		}
		return fmt.Sprintf("(%s ?: %s)", sub(optional), sub(t))
	})
	callable := slices.DeleteFunc(slices.Clone(g.funcs), func(f fuzzFunc) bool { return !fits(f.ret) })
	add(len(callable) > 0, func() string { return g.call(callable[g.intn(len(callable))], depth) })
	// The operand of a cast is a variable because the compiler does not pass the type of a cast on to a
	// constructor. checkpanic is left out when t takes an error, because on an operand that is only an error its
	// type is never; the cast gives its operand a type that has an error in it.
	wider := g.vars(func(v fuzzVar) bool { return v.typ != t && fuzzSubtype(t, v.typ) })
	add(len(wider) > 0, func() string {
		return fmt.Sprintf("(<%s>%s)", t, wider[g.intn(len(wider))].name)
	})
	fitting := g.vars(func(v fuzzVar) bool { return fits(v.typ) })
	add(len(fitting) > 0 && !fits(fuzzError), func() string {
		return fmt.Sprintf("(checkpanic <%s>%s)", fuzzUnionOf(t, fuzzError), fitting[g.intn(len(fitting))].name)
	})
	add(fits(fuzzError), func() string { return "(trap " + sub(t) + ")" })

	var accesses []func() string
	for _, v := range g.vars(func(fuzzVar) bool { return true }) {
		switch v.typ.kind {
		case "array", "fixed array":
			if fits(v.typ.elems[0]) {
				accesses = append(accesses, func() string { return v.name + "[" + g.index(v.typ, depth-1) + "]" })
			}
		case "tuple":
			for i, member := range v.typ.elems {
				if fits(member) {
					accesses = append(accesses, func() string { return fmt.Sprintf("%s[%d]", v.name, i) })
				}
			}
		case "record":
			for _, field := range v.typ.fields {
				if !field.optional && fits(field.typ) {
					accesses = append(accesses,
						func() string { return v.name + "." + field.name },
						func() string { return v.name + `["` + field.name + `"]` })
				}
				if field.optional && fits(field.typ) && fits(fuzzNil) {
					accesses = append(accesses, func() string { return v.name + "?." + field.name })
				}
			}
		case "map":
			if fits(v.typ.elems[0]) {
				accesses = append(accesses, func() string { return v.name + ".get(" + sub(fuzzString) + ")" })
				if fits(fuzzNil) {
					accesses = append(accesses, func() string { return v.name + "[" + sub(fuzzString) + "]" })
				}
			}
		case "function":
			if fits(v.typ.elems[0]) {
				function := fuzzFunc{name: v.name, params: v.typ.elems[1:], ret: v.typ.elems[0]}
				accesses = append(accesses, func() string { return g.call(function, depth) })
			}
		}
	}
	add(len(accesses) > 0, func() string { return accesses[g.intn(len(accesses))]() })
	return options
}

// index returns an index into a list of type t. For a fixed array it is a literal within the length, because the
// compiler rejects a constant index that is out of range.
func (g *fuzzTypedGen) index(t *fuzzType, depth int) string {
	if t.kind == "fixed array" {
		return fmt.Sprint(g.intn(t.length))
	}
	return g.expr(fuzzInt, depth)
}

func (g *fuzzTypedGen) call(f fuzzFunc, depth int) string {
	var args []string
	for i, param := range f.params {
		if i >= len(f.params)-f.defaulted && g.flip() {
			return f.name + "(" + strings.Join(args, ", ") + ")"
		}
		args = append(args, g.expr(param, depth-1))
	}
	if f.rest != nil {
		for range g.intn(3) {
			args = append(args, g.expr(f.rest, depth-1))
		}
	}
	return f.name + "(" + strings.Join(args, ", ") + ")"
}

// query returns a query expression that gives a value of the array type t.
func (g *fuzzTypedGen) query(t *fuzzType, depth int) string {
	source, member := g.iterable(depth-1, true)
	v := g.fresh("q")
	query := "from " + g.oneOf("var", member.String()) + " " + v + " in " + source
	g.push(fuzzVar{v, member, true})
	defer g.pop()
	if g.flip() {
		query += " where " + g.expr(fuzzBoolean, depth-1)
	}
	if g.flip() {
		name, typ := g.fresh("l"), g.typ(1)
		query += fmt.Sprintf(" let %s %s = %s", typ, name, g.expr(typ, depth-1))
		g.declare(fuzzVar{name, typ, true})
	}
	if g.flip() {
		query += " order by " + g.expr(g.orderedType(), depth-1) + g.oneOf("", " descending")
	}
	if g.flip() {
		query += " limit " + g.expr(fuzzInt, depth-1)
	}
	return "(" + query + " select " + g.expr(t.elems[0], depth-1) + ")"
}

// iterable returns an expression to iterate over and the type of its members. A query iterates over lists and
// maps only.
func (g *fuzzTypedGen) iterable(depth int, inQuery bool) (string, *fuzzType) {
	member := g.typ(1)
	options := 2
	if !inQuery {
		options = 4
	}
	switch g.intn(options) {
	case 0:
		return g.expr(fuzzArrayOf(member), depth), member
	case 1:
		return g.expr(&fuzzType{kind: "map", elems: []*fuzzType{member}}, depth), member
	case 2:
		return g.expr(fuzzInt, 0) + g.oneOf(" ..< ", " ... ") + g.expr(fuzzInt, 0), fuzzInt
	default:
		return g.expr(fuzzString, depth), fuzzString
	}
}

// block writes the statements of a nested block, in a scope of its own that starts with vars.
func (g *fuzzTypedGen) block(depth int, loop bool, vars ...fuzzVar) {
	outer := g.inLoop
	g.inLoop = g.inLoop || loop
	g.indent++
	g.push(vars...)
	for range 1 + g.intn(4) {
		if g.stmt(depth - 1) {
			break
		}
	}
	g.pop()
	g.indent--
	g.inLoop = outer
}

// lvalue returns something to assign to and its type, or a nil type when no variable in scope can be assigned to.
func (g *fuzzTypedGen) lvalue() (string, *fuzzType) {
	vars := g.vars(func(v fuzzVar) bool { return !v.final })
	if len(vars) == 0 {
		return "", nil
	}
	v := vars[g.intn(len(vars))]
	target, t := v.name, v.typ
	for g.flip() {
		switch t.kind {
		case "array", "fixed array":
			target, t = target+"["+g.index(t, 1)+"]", t.elems[0]
		case "map":
			target, t = target+"["+g.expr(fuzzString, 1)+"]", t.elems[0]
		case "tuple":
			i := g.intn(len(t.elems))
			target, t = fmt.Sprintf("%s[%d]", target, i), t.elems[i]
		case "record":
			field := t.fields[g.intn(len(t.fields))]
			target, t = target+"."+field.name, field.typ
		}
	}
	return target, t
}

var fuzzCompoundOperators = map[string][]string{
	"int":     {"+=", "-=", "*=", "/=", "&=", "|=", "^=", "<<=", ">>=", ">>>="},
	"string":  {"+="},
	"float":   {"+=", "-=", "*=", "/="},
	"decimal": {"+=", "-=", "*=", "/="},
}

// stmt writes a statement, at times two or none, and reports whether it ends the block, as a return does.
func (g *fuzzTypedGen) stmt(depth int) (ends bool) {
	options := []func(){func() {
		t, name, final := g.typ(2), g.fresh("v"), g.flip()
		modifier := ""
		if final {
			modifier = "final "
		}
		g.line(fmt.Sprintf("%s%s %s = %s;", modifier, t, name, g.expr(t, 3)))
		g.declare(fuzzVar{name, t, final})
	}, func() {
		t, name := g.orderedType(), g.fresh("v")
		g.line("var " + name + " = " + g.expr(t, 3) + ";")
		g.declare(fuzzVar{name, t, true})
	}, func() {
		t, name := g.typ(2), g.fresh("v")
		g.line(fmt.Sprintf("%s %s;", t, name))
		g.line(name + " = " + g.expr(t, 3) + ";")
		g.declare(fuzzVar{name, t, false})
	}, func() {
		if target, t := g.lvalue(); t != nil {
			g.line(target + " = " + g.expr(t, 3) + ";")
		}
	}, func() {
		if target, t := g.lvalue(); t != nil && fuzzCompoundOperators[t.kind] != nil {
			g.line(target + " " + g.oneOf(fuzzCompoundOperators[t.kind]...) + " " + g.expr(t, 2) + ";")
		}
	}, func() {
		g.line("_ = " + g.expr(fuzzAny, 3) + ";")
	}, func() {
		g.line("return " + g.expr(g.ret, 3) + ";")
		ends = true
	}, func() {
		g.line("panic " + g.expr(fuzzError, 1) + ";")
		ends = true
	}}
	add := func(when bool, option func()) {
		if when {
			options = append(options, option)
		}
	}
	add(g.inLoop, func() {
		g.line(g.oneOf("break;", "continue;"))
		ends = true
	})
	nested := depth > 0
	add(nested, func() {
		g.line("if " + g.expr(fuzzBoolean, 3) + " {")
		g.block(depth, false)
		if g.flip() {
			g.line("} else if " + g.expr(fuzzBoolean, 2) + " {")
			g.block(depth, false)
		}
		if g.flip() {
			g.line("} else {")
			g.block(depth, false)
		}
		g.line("}")
	})
	unions := g.vars(func(v fuzzVar) bool { return v.typ.kind == "union" })
	add(nested && len(unions) > 0, func() { g.narrowing(unions[g.intn(len(unions))], depth) })
	add(nested, func() {
		g.line("while " + g.expr(fuzzBoolean, 2) + " {")
		g.block(depth, true)
		g.line("}")
	})
	add(nested, func() {
		source, member := g.iterable(2, false)
		name := g.fresh("i")
		g.line(fmt.Sprintf("foreach %s %s in %s {", member, name, source))
		g.block(depth, true, fuzzVar{name, member, true})
		g.line("}")
	})
	matchable := g.vars(func(v fuzzVar) bool {
		return !v.final && slices.Contains([]string{"int", "float", "decimal", "string", "boolean", "union"}, v.typ.kind)
	})
	add(nested && len(matchable) > 0, func() { g.match(matchable[g.intn(len(matchable))], depth) })
	options[g.intn(len(options))]()
	return ends
}

// narrowing writes an if statement whose condition is a type test on v, a variable of a union type. The branches
// see v with the type the test narrows it to.
func (g *fuzzTypedGen) narrowing(v fuzzVar, depth int) {
	i := g.intn(len(v.typ.elems))
	tested := v.typ.elems[i]
	others := slices.Delete(slices.Clone(v.typ.elems), i, i+1)
	rest := fuzzUnionOf(others...)
	if len(others) == 1 {
		rest = others[0]
	}
	operator, whenTrue, whenFalse := " is ", tested, rest
	if g.flip() {
		operator, whenTrue, whenFalse = " !is ", rest, tested
	}
	condition := v.name + operator + tested.String()
	if g.flip() {
		// With a second condition the else branch learns nothing about v.
		condition += " && " + g.expr(fuzzBoolean, 2)
		whenFalse = v.typ
	}
	g.line("if " + condition + " {")
	g.block(depth, false, fuzzVar{v.name, whenTrue, v.final})
	if g.flip() {
		g.line("} else {")
		g.block(depth, false, fuzzVar{v.name, whenFalse, v.final})
	}
	g.line("}")
}

// match writes a match statement on v with literal patterns of its type.
func (g *fuzzTypedGen) match(v fuzzVar, depth int) {
	g.line("match " + v.name + " {")
	g.indent++
	seen := map[string]bool{}
	for range 1 + g.intn(3) {
		t := v.typ
		if t.kind == "union" {
			t = t.elems[g.intn(len(t.elems))]
		}
		pattern := g.literal(t)
		// A pattern may be written once, and literal gives () for a type that has no literals.
		if seen[pattern] || pattern == "()" && t != fuzzNil {
			continue
		}
		seen[pattern] = true
		if g.flip() {
			pattern += " if " + g.expr(fuzzBoolean, 1)
		}
		g.line(pattern + " => {")
		g.block(depth, false)
		g.line("}")
	}
	if g.flip() || len(seen) == 0 {
		g.line("_ => {")
		g.block(depth, false)
		g.line("}")
	}
	g.indent--
	g.line("}")
}

// recordType writes the definition of a record type and adds it to the types in use.
func (g *fuzzTypedGen) recordType() {
	record := &fuzzType{kind: "record", name: g.fresh("R")}
	recursive := g.flip()
	if recursive {
		g.records = append(g.records, record)
	}
	body := ""
	for i := range 1 + g.intn(4) {
		field := fuzzField{name: string(rune('a' + i)), typ: g.typ(2)}
		// A field that contains the record itself is optional, so that a value of the record can be written.
		switch option := g.intn(3); {
		case option == 0 || fuzzMentions(field.typ, record):
			field.optional = true
		case option == 1:
			field.hasDefault = true
		}
		body += field.typ.String() + " " + field.name
		if field.optional {
			body += "?"
		} else if field.hasDefault {
			body += " = " + g.expr(field.typ, 1)
		}
		body += "; "
		record.fields = append(record.fields, field)
	}
	if !recursive {
		g.records = append(g.records, record)
	}
	switch g.intn(3) {
	case 0:
		g.line("type " + record.name + " record { " + body + "};")
	case 1:
		g.line("type " + record.name + " record {| " + body + "|};")
	default:
		g.line("type " + record.name + " record {| " + body + g.basicType().String() + "...; |};")
	}
}

// function writes the definition of f.
func (g *fuzzTypedGen) function(f fuzzFunc) {
	g.line("")
	g.ret = f.ret
	g.push()
	var params []string
	for i, param := range f.params {
		name := g.fresh("p")
		text := param.String() + " " + name
		if i >= len(f.params)-f.defaulted {
			text += " = " + g.expr(param, 1)
		}
		params = append(params, text)
		g.declare(fuzzVar{name, param, true})
	}
	if f.rest != nil {
		name := g.fresh("p")
		params = append(params, f.rest.parenthesized()+"... "+name)
		g.declare(fuzzVar{name, fuzzArrayOf(f.rest), true})
	}
	g.line("function " + f.name + "(" + strings.Join(params, ", ") + ") returns " + f.ret.String() + " {")
	g.indent++
	ended := false
	for range 1 + g.intn(4) {
		if ended = g.stmt(3); ended {
			break
		}
	}
	if !ended {
		g.line("return " + g.expr(f.ret, 3) + ";")
	}
	g.indent--
	g.line("}")
	g.pop()
}

// module writes a module: record types, type aliases, constants, module variables and functions.
func (g *fuzzTypedGen) module() {
	g.push()
	for range g.intn(4) {
		g.recordType()
	}
	for range g.intn(3) {
		alias := &fuzzType{kind: "alias", name: g.fresh("A"), elems: []*fuzzType{g.typ(2)}}
		g.line("type " + alias.name + " " + alias.elems[0].String() + ";")
		g.aliases = append(g.aliases, alias)
	}
	for range g.intn(3) {
		t, name := g.orderedType(), g.fresh("K")
		g.constOnly = true
		value := g.expr(t, 2)
		g.constOnly = false
		if g.flip() {
			g.line(fmt.Sprintf("const %s %s = %s;", t, name, value))
		} else {
			g.line("const " + name + " = " + value + ";")
		}
		g.declare(fuzzVar{name, t, true})
	}
	// Functions are known before any body is written, so that they can call each other.
	for range 1 + g.intn(2) {
		f := fuzzFunc{name: g.fresh("f"), ret: g.typ(2)}
		for range g.intn(4) {
			f.params = append(f.params, g.typ(2))
		}
		// A function with no parameter cannot have one with a default, which leaves it two options.
		switch g.intn(min(3, 2+len(f.params))) {
		case 1:
			f.rest = g.typ(1)
		case 2:
			f.defaulted = 1
		}
		g.funcs = append(g.funcs, f)
	}
	for range g.intn(4) {
		t, name, final := g.typ(2), g.fresh("m"), g.flip()
		modifier := ""
		if final {
			modifier = "final "
		}
		// The compiler rejects an initializer that calls a function or uses the default of a record field.
		g.constOnly = true
		g.line(fmt.Sprintf("%s%s %s = %s;", modifier, t, name, g.expr(t, 2)))
		g.constOnly = false
		g.declare(fuzzVar{name, t, final})
	}
	for _, f := range g.funcs {
		g.function(f)
	}
}

// fuzzTypedModule returns the module of seed, generated to be well typed. With mistake, one expression of the
// module, picked by random, is written for a type picked by random instead: the compiler must report a wrong type
// without failing.
func fuzzTypedModule(seed uint64, mistake bool) string {
	generate := func(mistakeAt int) *fuzzTypedGen {
		g := &fuzzTypedGen{random: rand.New(rand.NewPCG(seed, 0)), mistakeAt: mistakeAt}
		g.module()
		return g
	}
	g := generate(0)
	if mistake {
		// The module is the same up to the expression that takes the mistake, so that expression is reached again.
		g = generate(1 + rand.New(rand.NewPCG(seed, 1)).IntN(g.exprs))
	}
	return g.out.String()
}

func TestFuzzTypedModule(t *testing.T) {
	t.Parallel()
	for seed := range uint64(200) {
		plain := fuzzTypedModule(seed, false)
		if plain != fuzzTypedModule(seed, false) {
			t.Fatalf("seed %d gave two modules", seed)
		}
		mistaken := fuzzTypedModule(seed, true)
		if mistaken != fuzzTypedModule(seed, true) {
			t.Fatalf("seed %d gave two modules with a mistake", seed)
		}
	}
}

func TestFuzzSubtype(t *testing.T) {
	t.Parallel()
	optionalInt := fuzzUnionOf(fuzzInt, fuzzNil)
	for _, test := range []struct {
		a, b *fuzzType
		want bool
	}{
		{fuzzInt, fuzzInt, true},
		{fuzzByte, fuzzInt, true},
		{fuzzInt, fuzzByte, false},
		{fuzzInt, optionalInt, true},
		{optionalInt, fuzzInt, false},
		{optionalInt, fuzzAnydata, true},
		{fuzzError, fuzzAny, false},
		{fuzzInt, &fuzzType{kind: "alias", name: "B", elems: []*fuzzType{fuzzInt}}, true},
		{&fuzzType{kind: "alias", name: "A", elems: []*fuzzType{fuzzError}}, fuzzAny, false},
		{fuzzArrayOf(fuzzByte), fuzzArrayOf(fuzzInt), true},
		{fuzzArrayOf(fuzzInt), fuzzArrayOf(fuzzString), false},
	} {
		if got := fuzzSubtype(test.a, test.b); got != test.want {
			t.Errorf("fuzzSubtype(%s, %s) = %v, want %v", test.a, test.b, got, test.want)
		}
	}
}
