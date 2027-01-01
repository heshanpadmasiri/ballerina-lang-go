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

// cellHeldType returns what the cells of cell, which may have excluded cell atoms, can hold. An excluded atom takes
// its type out of an immutable cell. A mutable cell keeps its whole type: it is told apart from the excluded atom by
// its inherent type, and with the widest inherent type it can hold any value of its type.
func cellHeldType(cx Context, cell SemType) SemType {
	if atomic := getCellAtomicType(cell); atomic != nil {
		return atomic.Ty
	}
	held := Never
	bddEvery(cx, getComplexSubtypeData(cell, btCell).(bdd), conjunctionNil, conjunctionNil,
		func(cx Context, pos conjunctionHandle, neg conjunctionHandle) bool {
			held = Union(held, cellPathHeldType(cx, pos, neg))
			return true
		})
	return held
}

func cellPathHeldType(cx Context, pos conjunctionHandle, neg conjunctionHandle) SemType {
	combined := cellAtomicTypeFrom(Inner, CellMutabilityUnlimited)
	for ; pos != conjunctionNil; pos = cx.conjunctionNext(pos) {
		combined = intersectCellAtomicType(&combined, cellAtomType(cx.conjunctionAtom(pos)))
	}
	if !cellInhabited(cx, combined, neg) {
		return Never
	}
	if combined.Mut != CellMutabilityNone {
		return combined.Ty
	}
	return Diff(combined.Ty, cellNegListUnion(cx, neg))
}
