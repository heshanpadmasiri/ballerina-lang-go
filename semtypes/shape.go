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

package semtypes

import (
	"math"
	"math/bits"
	"slices"
)

// Shape is a value as a type sees it. A mutable member is known only by its inherent type, and an immutable member by
// its value.
type Shape interface {
	// InherentType returns a type the value belongs to. When the value has no immutable member, the value belongs to
	// exactly the supertypes of it.
	InherentType() SemType
	// Members returns the members of a value with an immutable member. ok is false for any other value.
	Members(cx Context) (members ShapeMembers, ok bool)
}

// ShapeMembers gives the members of a list, table, mapping, error or object.
type ShapeMembers struct {
	// BasicType is the basic type of the value: List, Table, Mapping, Error or Object.
	BasicType SemType
	// List holds the members of a list, or the members of the tuple that stands for a table. All are immutable.
	List ListShape
	// Mapping holds the members of a mapping, an error detail or an object.
	Mapping MappingShape
}

// ListShape gives the members of a list.
type ListShape struct {
	Length int
	Get    func(index int) Shape
}

// MappingShape gives the members of a mapping.
type MappingShape struct {
	// Atomic has the cell of every member. An immutable cell gives no more than the declared type of the member.
	Atomic *MappingAtomicType
	// Immutable is set when every cell is immutable, whatever Atomic says.
	Immutable bool
	// Names are the names of the members the value has.
	Names []string
	// Get returns the value of the member name, or nil when the value has no such member.
	Get func(name string) Shape
}

// HasImmutableMember reports whether a mapping of this type has a member that cannot be assigned.
func (m *MappingAtomicType) HasImmutableMember() bool {
	immutable := func(cell SemType) bool {
		return CellMut(cell) == CellMutabilityNone && !IsNever(CellInnerVal(cell))
	}
	return slices.ContainsFunc(m.types, immutable) || immutable(m.rest)
}

// declares reports whether m has a cell of its own for the member name.
func (m *MappingAtomicType) declares(name string) bool {
	_, ok := slices.BinarySearch(m.names, name)
	return ok
}

// ShapeOfType is the shape of a value of which only the type is known.
func ShapeOfType(t SemType) Shape {
	return typeShape{t}
}

type typeShape struct {
	ty SemType
}

func (s typeShape) InherentType() SemType {
	return s.ty
}

func (s typeShape) Members(Context) (ShapeMembers, bool) {
	return ShapeMembers{}, false
}

type rowsShape struct {
	typeShape
	rows ListShape
}

func (s *rowsShape) Members(Context) (ShapeMembers, bool) {
	return ShapeMembers{BasicType: List, List: s.rows}, true
}

// ImmutableTableMembers returns the members of a readonly table with the inherent type ty and the given rows.
func ImmutableTableMembers(cx Context, ty SemType, rows ListShape) ShapeMembers {
	tuple := []Shape{
		tableRowIndex:           &rowsShape{typeShape{tableTupleMember(cx, ty, tableRowIndex)}, rows},
		tableKeyConstraintIndex: typeShape{tableTupleMember(cx, ty, tableKeyConstraintIndex)},
		tableKeySequenceIndex:   typeShape{tableTupleMember(cx, ty, tableKeySequenceIndex)},
	}
	return ShapeMembers{BasicType: Table, List: ListShape{len(tuple), func(index int) Shape { return tuple[index] }}}
}

// objectMemberShape is the mapping that stands for a field of an object in the type of the object.
type objectMemberShape struct {
	typeShape
	value Shape
}

func (s *objectMemberShape) Members(cx Context) (ShapeMembers, bool) {
	atomic := ToMappingAtomicType(cx, s.ty)
	if atomic == nil {
		return ShapeMembers{}, false
	}
	return ShapeMembers{BasicType: Mapping, Mapping: MappingShape{
		Atomic:    atomic,
		Immutable: true,
		Get: func(name string) Shape {
			if name == "value" {
				return s.value
			}
			return typeShape{atomic.FieldInnerVal(name)}
		},
	}}, true
}

// ObjectMembers returns the members of an object of the class type ty, whose fields have the values field returns. field
// returns nil for a method. immutable is set for an object of a readonly class. ok is false when no field is immutable.
func ObjectMembers(cx Context, ty SemType, immutable bool, field func(name string) Shape) (members ShapeMembers, ok bool) {
	atomic, ok := ObjectPositiveAtom(cx, ty)
	if !ok {
		return ShapeMembers{}, false
	}
	isImmutableField := func(name string) bool {
		return CellMut(atomic.FieldCell(name)) == CellMutabilityNone && field(name) != nil
	}
	if !immutable && !slices.ContainsFunc(atomic.names, isImmutableField) {
		return ShapeMembers{}, false
	}
	return ShapeMembers{BasicType: Object, Mapping: MappingShape{
		Atomic:    atomic,
		Immutable: immutable,
		Get: func(name string) Shape {
			member := typeShape{atomic.FieldInnerVal(name)}
			if value := field(name); value != nil {
				return &objectMemberShape{member, value}
			}
			if IsNever(member.ty) {
				return nil
			}
			return member
		},
	}}, true
}

// ShapeBelongs reports whether the value v belongs to t. It is the `is` operator.
func ShapeBelongs(cx Context, v Shape, t SemType) bool {
	return (&shapeTest{cx: cx}).belongs(v, t)
}

// shapeTest answers whether values belong to types. It keeps the answers, because a value can be reached along many
// paths.
//
// An immutable value can be cyclic. A question met again on the way to its own answer is assumed to be true. Until that
// question is answered, the answers that rest on the assumption are provisional: a true answer confirms them and a false
// one drops them.
type shapeTest struct {
	cx      Context
	answers map[Shape][]*shapeAnswer
	// open is the number of questions that are not answered yet.
	open int
	// provisional has the provisional answers, in the order they were given.
	provisional []*shapeAnswer
	// restsOn is the depth of the outermost open question that the answer being worked out rests on so far.
	restsOn int
}

type shapeAnswer struct {
	value   Shape
	ty      SemType
	belongs bool
	// pending is set while the question is open.
	pending bool
	// assumed is set when another answer rests on this question.
	assumed bool
	// depth is the number of questions that were open when this one was asked.
	depth int
	// restsOn is the depth of the outermost question a provisional answer rests on, or restsOnNothing.
	restsOn int
}

const restsOnNothing = math.MaxInt

func (st *shapeTest) belongs(v Shape, t SemType) bool {
	if IsSubtype(st.cx, v.InherentType(), t) {
		return true
	}
	if WidenToBasicTypes(t).all()&WidenToBasicTypes(v.InherentType()).all() == 0 {
		return false
	}
	members, ok := v.Members(st.cx)
	if !ok {
		return false
	}
	for _, answer := range st.answers[v] {
		if !sameSemType(answer.ty, t) {
			continue
		}
		if answer.pending {
			answer.assumed = true
			st.restsOn = min(st.restsOn, answer.depth)
			return true
		}
		st.restsOn = min(st.restsOn, answer.restsOn)
		return answer.belongs
	}
	if st.answers == nil {
		st.answers = make(map[Shape][]*shapeAnswer)
	}
	answer := &shapeAnswer{value: v, ty: t, pending: true, depth: st.open}
	st.answers[v] = append(st.answers[v], answer)
	enclosing, firstProvisional := st.restsOn, len(st.provisional)
	st.restsOn = restsOnNothing
	st.open++
	answer.belongs = st.inBdd(v, members, subtypeDataAt(t, members.code()))
	st.open--
	st.settle(answer, firstProvisional)
	st.restsOn = min(enclosing, answer.restsOn)
	return answer.belongs
}

// settle records that answer is known. The provisional answers from first on were given while it was open.
func (st *shapeTest) settle(answer *shapeAnswer, first int) {
	answer.pending = false
	answer.restsOn = st.restsOn
	if answer.restsOn >= answer.depth {
		answer.restsOn = restsOnNothing
	}
	inner := st.provisional[first:]
	if answer.assumed && !answer.belongs {
		for _, dropped := range inner {
			st.answers[dropped.value] = slices.DeleteFunc(st.answers[dropped.value], func(a *shapeAnswer) bool { return a == dropped })
		}
		inner = nil
	}
	for _, confirmed := range inner {
		confirmed.restsOn = answer.restsOn
	}
	st.provisional = st.provisional[:first+len(inner)]
	if answer.restsOn == restsOnNothing {
		st.provisional = st.provisional[:first]
		return
	}
	st.provisional = append(st.provisional, answer)
}

func (m ShapeMembers) code() basicTypeCode {
	return basicTypeCode(bits.TrailingZeros(uint(m.BasicType.all())))
}

func (st *shapeTest) inBdd(v Shape, members ShapeMembers, data subtypeData) bool {
	node, ok := data.(bddNode)
	if !ok {
		return !isNothingSubtype(data) && !isNothingBdd(data)
	}
	if st.inBdd(v, members, node.middle()) {
		return true
	}
	if st.inAtom(v, members, node.atom()) {
		return st.inBdd(v, members, node.left())
	}
	return st.inBdd(v, members, node.right())
}

func isNothingBdd(data subtypeData) bool {
	leaf, ok := data.(*bddAllOrNothing)
	return ok && leaf.IsNothing()
}

func (st *shapeTest) inAtom(v Shape, members ShapeMembers, a atom) bool {
	switch code := members.code(); {
	case code == btList || code == btTable:
		return st.listInAtom(members.List, st.cx.ListAtomType(a))
	case !isPositiveAtom(a):
		// The type-ids of a value are those of its inherent type.
		return IsSubtype(st.cx, v.InherentType(), createBasicSemType(code, bddAtom(a)))
	default:
		return st.mappingInAtom(members.Mapping, st.cx.MappingAtomType(a))
	}
}

func (st *shapeTest) listInAtom(members ListShape, atomic *ListAtomicType) bool {
	if members.Length < atomic.FixedLength() {
		return false
	}
	for i := range members.Length {
		if !st.belongs(members.Get(i), atomic.MemberAtInnerVal(i)) {
			return false
		}
	}
	return true
}

func (st *shapeTest) mappingInAtom(v MappingShape, atomic *MappingAtomicType) bool {
	for i, name := range atomic.names {
		if !st.inCell(v, name, atomic.types[i]) {
			return false
		}
	}
	for _, name := range v.Atomic.names {
		if !atomic.declares(name) && !st.inCell(v, name, atomic.rest) {
			return false
		}
	}
	for _, name := range v.Names {
		if !atomic.declares(name) && !v.Atomic.declares(name) && !st.inCell(v, name, atomic.rest) {
			return false
		}
	}
	// No other name has a member. It may get one later when the rest cell of the value is mutable.
	return v.Immutable || CellMut(v.Atomic.rest) == CellMutabilityNone || IsSubtype(st.cx, v.Atomic.rest, atomic.rest)
}

// inCell reports whether the member name of v, which may be absent, belongs to cell.
func (st *shapeTest) inCell(v MappingShape, name string, cell SemType) bool {
	own := v.Atomic.FieldCell(name)
	if !v.Immutable && CellMut(own) != CellMutabilityNone {
		return IsSubtype(st.cx, own, cell)
	}
	if member := v.Get(name); member != nil {
		return st.belongs(member, CellInnerVal(cell))
	}
	return ContainsUndef(cellInner(cell))
}
