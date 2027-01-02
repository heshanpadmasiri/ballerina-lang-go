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

package parser_test

import (
	"flag"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ballerina-nutcracker/ballerina/parser"
	"github.com/ballerina-nutcracker/ballerina/test_util"
	"golang.org/x/tools/txtar"
)

var updateTraces = flag.Bool("update", false, "update the trace sections of the recovery fixtures")

// TestRecoveryTraces compares the trace section of each fixture in corpus/recovery. TestRecovery of the corpus
// package compares the other sections; the parser only records a trace in debug builds.
func TestRecoveryTraces(t *testing.T) {
	t.Parallel()
	count := 0
	err := filepath.WalkDir(recoveryDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".txtar" {
			return err
		}
		count++
		name := strings.TrimSuffix(filepath.ToSlash(strings.TrimPrefix(path, recoveryDir+string(filepath.Separator))), ".txtar")
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			archive, err := txtar.ParseFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if len(archive.Files) < 3 {
				t.Fatalf("expected a source, an ast and a stderr section in %s", path)
			}
			actual := parser.RecoveryTrace(newParserContext(), archive.Files[0].Name, string(archive.Files[0].Data))
			index := slices.IndexFunc(archive.Files, func(section txtar.File) bool { return section.Name == "trace" })
			if *updateTraces {
				if index < 0 {
					index = 3
					archive.Files = slices.Insert(archive.Files, index, txtar.File{Name: "trace"})
				}
				archive.Files[index].Data = []byte(actual)
				if test_util.UpdateTxtarArchiveIfNeeded(t, path, archive.Files) {
					t.Errorf("updated recovery trace: %s", path)
				}
				return
			}
			if index < 0 {
				t.Fatalf("expected a trace section in %s", path)
			}
			expected := string(archive.Files[index].Data)
			if test_util.NormalizeNewlines(expected) != test_util.NormalizeNewlines(actual) {
				t.Errorf("recovery trace mismatch: %s\n%s", path, test_util.FormatExpectedGot(expected, actual))
			}
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if count == 0 {
		t.Fatal("no recovery fixtures discovered")
	}
}

// The corpus has traces for the rest. It cannot have this source: its errors are after the last line, where no
// @error marker fits.
func TestRecoveryTraceAtEndOfFile(t *testing.T) {
	t.Parallel()
	trace := parser.RecoveryTrace(newParserContext(), "eof.bal", "function f() {\n    [(T)[1]]\n")
	for _, want := range []string{
		"3:1 end of file after inserted \"]\" at BRACKETED_LIST_RHS in ",
		"\n  => remove (no path found)\n",
		"\n  => insert SEMICOLON (removing the end of the file does not help)\n",
	} {
		if !strings.Contains(trace, want) {
			t.Errorf("the trace does not contain %q:\n%s", want, trace)
		}
	}
}
