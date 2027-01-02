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

// Package build builds the cst.Unit of a source file. Only the parser imports it: a depguard
// rule in every lint configuration denies it to other packages, and the storage format it writes
// is in cst/internal/raw, which only packages under cst can import. Every other package reads a
// finished cst.Unit through package cst.
package build

//go:generate ../../tree-gen -config ../nodes.json -template ../../compiler-tools/tree-gen/templates/cst-builder.go.tmpl -output accessors_gen.go

import (
	"fmt"
	"math"
	"slices"

	"github.com/ballerina-nutcracker/ballerina/cst"
	"github.com/ballerina-nutcracker/ballerina/cst/internal/raw"
)

// TransientNode is a handle to a token, node or list that the lexer and parser hold while they
// build the tree. It is one machine word: the index of an entry of the builder, plus a copy of the
// entry's kind and flag bits as they were when the handle was made, so that Kind, IsPresent,
// IsToken, IsMissing and HasDiagnostics read nothing but the handle. Everything else is read
// through the Builder. The zero TransientNode is an absent slot.
//
// A token, node or list is written to the builder's entry array when it is created, and is never
// moved. A parent names its children in a block of the child table. Two values need no entry
// until they are placed in a parent: a missing token and an empty list are fully described by
// their handle.
type TransientNode struct {
	// check is empty unless the package is built with the handlecheck tag.
	check checkData
	// v packs, from the low bits: the 16 flag bits of raw.Entry (bit 14 is handleStored), the
	// kind, and the entry reference, one more than the entry's index, or 0 when the handle has no
	// entry.
	v uint64
}

const (
	// handleStored is set in a handle that was read back from a slot of a stored parent, through
	// a Builder getter or ListAt. Replace finds its target by such a handle. A handle without it
	// is the value an operation returned, and reads a zero-full entry as it was before it was
	// placed.
	handleStored uint16 = 1 << 14
	// entryPlaced is set in an entry that a slot names. An entry is in at most one slot: placing
	// it again places a copy.
	entryPlaced uint16 = 1 << 14
	// sharedBlock is set in the block index of a node or list whose block another entry has too.
	sharedBlock uint32 = 1 << 31
	// emptyBlock is the block of a list without elements: the count before it is 0.
	emptyBlock uint32 = 1
)

func makeHandle(ref uint32, kind, bits uint16) TransientNode {
	return TransientNode{v: uint64(ref)<<32 | uint64(kind)<<16 | uint64(bits)}
}

func (n TransientNode) rawKind() cst.SyntaxKind { return cst.SyntaxKind(uint16(n.v >> 16)) } //nolint:gosec // the kind field
func (n TransientNode) flags() uint16           { return uint16(n.v) }                       //nolint:gosec // the flag field
func (n TransientNode) ref() uint32             { return uint32(n.v >> 32) }                 //nolint:gosec // the reference field
func (n TransientNode) isStored() bool          { return n.flags()&handleStored != 0 }

// Kind returns the kind of a transient node, or NONE for the zero TransientNode.
func (n TransientNode) Kind() cst.SyntaxKind {
	if !n.IsPresent() {
		return cst.NONE
	}
	return n.rawKind()
}

// IsPresent reports whether n is a node rather than an absent slot.
func (n TransientNode) IsPresent() bool {
	return n.flags()&raw.BitValid != 0
}

// IsToken reports whether n is a token.
func (n TransientNode) IsToken() bool {
	return n.IsPresent() && raw.IsTokenKind(n.rawKind())
}

// IsMissing reports whether n is a token the parser inserted.
func (n TransientNode) IsMissing() bool {
	return n.IsToken() && n.flags()&raw.BitMissing != 0
}

// HasDiagnostics reports whether n or a descendant, skipped tokens included, has a diagnostic.
func (n TransientNode) HasDiagnostics() bool {
	return n.flags()&raw.BitSubtreeDiag != 0
}

func (n TransientNode) isZeroFull() bool {
	return n.flags()&raw.BitZeroFull != 0
}

// LeadingWidth returns, for a token, the bytes of its leading minutiae, skipped tokens included.
func (b *Builder) LeadingWidth(n TransientNode) int {
	v := b.load(n)
	return int(v.leading)
}

// TrailingWidth returns, for a token, the bytes of its trailing minutiae, skipped tokens
// included.
func (b *Builder) TrailingWidth(n TransientNode) int {
	v := b.load(n)
	return int(v.trailing)
}

// entry is a stored token, node or list.
type entry struct {
	kind uint16
	bits uint16 // the bits of raw.Entry, plus entryPlaced
	// a is, for a node or list, the index in kids of its block, with sharedBlock; the count of a
	// list is the word before its block. For a token it is the index of its skippedLists, plus
	// one, or 0.
	a uint32
	// start and end are the text range. A zero-full entry has both at its position once it is
	// placed.
	start, end uint32
	// fullStart and fullEnd are the range with minutiae. A zero-full entry keeps in fullStart the
	// offset it was created with, which a handle that is not stored reads as its position.
	fullStart, fullEnd uint32
}

func (e *entry) block() uint32 { return e.a &^ sharedBlock }

// value is an entry in full, as the edit operations read and write it.
type value struct {
	kind cst.SyntaxKind
	bits uint16
	// a is, for a node or list, the index in kids of its block.
	a     uint32
	count uint32 // list: number of elements
	// start and end are the strict range; fullStart and fullEnd the range with minutiae.
	start, end         uint32
	fullStart, fullEnd uint32
	leading, trailing  uint32 // token: minutiae widths, skipped tokens included
	diags              int32  // newest of the own pending diagnostics, plus one; 0 when none
	skipped            int32  // token: index of its skippedLists, plus one; 0 when none
	// ref is the reference of the entry the value was loaded from, or 0.
	ref uint32
}

func (n *value) IsPresent() bool { return n.bits&raw.BitValid != 0 }
func (n *value) IsMissing() bool {
	return n.IsPresent() && raw.IsTokenKind(n.kind) && n.bits&raw.BitMissing != 0
}
func (n *value) HasDiagnostics() bool { return n.bits&raw.BitSubtreeDiag != 0 }
func (n *value) isZeroFull() bool     { return n.bits&raw.BitZeroFull != 0 }

func (n *value) childCount() uint32 {
	if n.kind == cst.LIST {
		return n.count
	}
	return raw.SlotCount(n.bits & raw.SlotMask)
}

// pendingDiagnostic is a diagnostic of an entry, in a list per entry. A list is its newest
// record, and each record links to the one added before it: appending adds one record, and lists
// share their older records, which never change.
type pendingDiagnostic struct {
	diagnostic raw.Diagnostic
	prev       int32
}

// pendingSkipped is a skipped token in a list of the token it is attached to.
type pendingSkipped struct {
	kind       cst.SyntaxKind
	trailing   bool
	start, end uint32
	// fullStart and fullEnd extend the text range by the token's own minutiae.
	fullStart, fullEnd uint32
	// flagged is set when the token had diagnostics before it was skipped, its own or those of
	// the skipped tokens in its minutiae, which become records of their own.
	flagged bool
	diags   int32
	// next links the record to the one after it in a leading list, or to the one before it in a
	// trailing list.
	next int32
}

// skippedLists holds the pending skipped tokens of a token: lead links its leading records oldest
// first and trail its trailing records newest first, so that adding records on either side adds
// only them. Lists share their records, which never change once linked.
type skippedLists struct{ lead, trail int32 }

// Builder builds the cst.Unit of one source file.
type Builder struct {
	fileName string
	source   string
	// entries holds every token, node and list in the order they were created. An entry is not
	// moved; Finish copies the ones the root reaches into the layout of the unit.
	entries []entry
	// kids holds the blocks: the entry references of the present children of a node in slot
	// order, or of the elements of a list, 0 for an absent element, after a word with their
	// count. kids[0] is the count of emptyBlock.
	kids []uint32
	// slots counts the block members written, which bounds the entries of the unit.
	slots int

	pendingDiags   []pendingDiagnostic
	pendingSkipped []pendingSkipped
	skippedSets    []skippedLists

	// diagRows holds the diagnostic list of each entry that has one, sorted by entry reference:
	// entries are only appended.
	diagRows []storedRow

	// free holds the slices returned by Release, for Scratch to hand out again.
	free [][]TransientNode
}

// storedRow is a side row of an entry.
type storedRow struct {
	id   uint32
	head int32
}

const (
	// bytesPerEntry is the length of the source for which NewBuilder makes room for one entry. Without license headers,
	// half of the corpus files have 2.2 bytes or more for an entry, and 90% have 1.6 or more.
	bytesPerEntry = 2
	// maxInitialEntries bounds the memory that a large file with few entries wastes, such as one long string. The
	// two arrays then take 7 MiB.
	maxInitialEntries = 1 << 18
)

// NewBuilder returns a builder for the syntax tree of source, registered as fileName.
func NewBuilder(fileName, source string) *Builder {
	if len(source) > math.MaxUint32 {
		panic(fmt.Sprintf("cst: %s is 4 GiB or larger; offsets are 32-bit", fileName)) //nolint:forbidigo // a precondition: 32-bit offsets cannot address such a source, and no caller can recover
	}
	entries := min(len(source)/bytesPerEntry, maxInitialEntries)
	return &Builder{
		fileName: fileName,
		source:   source,
		entries:  make([]entry, 0, entries),
		kids:     make([]uint32, 1, entries+1),
	}
}

// Token returns a token whose text range is [start, end), with the given minutiae widths.
func (b *Builder) Token(kind cst.SyntaxKind, start, end, leadingWidth, trailingWidth int) TransientNode {
	e := entry{
		kind:      uint16(kind),
		bits:      raw.BitValid,
		start:     sourceOffset(start),
		end:       sourceOffset(end),
		fullStart: sourceOffset(start - leadingWidth),
		fullEnd:   sourceOffset(end + trailingWidth),
	}
	if e.fullStart == e.fullEnd {
		e.bits |= raw.BitZeroFull
	}
	return b.appendEntry(e)
}

// appendEntry stores e and returns the handle of the value it holds.
func (b *Builder) appendEntry(e entry) TransientNode {
	b.entries = append(b.entries, e)
	return b.stamp(makeHandle(raw.TableIndex(len(b.entries)), e.kind, e.bits), 0)
}

// MissingToken returns a token the parser inserted. It covers no source byte, and has no entry
// until it is placed.
func (b *Builder) MissingToken(kind cst.SyntaxKind) TransientNode {
	return b.stamp(makeHandle(0, uint16(kind), raw.BitValid|raw.BitMissing|raw.BitZeroFull), 0)
}

// List returns a list of elements. It copies them; the caller may reuse the slice.
func (b *Builder) List(elements []TransientNode) TransientNode {
	b.kids = append(b.kids, raw.TableIndex(len(elements)))
	e := entry{kind: uint16(cst.LIST), bits: raw.BitValid, a: raw.TableIndex(len(b.kids))}
	b.storeBlock(&e, elements, true)
	return b.appendEntry(e)
}

// EmptyList returns a list with no elements. It has no entry until it is placed.
func (b *Builder) EmptyList() TransientNode {
	return b.stamp(makeHandle(0, uint16(cst.LIST), raw.BitValid|raw.BitZeroFull), 0)
}

// node returns a node of kind with the given slots; slots past the end are absent.
func (b *Builder) node(kind cst.SyntaxKind, typ cst.NodeType, slots ...TransientNode) TransientNode {
	assertKind(kind, typ)
	e := entry{kind: uint16(kind), bits: raw.BitValid, a: raw.TableIndex(len(b.kids))}
	b.storeBlock(&e, slots, false)
	return b.appendEntry(e)
}

// storeBlock places the members of the block of parent, which starts at the end of kids,
// positions the zero-full ones, and derives the ranges and flags of parent from them. An absent
// member takes a word of a list block and none of a node block; a present member of a node block
// sets its bit of the slot mask.
func (b *Builder) storeBlock(parent *entry, block []TransientNode, list bool) {
	base := len(b.kids)
	if cap(b.kids)-base < len(block) {
		b.kids = slices.Grow(b.kids, len(block))
	}
	kids := b.kids[:base+len(block)]
	entries := b.entries
	next := base
	bits := parent.bits
	// last is the reference of the last member placed that covers a source byte, or 0.
	last := uint32(0)
	for i, member := range block {
		flags := member.flags()
		if flags&raw.BitValid == 0 {
			if list {
				kids[next] = 0
				next++
			}
			continue
		}
		b.verify(member)
		if !list {
			bits |= 1 << i
		}
		bits |= flags & raw.BitSubtreeDiag
		ref := member.ref()
		if flags&raw.BitZeroFull == 0 {
			e := &entries[ref-1]
			if e.bits&entryPlaced != 0 {
				ref = b.put(b.load(member)).ref()
				entries = b.entries
				e = &entries[ref-1]
			}
			e.bits |= entryPlaced
			if last == 0 {
				parent.start, parent.fullStart = e.start, e.fullStart
				// The zero-full members before the first that covers a source byte start
				// where it starts.
				for _, zero := range kids[base:next] {
					if zero != 0 {
						b.positionEntry(zero, e.fullStart)
					}
				}
			}
			last = ref
		} else {
			ref = b.place(member)
			entries = b.entries
			if last != 0 {
				// A block that is zero-full as a whole is placed with its parent instead.
				b.positionEntry(ref, entries[last-1].fullEnd)
			}
		}
		kids[next] = ref
		next++
	}
	if last == 0 {
		bits |= raw.BitZeroFull
	} else {
		e := &entries[last-1]
		parent.end, parent.fullEnd = e.end, e.fullEnd
	}
	parent.bits = bits
	b.kids = kids[:next]
	b.slots += next - base
}

// place returns the reference of the entry that a slot names for member, which is present: the
// entry of member, a new one when member has none, or a copy when the entry is in a slot already.
func (b *Builder) place(member TransientNode) uint32 {
	ref := member.ref()
	if ref == 0 {
		e := entry{kind: uint16(member.rawKind()), bits: member.flags() | entryPlaced}
		if member.rawKind() == cst.LIST {
			e.a = emptyBlock
		}
		b.entries = append(b.entries, e)
		return raw.TableIndex(len(b.entries))
	}
	e := &b.entries[ref-1]
	if e.bits&entryPlaced != 0 {
		ref = b.put(b.load(member)).ref()
		e = &b.entries[ref-1]
	}
	e.bits |= entryPlaced
	return ref
}

// positionEntry places a zero-full entry and its descendants, which are zero-full too, at offset.
func (b *Builder) positionEntry(ref, offset uint32) {
	e := &b.entries[ref-1]
	e.start, e.end = offset, offset
	if !raw.IsTokenKind(e.kind) {
		b.positionBlock(e.block(), b.childCountOf(e), offset)
	}
}

func (b *Builder) positionBlock(first, count, offset uint32) {
	for _, ref := range b.kids[first : first+count] {
		if ref != 0 {
			b.positionEntry(ref, offset)
		}
	}
}

func (b *Builder) childCountOf(e *entry) uint32 {
	if cst.SyntaxKind(e.kind) == cst.LIST {
		return b.kids[e.block()-1]
	}
	return raw.SlotCount(e.bits & raw.SlotMask)
}

// load returns the value a handle stands for.
func (b *Builder) load(n TransientNode) value {
	b.verify(n)
	return b.view(n)
}

func (b *Builder) view(n TransientNode) value {
	if !n.IsPresent() {
		return value{bits: n.flags() &^ handleStored}
	}
	ref := n.ref()
	if ref == 0 {
		v := value{kind: n.rawKind(), bits: n.flags()}
		if v.kind == cst.LIST {
			v.a = emptyBlock
		}
		return v
	}
	e := &b.entries[ref-1]
	v := value{
		kind: cst.SyntaxKind(e.kind), bits: e.bits &^ entryPlaced, ref: ref,
		start: e.start, end: e.end, fullStart: e.fullStart, fullEnd: e.fullEnd,
	}
	if v.bits&raw.BitZeroFull != 0 {
		at := e.fullStart
		if n.isStored() {
			at = e.start
		}
		v.start, v.end, v.fullStart, v.fullEnd = at, at, at, at
	}
	if v.bits&raw.BitOwnDiag != 0 {
		v.diags = rowHead(b.diagRows, ref)
	}
	switch {
	case raw.IsTokenKind(e.kind):
		v.leading, v.trailing = v.start-v.fullStart, v.fullEnd-v.end
		v.skipped = int32(e.a) //nolint:gosec // a record reference, below 2^31
	case v.kind == cst.LIST:
		v.a = e.block()
		v.count = b.kids[v.a-1]
	default:
		v.a = e.block()
	}
	return v
}

// put stores v as a new entry and returns its handle. The entry v was loaded from is unchanged;
// a node or list shares its block with it.
func (b *Builder) put(v value) TransientNode {
	if !v.IsPresent() {
		return TransientNode{v: uint64(v.bits)}
	}
	e := entry{kind: uint16(v.kind), bits: v.bits, start: v.start, end: v.end, fullStart: v.fullStart, fullEnd: v.fullEnd}
	if v.isZeroFull() {
		e.end, e.fullStart, e.fullEnd = v.start, v.start, v.start
	}
	if raw.IsTokenKind(v.kind) {
		e.a = uint32(v.skipped) //nolint:gosec // a record reference, never negative
	} else {
		e.a = v.a | sharedBlock
		if v.ref != 0 {
			b.entries[v.ref-1].a |= sharedBlock
		}
	}
	if v.diags != 0 {
		b.diagRows = append(b.diagRows, storedRow{id: raw.TableIndex(len(b.entries) + 1), head: v.diags})
	}
	return b.appendEntry(e)
}

// Finish returns the unit of the tree under root. The builder must not be used afterwards.
func (b *Builder) Finish(root TransientNode) *cst.Unit {
	t := b.finishTables(root)
	return cst.NewUnit(&t)
}

// finishTables returns the tables of the unit: it copies the entries that root reaches into one
// array in which the present children of a node, and the elements of a list, are adjacent,
// and root is last. Entries the parser abandoned are left behind. It resets
// the builder.
func (b *Builder) finishTables(root TransientNode) raw.Tables {
	t := raw.Tables{FileName: b.fileName, Source: b.source}
	if !root.IsPresent() {
		t.Entries = []raw.Entry{{}}
		*b = Builder{}
		return t
	}
	ref := b.place(root)
	if root.isZeroFull() {
		b.positionEntry(ref, 0)
	}
	c := compactor{b: b, t: &t, out: make([]raw.Entry, b.slots+1)}
	c.run(ref)
	t.Skipped = exactCopy(t.Skipped)
	*b = Builder{}
	return t
}

// maxSlackDiv bounds the unused part of the entry array that a unit keeps: one part in
// maxSlackDiv of its length. Beyond that Finish copies the entries to an array of their length.
const maxSlackDiv = 32

// compactor copies the entries the root reaches into the tables of the unit. It fills out from
// the end: the root is the last entry, and the block of an entry is put below everything placed
// so far, the blocks of its last members first. A subtree is therefore one run of entries, and
// every entry is read once.
type compactor struct {
	b   *Builder
	t   *raw.Tables
	out []raw.Entry
	// low is the index of the lowest entry of out that is filled.
	low uint32
	// placed maps a shared block to its index in out. A block without members has the index of the block after it, so
	// it is not in the map.
	placed map[uint32]uint32
	// The side rows of the copied entries, by index in out.
	diagRuns, skippedRuns []runAt
	widths                []widthsAt
}

type runAt struct {
	at   uint32
	span raw.Span
}

type widthsAt struct {
	at     uint32
	widths raw.TokenWidths
}

func (c *compactor) run(root uint32) {
	b, out := c.b, c.out
	entries, kids := b.entries, b.kids
	low := raw.TableIndex(len(out) - 1)
	// todo holds the indexes in out of the nodes and lists whose blocks are still to be copied.
	// Until then the entry in out has the index in kids of its block.
	todo := make([]uint32, 0, 128)
	// The root is copied as the one member of a block of its own.
	block := []uint32{root}
	for {
		var rows bool
		todo, rows = copyBlock(out[low:low+uint32(len(block))], block, entries, low, todo) //nolint:gosec // a block length
		if rows {
			c.copyRows(block, low)
		}
		// Take the next block that is not in out yet.
		for {
			if len(todo) == 0 {
				c.low = low
				c.finish()
				return
			}
			r := &out[todo[len(todo)-1]]
			todo = todo[:len(todo)-1]
			first := r.A &^ sharedBlock
			shared := r.A != first
			count := raw.SlotCount(r.Bits & raw.SlotMask)
			if cst.SyntaxKind(r.Kind) == cst.LIST {
				count = kids[first-1]
				r.End = count
			}
			if shared && count != 0 {
				if at, ok := c.placed[first]; ok {
					r.A = at
					continue
				}
				if c.placed == nil {
					c.placed = map[uint32]uint32{}
				}
				c.placed[first] = low - count
			}
			low -= count
			r.A = low
			if count != 0 {
				block = kids[first : first+count]
				break
			}
		}
	}
}

// copyBlock writes the entries a block names to dst, which has the length of the block and is at
// index low of the entries of the unit. A node or list is left with the index in kids of its
// block, and its index is appended to todo. copyBlock reports whether the block has members with
// side rows, which copyRows completes.
func copyBlock(dst []raw.Entry, block []uint32, entries []entry, low uint32, todo []uint32) ([]uint32, bool) {
	rows := false
	for i, ref := range block {
		r := &dst[i]
		if ref == 0 {
			r.Kind = uint16(cst.NONE)
			continue
		}
		e := &entries[ref-1]
		kind, bits := e.kind, e.bits&^entryPlaced
		r.Kind, r.Bits, r.Start, r.End = kind, bits, e.start, e.end
		if raw.IsTokenKind(kind) {
			leading, trailing := e.start-e.fullStart, e.fullEnd-e.end
			r.A = leading<<raw.TrailingBits | trailing
			if bits&(raw.BitZeroFull|raw.BitOwnDiag) != 0 || e.a != 0 || leading > raw.MaxLeading || trailing > raw.MaxTrailing {
				rows = true
			}
			continue
		}
		r.A = e.a
		todo = append(todo, low+uint32(i)) //nolint:gosec // an index of out
		if bits&raw.BitOwnDiag != 0 {
			rows = true
		}
	}
	return todo, rows
}

// copyRows completes the copies at low of the members of block that have side rows: a token with
// minutiae that do not fit its entry, skipped tokens, diagnostics or no width, and a node or list
// with diagnostics.
func (c *compactor) copyRows(block []uint32, low uint32) {
	b := c.b
	for i, ref := range block {
		if ref == 0 {
			continue
		}
		e := &b.entries[ref-1]
		at := low + uint32(i) //nolint:gosec // an index of out
		if raw.IsTokenKind(e.kind) {
			r := &c.out[at]
			r.A = 0
			if e.bits&raw.BitZeroFull == 0 {
				leading, trailing := e.start-e.fullStart, e.fullEnd-e.end
				if leading > raw.MaxLeading || trailing > raw.MaxTrailing {
					r.Bits |= raw.BitOverflow
					c.widths = append(c.widths, widthsAt{at, raw.TokenWidths{Leading: leading, Trailing: trailing}})
				} else {
					r.A = leading<<raw.TrailingBits | trailing
				}
			}
			if e.a != 0 {
				c.copySkipped(e.a, at)
			}
		}
		if e.bits&raw.BitOwnDiag != 0 {
			c.diagRuns = append(c.diagRuns, runAt{at, b.compactDiagnostics(c.t, rowHead(b.diagRows, ref))})
		}
	}
}

func (c *compactor) copySkipped(list, at uint32) {
	b, t := c.b, c.t
	start := raw.TableIndex(len(t.Skipped))
	b.eachSkipped(int32(list), true, true, func(r int32) { //nolint:gosec // a record reference, below 2^31
		p := b.pendingSkipped[r-1]
		t.Skipped = append(t.Skipped, raw.SkippedToken{
			Kind: uint16(p.kind), Trailing: p.trailing, Start: p.start, End: p.end,
			FullStart: p.fullStart, FullEnd: p.fullEnd, Flagged: p.flagged, Diags: b.compactDiagnostics(t, p.diags),
		})
	})
	c.skippedRuns = append(c.skippedRuns, runAt{at, raw.Span{Start: start, Len: raw.TableIndex(len(t.Skipped)) - start}})
}

// finish hands the filled part of out to the tables. The entries below low were reserved for
// members the root does not reach: when they are few the unit keeps them as slack, otherwise the
// entries are copied to an array of their length. Either way the indexes move down by low.
func (c *compactor) finish() {
	t, low := c.t, c.low
	used := c.out[low:]
	if low != 0 {
		if int(low) > len(used)/maxSlackDiv {
			used = make([]raw.Entry, len(used))
			copy(used, c.out[low:])
		}
		for i := range used {
			if e := &used[i]; e.Bits&raw.BitValid != 0 && !raw.IsTokenKind(e.Kind) {
				e.A -= low
			}
		}
	}
	t.Entries = used
	if len(c.widths) != 0 {
		t.Widths = make(map[uint32]raw.TokenWidths, len(c.widths))
		for _, w := range c.widths {
			t.Widths[w.at-low] = w.widths
		}
	}
	if len(c.diagRuns) != 0 {
		t.DiagRuns = make(map[uint32]raw.Span, len(c.diagRuns))
		for _, r := range c.diagRuns {
			t.DiagRuns[r.at-low] = r.span
		}
	}
	if len(c.skippedRuns) != 0 {
		t.SkippedRuns = make(map[uint32]raw.Span, len(c.skippedRuns))
		for _, r := range c.skippedRuns {
			t.SkippedRuns[r.at-low] = r.span
		}
	}
}

// exactCopy returns s in a backing array of its own length, so that the slack left by growing s
// is not retained; it returns nil for an empty s.
func exactCopy[T any](s []T) []T {
	if len(s) == 0 {
		return nil
	}
	exact := make([]T, len(s))
	copy(exact, s)
	return exact
}

// compactDiagnostics copies a pending list into one run of the diagnostic table of t, oldest
// first.
func (b *Builder) compactDiagnostics(t *raw.Tables, newest int32) raw.Span {
	start := raw.TableIndex(len(t.Diags))
	for d := newest; d != 0; d = b.pendingDiags[d-1].prev {
		t.Diags = append(t.Diags, b.pendingDiags[d-1].diagnostic)
	}
	slices.Reverse(t.Diags[start:])
	return raw.Span{Start: start, Len: raw.TableIndex(len(t.Diags)) - start}
}

// sourceOffset converts an offset into, or a width within, the source of a builder, which
// NewBuilder keeps below 4 GiB.
func sourceOffset(i int) uint32 {
	return uint32(i) //nolint:gosec // bounded by the source length, which NewBuilder checks against 4 GiB
}

// recordRef converts the length of a pending-record table into a record reference, one more than
// the record's index. The tables are bounded as raw.TableIndex explains, here below 2^31.
func recordRef(n int) int32 {
	if n <= 0 || n > math.MaxInt32 {
		panic("cst: record reference out of the 31-bit range") //nolint:forbidigo // unreachable: see raw.TableIndex
	}
	return int32(n)
}
