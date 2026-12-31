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

//go:build debug

package parser

import (
	"fmt"
	"strings"

	debugcommon "github.com/ballerina-nutcracker/ballerina/common"
	"github.com/ballerina-nutcracker/ballerina/cst"
	"github.com/ballerina-nutcracker/ballerina/cst/build"
	"github.com/ballerina-nutcracker/ballerina/parser/common"
)

// logStart writes the start of a step of the recovery search.
func (m *abstractParserErrorHandlerMethods) logStart(name string, args ...any) {
	debugcommon.DebugWriteLazy(debugcommon.DEBUG_ERROR_RECOVERY, func() string {
		if len(args) == 0 {
			return fmt.Sprintf("(%s start)", name)
		}
		return fmt.Sprintf("(%s start %s)", name, m.formatLogged(args))
	})
}

// logEnd writes the end of a step of the recovery search. result is what the step returns, or nil if it returns nothing.
// A step on a path that is abandoned has no end.
func (m *abstractParserErrorHandlerMethods) logEnd(name string, result any, args ...any) {
	debugcommon.DebugWriteLazy(debugcommon.DEBUG_ERROR_RECOVERY, func() string {
		line := "(" + name + " end"
		if len(args) > 0 {
			line += " (" + m.formatLogged(args) + ")"
		}
		if result != nil {
			line += " " + m.formatLogged([]any{result})
		}
		return line + ")"
	})
}

func (m *abstractParserErrorHandlerMethods) formatLogged(values []any) string {
	parts := make([]string, len(values))
	for i, value := range values {
		switch value := value.(type) {
		case build.TransientNode:
			parts[i] = formatSTToken(m.tokenReader.builder, value)
		case []common.ParserRuleContext:
			parts[i] = formatContextStack(value)
		case *solution:
			parts[i] = formatSolution(value)
		case recoveryResult:
			parts[i] = formatResult(&value)
		case *recoveryResult:
			parts[i] = formatResult(value)
		default:
			parts[i] = fmt.Sprint(value)
		}
	}
	return strings.Join(parts, " ")
}

func formatSTToken(builder *build.Builder, token build.TransientNode) string {
	if !token.IsPresent() {
		return "nil"
	}
	kindStr := token.Kind().StrValue()
	if kindStr == "" {
		// For tokens without StrValue (like IDENTIFIER_TOKEN), use a descriptive name
		switch token.Kind() {
		case cst.IDENTIFIER_TOKEN:
			kindStr = "IDENTIFIER_TOKEN"
		case cst.STRING_LITERAL_TOKEN:
			kindStr = "STRING_LITERAL_TOKEN"
		case cst.DECIMAL_INTEGER_LITERAL_TOKEN:
			kindStr = "DECIMAL_INTEGER_LITERAL_TOKEN"
		case cst.HEX_INTEGER_LITERAL_TOKEN:
			kindStr = "HEX_INTEGER_LITERAL_TOKEN"
		case cst.DECIMAL_FLOATING_POINT_LITERAL_TOKEN:
			kindStr = "DECIMAL_FLOATING_POINT_LITERAL_TOKEN"
		case cst.HEX_FLOATING_POINT_LITERAL_TOKEN:
			kindStr = "HEX_FLOATING_POINT_LITERAL_TOKEN"
		case cst.INVALID_TOKEN:
			kindStr = "INVALID_TOKEN"
		default:
			kindStr = fmt.Sprintf("TOKEN_%d", token.Kind().Tag())
		}
	}
	return fmt.Sprintf("%s:%s", kindStr, builder.Text(token))
}

func formatSolution(sol *solution) string {
	if sol == nil {
		return "nil"
	}
	actionStr := "UNKNOWN"
	switch sol.Action {
	case actionInsert:
		actionStr = "INSERT"
	case actionRemove:
		actionStr = "REMOVE"
	case actionKeep:
		actionStr = "KEEP"
	}
	kindStr := sol.TokenKind.StrValue()
	if kindStr == "" {
		kindStr = fmt.Sprintf("KIND_%d", sol.TokenKind.Tag())
	}
	return fmt.Sprintf("%s:%s:%s", actionStr, sol.Ctx.String(), kindStr)
}

func formatContextStack(stack []common.ParserRuleContext) string {
	if stack == nil {
		return "nil"
	}
	if len(stack) == 0 {
		return "[]"
	}
	parts := make([]string, len(stack))
	for i, ctx := range stack {
		parts[i] = ctx.String()
	}
	return fmt.Sprintf("[%s]", strings.Join(parts, " "))
}

func formatResult(result *recoveryResult) string {
	if result == nil {
		return "nil"
	}
	solutionStr := formatSolution(result.solution)
	return fmt.Sprintf("matches:%d removeFixes:%d fixes:%d solution:%s", result.matches, result.removeFixes, len(result.fixes), solutionStr)
}
