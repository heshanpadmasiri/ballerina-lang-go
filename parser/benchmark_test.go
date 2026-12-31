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
	"path/filepath"
	"testing"

	"github.com/ballerina-nutcracker/ballerina/context"
	"github.com/ballerina-nutcracker/ballerina/parser"
)

func BenchmarkLargeValid(b *testing.B) {
	benchmarkParse(b, largeInputs(b))
}

func BenchmarkValidCorpus(b *testing.B) {
	valid, _ := partitionInputs(b, readInputs(b, corpusDir, libDir))
	benchmarkParse(b, valid)
}

func BenchmarkBroken(b *testing.B) {
	_, broken := partitionInputs(b, readInputs(b, corpusDir, libDir, recoveryDir, jbalDir))
	benchmarkParse(b, broken)
}

func BenchmarkMutants(b *testing.B) {
	benchmarkParse(b, readInputs(b, mutantsPath))
}

func BenchmarkLongBracketedStart(b *testing.B) {
	var paths []string
	for _, input := range longStartInputs {
		paths = append(paths, filepath.Join(jbalDir, input))
	}
	benchmarkParse(b, readInputs(b, paths...))
}

// benchmarkParse parses every input once per iteration. It creates the compiler contexts outside the
// timed region, because creating one costs about as much as parsing 1 KB of source.
func benchmarkParse(b *testing.B, inputs []parserInput) {
	bytes := 0
	for _, input := range inputs {
		bytes += len(input.source)
	}
	b.SetBytes(int64(bytes))
	b.ReportAllocs()
	contexts := make([]*context.CompilerContext, len(inputs))
	for b.Loop() {
		b.StopTimer()
		for i := range contexts {
			contexts[i] = newParserContext()
		}
		b.StartTimer()
		for i, input := range inputs {
			if _, err := parser.GetSyntaxTree(contexts[i], input.name, input.source); err != nil {
				b.Fatalf("parsing %s: %v", input.name, err)
			}
		}
	}
	b.ReportMetric(float64(len(inputs)), "files")
}
