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

package corpus

import (
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/ballerina-nutcracker/ballerina/context"
	"github.com/ballerina-nutcracker/ballerina/cst"
	"github.com/ballerina-nutcracker/ballerina/parser"
	"github.com/ballerina-nutcracker/ballerina/semtypes"
)

// fuzzCorpusDir holds the programs that fuzzEditedProgram edits, relative to this package.
const fuzzCorpusDir = "bal"

// fuzzCorpusFiles returns the paths of the corpus programs in the order WalkDir gives, which is fixed.
var fuzzCorpusFiles = sync.OnceValues(func() ([]string, error) {
	var files []string
	err := filepath.WalkDir(fuzzCorpusDir, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && strings.HasSuffix(path, ".bal") {
			files = append(files, path)
		}
		return err
	})
	return files, err
})

// fuzzSubtree is the text range of one subtree of a program, and the syntactic category it can be exchanged within.
type fuzzSubtree struct {
	category   string
	start, end int
}

// fuzzCategory returns the category of subtrees that a subtree of kind can stand in for, or "" when it has none.
func fuzzCategory(kind cst.SyntaxKind) string {
	name := kind.String()
	switch {
	case slices.Contains([]string{
		"FUNCTION_DEFINITION", "TYPE_DEFINITION", "CONST_DECLARATION", "MODULE_VAR_DECL", "CLASS_DEFINITION",
	}, name):
		return "member"
	case strings.HasSuffix(name, "_STATEMENT"), name == "LOCAL_VAR_DECL":
		return "statement"
	case strings.HasSuffix(name, "_TYPE_DESC"):
		return "type"
	case strings.HasSuffix(name, "_EXPRESSION"), strings.HasSuffix(name, "_LITERAL"), strings.HasSuffix(name, "_CALL"),
		strings.HasSuffix(name, "_CONSTRUCTOR"), strings.HasSuffix(name, "_ACCESS"):
		return "expression"
	}
	return ""
}

// fuzzSubtrees returns the subtrees of src that have a category, in source order.
func fuzzSubtrees(src string) ([]fuzzSubtree, error) {
	cx := context.NewCompilerContext(context.NewCompilerEnvironment(semtypes.CreateTypeEnv(), context.TraceOff))
	unit, err := parser.GetSyntaxTree(cx, "fuzz.bal", src)
	if err != nil {
		return nil, err
	}
	var subtrees []fuzzSubtree
	var walk func(node cst.Node)
	walk = func(node cst.Node) {
		if !node.IsPresent() || node.IsToken() {
			return
		}
		if category := fuzzCategory(node.Kind()); category != "" {
			if textRange := unit.TextRange(node); textRange.EndOffset > textRange.StartOffset {
				subtrees = append(subtrees, fuzzSubtree{category, textRange.StartOffset, textRange.EndOffset})
			}
		}
		children := unit.Slots
		if node.IsList() {
			children = unit.Elements
		}
		for child := range children(node) {
			walk(child)
		}
	}
	walk(unit.Root())
	return subtrees, nil
}

// fuzzEdit changes up to four subtrees of src, picked by random: it replaces a subtree by one of the same category
// from donor or from src itself, and a statement or module member it may also delete or write twice. Every subtree
// is equally likely to be picked, and so is every kind of change its category has. Of the picked subtrees that
// overlap, only the last in the text is changed.
func fuzzEdit(random *rand.Rand, src, donor string) (string, error) {
	subtrees, err := fuzzSubtrees(src)
	if err != nil || len(subtrees) == 0 {
		return src, err
	}
	donorSubtrees, err := fuzzSubtrees(donor)
	if err != nil {
		return src, err
	}
	targets := make([]fuzzSubtree, 1+random.IntN(4))
	for i := range targets {
		targets[i] = subtrees[random.IntN(len(subtrees))]
	}
	// Changing from the end of the text backwards keeps the ranges of the targets still to change.
	slices.SortStableFunc(targets, func(a, b fuzzSubtree) int { return b.start - a.start })
	edited, unchanged := src, len(src)
	for _, target := range targets {
		changes := 2
		if target.category == "statement" || target.category == "member" {
			changes = 4
		}
		change := random.IntN(changes)
		from, candidates := src, subtrees
		if change == 0 {
			from, candidates = donor, donorSubtrees
		}
		candidates = slices.DeleteFunc(slices.Clone(candidates), func(candidate fuzzSubtree) bool {
			return candidate.category != target.category
		})
		if target.end > unchanged || len(candidates) == 0 {
			continue
		}
		unchanged = target.start
		text := src[target.start:target.end]
		switch change {
		case 2:
			text = ""
		case 3:
			text += "\n" + text
		default:
			replacement := candidates[random.IntN(len(candidates))]
			text = from[replacement.start:replacement.end]
		}
		edited = edited[:target.start] + text + edited[target.end:]
	}
	return edited, nil
}

// fuzzEditedProgram returns a corpus program with a few subtrees changed. It reaches what the corpus programs set up,
// such as imports and the types the compiler implements, which a program generated from the grammar rarely has.
func fuzzEditedProgram(random *rand.Rand) (string, error) {
	files, err := fuzzCorpusFiles()
	if err != nil {
		return "", err
	}
	var programs [2]string
	for i := range programs {
		content, err := os.ReadFile(files[random.IntN(len(files))])
		if err != nil {
			return "", err
		}
		programs[i] = string(content)
	}
	return fuzzEdit(random, programs[0], programs[1])
}

func TestFuzzSubtrees(t *testing.T) {
	t.Parallel()
	const src = "const A = 1;\n\nfunction f() {\n    int x = A + 2;\n    return;\n}\n"
	subtrees, err := fuzzSubtrees(src)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]string{}
	for _, subtree := range subtrees {
		got[subtree.category] = append(got[subtree.category], src[subtree.start:subtree.end])
	}
	want := map[string][]string{
		"member":     {"const A = 1;", "function f() {\n    int x = A + 2;\n    return;\n}"},
		"statement":  {"int x = A + 2;", "return;"},
		"type":       {"int"},
		"expression": {"1", "A + 2", "2"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("subtrees of %q:\n got %q\nwant %q", src, got, want)
	}
}

// TestFuzzEdit checks that an edit is decided by the random source alone, and that edits give each kind of change.
func TestFuzzEdit(t *testing.T) {
	t.Parallel()
	const (
		src   = "function f() {\n    int x = 1;\n    return;\n}\n"
		donor = "function g() returns string {\n    string s = \"a\";\n    return s;\n}\n"
	)
	seen := map[string]bool{}
	for seed := range uint64(200) {
		edited, err := fuzzEdit(rand.New(rand.NewPCG(seed, 0)), src, donor)
		if err != nil {
			t.Fatal(err)
		}
		again, _ := fuzzEdit(rand.New(rand.NewPCG(seed, 0)), src, donor)
		if edited != again {
			t.Fatalf("seed %d gave two programs:\n%s\n%s", seed, edited, again)
		}
		seen[edited] = true
	}
	for name, edited := range map[string]string{
		"delete":             "function f() {\n    int x = 1;\n    \n}\n",
		"write twice":        "function f() {\n    int x = 1;\n    return;\nreturn;\n}\n",
		"replace from src":   "function f() {\n    return;\n    return;\n}\n",
		"replace from donor": "function f() {\n    int x = \"a\";\n    return;\n}\n",
	} {
		if !seen[edited] {
			t.Errorf("%s: no edit gave\n%s", name, edited)
		}
	}
}

// TestFuzzEditedProgram checks that a seed decides the corpus programs too.
func TestFuzzEditedProgram(t *testing.T) {
	t.Parallel()
	for seed := range uint64(20) {
		first, err := fuzzEditedProgram(rand.New(rand.NewPCG(seed, 0)))
		if err != nil {
			t.Fatal(err)
		}
		second, _ := fuzzEditedProgram(rand.New(rand.NewPCG(seed, 0)))
		if first != second {
			t.Fatalf("seed %d gave two programs", seed)
		}
	}
}
