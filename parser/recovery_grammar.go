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
	"slices"

	"github.com/ballerina-nutcracker/ballerina/cst"
	"github.com/ballerina-nutcracker/ballerina/cst/build"
	"github.com/ballerina-nutcracker/ballerina/parser/common"
)

// The recovery grammar in parser/grammar says which rules follow each other. recovery_grammar_gen.go is
// generated from it. This file has the functions that the generated code uses.

//go:generate python3 ../compiler-tools/recovery-gen/recovery_gen.py --output recovery_grammar_gen.go
//go:generate python3 ../compiler-tools/recovery-gen/recovery_gen.py --output grammar/listing.txt

// frame returns the context depth entries below the top of the context stack.
func (m *abstractParserErrorHandlerMethods) frame(depth int) common.ParserRuleContext {
	index := len(m.ctxStack) - 1 - depth
	m.stackUse.read(index)
	if index < 0 {
		return common.PARSER_RULE_CONTEXT_NONE
	}
	return m.ctxStack[index]
}

// leaveFrames leaves all frames on top of the context stack that are in contexts.
func (b *ballerinaParserErrorHandler) leaveFrames(contexts ...common.ParserRuleContext) {
	for slices.Contains(contexts, b.frame(0)) {
		b.EndContext()
	}
}

// The rest are the predicates of the grammar, for what its rules cannot say.

// insideFuncTypeDesc reports whether the search is somewhere in a function type. The function type can be
// anywhere on the context stack, and the grammar only tests the innermost frames.
func (b *ballerinaParserErrorHandler) insideFuncTypeDesc(int) bool {
	return b.HasAncestorContext(common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC)
}

// isEndOfObjectType reports whether one of the next two tokens is taken for the end of the members of an object. The
// grammar only tests the first of them.
func (b *ballerinaParserErrorHandler) isEndOfObjectType(nextLookahead int) bool {
	ends := []cst.SyntaxKind{cst.CLOSE_BRACE_TOKEN, cst.EOF_TOKEN, cst.CLOSE_BRACE_PIPE_TOKEN, cst.TYPE_KEYWORD, cst.SERVICE_KEYWORD}
	return slices.Contains(ends, b.tokenReader.PeekN(nextLookahead).Kind()) || slices.Contains(ends, b.tokenReader.PeekN(nextLookahead+1).Kind())
}

// isEndOfLetVariables reports whether no other variable of a let clause comes next. The parser decides that with the
// same function.
func (b *ballerinaParserErrorHandler) isEndOfLetVariables(nextLookahead int) bool {
	return isEndOfLetVarDeclarations(b.tokenReader.builder, b.tokenReader.PeekN(nextLookahead), b.tokenReader.PeekN(nextLookahead+1))
}

// isImportPrefix reports whether token can be the prefix of an import. The parser has the list of predeclared prefixes.
func (b *ballerinaParserErrorHandler) isImportPrefix(token build.TransientNode) bool {
	return token.Kind() == cst.IDENTIFIER_TOKEN || isPredeclaredPrefix(token.Kind())
}

// isSimpleTypeName reports whether token is a type, or the start of a type, that a type descriptor may consist of. The
// parser has the list of simple types.
func (b *ballerinaParserErrorHandler) isSimpleTypeName(token build.TransientNode) bool {
	switch token.Kind() {
	case cst.ERROR_KEYWORD, cst.STREAM_KEYWORD, cst.TYPEDESC_KEYWORD:
		return true
	default:
		return isSimpleType(token.Kind())
	}
}
