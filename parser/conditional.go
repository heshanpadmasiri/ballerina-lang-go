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

import (
	"unicode/utf8"

	"github.com/ballerina-nutcracker/ballerina/cst"
	"github.com/ballerina-nutcracker/ballerina/cst/build"
	"github.com/ballerina-nutcracker/ballerina/parser/common"
)

// `?` and `:` have two meanings in an expression. After a type, `?` makes it optional or starts a conditional
// expression, and after a name, `:` is a part of a qualified name or of a conditional expression:
//
//	x is T? && b        x is T ? a : b        c ? x is T?[2] : b        x is T ? [a] : [b]
//	c ? m:f() : b       c ? a : b             c ? x is T : b
//
// A qualified name has no whitespace around its `:`. So with whitespace it is that of a conditional expression, if one
// is open in the same brackets. Without, as in `c ? a:b`, it is read as a qualified name first, and
// parseConditionalExpression takes that apart if it does not find another `:`.
//
// `?` starts a conditional expression if an expression follows it. A few tokens can start an expression and also follow
// an optional type: `[` for an array of it, `{` for the body of a statement, and `let`, `from`, `group` and `collect`
// for the next clause of a query. Before `{`, the token after the `}` tells. For the others, the conditional expression
// needs a `:` for itself, one more than those that enclose it.
//
// The return type of a function type is not covered: the `?` in `x is function () returns T?` always belongs to it.

// isConditionalColon tells if the next token is the `:` of a conditional expression and not of a qualified name that
// starts with prefix, the token before it.
func (b *ballerinaParser) isConditionalColon(prefix build.TransientNode) bool {
	colon := b.peek()
	if colon.Kind() != cst.COLON_TOKEN || len(b.openConditionals) == 0 {
		return false
	}
	if b.hasTrailingMinutiae(prefix) || b.hasTrailingMinutiae(colon) {
		open := b.openConditionals[len(b.openConditionals)-1]
		return isInSameBrackets(b.builder.Source(), open, b.builder.TextRange(colon).StartOffset)
	}
	switch b.peekN(2).Kind() {
	case cst.IDENTIFIER_TOKEN:
		// `c ? a:x => x`: a qualified name cannot be the parameter of an anonymous function. Deeper in the operand
		// it can be a return type or a match pattern before a `=>`.
		if b.errorHandler.GetParentContext() != common.PARSER_RULE_CONTEXT_CONDITIONAL_EXPRESSION {
			return false
		}
		next := b.peekN(3)
		return next.Kind() == cst.RIGHT_DOUBLE_ARROW_TOKEN && !b.isMatchGuardEnd(next)
	case cst.COLON_TOKEN:
		return false
	case cst.MAP_KEYWORD:
		return b.peekN(3).Kind() == cst.LT_TOKEN
	default:
		return true
	}
}

// isConditionalQuestionMark tells if the next token, a `?` after a type, starts a conditional expression.
func (b *ballerinaParser) isConditionalQuestionMark() bool {
	around := b.errorHandler.GetGrandParentContext()
	switch kind := b.peekN(2).Kind(); kind {
	case cst.OPEN_BRACKET_TOKEN:
		return b.hasColonForQuestionMark()
	case cst.OPEN_BRACE_TOKEN:
		switch around {
		case common.PARSER_RULE_CONTEXT_IF_BLOCK, common.PARSER_RULE_CONTEXT_WHILE_BLOCK, common.PARSER_RULE_CONTEXT_MATCH_STMT:
			return isMappingInCondition(b.builder.Source(), b.builder.TextRange(b.peekN(2)).StartOffset)
		default:
			return true
		}
	default:
		startsClause := kind == cst.LET_KEYWORD || kind == cst.FROM_KEYWORD || isGroupOrCollectKeyword(b.builder, b.peekN(2))
		switch around {
		case common.PARSER_RULE_CONTEXT_QUERY_EXPRESSION, common.PARSER_RULE_CONTEXT_LET_CLAUSE_LET_VAR_DECL:
			if startsClause {
				return b.hasColonForQuestionMark()
			}
		default:
		}
		return isValidExprStart(kind)
	}
}

// isMappingInCondition tells if the braces at pos, in the condition of a statement, are a mapping and not the body of
// the statement. A statement does not start with an operator.
func isMappingInCondition(src string, pos int) bool {
	next, ok := afterBracket(src, pos)
	if !ok {
		return false
	}
	switch token, _ := sourceTokenAt(src, next); token {
	case sourceColon, sourceAccess, sourceOperator, sourcePipeOrAnd, sourceQuestion:
		return true
	default:
		return false
	}
}

// hasColonForQuestionMark tells if there is a `:` for the next token, a `?`, after those for the conditional
// expressions around it.
func (b *ballerinaParser) hasColonForQuestionMark() bool {
	src := b.builder.Source()
	pos := b.builder.TextRange(b.peek()).StartOffset
	needed := 1
	inner := pos
	for i := len(b.openConditionals) - 1; i >= 0 && isInSameBrackets(src, b.openConditionals[i], inner); i-- {
		needed++
		inner = b.openConditionals[i]
	}
	return b.hasConditionalColons(src, pos+1, needed)
}

// isInSameBrackets tells if no bracket opens between pos and end and closes after end. A bracket that is not closed does
// not count.
func isInSameBrackets(src string, pos, end int) bool {
	for pos = skipMinutiae(src, pos); pos < end; pos = skipMinutiae(src, pos) {
		token, next := sourceTokenAt(src, pos)
		if closed, ok := afterOpeningBracket(src, pos, token); ok {
			next = closed
		}
		pos = next
	}
	return pos == end
}

// hasConditionalColons tells if the rest of the expression at pos has the given number of `:` for the conditional
// expressions that are open there.
func (b *ballerinaParser) hasConditionalColons(src string, pos, count int) bool {
	inner := 0        // conditional expressions that started after pos
	inList := false   // after `let` or `by`, where a comma does not end the expression
	declares := false // the items of that list declare variables, as in `let` and `group by`
	inType := false   // in the type of a variable of a clause
	isMember := false // after an access operator, where a keyword can be the name of a method
	for {
		start := skipMinutiae(src, pos)
		token, next := sourceTokenAt(src, pos)
		if closed, ok := afterOpeningBracket(src, start, token); ok {
			pos = closed
			continue
		}
		switch token {
		case sourceOpenBrace, sourceOpenBracket, sourceOpenParen, sourceClose, sourceSemicolon, sourceEOF:
			return false
		case sourceComma:
			if !inList {
				return false
			}
			inType = declares
		case sourceEqual:
			inType = false
		case sourceName:
			if isMember {
				break
			}
			switch clauseWordAt(src, start, next) {
			case cst.JOIN_KEYWORD:
				inList, declares, inType = false, true, true
			case cst.GROUP_KEYWORD:
				declares = true
			case cst.ORDER_KEYWORD:
				declares = false
			case cst.BY_KEYWORD:
				inList, inType = true, declares
			case cst.WHERE_KEYWORD, cst.LIMIT_KEYWORD, cst.SELECT_KEYWORD, cst.COLLECT_KEYWORD:
				inList, inType = false, false
			default:
				next = afterQualifier(src, next)
			}
		case sourceOther:
			if isMember {
				break
			}
			keyword := keywordKind(src[start:next])
			switch keyword {
			case cst.LET_KEYWORD, cst.FROM_KEYWORD:
				inList, declares, inType = keyword == cst.LET_KEYWORD, true, true
			case cst.IN_KEYWORD:
				inList, inType = false, false
			default:
				if isPredeclaredPrefix(keyword) {
					next = afterQualifier(src, next)
				}
			}
		case sourceErrorKeyword:
			next = afterQualifier(src, next)
		case sourceQuestion:
			if !inType && canStartExpression(src, next) {
				inner++
			}
		case sourceColon:
			if inner > 0 {
				inner--
			} else if count--; count == 0 {
				return true
			}
		default:
		}
		isMember = token == sourceAccess
		pos = next
	}
}

// canStartExpression tells if the token at or after pos can be the first one of an expression.
func canStartExpression(src string, pos int) bool {
	start := skipMinutiae(src, pos)
	switch token, next := sourceTokenAt(src, start); token {
	case sourceName:
		return clauseWordAt(src, start, next) == cst.IDENTIFIER_TOKEN
	case sourceErrorKeyword, sourceOpenBrace, sourceOpenBracket, sourceOpenParen:
		return true
	case sourceOperator:
		return src[start] == lt || src[start] == plus || src[start] == minus
	case sourceOther:
		if isIdentifierInitialChar(rune(src[start])) {
			return isValidExprStart(keywordKind(src[start:next]))
		}
		return true
	default:
		return false
	}
}

// afterOpeningBracket returns the offset after the bracket that closes the token at pos. ok is false if the token is no
// opening bracket, or is not closed.
func afterOpeningBracket(src string, pos int, token sourceToken) (next int, ok bool) {
	switch token {
	case sourceOpenBrace, sourceOpenBracket, sourceOpenParen:
		return afterBracket(src, pos)
	case sourceOther:
		if src[pos] == openBrace { // `{|`
			return afterBracket(src, pos)
		}
	default:
	}
	return pos, false
}

// afterQualifier returns the offset after the `:` of a qualified name if there is one at pos, the end of a name.
func afterQualifier(src string, pos int) int {
	if byteAt(src, pos) != colon {
		return pos
	}
	name, _ := utf8.DecodeRuneInString(src[pos+1:])
	if isIdentifierInitialChar(name) || name == singleQuote || name == backslash || name == asterisk {
		return pos + 1
	}
	return pos
}
