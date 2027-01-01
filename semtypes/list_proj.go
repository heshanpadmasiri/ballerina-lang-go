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
	"sort"
)

func listProjPathInnerVal(cx Context, k subtypeData, pos conjunctionHandle, neg conjunctionHandle) SemType {
	var members fixedLengthArray
	var rest SemType
	if pos == conjunctionNil {
		members = fixedLengthArrayEmpty()
		rest = cellContaining(cx.Env(), Union(Val, Undef))
	} else {
		// combine all the positive tuples using intersection
		lt := cx.ListAtomType(cx.conjunctionAtom(pos))
		members = lt.members
		rest = lt.rest
		p := cx.conjunctionNext(pos)
		// the neg case is in case we grow the array in listInhabited
		if p != conjunctionNil || neg != conjunctionNil {
			members = fixedArrayShallowCopy(members)
		}

		for {
			if p == conjunctionNil {
				break
			} else {
				d := cx.conjunctionAtom(p)
				p = cx.conjunctionNext(p)
				lt = cx.ListAtomType(d)
				intersectedMembers, intersectedRest, ok := listIntersectWith(cx.Env(), members, rest, lt.members, lt.rest)
				if !ok {
					return Never
				}
				members = intersectedMembers
				rest = intersectedRest
			}
		}
		if fixedArrayAnyEmpty(cx, members) {
			return Never
		}
		// Ensure that we can use isNever on rest in listInhabited
		if !IsNever(CellInnerVal(rest)) && IsEmpty(cx, rest) {
			rest = roCellContaining(cx.Env(), Never)
		}
	}
	// With `(int|string)[] - int[]`, some member is a string, but the one that is read need not be it. So each run of
	// indices needs one more, at which no atom has to be avoided.
	neg = listNegCoveringRest(cx, members, rest, neg)
	indices := listSamples(cx, members, neg, 1)
	projIndices, keyIndices := listProjSamples(indices, k)
	sampleTypes, nRequired := listSampleTypes(cx, members, rest, projIndices)
	return listProjExcludeInnerVal(cx, projIndices, keyIndices, sampleTypes, nRequired, neg, Never)
}

func listProjSamples(indices []int, k subtypeData) ([]int, []int) {
	type indexBoolPair struct {
		index   int
		isInKey bool
	}
	var v []indexBoolPair
	for _, i := range indices {
		v = append(v, indexBoolPair{i, intSubtypeContains(k, int64(i))})
	}
	var keyRanges []intRange
	switch sd := k.(type) {
	case intSubtype:
		keyRanges = sd.Ranges
	case *intSubtype:
		keyRanges = sd.Ranges
	}
	for _, rng := range keyRanges {
		max := rng.Max
		if rng.Max >= 0 {
			v = append(v, indexBoolPair{int(max), true})
			var min int
			if 0 > int(rng.Min) {
				min = 0
			} else {
				min = int(rng.Min)
			}
			if min < int(max) {
				v = append(v, indexBoolPair{min, true})
			}
		}
	}
	sort.Slice(v, func(i, j int) bool {
		return v[i].index < v[j].index
	})
	var indices1 []int
	var keyIndices []int
	for _, ib := range v {
		if len(indices1) == 0 || ib.index != indices1[len(indices1)-1] {
			if ib.isInKey {
				keyIndices = append(keyIndices, len(indices1))
			}
			indices1 = append(indices1, ib.index)
		}
	}
	return indices1, keyIndices
}

// listProjExcludeInnerVal returns what the members at keyIndices can hold over the lists that have memberTypes, which are
// cells, and do not belong to any atom of neg. A list is outside an atom because of its length or because of one
// member, so each atom is taken out of one member at a time. The difference is between cells and not between what they
// hold, because a mutable member outside the atom can still hold a value the atom allows.
//
// The result includes found, the type found so far. Ways to avoid the atoms that cannot add to it are not followed. Their
// number is exponential in the number of atoms.
func listProjExcludeInnerVal(cx Context, indices []int, keyIndices []int, memberTypes []SemType, nRequired int, neg conjunctionHandle, found SemType) SemType {
	widest := Never
	for _, k := range keyIndices {
		if k < len(memberTypes) {
			widest = Union(widest, cellHeldType(cx, memberTypes[k]))
		}
	}
	if neg == conjunctionNil {
		return Union(found, widest)
	}
	if IsSubtype(cx, widest, found) {
		return found
	}
	nt := cx.ListAtomType(cx.conjunctionAtom(neg))
	negNext := cx.conjunctionNext(neg)
	if nRequired > 0 && IsNever(listMemberAtInnerVal(nt.members, nt.rest, indices[nRequired-1])) {
		return listProjExcludeInnerVal(cx, indices, keyIndices, memberTypes, nRequired, negNext, found)
	}
	if negLen := nt.members.FixedLength; negLen > 0 {
		length := len(memberTypes)
		if length < len(indices) && indices[length] < negLen {
			return listProjExcludeInnerVal(cx, indices, keyIndices, memberTypes, nRequired, negNext, found)
		}
		for i := nRequired; i < len(memberTypes); i++ {
			if indices[i] >= negLen {
				break
			}
			found = listProjExcludeInnerVal(cx, indices, keyIndices, memberTypes[:i:i], nRequired, negNext, found)
		}
	}
	for i := range memberTypes {
		d := Diff(memberTypes[i], listMemberAt(nt.members, nt.rest, indices[i]))
		if IsEmpty(cx, d) {
			continue
		}
		t := append([]SemType(nil), memberTypes...)
		t[i] = d
		found = listProjExcludeInnerVal(cx, indices, keyIndices, t, max(nRequired, i+1), negNext, found)
	}
	return found
}
