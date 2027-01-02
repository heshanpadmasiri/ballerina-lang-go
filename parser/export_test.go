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
	"github.com/ballerina-nutcracker/ballerina/cst/build"
	"github.com/ballerina-nutcracker/ballerina/tools/text"
)

// SyntaxTreeWithoutMemo is GetSyntaxTree, but recovery searches every path again instead of reusing the
// results of sub-searches. It calls onMismatch for each result that differs from the one it would have reused.
func SyntaxTreeWithoutMemo(cx *context.CompilerContext, fileName, content string, onMismatch func()) *cst.Unit {
	cx.DiagnosticEnv().RegisterFile(fileName, text.TextDocumentFromText(content))
	builder := build.NewBuilder(fileName, content)
	lexer := newLexer(cx, fileName, text.CharReaderFromText(content), builder)
	parser := newBallerinaParserFromTokenReader(createTokenReader(cx, fileName, lexer, builder))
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
	return builder.Finish(parser.Parse())
}

// SyntaxTreeOfFullSearch is GetSyntaxTree, but recovery follows each path to its end, also if it cannot be the best.
func SyntaxTreeOfFullSearch(cx *context.CompilerContext, fileName, content string) *cst.Unit {
	cx.DiagnosticEnv().RegisterFile(fileName, text.TextDocumentFromText(content))
	builder := build.NewBuilder(fileName, content)
	lexer := newLexer(cx, fileName, text.CharReaderFromText(content), builder)
	parser := newBallerinaParserFromTokenReader(createTokenReader(cx, fileName, lexer, builder))
	parser.createXMLParser()
	parser.errorHandler.(*ballerinaParserErrorHandler).followAll = true
	parser.xmlParser.errorHandler.(*xmlParserErrorHandler).followAll = true
	return builder.Finish(parser.Parse())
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
