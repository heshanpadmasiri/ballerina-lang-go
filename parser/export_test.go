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

package parser

import (
	"math"

	"github.com/ballerina-nutcracker/ballerina/context"
	"github.com/ballerina-nutcracker/ballerina/cst"
	"github.com/ballerina-nutcracker/ballerina/tools/text"
)

// SyntaxTreeWithoutMemo is GetSyntaxTree, but recovery searches every path again instead of reusing the
// results of sub-searches. It calls onMismatch for each result that differs from the one it would have reused.
func SyntaxTreeWithoutMemo(cx *context.CompilerContext, fileName, content string, onMismatch func()) *cst.Unit {
	cx.DiagnosticEnv().RegisterFile(fileName, text.TextDocumentFromText(content))
	parser := newSourceParser(cx, fileName, content)
	parser.createXMLParser()
	for _, search := range []*abstractParserErrorHandlerMethods{
		&parser.errorHandler.(*ballerinaParserErrorHandler).abstractParserErrorHandlerMethods,
		&parser.xmlParser.errorHandler.(*xmlParserErrorHandler).abstractParserErrorHandlerMethods,
	} {
		search.checkMemo = func(remembered, result *recoveryResult) {
			if !sameResult(remembered, result) {
				onMismatch()
			}
		}
		search.maxSteps = math.MaxInt
	}
	return parser.builder.Finish(parser.Parse())
}

// SyntaxTreeOfFullSearch is GetSyntaxTree, but recovery follows each path to its end, also if it cannot be the best.
func SyntaxTreeOfFullSearch(cx *context.CompilerContext, fileName, content string) *cst.Unit {
	cx.DiagnosticEnv().RegisterFile(fileName, text.TextDocumentFromText(content))
	parser := newSourceParser(cx, fileName, content)
	parser.createXMLParser()
	parser.errorHandler.(*ballerinaParserErrorHandler).followAll = true
	parser.xmlParser.errorHandler.(*xmlParserErrorHandler).followAll = true
	return parser.builder.Finish(parser.Parse())
}

func sameResult(a, b *recoveryResult) bool {
	if a.matches != b.matches || a.removeFixes != b.removeFixes || a.fixCount != b.fixCount || !sameSolution(a.solution, b.solution) {
		return false
	}
	for x, y := a.fixes, b.fixes; x != nil; x, y = x.next, y.next {
		if !sameSolution(x, y) {
			return false
		}
	}
	return true
}

func sameSolution(a, b *solution) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Ctx == b.Ctx && a.Action == b.Action && a.TokenText == b.TokenText && a.TokenKind == b.TokenKind && a.Depth == b.Depth
}

// MatchBracket returns the offset of the bracket that closes the one at open, as the parser finds it in the source.
func MatchBracket(source string, open int) (close int, ok bool) {
	group, ok := matchBracket(source, open)
	return group.close, ok
}

// SourceTokenIs tells if the parser, reading the source at pos, finds the token with the given kind and text, or one
// that it does not tell from it.
func SourceTokenIs(source string, pos int, kind cst.SyntaxKind, text string) bool {
	want, ok := sourceTokenKinds[kind]
	if !ok || kind == cst.IDENTIFIER_TOKEN && keywordKind(text) != clauseWord(text) {
		want = sourceOther // The tree has `xml` as an identifier if it is a prefix.
	}
	got, _ := sourceTokenAt(source, pos)
	return got == want
}

var sourceTokenKinds = map[cst.SyntaxKind]sourceToken{
	cst.EOF_TOKEN:        sourceEOF,
	cst.IDENTIFIER_TOKEN: sourceName,
	// The parser makes these from identifiers and other tokens.
	cst.UNDERSCORE_KEYWORD: sourceName,
	cst.GROUP_KEYWORD:      sourceName,
	cst.COLLECT_KEYWORD:    sourceName,
	cst.WHERE_KEYWORD:      sourceName,
	cst.LIMIT_KEYWORD:      sourceName,
	cst.SELECT_KEYWORD:     sourceName,
	cst.JOIN_KEYWORD:       sourceName,
	cst.OUTER_KEYWORD:      sourceName,
	cst.ORDER_KEYWORD:      sourceName,
	cst.BY_KEYWORD:         sourceName,
	cst.CONFLICT_KEYWORD:   sourceName,
	cst.SLASH_LT_TOKEN:     sourceOperator,

	cst.ERROR_KEYWORD:           sourceErrorKeyword,
	cst.OPEN_BRACE_TOKEN:        sourceOpenBrace,
	cst.OPEN_BRACKET_TOKEN:      sourceOpenBracket,
	cst.OPEN_PAREN_TOKEN:        sourceOpenParen,
	cst.CLOSE_BRACE_TOKEN:       sourceClose,
	cst.CLOSE_BRACE_PIPE_TOKEN:  sourceClose,
	cst.CLOSE_BRACKET_TOKEN:     sourceClose,
	cst.CLOSE_PAREN_TOKEN:       sourceClose,
	cst.COMMA_TOKEN:             sourceComma,
	cst.COLON_TOKEN:             sourceColon,
	cst.SEMICOLON_TOKEN:         sourceSemicolon,
	cst.EQUAL_TOKEN:             sourceEqual,
	cst.ELLIPSIS_TOKEN:          sourceEllipsis,
	cst.QUESTION_MARK_TOKEN:     sourceQuestion,
	cst.PIPE_TOKEN:              sourcePipeOrAnd,
	cst.BITWISE_AND_TOKEN:       sourcePipeOrAnd,
	cst.DOT_TOKEN:               sourceAccess,
	cst.OPTIONAL_CHAINING_TOKEN: sourceAccess,
	cst.ANNOT_CHAINING_TOKEN:    sourceAccess,
	cst.RIGHT_ARROW_TOKEN:       sourceAccess,
	cst.SYNC_SEND_TOKEN:         sourceAccess,

	cst.IS_KEYWORD:                            sourceOperator,
	cst.NOT_IS_KEYWORD:                        sourceOperator,
	cst.RIGHT_DOUBLE_ARROW_TOKEN:              sourceOperator,
	cst.DOT_LT_TOKEN:                          sourceOperator,
	cst.DOUBLE_DOT_LT_TOKEN:                   sourceOperator,
	cst.DOUBLE_SLASH_DOUBLE_ASTERISK_LT_TOKEN: sourceOperator,
	cst.SLASH_ASTERISK_TOKEN:                  sourceOperator,
	cst.PLUS_TOKEN:                            sourceOperator,
	cst.MINUS_TOKEN:                           sourceOperator,
	cst.SLASH_TOKEN:                           sourceOperator,
	cst.ASTERISK_TOKEN:                        sourceOperator,
	cst.PERCENT_TOKEN:                         sourceOperator,
	cst.GT_TOKEN:                              sourceOperator,
	cst.LT_TOKEN:                              sourceOperator,
	cst.GT_EQUAL_TOKEN:                        sourceOperator,
	cst.LT_EQUAL_TOKEN:                        sourceOperator,
	cst.DOUBLE_LT_TOKEN:                       sourceOperator,
	cst.DOUBLE_GT_TOKEN:                       sourceOperator,
	cst.TRIPPLE_GT_TOKEN:                      sourceOperator,
	cst.DOUBLE_EQUAL_TOKEN:                    sourceOperator,
	cst.TRIPPLE_EQUAL_TOKEN:                   sourceOperator,
	cst.NOT_EQUAL_TOKEN:                       sourceOperator,
	cst.NOT_DOUBLE_EQUAL_TOKEN:                sourceOperator,
	cst.BITWISE_XOR_TOKEN:                     sourceOperator,
	cst.LOGICAL_AND_TOKEN:                     sourceOperator,
	cst.LOGICAL_OR_TOKEN:                      sourceOperator,
	cst.ELVIS_TOKEN:                           sourceOperator,
}
