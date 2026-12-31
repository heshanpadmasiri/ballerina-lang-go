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

package parser_test

import (
	"testing"

	"github.com/ballerina-nutcracker/ballerina/cst"
	"github.com/ballerina-nutcracker/ballerina/parser"
)

// The parser reads ahead in the source text without the lexer. This checks that both see the same thing: the bracket
// that closes each bracket, and the kind of the token after it.
func TestSourceScan(t *testing.T) {
	t.Parallel()
	brackets := 0
	for _, input := range readInputs(t, corpusDir, libDir, jbalDir) {
		unit := parseInput(t, input)
		if hasSyntaxError(unit) {
			continue // The tree does not have all brackets, or some that are not in the source.
		}
		tokens := appendTokens(nil, unit, unit.Root())
		var open []cst.Node
		for i, token := range tokens {
			switch token.Kind() {
			case cst.OPEN_PAREN_TOKEN, cst.OPEN_BRACKET_TOKEN, cst.OPEN_BRACE_TOKEN, cst.OPEN_BRACE_PIPE_TOKEN, cst.INTERPOLATION_START_TOKEN:
				open = append(open, token)
				continue
			case cst.CLOSE_PAREN_TOKEN, cst.CLOSE_BRACKET_TOKEN, cst.CLOSE_BRACE_TOKEN, cst.CLOSE_BRACE_PIPE_TOKEN:
			default:
				continue
			}
			start, end := open[len(open)-1], unit.TextRange(token).EndOffset
			open = open[:len(open)-1]
			if start.Kind() == cst.INTERPOLATION_START_TOKEN {
				continue // What follows is the text of a template.
			}
			brackets++
			offset := unit.TextRange(start).StartOffset
			if found, ok := parser.MatchBracket(unit.Source(), offset); !ok || found != end-1 {
				t.Errorf("%s: the bracket at %d is closed at %d, but the scan found %d, %t", input.name, offset, end-1, found, ok)
			}
			if next := tokens[i+1]; !parser.SourceTokenIs(unit.Source(), end, next.Kind(), unit.Text(next)) {
				t.Errorf("%s: the scan did not find %s after %d", input.name, next.Kind(), end)
			}
		}
	}
	if brackets == 0 {
		t.Fatal("no brackets in the inputs")
	}
}

func appendTokens(tokens []cst.Node, unit *cst.Unit, node cst.Node) []cst.Node {
	switch {
	case !node.IsPresent():
	case node.IsToken():
		return append(tokens, node)
	case node.IsList():
		for element := range unit.Elements(node) {
			tokens = appendTokens(tokens, unit, element)
		}
	default:
		for child := range unit.Slots(node) {
			tokens = appendTokens(tokens, unit, child)
		}
	}
	return tokens
}
