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

package values

import "github.com/ballerina-nutcracker/ballerina/semtypes"

// BelongsTo reports whether v belongs to ty. A mutable structure belongs to the supertypes of the type it was constructed
// with. An immutable one, and an error, belongs to every type that contains its shape.
func BelongsTo(tc semtypes.Context, v BalValue, ty semtypes.SemType) bool {
	if semtypes.IsSubtype(tc, SemTypeForValue(v), ty) {
		return true
	}
	if !belongsByShape(v) {
		return false
	}
	c := belongsChecker{tc: tc, interner: semtypes.NewSemtypeInterner(), results: make(map[belongsKey]bool)}
	return c.belongs(v, ty)
}

// belongsByShape reports whether v can belong to a type that its own type is not a subtype of.
func belongsByShape(v BalValue) bool {
	switch v := v.(type) {
	case *List:
		return v.isReadonly
	case *Map:
		return v.isReadonly
	case *Error:
		return true
	default:
		return false
	}
}

type belongsKey struct {
	value BalValue
	ty    semtypes.InternHandle
}

// belongsChecker is the state of one BelongsTo call. The alternatives of a union test the same members again, so it keeps
// the result for each structure and type.
type belongsChecker struct {
	tc       semtypes.Context
	interner *semtypes.SemTypeInterner
	results  map[belongsKey]bool
}

func (c *belongsChecker) belongs(v BalValue, ty semtypes.SemType) bool {
	if !belongsByShape(v) {
		return semtypes.IsSubtype(c.tc, SemTypeForValue(v), ty)
	}
	key := belongsKey{value: v, ty: c.interner.Intern(ty)}
	if result, ok := c.results[key]; ok {
		return result
	}
	result := c.belongsByShape(v, ty)
	c.results[key] = result
	return result
}

func (c *belongsChecker) belongsByShape(v BalValue, ty semtypes.SemType) bool {
	switch v := v.(type) {
	case *List:
		return semtypes.ImmutableListBelongs(c.tc, ty, v.Type, v.Len(), func(index int, memberTy semtypes.SemType) bool {
			return c.belongs(v.Get(index), memberTy)
		})
	case *Map:
		return semtypes.ImmutableMappingBelongs(c.tc, ty, v.Type, v.Keys(), c.mapMemberBelongs(v))
	case *Error:
		return semtypes.ErrorBelongs(c.tc, ty, v.Type, v.Detail.Keys(), c.mapMemberBelongs(v.Detail))
	default:
		return false
	}
}

func (c *belongsChecker) mapMemberBelongs(m *Map) func(key string, ty semtypes.SemType) bool {
	return func(key string, ty semtypes.SemType) bool {
		value, _ := m.Get(key)
		return c.belongs(value, ty)
	}
}
