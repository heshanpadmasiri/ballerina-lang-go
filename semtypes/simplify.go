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

import "slices"

// maxSimplifyPaths bounds the work Simplify does for one basic type. A type with more paths is left as it is.
const maxSimplifyPaths = 64

// Simplify returns a type that has the same values as t, without the parts of the representation that hold no value.
//
// Diff and Intersect keep such parts: (int[]|int) - int[] still has the list basic type, with a path that is empty. Code
// that looks at the basic types or the atoms of a type, rather than testing subtyping, then sees int[] in it. Simplify
// drops the empty paths, the negative atoms that exclude nothing, and the negative atoms that only restrict one
// immutable member, for which it restricts the type of that member instead.
func Simplify(cx Context, t SemType) SemType {
	if t.some() == 0 {
		return t
	}
	result := t.all().semType()
	changed := false
	for code := btNil; code.Code() < valueTypeCount; code++ {
		if t.some()&(1<<code.Code()) == 0 {
			continue
		}
		data := getComplexSubtypeData(t, code)
		part := createBasicSemType(code, data)
		if b, ok := data.(bdd); ok {
			if simplified, ok := simplifyBdd(cx, code, b); ok {
				part = simplified
				changed = true
			}
		}
		result = Union(result, part)
	}
	if !changed || t.some()>>valueTypeCount != 0 || t.all()>>valueTypeCount != 0 {
		return t
	}
	return result
}

// simplifyBdd returns the simplified type for b, and false if b is already simple or has too many paths.
func simplifyBdd(cx Context, code basicTypeCode, b bdd) (SemType, bool) {
	if isNothing(b) {
		return Never, true
	}
	if !hasNegativeOrCombinedPath(b) || countBddPaths(b, maxSimplifyPaths) >= maxSimplifyPaths {
		return SemType{}, false
	}
	var paths []bddPath
	bddPaths(b, &paths, bddPathFrom())
	result := Never
	changed := false
	for _, path := range paths {
		if IsEmpty(cx, createBasicSemType(code, path.bdd)) {
			changed = true
			continue
		}
		simplified, pathChanged := simplifyPath(cx, code, path)
		changed = changed || pathChanged
		result = Union(result, createBasicSemType(code, simplified))
	}
	return result, changed
}

func simplifyPath(cx Context, code basicTypeCode, path bddPath) (bdd, bool) {
	pos := intersectAtoms(path.pos)
	canRestrict := (code == btList || code == btMapping) && len(path.pos) > 0
	var kept []atom
	for _, neg := range path.neg {
		if IsEmpty(cx, createBasicSemType(code, bddIntersect(pos, bddAtom(neg)))) {
			continue
		}
		kept = append(kept, neg)
	}
	changed := len(kept) != len(path.neg)
	posAtoms := path.pos
	var result bdd = bddAll()
	for _, neg := range kept {
		if canRestrict {
			if restricted, ok := restrictSoleMember(cx, code, posAtoms, neg); ok {
				posAtoms = []atom{restricted}
				changed = true
				continue
			}
		}
		result = bddDiff(result, bddAtom(neg))
	}
	return bddIntersect(result, intersectAtoms(posAtoms)), changed
}

// restrictSoleMember returns an atom for the intersection of pos without the values of neg, if all those values differ
// from neg in the same immutable member.
func restrictSoleMember(cx Context, code basicTypeCode, pos []atom, neg atom) (atom, bool) {
	if code == btList {
		atoms := make([]*ListAtomicType, len(pos))
		for i, a := range pos {
			atoms[i] = cx.ListAtomType(a)
		}
		_, combined, ok := intersectListAtoms(cx.Env(), atoms)
		if !ok {
			return nil, false
		}
		return restrictSoleListMember(cx, combined, cx.ListAtomType(neg))
	}
	atoms := make([]*MappingAtomicType, len(pos))
	for i, a := range pos {
		atoms[i] = cx.MappingAtomType(a)
	}
	_, combined, ok := intersectMappingAtoms(cx.Env(), atoms)
	if !ok {
		return nil, false
	}
	return restrictSoleMappingMember(cx, combined, cx.MappingAtomType(neg))
}

func restrictSoleListMember(cx Context, pos ListAtomicType, neg *ListAtomicType) (atom, bool) {
	n := pos.members.FixedLength
	if n != len(pos.members.initial) || neg.members.FixedLength > n || !IsSubtype(cx, pos.rest, neg.rest) {
		return nil, false
	}
	index := -1
	for i := range n {
		if IsSubtype(cx, pos.members.initial[i], listMemberAt(neg.members, neg.rest, i)) {
			continue
		}
		if index >= 0 {
			return nil, false
		}
		index = i
	}
	if index < 0 {
		return nil, false
	}
	restricted, ok := immutableCellDiff(cx, pos.members.initial[index], listMemberAt(neg.members, neg.rest, index))
	if !ok {
		return nil, false
	}
	members := slices.Clone(pos.members.initial)
	members[index] = restricted
	return cx.Env().listAtom(&ListAtomicType{members: fixedLengthArrayFrom(members, n), rest: pos.rest}), true
}

func restrictSoleMappingMember(cx Context, pos, neg *MappingAtomicType) (atom, bool) {
	if !IsSubtype(cx, pos.rest, neg.rest) {
		return nil, false
	}
	var sole fieldPair
	found := false
	for pair := range newFieldPairs(pos, neg) {
		if IsSubtype(cx, pair.Type1, pair.Type2) {
			continue
		}
		if found {
			return nil, false
		}
		sole = pair
		found = true
	}
	if !found {
		return nil, false
	}
	restricted, ok := immutableCellDiff(cx, sole.Type1, sole.Type2)
	if !ok {
		return nil, false
	}
	var atomic MappingAtomicType
	if sole.Index1 < 0 {
		atomic = insertField(*pos, sole.Name, restricted)
	} else {
		types := slices.Clone(pos.types)
		types[sole.Index1] = restricted
		atomic = mappingAtomicTypeFrom(pos.names, types, pos.rest)
	}
	return cx.Env().mappingAtom(&atomic), true
}

// immutableCellDiff is c1 without the values of c2, if c1 is immutable. The difference of mutable cells is not a cell of
// the difference: what an (int|string) member holds can change, so excluding int members says nothing about its value.
func immutableCellDiff(cx Context, c1, c2 SemType) (SemType, bool) {
	if CellMut(c1) != CellMutabilityNone {
		return SemType{}, false
	}
	return roCellContaining(cx.Env(), Diff(cellInner(c1), cellInner(c2))), true
}

// IncludeExcludedShapes returns t together with every mutable list and mapping that Diff removed from it. Diff removes a
// mutable list by what it can be changed to hold, so (int|string)[] - int[] has no int[] value, but it does have a list that
// holds [1, 2] and is equal to the int[] value [1, 2].
func IncludeExcludedShapes(cx Context, t SemType) SemType {
	if t.some() == 0 {
		return t
	}
	result := t
	for _, code := range []basicTypeCode{btList, btMapping} {
		b, ok := subtypeDataAt(t, code).(bdd)
		if !ok {
			continue
		}
		if countBddPaths(b, maxSimplifyPaths) >= maxSimplifyPaths {
			return Union(result, basicTypeBitSet(1<<code.Code()).semType())
		}
		var paths []bddPath
		bddPaths(b, &paths, bddPathFrom())
		for _, path := range paths {
			pos := createBasicSemType(code, intersectAtoms(path.pos))
			if len(path.neg) > 0 && !IsSubtype(cx, pos, ValReadonly) {
				result = Union(result, pos)
			}
		}
	}
	return result
}

func intersectAtoms(atoms []atom) bdd {
	var result bdd = bddAll()
	for _, a := range atoms {
		result = bddIntersect(result, bddAtom(a))
	}
	return result
}

// hasNegativeOrCombinedPath reports whether a path of b can be empty or have a negative atom.
func hasNegativeOrCombinedPath(b bdd) bool {
	node, ok := b.(bddNode)
	if !ok {
		return false
	}
	return !isAll(node.left()) || !isNothing(node.right()) || hasNegativeOrCombinedPath(node.middle())
}

// countBddPaths counts the paths of b, and stops at limit.
func countBddPaths(b bdd, limit int) int {
	node, ok := b.(bddNode)
	if !ok {
		if isAll(b) {
			return 1
		}
		return 0
	}
	count := 0
	for _, child := range []bdd{node.left(), node.middle(), node.right()} {
		if count >= limit {
			break
		}
		count += countBddPaths(child, limit-count)
	}
	return count
}
