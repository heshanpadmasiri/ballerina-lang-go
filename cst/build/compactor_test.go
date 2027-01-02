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

package build

import (
	"strings"
	"testing"

	"github.com/ballerina-nutcracker/ballerina/cst"
	"github.com/ballerina-nutcracker/ballerina/cst/internal/raw"
)

// The tests in this file are for the copy that Finish makes of the entries, and for what makes an entry be copied. Most
// of it needs an order of edits that no known source gives, or memory that a program cannot see.

// TestFinishKeepsLittleUnusedRoom checks that a unit does not keep the room for the members of abandoned lists.
func TestFinishKeepsLittleUnusedRoom(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		abandoned int
		copied    bool
	}{{1, false}, {100, true}} {
		b := NewBuilder("room.bal", strings.Repeat("a", 100))
		var tokens []TransientNode
		for i := range 100 {
			tokens = append(tokens, tok(b, i, i+1))
		}
		for range test.abandoned {
			b.List(tokens[:1])
		}
		root := b.CreateModulePartNode(b.EmptyList(), b.List(tokens), b.MissingToken(cst.EOF_TOKEN))
		tables := raw.Tables{}
		c := compactor{b: b, t: &tables, out: make([]raw.Entry, b.slots+1)}
		c.run(b.place(root))
		if c.low == 0 {
			t.Fatalf("%d abandoned lists: no unused room", test.abandoned)
		}
		if copied := &tables.Entries[0] != &c.out[c.low]; copied != test.copied {
			t.Errorf("%d abandoned lists: copied is %t, not %t", test.abandoned, copied, test.copied)
		}
	}
}

// TestCopiedEmptyListKeepsItsOwnBlock checks a node whose block has the same index as the block of an empty list, where
// an edit copied both.
func TestCopiedEmptyListKeepsItsOwnBlock(t *testing.T) {
	t.Parallel()
	b := NewBuilder("empty.bal", "ab")
	empty := b.List(nil)
	name := b.AddDiagnostic(b.CreateSimpleNameReferenceNode(tok(b, 0, 1)), testCode{})
	empty = b.AddDiagnostic(empty, testCode{})
	u := b.Finish(b.CreateModulePartNode(b.List([]TransientNode{name, empty}), b.List([]TransientNode{tok(b, 1, 2)}), b.MissingToken(cst.EOF_TOKEN)))
	if got := u.SourceText(u.Root()); got != "ab" {
		t.Errorf("the source text is %q, not \"ab\"", got)
	}
}

// TestNodeWithTwoParentsIsCopied checks that an edit below one parent does not change the other one.
func TestNodeWithTwoParentsIsCopied(t *testing.T) {
	t.Parallel()
	b := NewBuilder("twice.bal", "abcd")
	shared := b.CreateSimpleNameReferenceNode(tok(b, 0, 1))
	plus := b.MissingToken(cst.PLUS_TOKEN)
	first := b.CreateBinaryExpressionNode(cst.BINARY_EXPRESSION, shared, plus, tok(b, 1, 2))
	second := b.CreateBinaryExpressionNode(cst.BINARY_EXPRESSION, shared, plus, tok(b, 2, 3))
	list := b.List([]TransientNode{first, second})
	edited := b.Replace(list, b.BinaryExpressionLhsExpr(b.ListAt(list, 0)), tok(b, 3, 4))
	for i, want := range []string{"d", "a"} {
		if got := b.SourceText(b.BinaryExpressionLhsExpr(b.ListAt(edited, i))); got != want {
			t.Errorf("the left operand of expression %d is %q, not %q", i, got, want)
		}
	}
}

// TestZeroWidthTokenKeepsItsOwnPosition checks that a handle made before the token got a parent reads the position that
// the token was created with, and a handle read from the parent reads the one that the parent gave it.
func TestZeroWidthTokenKeepsItsOwnPosition(t *testing.T) {
	t.Parallel()
	b := NewBuilder("zero.bal", "abcdef")
	held := tok(b, 1, 1)
	parent := b.CreateBinaryExpressionNode(cst.BINARY_EXPRESSION, tok(b, 3, 4), b.MissingToken(cst.PLUS_TOKEN), held)
	if got := b.TextRange(held); got != textRange(1, 1) {
		t.Errorf("the range of the first handle is %v", got)
	}
	if got := b.TextRange(b.BinaryExpressionRhsExpr(parent)); got != textRange(4, 4) {
		t.Errorf("the range of the handle from the parent is %v", got)
	}
}

// TestWideMinutiaeBesideOrdinaryTokens checks a token whose minutiae do not fit its entry, in a list whose other
// members have no row in the side tables, after an abandoned list.
func TestWideMinutiaeBesideOrdinaryTokens(t *testing.T) {
	t.Parallel()
	wide := strings.Repeat(" ", 5000)
	source := "a" + wide + "b" + wide + "c"
	b := NewBuilder("wide.bal", source)
	first := b.Token(cst.IDENTIFIER_TOKEN, 0, 1, 0, 5000)
	b.List([]TransientNode{first})
	u := finish(b, first, tok(b, 5001, 5002), b.Token(cst.IDENTIFIER_TOKEN, 10002, 10003, 5000, 0))
	if got := u.SourceText(u.Root()); got != source {
		t.Errorf("the source text has %d bytes, not %d", len(got), len(source))
	}
}
