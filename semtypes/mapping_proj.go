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

// bddMappingMemberTypeInner returns the union over the paths of b of the type at key. accum is the type for the positive
// atoms in pos. Distinct atoms have no members, so they are left out.
func bddMappingMemberTypeInner(cx Context, b bdd, key subtypeData, pos, neg conjunctionHandle, accum SemType) SemType {
	if allOrNothing, ok := b.(*bddAllOrNothing); ok {
		switch {
		case !allOrNothing.IsAll():
			return Never
		case neg == conjunctionNil && (pos == conjunctionNil || cx.conjunctionNext(pos) == conjunctionNil):
			// Only atoms taken together can leave no value.
			return accum
		default:
			return mappingProjPathInner(cx, key, pos, neg)
		}
	}
	bn := b.(bddNode)
	saved := cx.conjunctionStackDepth()
	leftPos, rightNeg, leftAccum := andIfPositive(cx, bn.atom(), pos), andIfPositive(cx, bn.atom(), neg), accum
	if isPositiveAtom(bn.atom()) {
		leftAccum = Intersect(mappingAtomicMemberTypeInner(cx, cx.MappingAtomType(bn.atom()), key), accum)
	}
	result := Union(
		bddMappingMemberTypeInner(cx, bn.left(), key, leftPos, neg, leftAccum),
		Union(bddMappingMemberTypeInner(cx, bn.middle(), key, pos, neg, accum),
			bddMappingMemberTypeInner(cx, bn.right(), key, pos, rightNeg, accum)))
	cx.resetConjunctionStack(saved)
	return result
}

// mappingProjPathInner returns what the members at key can hold over the mappings that belong to every atom of pos and to
// no atom of neg.
func mappingProjPathInner(cx Context, key subtypeData, pos conjunctionHandle, neg conjunctionHandle) SemType {
	combined, ok := mappingIntersectAtoms(cx, pos)
	if !ok {
		return Never
	}
	return mappingProjExcludeInner(cx, key, combined, neg, Never)
}

// mappingProjExcludeInner follows mappingInhabited. A mapping is outside an excluded atom because of one member, so the
// atom is taken out of one member at a time, cell from cell. When the rest cells differ, a name no atom declares can be
// that member, and then the atom restricts no other.
//
// The result includes found, the type found so far. Ways to avoid the atoms that cannot add to it are not followed. Their
// number is exponential in the number of atoms.
func mappingProjExcludeInner(cx Context, key subtypeData, pos *MappingAtomicType, negList conjunctionHandle, found SemType) SemType {
	widest := mappingAtomicMemberTypeInner(cx, pos, key)
	if negList == conjunctionNil {
		return Union(found, widest)
	}
	if IsSubtype(cx, widest, found) {
		return found
	}
	neg := cx.MappingAtomType(cx.conjunctionAtom(negList))
	negNext := cx.conjunctionNext(negList)
	if !IsEmpty(cx, Diff(pos.rest, neg.rest)) {
		return mappingProjExcludeInner(cx, key, pos, negNext, found)
	}
	for pair := range newFieldPairs(pos, neg) {
		if IsEmpty(cx, Intersect(pair.Type1, pair.Type2)) {
			return mappingProjExcludeInner(cx, key, pos, negNext, found)
		}
		d := Diff(pair.Type1, pair.Type2)
		if IsEmpty(cx, d) {
			continue
		}
		mt := mappingWithField(pos, pair, d)
		found = mappingProjExcludeInner(cx, key, &mt, negNext, found)
	}
	return found
}

func mappingAtomicMemberTypeInner(cx Context, atomic *MappingAtomicType, key subtypeData) SemType {
	if isAllSubtype(key) {
		memberType := cellHeldType(cx, atomic.rest)
		for _, cell := range atomic.types {
			memberType = Union(memberType, cellHeldType(cx, cell))
		}
		return memberType
	}
	coverage := getStringSubtypeListCoverage(key.(stringSubtype), atomic.names)
	memberType := Never
	for _, index := range coverage.Indices {
		memberType = Union(memberType, cellHeldType(cx, atomic.types[index]))
	}
	if !coverage.IsSubtype {
		memberType = Union(memberType, cellHeldType(cx, atomic.rest))
	}
	return memberType
}
