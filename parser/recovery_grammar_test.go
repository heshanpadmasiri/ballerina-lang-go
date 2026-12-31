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

	"github.com/ballerina-nutcracker/ballerina/parser"
)

// TestGrammarMatchesHandWrittenRules is a Go test because the output of the parser only shows the rules that
// win a search.
func TestGrammarMatchesHandWrittenRules(t *testing.T) {
	t.Parallel()
	comparison := parser.NewGrammarComparison()
	for _, input := range readInputs(t, corpusDir, recoveryDir, jbalDir, mutantsPath) {
		comparison.AddInput(input.name, input.source)
	}
	// No file has a syntax error in these places.
	comparison.AddInput("function-type-or-definition.bal", "function; function (int a b); function (int a)")
	comparison.AddInput("function-type-or-anonymous-function.bal", "function f() { function (int a b); function () }")
	comparison.Run()
	t.Log(comparison.Summary())
	if count := len(comparison.Differences); count > 0 {
		t.Errorf("%d differences, the first ones are:", count)
	}
	for _, difference := range comparison.Differences[:min(20, len(comparison.Differences))] {
		t.Error(difference)
	}
}
