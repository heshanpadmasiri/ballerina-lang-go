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

package parser

import "github.com/ballerina-nutcracker/ballerina/cst"

// The words that start a clause of a query, and `by`, `outer` and `conflict` in such clauses, are not reserved: they
// can also be names. The lexer decides that, so that the parser sees a name as an IDENTIFIER_TOKEN. `group` and
// `collect` are not here: they always come as names, and the parser recognizes them.
//
//	from var limit in order where limit.by > 1 order by limit select order
//
// Such a word is a keyword only after the `from` of a query in the same statement, and there it depends on its place:
//
//   - After a token that needs an operand or a name next, as `in order` and `a > limit`, it is a name. Only if it
//     cannot be one, as in `where a == select {b}`, it is a keyword and the operand is missing.
//   - After a token that can come before an operand or end one, as in `<T>limit` and `a is T? limit 1`, the text after
//     it decides.
//   - After anything else, as `where` above, it is a keyword. It is a name if `=` or `in` follows, because then a type
//     came before it: `from T limit in xs`.
//
// The text after the word can fit both. Then `select (a)`, `select(a)` and `select -a` have a keyword, and so has
// `where`. The other words need the space: `limit (a)` has a keyword, `limit(a)` and `limit - a` have a name.

// The lexer has no keyword for these two: they are names outside of a query.
const (
	groupWord   = "group"
	collectWord = "collect"
)

// queryTracker follows the tokens that the lexer returns as far as isClauseKeyword needs it.
type queryTracker struct {
	previous cst.SyntaxKind
	// isRootPath tells if previous is the first slash of a resource path, as in `c->/`. The path can end there.
	isRootPath bool
	// angles is how many `<` may be open.
	angles int
	// angleDepth is how many brackets were open at the first of them.
	angleDepth int
	// endsAngle tells if previous is a `>` that may close one of them. Else it is the operator.
	endsAngle bool
	// queries has one bit for each open bracket, the last one in bit 0: there was a `from` in it or, if
	// it is no brace, before it in the bracket around it.
	queries uint64
	// own has a bit for each open bracket too: the `from` is not in a bracket around it.
	own uint64
	// braces has a bit for each open bracket too: it is a brace.
	braces uint64
	// depth is how many brackets are open.
	depth int
}

const maxTrackedDepth = 63

func (q *queryTracker) add(kind cst.SyntaxKind) {
	q.endsAngle = false
	switch kind {
	case cst.OPEN_PAREN_TOKEN, cst.OPEN_BRACKET_TOKEN:
		q.open(q.queries&1, 0) // the `)` can be missing
	case cst.OPEN_BRACE_TOKEN, cst.OPEN_BRACE_PIPE_TOKEN, cst.INTERPOLATION_START_TOKEN:
		q.open(0, 1)
	case cst.CLOSE_PAREN_TOKEN, cst.CLOSE_BRACKET_TOKEN:
		q.close(0)
	case cst.CLOSE_BRACE_TOKEN, cst.CLOSE_BRACE_PIPE_TOKEN:
		q.close(1)
	case cst.SEMICOLON_TOKEN:
		q.endQuery()
	case cst.FROM_KEYWORD:
		q.queries |= 1
		q.own |= 1
	case cst.IN_KEYWORD:
		q.queries |= q.queries >> 1 & 1 // the `}` of a binding pattern can be missing
	case cst.LT_TOKEN, cst.DOT_LT_TOKEN, cst.DOUBLE_SLASH_DOUBLE_ASTERISK_LT_TOKEN:
		if q.angles++; q.angles == 1 {
			q.angleDepth = q.depth
		}
	case cst.GT_TOKEN:
		q.endsAngle = q.angles > 0
		q.angles = max(q.angles-1, 0)
	case cst.LOGICAL_AND_TOKEN, cst.LOGICAL_OR_TOKEN, cst.ELVIS_TOKEN, cst.DOUBLE_EQUAL_TOKEN, cst.NOT_EQUAL_TOKEN,
		cst.WHERE_KEYWORD, cst.LIMIT_KEYWORD, cst.SELECT_KEYWORD, cst.BY_KEYWORD, cst.CONFLICT_KEYWORD:
		if q.depth <= q.angleDepth {
			q.angles = 0 // these are not in a type, except in brackets in it
		}
	default:
	}
	q.isRootPath = kind == cst.SLASH_TOKEN && q.previous == cst.RIGHT_ARROW_TOKEN
	q.previous = kind
}

func (q *queryTracker) open(query, brace uint64) {
	if q.depth < maxTrackedDepth {
		q.queries = q.queries<<1 | query
		q.own <<= 1
		q.braces = q.braces<<1 | brace
	}
	q.depth++
}

// close closes the last bracket. If that is of another kind, one of the two is too many or missing, and a query in it
// goes on.
func (q *queryTracker) close(brace uint64) {
	if q.depth == 0 {
		return
	}
	q.depth--
	if q.depth < maxTrackedDepth {
		rest := q.queries & (q.braces ^ brace) & 1
		q.queries = q.queries>>1 | rest
		q.own >>= 1
		q.braces >>= 1
	}
}

// endQuery ends the query that is not in a bracket opened after its `from`.
func (q *queryTracker) endQuery() {
	q.queries &^= 1
	q.own &^= 1
}

// isClauseKeyword tells if the word of the given kind in the range [start, end) of src is a keyword and not a name.
func (q *queryTracker) isClauseKeyword(kind cst.SyntaxKind, src string, start, end int) bool {
	if q.queries&1 == 0 && q.depth <= maxTrackedDepth {
		return false
	}
	switch q.previous {
	case cst.ORDER_KEYWORD:
		return kind == cst.BY_KEYWORD
	case cst.OUTER_KEYWORD:
		return kind == cst.JOIN_KEYWORD
	case cst.ON_KEYWORD:
		return kind == cst.CONFLICT_KEYWORD && isBeforeOperand(kind, src, end, maxClauseLookahead)
	case cst.GT_TOKEN, cst.QUESTION_MARK_TOKEN, cst.NEW_KEYWORD, cst.ERROR_KEYWORD, cst.FLUSH_KEYWORD:
		if q.previous == cst.GT_TOKEN && !q.endsAngle {
			return isOperandMissing(kind, cst.GT_TOKEN, src, end)
		}
		return kind != cst.BY_KEYWORD && kind != cst.CONFLICT_KEYWORD && startsClause(kind, src, end, maxClauseLookahead)
	case cst.FROM_KEYWORD, cst.LET_KEYWORD, cst.VAR_KEYWORD, cst.JOIN_KEYWORD, cst.SELECT_KEYWORD,
		cst.COLLECT_KEYWORD, cst.AT_TOKEN:
		return false
	case cst.COMMA_TOKEN, cst.OPEN_PAREN_TOKEN, cst.OPEN_BRACKET_TOKEN:
		return areClauseWords(kind, src, end)
	case cst.DOT_TOKEN, cst.OPTIONAL_CHAINING_TOKEN, cst.RIGHT_ARROW_TOKEN, cst.COLON_TOKEN:
		return hasSpaceBefore(src, start) && isOperandMissing(kind, q.previous, src, end)
	case cst.SLASH_TOKEN:
		if q.isRootPath {
			return hasSpaceBefore(src, start)
		}
	default:
	}
	if needsOperand(q.previous) {
		return isOperandMissing(kind, q.previous, src, end)
	}
	switch token, _, text := wordAfter(src, end); token {
	case sourceEqual:
		return false
	case sourceComma, sourceClose:
		return q.own&1 != 0 // else it can be a parameter or in a binding pattern
	default:
		return keywordKind(text) != cst.IN_KEYWORD
	}
}

// needsOperand tells if an operand or a name has to come after a token of the given kind.
func needsOperand(kind cst.SyntaxKind) bool {
	switch kind {
	case cst.WHERE_KEYWORD, cst.LIMIT_KEYWORD, cst.BY_KEYWORD, cst.CONFLICT_KEYWORD, cst.IN_KEYWORD, cst.EQUALS_KEYWORD,
		cst.RETURNS_KEYWORD, cst.CHECK_KEYWORD, cst.CHECKPANIC_KEYWORD, cst.TRAP_KEYWORD, cst.TYPEOF_KEYWORD,
		cst.START_KEYWORD, cst.WAIT_KEYWORD, cst.DISTINCT_KEYWORD, cst.IS_KEYWORD, cst.NOT_IS_KEYWORD,
		cst.OPEN_BRACE_TOKEN, cst.OPEN_BRACE_PIPE_TOKEN, cst.INTERPOLATION_START_TOKEN, cst.ELLIPSIS_TOKEN,
		cst.EQUAL_TOKEN, cst.DOUBLE_EQUAL_TOKEN, cst.TRIPPLE_EQUAL_TOKEN, cst.NOT_EQUAL_TOKEN, cst.NOT_DOUBLE_EQUAL_TOKEN,
		cst.LT_TOKEN, cst.LT_EQUAL_TOKEN, cst.GT_EQUAL_TOKEN, cst.DOUBLE_LT_TOKEN, cst.DOUBLE_DOT_LT_TOKEN,
		cst.PLUS_TOKEN, cst.MINUS_TOKEN, cst.ASTERISK_TOKEN, cst.SLASH_TOKEN, cst.PERCENT_TOKEN, cst.NEGATION_TOKEN,
		cst.EXCLAMATION_MARK_TOKEN, cst.PIPE_TOKEN, cst.BITWISE_AND_TOKEN, cst.BITWISE_XOR_TOKEN,
		cst.LOGICAL_AND_TOKEN, cst.LOGICAL_OR_TOKEN, cst.ELVIS_TOKEN, cst.RIGHT_DOUBLE_ARROW_TOKEN,
		cst.LEFT_ARROW_TOKEN, cst.SYNC_SEND_TOKEN, cst.ANNOT_CHAINING_TOKEN, cst.DOT_LT_TOKEN,
		cst.DOUBLE_SLASH_DOUBLE_ASTERISK_LT_TOKEN, cst.OBJECT_KEYWORD:
		return true
	default:
		return false
	}
}

// isOperandMissing tells if the word of the given kind that ends at pos is a keyword although an operand has to come
// after previous: what follows cannot be the rest of an expression that starts with a name. At the start of a statement
// previous is NONE.
func isOperandMissing(kind, previous cst.SyntaxKind, src string, pos int) bool {
	token, next, text := wordAfter(src, pos)
	switch token {
	case sourceOpenBrace:
		return kind == cst.SELECT_KEYWORD && previous != cst.OBJECT_KEYWORD
	case sourceName:
		if word := clauseWord(text); word != cst.IDENTIFIER_TOKEN {
			return kind == cst.ORDER_KEYWORD && word == cst.BY_KEYWORD
		}
		// A name after a name is that of a variable or a parameter: `from T|limit a in xs`.
		switch token, _, text = wordAfter(src, next); token {
		case sourceEqual:
			return false
		case sourceSemicolon:
			return previous != cst.NONE
		case sourceComma, sourceClose:
			return previous != cst.PIPE_TOKEN && previous != cst.BITWISE_AND_TOKEN && previous != cst.DISTINCT_KEYWORD
		default:
			return keywordKind(text) != cst.IN_KEYWORD
		}
	case sourceOther:
		keyword := keywordKind(text)
		switch keyword {
		case cst.FROM_KEYWORD, cst.LET_KEYWORD:
			return false // the next clause
		case cst.IDENTIFIER_TOKEN:
			switch char := text[0]; char {
			case doubleQuote, exclamationMark, negation:
				return true
			default:
				return '0' <= char && char <= '9'
			}
		default:
			return isValidExprStart(keyword) || kind == cst.JOIN_KEYWORD && startsTypedBinding(keyword)
		}
	default:
		return false
	}
}

// areClauseWords tells if the word of the given kind that ends at pos and the next one are the start of a clause and
// not a type and its variable. Use it where such a pair is possible: in a list, after its missing member.
func areClauseWords(kind cst.SyntaxKind, src string, pos int) bool {
	_, next, text := wordAfter(src, pos)
	switch keyword := keywordKind(text); {
	case kind == cst.JOIN_KEYWORD:
		return keyword == cst.VAR_KEYWORD
	case kind == cst.ORDER_KEYWORD && keyword == cst.BY_KEYWORD:
		switch token, _, text := wordAfter(src, next); token {
		case sourceEqual, sourceComma, sourceClose:
			return false
		default:
			return keywordKind(text) != cst.IN_KEYWORD
		}
	default:
		return false
	}
}

func startsTypedBinding(keyword cst.SyntaxKind) bool {
	switch keyword {
	case cst.VAR_KEYWORD, cst.RECORD_KEYWORD, cst.READONLY_KEYWORD, cst.DISTINCT_KEYWORD:
		return true
	default:
		return isSimpleType(keyword)
	}
}

// maxClauseLookahead is how many words in a row that can all be names or keywords are read to find out which they are.
const maxClauseLookahead = 8

// startsClause tells if what follows the word of the given kind that ends at pos is what follows the keyword. words is
// how many more words may be read.
func startsClause(kind cst.SyntaxKind, src string, pos, words int) bool {
	token, next, text := wordAfter(src, pos)
	switch kind {
	case cst.ORDER_KEYWORD, cst.GROUP_KEYWORD:
		return token == sourceName && keywordKind(text) == cst.BY_KEYWORD
	case cst.OUTER_KEYWORD:
		return token == sourceName && keywordKind(text) == cst.JOIN_KEYWORD
	case cst.JOIN_KEYWORD:
		if startsTypedBinding(keywordKind(text)) {
			return true
		}
		if name, _, in := wordAfter(src, next); token == sourceName && name == sourceName {
			_, _, in = wordAfter(src, skipMinutiae(src, next)+len(in))
			if keywordKind(in) == cst.IN_KEYWORD {
				return true // `join limit a in xs`
			}
		}
	default:
	}
	return isBeforeOperand(kind, src, pos, words)
}

// isBeforeOperand tells if what follows the word of the given kind that ends at pos is an operand, and not the rest of
// an expression that starts with the word. For words see startsClause.
func isBeforeOperand(kind cst.SyntaxKind, src string, pos, words int) bool {
	token, next, text := wordAfter(src, pos)
	start := next - len(text)
	switch token {
	case sourceName:
		word := clauseWord(text)
		switch word {
		case cst.BY_KEYWORD, cst.CONFLICT_KEYWORD:
			return true // they do not start a clause
		case cst.COLLECT_KEYWORD:
			if char := byteAt(src, next); char == openParanthesis || char == openBracket {
				return true
			}
		default:
		}
		return word == cst.IDENTIFIER_TOKEN || words == 0 || !startsClause(word, src, next, words-1)
	case sourceErrorKeyword, sourceOpenBrace:
		return true
	case sourceOpenBracket, sourceOpenParen:
		switch kind {
		case cst.SELECT_KEYWORD, cst.COLLECT_KEYWORD, cst.WHERE_KEYWORD, cst.CONFLICT_KEYWORD:
			return true
		default:
			return start > pos
		}
	case sourceOperator:
		if src[start] == lt && (byteAt(src, start+1) == equal || byteAt(src, start+1) == lt) {
			return false // `<=` and `<<`
		}
		if src[start] == lt && (kind == cst.SELECT_KEYWORD || kind == cst.WHERE_KEYWORD) {
			return true
		}
		isSign := src[start] == lt || src[start] == plus || src[start] == minus
		return isSign && (start > pos || kind == cst.SELECT_KEYWORD) && skipMinutiae(src, next) == next
	case sourceOther:
		keyword := keywordKind(text)
		return keyword == cst.IDENTIFIER_TOKEN || keyword == cst.CONST_KEYWORD || isValidExprStart(keyword) || isSimpleType(keyword)
	default:
		return false
	}
}

// wordAfter returns the token after pos, where it ends, and its text.
func wordAfter(src string, pos int) (token sourceToken, next int, text string) {
	start := skipMinutiae(src, pos)
	token, next = sourceTokenAt(src, start)
	return token, next, src[start:next]
}

func hasSpaceBefore(src string, pos int) bool {
	return pos > 0 && skipMinutiae(src, pos-1) >= pos
}

// canBeName tells if the keyword of the given kind is not reserved.
func canBeName(keyword cst.SyntaxKind) bool {
	switch keyword {
	case cst.WHERE_KEYWORD, cst.LIMIT_KEYWORD, cst.SELECT_KEYWORD, cst.JOIN_KEYWORD, cst.OUTER_KEYWORD,
		cst.ORDER_KEYWORD, cst.BY_KEYWORD, cst.CONFLICT_KEYWORD:
		return true
	default:
		return false
	}
}

// clauseWord returns the kind of the keyword with the given text if it is one of those that can also be names, and
// IDENTIFIER_TOKEN if not.
func clauseWord(text string) cst.SyntaxKind {
	switch text {
	case groupWord:
		return cst.GROUP_KEYWORD
	case collectWord:
		return cst.COLLECT_KEYWORD
	}
	if kind := keywordKind(text); canBeName(kind) {
		return kind
	}
	return cst.IDENTIFIER_TOKEN
}

// clauseWordAt is clauseWord for the word in the range [pos, end) of src, except that it returns IDENTIFIER_TOKEN if
// what follows the word shows that it is a name. Use it where the lexer is not there yet.
func clauseWordAt(src string, pos, end int) cst.SyntaxKind {
	kind := clauseWord(src[pos:end])
	if kind != cst.IDENTIFIER_TOKEN && startsClause(kind, src, end, maxClauseLookahead) {
		return kind
	}
	return cst.IDENTIFIER_TOKEN
}
