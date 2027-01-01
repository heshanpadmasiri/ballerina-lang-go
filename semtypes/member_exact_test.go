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
	"fmt"
	"math/rand"
	"slices"
	"testing"
)

// The member types of a narrowed list or mapping are compared with a count of the values in it. A value is
// represented by its inherent type: an immutable member has one basic type, and a mutable member the type of its cell.
// It belongs to a defined type when its inherent type is a subtype of it, as at runtime, and to a combination of such
// types accordingly.

const (
	exactMemberAtoms  = 60
	exactMemberRounds = 1000
)

// knownValue is a list or mapping with known members.
type knownValue struct {
	ty      SemType
	members map[string]SemType
}

// valueSet is a type with the values that belong to it.
type valueSet struct {
	ty       SemType
	contains []bool
}

func newValueSet(cx Context, values []knownValue, ty SemType) valueSet {
	contains := make([]bool, len(values))
	for i, value := range values {
		contains[i] = IsSubtype(cx, value.ty, ty)
	}
	return valueSet{ty, contains}
}

func (s valueSet) combine(other valueSet, ty SemType, op func(bool, bool) bool) valueSet {
	contains := make([]bool, len(s.contains))
	for i := range contains {
		contains[i] = op(s.contains[i], other.contains[i])
	}
	return valueSet{ty, contains}
}

// memberTypes returns the union of the types of the named members of the values in set.
func memberTypes(values []knownValue, set valueSet, names ...string) SemType {
	result := Never
	for i, value := range values {
		if !set.contains[i] {
			continue
		}
		for _, name := range names {
			if member, ok := value.members[name]; ok {
				result = Union(result, member)
			}
		}
	}
	return result
}

// randomAtoms returns a function that picks one of a fixed number of types made by atom.
func randomAtoms(rng *rand.Rand, atom func() valueSet) func() valueSet {
	atoms := make([]valueSet, exactMemberAtoms)
	for i := range atoms {
		atoms[i] = atom()
	}
	return func() valueSet { return atoms[rng.Intn(len(atoms))] }
}

// randomCombination combines types of atom with the set operations that narrowing uses.
func randomCombination(rng *rand.Rand, depth int, atom func() valueSet) valueSet {
	if depth == 0 {
		return atom()
	}
	left := randomCombination(rng, depth-1, atom)
	right := randomCombination(rng, rng.Intn(depth), atom)
	switch rng.Intn(4) {
	case 0:
		return left.combine(right, Union(left.ty, right.ty), func(l, r bool) bool { return l || r })
	case 1:
		return left.combine(right, Intersect(left.ty, right.ty), func(l, r bool) bool { return l && r })
	default:
		return left.combine(right, Diff(left.ty, right.ty), func(l, r bool) bool { return l && !r })
	}
}

func assertMemberType(t *testing.T, cx Context, what string, ty, got, want SemType) {
	t.Helper()
	if !IsSameType(cx, got, want) {
		t.Fatalf("%s of %s: got %s, want %s", what, ToString(cx, ty), ToString(cx, got), ToString(cx, want))
	}
}

func TestNarrowedListMemberTypes(t *testing.T) {
	env := CreateTypeEnv()
	cx := ContextFrom(env)
	// No atom names the last index, and nothing reads it: it is the member that can keep a list out of an atom.
	indexNames := []string{"0", "1", "2", "3"}

	var values []knownValue
	var addLists func(members []SemType, choices []SemType, mutability CellMutability)
	addLists = func(members []SemType, choices []SemType, mutability CellMutability) {
		ld := NewListDefinition()
		value := knownValue{ty: ld.Define(env, members, ListMutability(mutability)), members: make(map[string]SemType)}
		for i, member := range members {
			value.members[indexNames[i]] = member
		}
		values = append(values, value)
		if mutability != CellMutabilityNone {
			// A list that can grow: its length is not part of its inherent type, so every index can hold the rest type.
			for _, rest := range choices {
				grows := NewListDefinition()
				value := knownValue{
					ty:      grows.Define(env, members, ListRest(rest), ListMutability(mutability)),
					members: make(map[string]SemType),
				}
				for i, name := range indexNames {
					if i < len(members) {
						value.members[name] = members[i]
					} else {
						value.members[name] = rest
					}
				}
				values = append(values, value)
			}
		}
		if len(members) == len(indexNames) {
			return
		}
		for _, choice := range choices {
			addLists(append(slices.Clip(members), choice), choices, mutability)
		}
	}
	memberChoices := []SemType{Int, String, Union(Int, String)}
	addLists(nil, memberChoices[:2], CellMutabilityNone)
	addLists(nil, memberChoices, CellMutabilityLimited)

	rng := rand.New(rand.NewSource(1))
	atom := randomAtoms(rng, func() valueSet {
		members := make([]SemType, rng.Intn(3))
		for i := range members {
			members[i] = memberChoices[rng.Intn(3)]
		}
		mutability := CellMutabilityLimited
		if rng.Intn(3) == 0 {
			mutability = CellMutabilityNone
		}
		rest := Never
		if rng.Intn(2) == 0 {
			rest = memberChoices[rng.Intn(3)]
		}
		ld := NewListDefinition()
		return newValueSet(cx, values, ld.Define(env, members, ListRest(rest), ListMutability(mutability)))
	})
	for range exactMemberRounds {
		set := randomCombination(rng, 1+rng.Intn(3), atom)
		ty := set.ty
		for i, name := range indexNames[:3] {
			want := memberTypes(values, set, name)
			key := IntConst(int64(i))
			assertMemberType(t, cx, "ListMemberTypeInnerVal "+name, ty, ListMemberTypeInnerVal(cx, ty, key), want)
		}
		want := memberTypes(values, set, indexNames...)
		assertMemberType(t, cx, "ListMemberTypeInnerVal int", ty, ListMemberTypeInnerVal(cx, ty, Int), want)
	}
}

func TestNarrowedMappingMemberTypes(t *testing.T) {
	env := CreateTypeEnv()
	cx := ContextFrom(env)
	// No atom names the last two, and nothing reads the last: it is the member that can keep a mapping out of an atom.
	fieldNames := []string{"a", "bb", "other", "spare"}

	// A nil field is absent.
	fieldChoices := []*Field{nil}
	for _, ty := range []SemType{Int, String} {
		fieldChoices = append(fieldChoices, new(FieldFrom("", ty, true, false)))
	}
	for _, ty := range []SemType{Int, String, Union(Int, String)} {
		fieldChoices = append(fieldChoices, new(FieldFrom("", ty, false, false)), new(FieldFrom("", ty, false, true)))
	}
	var values []knownValue
	for n := range len(fieldChoices) * len(fieldChoices) * len(fieldChoices) * len(fieldChoices) {
		value := knownValue{members: make(map[string]SemType)}
		var fields []Field
		for i, rest := 0, n; i < len(fieldNames); i, rest = i+1, rest/len(fieldChoices) {
			if choice := fieldChoices[rest%len(fieldChoices)]; choice != nil {
				field := *choice
				field.name = fieldNames[i]
				fields = append(fields, field)
				value.members[field.name] = field.typeOf
			}
		}
		md := NewMappingDefinition()
		value.ty = md.Define(env, fields, Never)
		values = append(values, value)
		if !slices.ContainsFunc(fields, func(field Field) bool { return !field.readonly }) {
			immutable := NewMappingDefinition()
			value.ty = immutable.Define(env, fields, Never, MappingMutability(CellMutabilityNone))
			values = append(values, value)
		}
	}

	rng := rand.New(rand.NewSource(1))
	memberChoices := []SemType{Int, String, Union(Int, String)}
	atom := randomAtoms(rng, func() valueSet {
		var fields []Field
		for _, name := range fieldNames[:2] {
			if rng.Intn(3) > 0 {
				fields = append(fields, FieldFrom(name, memberChoices[rng.Intn(3)], rng.Intn(3) == 0, rng.Intn(3) == 0))
			}
		}
		rest := Never
		if rng.Intn(2) == 0 {
			rest = memberChoices[rng.Intn(3)]
		}
		mutability := CellMutabilityLimited
		if rng.Intn(4) == 0 {
			mutability = CellMutabilityNone
		}
		md := NewMappingDefinition()
		return newValueSet(cx, values, md.Define(env, fields, rest, MappingMutability(mutability)))
	})
	keys := []struct {
		ty    SemType
		names []string
	}{
		{StringConst("a"), fieldNames[:1]},
		{StringConst("bb"), fieldNames[1:2]},
		{StringConst("other"), fieldNames[2:3]},
		{String, fieldNames},
		{Diff(String, StringConst("a")), fieldNames[1:]},
		{Diff(String, Union(StringConst("a"), StringConst("bb"))), fieldNames[2:]},
		{Union(StringConst("a"), StringConst("bb")), fieldNames[:2]},
	}
	for range exactMemberRounds {
		set := randomCombination(rng, 1+rng.Intn(3), atom)
		ty := set.ty
		for _, key := range keys {
			want := memberTypes(values, set, key.names...)
			what := fmt.Sprintf("MappingMemberTypeInnerVal %s", ToString(cx, key.ty))
			assertMemberType(t, cx, what, ty, MappingMemberTypeInnerVal(cx, ty, key.ty), want)
		}
	}
}
