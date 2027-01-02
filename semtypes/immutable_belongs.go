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

// ImmutableListBelongs reports whether an immutable list of the given length belongs to t. own is the type the list was
// constructed with, and memberBelongs reports whether its member at an index belongs to a type.
//
// An immutable value belongs to every type that contains its shape (spec §5.3), so its own type does not decide this: the
// int[] & readonly value [1, 2] belongs to [int, int].
func ImmutableListBelongs(cx Context, t, own SemType, length int, memberBelongs func(index int, ty SemType) bool) bool {
	return immutableBelongs(cx, btList, t, own, func(a atom) bool {
		atomic := cx.ListAtomType(a)
		if length < atomic.FixedLength() {
			return false
		}
		for i := range length {
			if !memberBelongs(i, atomic.MemberAtInnerVal(i)) {
				return false
			}
		}
		return true
	})
}

// ImmutableMappingBelongs is ImmutableListBelongs for an immutable mapping with the given keys.
func ImmutableMappingBelongs(cx Context, t, own SemType, keys []string, memberBelongs func(key string, ty SemType) bool) bool {
	return immutableBelongs(cx, btMapping, t, own, mappingShapeTest(cx, keys, memberBelongs))
}

// ErrorBelongs is ImmutableListBelongs for an error whose detail has the given keys.
func ErrorBelongs(cx Context, t, own SemType, keys []string, memberBelongs func(key string, ty SemType) bool) bool {
	return immutableBelongs(cx, btError, t, own, mappingShapeTest(cx, keys, memberBelongs))
}

func mappingShapeTest(cx Context, keys []string, memberBelongs func(key string, ty SemType) bool) func(a atom) bool {
	return func(a atom) bool {
		if !isPositiveAtom(a) {
			// A distinct type-id comes only from the type the value was constructed with.
			return false
		}
		atomic := cx.MappingAtomType(a)
		present := make(map[string]bool, len(keys))
		for _, key := range keys {
			if !memberBelongs(key, atomic.FieldInnerVal(key)) {
				return false
			}
			present[key] = true
		}
		for _, name := range atomic.FieldNames() {
			if !present[name] && !atomic.IsOptional(cx, name) {
				return false
			}
		}
		return true
	}
}

// immutableBelongs reports whether a value of basic type code belongs to t. It belongs to an atom if its own type is a
// subtype of the atom or if its shape is in the atom.
func immutableBelongs(cx Context, code basicTypeCode, t, own SemType, shapeBelongs func(a atom) bool) bool {
	if IsSubtype(cx, own, t) {
		return true
	}
	b, ok := subtypeDataAt(t, code).(bdd)
	if !ok {
		return false
	}
	return bddContains(b, func(a atom) bool {
		return IsSubtype(cx, own, createBasicSemType(code, bddAtom(a))) || shapeBelongs(a)
	})
}

// bddContains reports whether a value belongs to b, given the atoms that it belongs to.
func bddContains(b bdd, atomContains func(a atom) bool) bool {
	node, ok := b.(bddNode)
	if !ok {
		return isAll(b)
	}
	if bddContains(node.middle(), atomContains) {
		return true
	}
	if atomContains(node.atom()) {
		return bddContains(node.left(), atomContains)
	}
	return bddContains(node.right(), atomContains)
}
