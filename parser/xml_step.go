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
	"github.com/ballerina-nutcracker/ballerina/cst"
	"github.com/ballerina-nutcracker/ballerina/cst/build"
	"github.com/ballerina-nutcracker/ballerina/parser/common"
)

// After an expression, `/` and `<` start the children step of an XML value, or a division by a type cast:
//
//	x/<a>        x/<a|p:b>.length()        a/<T>b        a / <map<int>>b
//
// It is a step if there is a name pattern up to the `>` and no expression after that. Some tokens can start an
// expression and also follow a step: `[` for a member, `{` for the body of a statement, `+` and `-` for an operation,
// `<` for a comparison, and `from` and `let` for the next clause of a query. The specification writes `/<` as one
// token, so before `[`, `+` and `-` it is a step without whitespace in the `/<`, and a division with it. See
// canFollowStep for the others.

// isXMLChildrenStep tells if the next token, a `/`, is the start of a children step.
func (b *ballerinaParser) isXMLChildrenStep() bool {
	if b.peekN(2).Kind() != cst.LT_TOKEN {
		return false
	}
	src := b.builder.Source()
	pos := b.builder.TextRange(b.peekN(2)).StartOffset + 1
	for {
		start := skipMinutiae(src, pos)
		token, next := sourceTokenAt(src, start)
		switch {
		case token == sourceName, token == sourceColon, token == sourcePipeOrAnd && src[start] == pipe:
			pos = next
		case token == sourceOperator && src[start] == asterisk:
			return true // no type has it
		case token == sourceOperator && src[start] == gt:
			next = skipMinutiae(src, next)
			return !b.canStartOperand(src, next) || b.canFollowStep(src, next)
		default:
			return false
		}
	}
}

// canFollowStep tells if the token at pos, one that can start an expression, can also follow the step that the next
// two tokens start.
func (b *ballerinaParser) canFollowStep(src string, pos int) bool {
	isSplit := b.hasMinutiaeBetween(b.peek(), b.peekN(2))
	switch token, next := sourceTokenAt(src, pos); token {
	case sourceOpenBracket:
		return !isSplit
	case sourceOpenBrace:
		return !isSplit || b.isInStatementHead() && !isMappingInCondition(src, pos)
	case sourceOperator:
		if src[pos] == lt {
			return !hasTypeCastAt(src, pos)
		}
		return !isSplit
	case sourceOther:
		keyword := keywordKind(src[pos:next])
		isClause := keyword == cst.FROM_KEYWORD || keyword == cst.LET_KEYWORD
		return isClause && (!isSplit || b.isInQueryClause())
	default:
		return false
	}
}

// isInStatementHead tells if the parser is between the keyword of a statement and its body.
func (b *ballerinaParser) isInStatementHead() bool {
	switch b.errorHandler.GetParentContext() {
	case common.PARSER_RULE_CONTEXT_IF_BLOCK, common.PARSER_RULE_CONTEXT_WHILE_BLOCK,
		common.PARSER_RULE_CONTEXT_FOREACH_STMT, common.PARSER_RULE_CONTEXT_MATCH_STMT:
		return true
	default:
		return false
	}
}

func (b *ballerinaParser) isInQueryClause() bool {
	switch b.errorHandler.GetParentContext() {
	case common.PARSER_RULE_CONTEXT_QUERY_EXPRESSION, common.PARSER_RULE_CONTEXT_LET_CLAUSE_LET_VAR_DECL,
		common.PARSER_RULE_CONTEXT_ORDER_KEY_LIST, common.PARSER_RULE_CONTEXT_GROUP_BY_CLAUSE:
		return true
	default:
		return false
	}
}

// hasTypeCastAt tells if the `<` at pos has its `>`, with only tokens of a type before that.
func hasTypeCastAt(src string, pos int) bool {
	open := 0
	previous := cst.NONE
	for {
		start := skipMinutiae(src, pos)
		token, next := sourceTokenAt(src, start)
		switch token {
		case sourceOperator:
			switch src[start] {
			case lt:
				open++
			case gt:
				open--
				if open == 0 {
					return true
				}
			case plus, minus: // the sign of a literal
			default:
				return false
			}
		case sourceComma:
			if open == 1 {
				return false
			}
		case sourceOpenBrace:
			if previous != cst.RECORD_KEYWORD && previous != cst.OBJECT_KEYWORD {
				return false
			}
		case sourceEqual, sourceClose, sourceSemicolon, sourceEOF:
			return false
		default:
		}
		if closed, ok := afterOpeningBracket(src, start, token); ok {
			next = closed
		}
		previous = keywordKind(src[start:next])
		pos = next
	}
}

// canStartOperand tells if the token at pos can be the first one of the right operand of a division. A keyword cannot be
// if it starts a declaration or a statement, which happens where a `;` is missing.
func (b *ballerinaParser) canStartOperand(src string, pos int) bool {
	token, next := sourceTokenAt(src, pos)
	if token != sourceErrorKeyword && (token != sourceOther || !isIdentifierInitialChar(rune(src[pos]))) {
		return b.canStartExpression(src, pos)
	}
	keyword := keywordKind(src[pos:next])
	after, next := sourceTokenAt(src, skipMinutiae(src, next))
	switch {
	case after == sourceColon && isPredeclaredPrefix(keyword):
		return true
	case keyword == cst.ERROR_KEYWORD:
		if after == sourceName {
			after, _ = sourceTokenAt(src, skipMinutiae(src, next))
		}
		return after == sourceOpenParen || after == sourceColon
	case keyword == cst.TRANSACTION_KEYWORD:
		return false
	case keyword == cst.TABLE_KEYWORD:
		return after == sourceOpenBracket || after == sourceName // table key(k)
	case b.isSimpleTypeInExpression(keyword), isTypeWithParameters(keyword):
		return after == sourceOther // a template, or the `from` of a query
	default:
		return b.canStartExpression(src, pos)
	}
}

func isTypeWithParameters(keyword cst.SyntaxKind) bool {
	switch keyword {
	case cst.MAP_KEYWORD, cst.STREAM_KEYWORD, cst.FUTURE_KEYWORD, cst.TYPEDESC_KEYWORD, cst.XML_KEYWORD:
		return true
	default:
		return false
	}
}

func (b *ballerinaParser) hasMinutiaeBetween(token, next build.TransientNode) bool {
	return b.hasTrailingMinutiae(token) || b.hasLeadingMinutiae(next)
}

// parseSlashAndLTToken joins the `/` and the `<` of a children step into one token.
func (b *ballerinaParser) parseSlashAndLTToken() build.TransientNode {
	slash := b.consume()
	lt := b.consume()
	if !b.hasMinutiaeBetween(slash, lt) {
		return b.builder.Merge(cst.SLASH_LT_TOKEN, slash, lt)
	}
	token := b.builder.AddDiagnostic(b.builder.MissingToken(cst.SLASH_LT_TOKEN),
		&common.ERROR_INVALID_WHITESPACE_IN_SLASH_LT_TOKEN)
	token = b.builder.WithLeadingSkipped(token, slash, nil)
	return b.builder.WithLeadingSkipped(token, lt, nil)
}
