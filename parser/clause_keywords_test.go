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
	"strings"
	"testing"

	"github.com/ballerina-nutcracker/ballerina/cst"
)

// TestClauseKeywords has expressions with the words that are keywords only in some places. keywords are those that the
// parser takes for one, in order. A corpus test does not show which words are keywords, and later stages do not support
// many of these expressions.
func TestClauseKeywords(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		expression string
		keywords   string
	}{
		{"where + limit * select", ""},
		{"from var limit in order where limit.by > 1 order by limit select order", "where order by select"},
		{"from var where in where where where where(where) select where", "where where select"},
		{"from var limit in limit limit limit select limit", "limit select"},
		{"from var order in order order by order.order, by select order", "order by select"},
		{"from T order in xs let int select = 1, T where = by select [select, where]", "select"},
		{"from var a in xs join T outer in join on by equals outer select a", "join select"},
		{"from var a in xs outer join var join in outer on join equals join select a", "outer join select"},
		{"table key(k) from var a in xs select a on conflict conflict", "select conflict"},
		{"table key(k) from var a in xs select a on conflict ()", "select conflict"},
		{"from var a in xs/<b> join var b in ys on a equals b select a", "join select"},
		{"from var a in xs where a is T? join record {} b in ys on a equals b select a", "where join select"},
		{"from var a in xs where a is T? outer join var b in ys on a equals b select a", "where outer join select"},
		{"from var a in xs where a > limit select a", "where select"},
		{"from var a in xs where a > limit limit limit select a", "where limit select"},
		{"from var a in xs where a > order order by order select a", "where order by select"},
		{"from var a in xs where a > by where a select a", "where where select"},
		{"from var a in xs where a > limit let int b = 3 select a", "where select"},
		{"from var a in xs where a > limit group by a select a", "where by select"},
		{"from var a in xs where a is T? select let int b = 3 in b", "where select"},
		{"from var a in xs where a is T? limit limit select a", "where limit select"},
		{"from var a in xs where a is T? select(a)", "where select"},
		{"from var a in xs where <boolean>limit select {a}", "where select"},
		{"from order o in orders let limit b = o join T|limit c in ys on o equals c select function (order o) returns T => o", "join select"},
		{"from var a in check c->/ where (a) order by a select {a}", "where order by select"},
		{"from var a in check c->/order/limit select {a}", "select"},
		{"from var a in xs let var b = new select {a, b}", "select"},
		{"from var a in xs let var b = new limit(1) select {a, b}", "select"},
		{"from var a in xs where a is future where transactional order by a select {a}", "where where order by select"},
		{"table key(k) from var a in xs select a on conflict(e)", "select conflict"},
		{"table key(k) from var a in xs join var b in ys on conflict equals b select a", "join select"},
		{"from var a in xs where a > limit from var b in ys where a > outer join var c in zs on b equals c select a > select - 1", "where where join select"},
		{"from var a in xs where a is T? where let int k = 1 in k > 0 select-a", "where where select"},
		{"from var a in xs where a is map<T> limit let int k = 1 in k select const natural {a}", "where limit select"},
		{"from var a in xs where a is T? join limit b in ys on a equals b select a", "where join select"},
		{"from var a in x/<b> collect(a)", ""},
		{"from var a in xs group by order collect order * limit(where)", "by"},
		{"from var a in xs select error conflict(\"x\")", "select"},
		{"from var a in xs where a is error where a select error(\"x\")", "where where select"},
		{"from var a in xs let error e = error order(\"x\") select e", "select"},
		{"from var a in xs let var b = object order { } select b", "select"},
		{"from var a in xs let error? b = flush order select b", "select"},
		{"from var a in xs select x/**/<order>", "select"},
		{"from var a in xs select @limit function () returns int => 1", "select"},
		{"from var a in xs select function (T|order b, readonly & limit c, distinct where d) returns int => a", "select"},
		{"[(from var a in xs select a), limit, function (int a = (from var a in xs select a), T... order) returns T => a]", "select select"},
		{"from var a in check c->limit() select a?.limit", "select"},
		{"from var a in xs select a == limit", "select"},
		{"from var a in xs select a === limit", "select"},
		{"from var a in xs select a != limit", "select"},
		{"from var a in xs select a !== limit", "select"},
		{"from var a in xs select a < limit", "select"},
		{"from var a in xs select a <= limit", "select"},
		{"from var a in xs select a >= limit", "select"},
		{"from var a in xs select a << limit", "select"},
		{"from var a in xs select a ..< limit", "select"},
		{"from var a in xs select a ... limit", "select"},
		{"from var a in xs select a - limit", "select"},
		{"from var a in xs select a % limit", "select"},
		{"from var a in xs select a & limit", "select"},
		{"from var a in xs select a ^ limit", "select"},
		{"from var a in xs select a && limit", "select"},
		{"from var a in xs select a || limit", "select"},
		{"from var a in xs select a ?: limit", "select"},
		{"from var a in xs let var b = ~limit select b", "select"},
		{"from var a in xs let var b = !limit select b", "select"},
		{"from var a in xs let var b = check limit select b", "select"},
		{"from var a in xs let var b = checkpanic limit select b", "select"},
		{"from var a in xs let var b = trap limit select b", "select"},
		{"from var a in xs let var b = typeof limit select b", "select"},
		{"from var a in xs let var b = start limit() select b", "select"},
		{"from var a in xs let var b = wait limit select b", "select"},
		{"from var a in xs let var b = <- limit select b", "select"},
		{"from var a in xs where a is order select a", "where select"},
		{"from var a in xs where a !is order select a", "where select"},
		{"from var a in xs select a.@limit", "select"},
		{"from var a in xs select x.<order>", "select"},
		{"from var a in xs select function () returns order => a", "select"},
		{"from var a in xs where a < b && c > limit (a) select a", "where select"},
		{"from var a in xs where a < b || c > limit (a) select a", "where select"},
		{"from var a in xs where (a < b) == (c > limit (a)) select a", "where select"},
		{"from var a in xs where (a < b) != (c > limit (a)) select a", "where select"},
		{"from var a in xs where a < b where c > limit (a) select a", "where where select"},
		{"from var a in xs let boolean c = a > b, boolean d = a is map<T> where (a) select a", "where select"},
		{"from var a in xs where a is T? select-a", "where select"},
		{"from var a in xs where a is T? select const natural {a}", "where select"},
		{"from var a in xs let var b = object select { } select b", "select"},
		{"from var a in xs where a is map<record {| boolean x = b == c; |}> select (a)", "where select"},
		{"from var a in xs where a is T? select collect(a)", "where select"},
		{"from var a in xs where a is T? select collect[0]", "where select"},
		{"from var a in xs where a is T? select conflict(a)", "where select"},
		{"from var a in xs where a is T? select limit <= 5", "where select"},
		{"from var a in xs where a is T? select collect << 5", "where select"},
		{"from var a in xs where <int>limit <= a select <int>order << b", "where select"},
		{"from var a in xs where a == limit !is T select a", "where select"},
		{"from var a in xs where a == limit != b select a", "where select"},
		{"from var a in xs select function (order by) returns T => by", "select"},
		{"from var a in xs select function (order by, order where) returns T => by", "select"},
		{"from var a in x/<b> select collect(a)", "select"},
		{"table key(k) from var a in xs select a on conflict collect(a)", "select conflict"},
		{"from var a in x.<b> where (a) select a", "where select"},
		{"from var a in x/**/<b> where (a) select a", "where select"},
		{"from var {select, by: where} in xs select f(select, limit = where)", "select"},
		{"from var a in xs where a > limit - 1 select a", "where select"},
		{"from var a in xs where a > limit[0] select a", "where select"},
		{"from var a in xs where a > limit(0) select a", "where select"},
		{"from var a in xs where a is T? select -a", "where select"},
		{"from var a in xs where a is T? select (a)", "where select"},
		{"from var a in xs where a is T? select [a]", "where select"},
		{"from var a in xs where a is T? select {a}", "where select"},
		{"from var a in xs where a is T? select by (a)", "where select"},
		{"from var a in xs select function (order by = 1) returns T => by", "select"},
		{"from var a in xs where a is map<T> order by a select a", "where order by select"},
		{"from var a in xs select b ? limit : where", "select"},
		{"from var a in xs select <T>limit", "select"},
		{"from var a in x/<b> where true limit 1 select a", "where limit select"},
		{"from var a in x/* where a is int limit 1 select xml `a`", "where limit select"},
		{"from var a in xml `a` where a is xml limit 0x1 select \"a\"", "where limit select"},
		{"from var a in xs select function (T limit, T order) returns T => limit", "select"},
		{"from var a in (from var b in xs where b select b) where a select (limit)", "where select where select"},
		{"[from var a in xs select a, limit, order]", "select"},
		{"from var a in xs group by T where = a, by select where", "by select"},
		{"c ? x is T?[1] && limit[0] : where", ""},
		{"x is T ? [limit] : [where]", ""},
		{"x/<a>.select(where)", ""},
		{"a/<T>limit", ""},
		{strings.Repeat("(", 70) + "from var limit in xs where limit select limit" + strings.Repeat(")", 70), "where select"},
	} {
		unit := parseInput(t, parserInput{test.expression, "function f() {\nvar r = " + test.expression + ";\n}\n"})
		if hasSyntaxError(unit) {
			t.Errorf("%s: syntax error", test.expression)
		}
		if got := strings.Join(clauseKeywords(unit, unit.Root()), " "); got != test.keywords {
			t.Errorf("%s: the keywords are %q, not %q", test.expression, got, test.keywords)
		}
	}
}

func clauseKeywords(unit *cst.Unit, node cst.Node) []string {
	if !node.IsPresent() {
		return nil
	}
	switch node.Kind() {
	case cst.WHERE_KEYWORD, cst.LIMIT_KEYWORD, cst.SELECT_KEYWORD, cst.JOIN_KEYWORD, cst.OUTER_KEYWORD, cst.ORDER_KEYWORD,
		cst.BY_KEYWORD, cst.CONFLICT_KEYWORD:
		return []string{unit.Text(node)}
	default:
	}
	if node.IsToken() {
		return nil
	}
	children := unit.Slots
	if node.IsList() {
		children = unit.Elements
	}
	var keywords []string
	for child := range children(node) {
		keywords = append(keywords, clauseKeywords(unit, child)...)
	}
	return keywords
}
