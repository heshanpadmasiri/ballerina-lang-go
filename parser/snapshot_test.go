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
	"crypto/sha256"
	"flag"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ballerina-nutcracker/ballerina/ast"
	"github.com/ballerina-nutcracker/ballerina/context"
	"github.com/ballerina-nutcracker/ballerina/cst"
	"github.com/ballerina-nutcracker/ballerina/nodebuilder"
	"github.com/ballerina-nutcracker/ballerina/parser"
	"github.com/ballerina-nutcracker/ballerina/tools/diagnostics"
	"github.com/ballerina-nutcracker/ballerina/tools/text"
)

var (
	snapshotPath = flag.String("snapshot", "", "write the digest of the parser's output for every input to this file")
	extraInputs  = flag.String("extra-inputs", "", "directory of further inputs for -snapshot and -show")
	showInput    = flag.String("show", "", "print the parser's output for the input of this name")
)

const (
	panicPrefix = "panic: "
	// The slowest input takes a few seconds.
	inputTimeout = 30 * time.Second
)

// parserOutput is everything a later stage can see of a parsed source, as text.
type parserOutput struct {
	tree        string
	ast         string
	diagnostics string
}

// TestSnapshot writes one line per input with a digest of its syntax tree, AST and diagnostics. Compare
// the files of two commits with compiler-tools/parser-check/compare_snapshots.py to find the inputs that
// a parser change affects.
func TestSnapshot(t *testing.T) {
	if *snapshotPath == "" {
		t.Skip("-snapshot is not set")
	}
	inputs := snapshotInputs(t)
	lines := make([]string, len(inputs))
	next := make(chan int)
	var workers sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		workers.Go(func() {
			for i := range next {
				name := inputs[i].name
				// A parser that loops also allocates without end, so stop the run while it can still say where.
				watchdog := time.AfterFunc(inputTimeout, func() {
					panic(fmt.Sprintf("the parser did not finish %s in %v", name, inputTimeout))
				})
				output := parserOutputOf(inputs[i])
				watchdog.Stop()
				lines[i] = fmt.Sprintf("%s\t%s\t%s\t%s\n", name,
					digest(output.tree), digest(output.ast), digest(output.diagnostics))
			}
		})
	}
	for i := range inputs {
		next <- i
	}
	close(next)
	workers.Wait()
	content := "input\ttree\tast\tdiagnostics\n" + strings.Join(lines, "")
	if err := os.WriteFile(*snapshotPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestShow prints the texts whose digests TestSnapshot writes.
func TestShow(t *testing.T) {
	if *showInput == "" {
		t.Skip("-show is not set")
	}
	for _, input := range snapshotInputs(t) {
		if input.name == *showInput {
			output := parserOutputOf(input)
			fmt.Printf("%s\n%s\n%s", output.tree, output.ast, output.diagnostics)
			return
		}
	}
	t.Fatalf("no input is named %s", *showInput)
}

func snapshotInputs(t *testing.T) []parserInput {
	t.Helper()
	paths := []string{corpusDir, libDir, recoveryDir, jbalDir, mutantsPath}
	if *extraInputs != "" {
		paths = append(paths, *extraInputs)
	}
	return readInputs(t, paths...)
}

func digest(text string) string {
	sum := sha256.Sum256([]byte(text))
	if strings.HasPrefix(text, panicPrefix) {
		return fmt.Sprintf("panic-%x", sum[:8])
	}
	return fmt.Sprintf("%x", sum[:8])
}

func parserOutputOf(input parserInput) parserOutput {
	cx := newParserContext()
	var output parserOutput
	var unit *cst.Unit
	output.tree = textOrPanic(func() string {
		var err error
		if unit, err = parser.GetSyntaxTree(cx, input.name, input.source); err != nil {
			return err.Error()
		}
		return treeText(unit)
	})
	if unit != nil {
		output.ast = textOrPanic(func() string { return astText(cx, unit) })
	}
	output.diagnostics = diagnosticsText(cx)
	return output
}

// textOrPanic returns the result of f, or the panic value if f panics. A panic is output like any other:
// a change that fixes or introduces one shows up in the comparison.
func textOrPanic(f func() string) (text string) {
	defer func() {
		if r := recover(); r != nil {
			text = fmt.Sprint(panicPrefix, r)
		}
	}()
	return f()
}

// treeText lists every node with its ranges, flags, diagnostics and text, and then the JSON dump, which
// has the minutiae and skipped tokens.
func treeText(unit *cst.Unit) string {
	var sb strings.Builder
	writeNode(&sb, unit, unit.Root())
	for site := range unit.DiagnosticSites(unit.Root()) {
		fmt.Fprintf(&sb, "site %s %v", site.Kind, site.Range)
		writeNodeDiagnostics(&sb, site.Diagnostics)
	}
	json, err := cst.GenerateJSON(unit, cst.SyntaxKind.String)
	if err != nil {
		return sb.String() + err.Error()
	}
	return sb.String() + json
}

func writeNode(sb *strings.Builder, unit *cst.Unit, node cst.Node) {
	if !node.IsPresent() {
		sb.WriteString("absent\n")
		return
	}
	fmt.Fprintf(sb, "%s missing=%t %v %v at %d", node.Kind(), node.IsMissing(),
		unit.TextRange(node), unit.TextRangeWithMinutiae(node), unit.Position(node))
	if node.IsToken() {
		fmt.Fprintf(sb, " %q", unit.Text(node))
	}
	writeNodeDiagnostics(sb, unit.Diagnostics(node))
	switch {
	case node.IsToken():
	case node.IsList():
		for element := range unit.Elements(node) {
			writeNode(sb, unit, element)
		}
		sb.WriteString("end\n")
	default:
		for child := range unit.Slots(node) {
			writeNode(sb, unit, child)
		}
		sb.WriteString("end\n")
	}
}

func writeNodeDiagnostics(sb *strings.Builder, own []cst.Diagnostic) {
	for _, diagnostic := range own {
		fmt.Fprintf(sb, " %s", diagnostic.Code().DiagnosticId())
		if diagnostic.HasRange() {
			fmt.Fprintf(sb, "%v", diagnostic.Range())
		}
	}
	sb.WriteString("\n")
}

// astText prints the AST with both kinds of positions that nodebuilder can give it.
func astText(cx *context.CompilerContext, unit *cst.Unit) string {
	exact := nodebuilder.GetCompilationUnit(cx, cx.GetDefaultPackage(), unit)
	// Building an AST reports the syntax errors, so the second one must not use cx.
	other := newParserContext()
	other.DiagnosticEnv().RegisterFile(unit.FileName(), text.TextDocumentFromText(unit.Source()))
	recovered := nodebuilder.GetRecoveredCompilationUnit(other, other.GetDefaultPackage(), unit)
	return printAST(cx, exact) + printAST(other, recovered)
}

func printAST(cx *context.CompilerContext, unit *ast.BLangCompilationUnit) string {
	printer := ast.PrettyPrinter{
		DiagnosticEnv: cx.DiagnosticEnv(),
		Fallback: func(p *ast.PrettyPrinter, node ast.BLangNode) {
			p.StartNode()
			p.PrintString(fmt.Sprintf("%T", node))
			p.EndNode()
		},
	}
	return printer.Print(unit)
}

func diagnosticsText(cx *context.CompilerContext) string {
	var sb strings.Builder
	env := cx.DiagnosticEnv()
	for _, diagnostic := range cx.Diagnostics() {
		position := "no location"
		// Internal errors of the parser have none.
		if location := diagnostic.Location(); diagnostics.LocationHasSource(location) {
			position = fmt.Sprintf("%d:%d-%d:%d", env.StartLine(location), env.StartColumn(location),
				env.EndLine(location), env.EndColumn(location))
		}
		fmt.Fprintf(&sb, "%s %s %s\n", diagnostic.DiagnosticInfo().Code(), position, diagnostic.Message())
	}
	return sb.String()
}
