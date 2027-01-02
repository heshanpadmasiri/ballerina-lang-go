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
	"testing"

	"github.com/ballerina-nutcracker/ballerina/context"
	"github.com/ballerina-nutcracker/ballerina/cst/build"
	"github.com/ballerina-nutcracker/ballerina/parser/common"
	"github.com/ballerina-nutcracker/ballerina/semtypes"
	"github.com/ballerina-nutcracker/ballerina/tools/text"
)

// These are Go tests because no known source reaches the limits of a search.

func TestRecoverySearchEndsAtMaxSteps(t *testing.T) {
	t.Parallel()
	handler := recoveryHandler("1;\nint y = 1;")
	handler.StartContext(common.PARSER_RULE_CONTEXT_COMP_UNIT)
	handler.StartContext(common.PARSER_RULE_CONTEXT_VAR_DECL_STMT)

	search := func() action {
		return handler.seekMatchStart(common.PARSER_RULE_CONTEXT_ASSIGN_OP).solution.Action
	}
	if got := search(); got == actionRemove {
		t.Errorf("a search with steps left ends in %v", got)
	}
	handler.memo.reset()
	handler.budget.steps = maxSearchSteps
	if got := search(); got != actionRemove {
		t.Errorf("a search without steps left ends in %v, want %v", got, actionRemove)
	}
}

func TestRecoverySearchEndsOnSelfAlternative(t *testing.T) {
	t.Parallel()
	handler := recoveryHandler("1;")
	handler.Self = selfAlternativeHandler{handler}
	handler.StartContext(common.PARSER_RULE_CONTEXT_COMP_UNIT)
	if got := handler.seekMatchStart(common.PARSER_RULE_CONTEXT_VAR_DECL_STMT_RHS).solution.Action; got != actionRemove {
		t.Errorf("the search ends in %v, want %v", got, actionRemove)
	}
}

// selfAlternativeHandler is a handler in whose grammar every rule is its own only alternative.
type selfAlternativeHandler struct {
	*ballerinaParserErrorHandler
}

func (h selfAlternativeHandler) SeekMatch(currentCtx common.ParserRuleContext, lookahead int, currentDepth int, isEntryPoint bool) *recoveryResult {
	return h.seekInAlternativesPaths(lookahead, currentDepth, 0, []common.ParserRuleContext{currentCtx}, isEntryPoint)
}

func recoveryHandler(source string) *ballerinaParserErrorHandler {
	const fileName = "source.bal"
	cx := context.NewCompilerContext(context.NewCompilerEnvironment(semtypes.CreateTypeEnv(), context.TraceOff))
	cx.DiagnosticEnv().RegisterFile(fileName, text.TextDocumentFromText(source))
	builder := build.NewBuilder(fileName, source)
	lexer := newLexer(cx, fileName, text.CharReaderFromText(source), builder)
	return newBallerinaParserErrorHandlerFromTokenReader(createTokenReader(cx, fileName, lexer, builder))
}
