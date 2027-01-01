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

type mappingOps struct{}

var _ basicTypeOps = &mappingOps{}

func mappingSubtypeIsEmpty(cx Context, t subtypeData) bool {
	return memoSubtypeIsEmpty(cx, cx.mappingMemo(), func(cx Context, b bdd) bool {
		return bddEvery(cx, b, conjunctionNil, conjunctionNil, mappingFormulaIsEmpty)
	}, t.(bdd))
}

func mappingFormulaIsEmpty(cx Context, posList conjunctionHandle, negList conjunctionHandle) bool {
	combined, ok := mappingIntersectAtoms(cx, posList)
	if !ok {
		return true
	}
	if !mappingInhabitedFast(cx, combined, negList) {
		return true
	}
	return (!mappingInhabited(cx, combined, negList))
}

// mappingIntersectAtoms returns the intersection of the atoms of posList. ok is false when it is empty.
func mappingIntersectAtoms(cx Context, posList conjunctionHandle) (combined *MappingAtomicType, ok bool) {
	if posList == conjunctionNil {
		return &MappingAtomicInner, true
	}
	combined = cx.MappingAtomType(cx.conjunctionAtom(posList))
	for p := cx.conjunctionNext(posList); p != conjunctionNil; p = cx.conjunctionNext(p) {
		combined = intersectMapping(cx.Env(), combined, cx.MappingAtomType(cx.conjunctionAtom(p)))
		if combined == nil {
			return nil, false
		}
	}
	for i := range combined.types {
		if IsEmpty(cx, combined.types[i]) {
			return nil, false
		}
	}
	return combined, true
}

func mappingInhabitedFast(cx Context, pos *MappingAtomicType, negList conjunctionHandle) bool {
	if negList == conjunctionNil {
		return true
	} else {
		neg := cx.MappingAtomType(cx.conjunctionAtom(negList))
		negNext := cx.conjunctionNext(negList)
		pairing := newFieldPairs(pos, neg)
		if !IsEmpty(cx, Diff(pos.rest, neg.rest)) {
			return mappingInhabitedFast(cx, pos, negNext)
		}
		for fieldPair := range pairing {
			intersect := Intersect(fieldPair.Type1, fieldPair.Type2)
			if IsEmpty(cx, intersect) {
				return mappingInhabitedFast(cx, pos, negNext)
			}
			d := Diff(fieldPair.Type1, fieldPair.Type2)
			if !IsEmpty(cx, d) {
				return mappingInhabitedFast(cx, pos, negNext)
			}
		}
		return false
	}
}

func mappingInhabited(cx Context, pos *MappingAtomicType, negList conjunctionHandle) bool {
	if negList == conjunctionNil {
		return true
	} else {
		neg := cx.MappingAtomType(cx.conjunctionAtom(negList))
		negNext := cx.conjunctionNext(negList)
		pairing := newFieldPairs(pos, neg)
		if !IsEmpty(cx, Diff(pos.rest, neg.rest)) {
			return mappingInhabited(cx, pos, negNext)
		}
		for fieldPair := range pairing {
			intersect := Intersect(fieldPair.Type1, fieldPair.Type2)
			if IsEmpty(cx, intersect) {
				return mappingInhabited(cx, pos, negNext)
			}
			d := Diff(fieldPair.Type1, fieldPair.Type2)
			if !IsEmpty(cx, d) {
				mt := mappingWithField(pos, fieldPair, d)
				if mappingInhabited(cx, &mt, negNext) {
					return true
				}
			}
		}
		return false
	}
}

// mappingWithField returns pos with the cell t for the field of pair.
func mappingWithField(pos *MappingAtomicType, pair fieldPair, t SemType) MappingAtomicType {
	if pair.Index1 < 0 {
		return insertField(*pos, pair.Name, t)
	}
	posTypes := append([]SemType(nil), pos.types...)
	posTypes[pair.Index1] = t
	return mappingAtomicTypeFrom(pos.names, posTypes, pos.rest)
}

func insertField(m MappingAtomicType, name string, t SemType) MappingAtomicType {
	names := append([]string(nil), m.names...)
	names = append(names, "")
	types := append([]SemType(nil), m.types...)
	types = append(types, SemType{})
	i := len(names) - 1
	for {
		if (i == 0) || codePointCompare(names[i-1], name) {
			names[i] = name
			types[i] = t
			break
		}
		names[i] = names[i-1]
		types[i] = types[i-1]
		i = (i - 1)
	}
	return mappingAtomicTypeFrom(names, types, m.rest)
}

func intersectMapping(env Env, m1 *MappingAtomicType, m2 *MappingAtomicType) *MappingAtomicType {
	var names []string
	var types []SemType
	pairing := newFieldPairs(m1, m2)
	for fieldPair := range pairing {
		names = append(names, fieldPair.Name)
		t := intersectMemberSemTypes(env, fieldPair.Type1, fieldPair.Type2)
		if IsNever(cellInner(fieldPair.Type1)) {
			return nil
		}
		types = append(types, t)
	}
	rest := intersectMemberSemTypes(env, m1.rest, m2.rest)
	return new(mappingAtomicTypeFrom(names, types, rest))
}

func (m *mappingOps) Union(d1 subtypeData, d2 subtypeData) subtypeData {
	return bddSubtypeUnion(d1, d2)
}

func (m *mappingOps) Intersect(d1 subtypeData, d2 subtypeData) subtypeData {
	return bddSubtypeIntersect(d1, d2)
}

func (m *mappingOps) Diff(d1 subtypeData, d2 subtypeData) subtypeData {
	return bddSubtypeDiff(d1, d2)
}

func (m *mappingOps) complement(d subtypeData) subtypeData {
	return bddSubtypeComplement(d)
}

func (m *mappingOps) IsEmpty(cx Context, d subtypeData) bool {
	return mappingSubtypeIsEmpty(cx, d)
}
