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

// inTypeDesc is a predicate of the grammar.
func (b *ballerinaParserErrorHandler) inTypeDesc(int) bool {
	return b.isInTypeDescContext()
}

// insideFuncTypeDesc is a predicate of the grammar.
func (b *ballerinaParserErrorHandler) insideFuncTypeDesc(int) bool {
	return b.HasAncestorContext(common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC)
}
