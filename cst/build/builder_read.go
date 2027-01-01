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

package build

import (
	"iter"
	"slices"
	"strings"

	"github.com/ballerina-nutcracker/ballerina/cst"
	"github.com/ballerina-nutcracker/ballerina/cst/internal/raw"
)

// Scratch returns an empty slice with reusable capacity, for accumulating the elements of a
// list. Return it with Release once the list is built.
func (b *Builder) Scratch() []TransientNode {
	if len(b.free) == 0 {
		return nil
	}
	s := b.free[len(b.free)-1]
	b.free = b.free[:len(b.free)-1]
	return s
}

// Release returns a slice obtained from Scratch, so that a later Scratch can reuse its capacity.
// The caller must not use s afterwards.
func (b *Builder) Release(s []TransientNode) {
	if cap(s) == 0 {
		return
	}
	b.free = append(b.free, s[:0])
}

// ListLen returns the number of elements of a transient list, separators included.
func (b *Builder) ListLen(list TransientNode) int {
	_, count := b.blockOf(list)
	if list.rawKind() != cst.LIST {
		return 0
	}
	return int(count)
}

// ListAt returns element i of a transient list.
func (b *Builder) ListAt(list TransientNode, i int) TransientNode {
	first, _ := b.blockOf(list)
	return b.slotHandle(first + raw.TableIndex(i))
}

// child returns slot i of a transient node.
func (b *Builder) child(n TransientNode, i int) TransientNode {
	bit := uint16(1) << i
	if n.flags()&bit == 0 || n.ref() == 0 {
		return TransientNode{}
	}
	b.verify(n)
	return b.slotHandle(b.entries[n.ref()-1].block() + raw.SlotCount(n.flags()&(bit-1)))
}

// slotHandle returns the handle of the entry that word slot of kids names.
func (b *Builder) slotHandle(slot uint32) TransientNode {
	ref := b.kids[slot]
	if ref == 0 {
		return TransientNode{}
	}
	e := &b.entries[ref-1]
	return b.stamp(makeHandle(ref, e.kind, e.bits|handleStored), slot+1)
}

// blockOf returns the block of a transient node or list: no members for a token or an absent
// node.
func (b *Builder) blockOf(n TransientNode) (first, count uint32) {
	if !n.IsPresent() || raw.IsTokenKind(n.rawKind()) {
		return 0, 0
	}
	if n.ref() == 0 {
		return emptyBlock, 0
	}
	b.verify(n)
	e := &b.entries[n.ref()-1]
	return e.block(), b.childCountOf(e)
}

// rowHead returns the head of the side row of entry id, or 0 when it has none.
func rowHead(rows []storedRow, id uint32) int32 {
	i, found := slices.BinarySearchFunc(rows, id, func(row storedRow, id uint32) int {
		return int(int64(row.id) - int64(id))
	})
	if !found {
		return 0
	}
	return rows[i].head
}

// Source returns the source text.
func (b *Builder) Source() string {
	return b.source
}

// Text returns the text of a transient token: its kind's fixed text for a keyword, a punctuation token,
// a merged token or a missing token, otherwise its text in the source.
func (b *Builder) Text(token TransientNode) string {
	if !token.IsPresent() {
		return ""
	}
	if fixed := token.rawKind().StrValue(); fixed != "" || token.flags()&raw.BitMissing != 0 {
		return fixed
	}
	if token.isZeroFull() || token.ref() == 0 {
		return ""
	}
	b.verify(token)
	e := &b.entries[token.ref()-1]
	return b.source[e.start:e.end]
}

// TextRange returns the range of a transient node without its surrounding minutiae. A node that covers
// no source byte has an empty range at its position, or at 0 while it is not yet positioned.
func (b *Builder) TextRange(n TransientNode) cst.TextRange {
	v := b.load(n)
	if !v.IsPresent() || v.isZeroFull() {
		return cst.TextRange{StartOffset: int(v.start), EndOffset: int(v.start)}
	}
	return cst.TextRange{StartOffset: int(v.start), EndOffset: int(v.end)}
}

// SourceText returns the leading minutiae, text and trailing minutiae of every token under a
// transient node, as cst.Unit.SourceText does.
func (b *Builder) SourceText(n TransientNode) string {
	var sb strings.Builder
	b.writeSource(n, &sb)
	return sb.String()
}

func (b *Builder) writeSource(n TransientNode, sb *strings.Builder) {
	if !n.IsPresent() {
		return
	}
	if !raw.IsTokenKind(n.rawKind()) {
		first, count := b.blockOf(n)
		for slot := first; slot < first+count; slot++ {
			b.writeSource(b.slotHandle(slot), sb)
		}
		return
	}
	v := b.load(n)
	if v.isZeroFull() {
		sb.WriteString(b.Text(n))
		return
	}
	sb.WriteString(b.source[v.fullStart:v.start])
	sb.WriteString(b.Text(n))
	sb.WriteString(b.source[v.end:v.fullEnd])
}

// firstToken returns the first token of a transient node, or the node itself when it is a token:
// absent slots and empty lists are passed over, a missing token is not.
func (b *Builder) firstToken(n TransientNode) TransientNode {
	return b.edgeToken(n, false)
}

// LastToken returns the last token of a transient node, or the node itself when it is a token, as
// firstToken does from the end.
func (b *Builder) LastToken(n TransientNode) TransientNode {
	return b.edgeToken(n, true)
}

func (b *Builder) edgeToken(n TransientNode, fromEnd bool) TransientNode {
	if !n.IsPresent() || raw.IsTokenKind(n.rawKind()) {
		return n
	}
	first, count := b.blockOf(n)
	for i := range count {
		slot := first + i
		if fromEnd {
			slot = first + count - 1 - i
		}
		child := b.slotHandle(slot)
		if !child.IsPresent() || (child.rawKind() == cst.LIST && b.ListLen(child) == 0) {
			continue
		}
		if token := b.edgeToken(child, fromEnd); token.IsPresent() {
			return token
		}
	}
	panic("cst: failed to find an edge token") //nolint:forbidigo // unreachable: every node the parser builds holds a token, a missing token included
}

// Slots yields every child slot of a transient node that is not a list, in slot order, absent slots
// as the zero TransientNode.
func (b *Builder) Slots(n TransientNode) iter.Seq[TransientNode] {
	return func(yield func(TransientNode) bool) {
		if !n.IsPresent() || raw.IsTokenKind(n.rawKind()) || n.rawKind() == cst.LIST {
			return
		}
		for i := range int(slotCounts[n.rawKind()]) {
			if !yield(b.child(n, i)) {
				return
			}
		}
	}
}
