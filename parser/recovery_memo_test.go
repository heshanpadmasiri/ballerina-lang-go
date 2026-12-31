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
	"os"
	"testing"

	"github.com/ballerina-nutcracker/ballerina/parser"
)

// TestSearchKeepsResults parses each broken input with and without what makes the recovery search faster. The
// memo reuses a result where the recorded stack use says that it cannot differ, so a search that reads the
// stack without recording it shows up here. The search also ends the paths that cannot be the best one. It is a Go
// test because the output of the parser does not show either.
func TestSearchKeepsResults(t *testing.T) {
	if os.Getenv("GOARCH") == "wasm" {
		t.Skip("slow without the memo")
	}
	t.Parallel()
	inputs := readInputs(t, corpusDir, recoveryDir, jbalDir, mutantsPath)
	// No file has a search whose result depends on where an alternative was abandoned.
	inputs = append(inputs, parserInput{"abandoned-alternative.bal", "typeof key(->,"})
	for _, input := range inputs {
		cx := newParserContext()
		unit, err := parser.GetSyntaxTree(cx, input.name, input.source)
		if err != nil {
			t.Fatal(err)
		}
		if !hasSyntaxError(unit) {
			continue
		}
		t.Run(input.name, func(t *testing.T) {
			t.Parallel()
			withoutMemo := newParserContext()
			mismatches := 0
			unitWithoutMemo := parser.SyntaxTreeWithoutMemo(withoutMemo, input.name, input.source, func() { mismatches++ })
			if mismatches > 0 {
				t.Errorf("%d remembered results differ from those of the search", mismatches)
			}
			if treeText(unitWithoutMemo) != treeText(unit) {
				t.Error("the syntax tree differs without the memo")
			}
			if diagnosticsText(withoutMemo) != diagnosticsText(cx) {
				t.Error("the diagnostics differ without the memo")
			}
			fullSearch := newParserContext()
			unitOfFullSearch := parser.SyntaxTreeOfFullSearch(fullSearch, input.name, input.source)
			if treeText(unitOfFullSearch) != treeText(unit) || diagnosticsText(fullSearch) != diagnosticsText(cx) {
				t.Error("the syntax tree or the diagnostics differ if each path is followed")
			}
		})
	}
}
