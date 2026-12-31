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

//go:generate python3 ../compiler-tools/parser-check/mutants.py sample

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/ballerina-nutcracker/ballerina/context"
	"github.com/ballerina-nutcracker/ballerina/cst"
	"github.com/ballerina-nutcracker/ballerina/parser"
	"github.com/ballerina-nutcracker/ballerina/semtypes"
)

const (
	corpusDir       = "../corpus/bal"
	libDir          = "../lib"
	recoveryDir     = "../corpus/recovery"
	jbalDir         = "testdata/bal"
	mutantsPath     = "testdata/mutants.txtar"
	maxInputBytes   = 4 << 20
	largeInputCount = 12
)

// longStartInputs are the files with a statement whose bracketed start is so long that the token
// deciding what the statement is comes 64 or more tokens after its first one.
var longStartInputs = []string{
	"jvm/largeMethods3/main.bal",
	"jvm/largeMethods/modules/functions/workers.bal",
	"object/object_field_initializer_with_check_negative.bal",
}

// parserInput is one Ballerina source. Its name starts with the directory or archive it was read
// from and is unique among all inputs.
type parserInput struct {
	name   string
	source string
}

// readInputs reads the sources under each path: .bal files, and the .bal members of .txtar archives.
// It leaves out sources larger than maxInputBytes: two jBallerina inputs of 42 and 66 MB, which are
// almost entirely long string literals.
func readInputs(tb testing.TB, paths ...string) []parserInput {
	tb.Helper()
	var inputs []parserInput
	add := func(name, source string) {
		if len(source) <= maxInputBytes {
			inputs = append(inputs, parserInput{strings.TrimPrefix(filepath.ToSlash(name), "../"), source})
		}
	}
	for _, root := range paths {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			switch filepath.Ext(path) {
			case ".bal":
				content, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				add(path, string(content))
			case ".txtar":
				archive, err := txtar.ParseFile(path)
				if err != nil {
					return err
				}
				for _, file := range archive.Files {
					if filepath.Ext(file.Name) == ".bal" {
						add(path+"/"+file.Name, string(file.Data))
					}
				}
			}
			return nil
		})
		if err != nil {
			tb.Fatalf("reading parser inputs: %v", err)
		}
	}
	if len(inputs) == 0 {
		tb.Fatalf("no parser inputs under %v", paths)
	}
	return inputs
}

func newParserContext() *context.CompilerContext {
	return context.NewCompilerContext(context.NewCompilerEnvironment(semtypes.CreateTypeEnv(), context.TraceOff))
}

func parseInput(tb testing.TB, input parserInput) *cst.Unit {
	tb.Helper()
	unit, err := parser.GetSyntaxTree(newParserContext(), input.name, input.source)
	if err != nil {
		tb.Fatalf("parsing %s: %v", input.name, err)
	}
	return unit
}

func hasSyntaxError(unit *cst.Unit) bool {
	return unit.Root().HasDiagnostics()
}

// partitionInputs parses each input and splits them by whether they have a syntax error.
func partitionInputs(tb testing.TB, inputs []parserInput) (valid, broken []parserInput) {
	tb.Helper()
	for _, input := range inputs {
		if hasSyntaxError(parseInput(tb, input)) {
			broken = append(broken, input)
		} else {
			valid = append(valid, input)
		}
	}
	return valid, broken
}

func largeInputs(tb testing.TB) []parserInput {
	tb.Helper()
	inputs := readInputs(tb, jbalDir)
	slices.SortFunc(inputs, func(a, b parserInput) int { return len(b.source) - len(a.source) })
	return inputs[:largeInputCount]
}
