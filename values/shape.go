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

// BelongsTo reports whether value belongs to ty. SemTypeForValue alone does not decide it: a list, mapping, table, error or
// object keeps the type it was constructed with, and an immutable member can belong to a narrower type than that.
func BelongsTo(tc semtypes.Context, value BalValue, ty semtypes.SemType) bool {
	return semtypes.ShapeBelongs(tc, shapeOf(value), ty)
}

func shapeOf(value BalValue) semtypes.Shape {
	switch v := value.(type) {
	case *List:
		return listShape{v}
	case *Map:
		return mapShape{v}
	case Table:
		return tableShape{v}
	case *Error:
		return errorShape{v}
	case *Object:
		return objectShape{v}
	default:
		return semtypes.ShapeOfType(SemTypeForValue(value))
	}
}

type listShape struct{ list *List }

func (s listShape) InherentType() semtypes.SemType {
	return s.list.Type
}

func (s listShape) Members(semtypes.Context) (semtypes.ShapeMembers, bool) {
	if !s.list.isReadonly {
		return semtypes.ShapeMembers{}, false
	}
	return semtypes.ShapeMembers{BasicType: semtypes.List, List: semtypes.ListShape{
		Length: s.list.Len(),
		Get:    func(index int) semtypes.Shape { return shapeOf(s.list.Get(index)) },
	}}, true
}

type mapShape struct{ mapping *Map }

func (s mapShape) InherentType() semtypes.SemType {
	return s.mapping.Type
}

func (s mapShape) Members(semtypes.Context) (semtypes.ShapeMembers, bool) {
	if !s.mapping.isReadonly && !s.mapping.atomic.HasImmutableMember() {
		return semtypes.ShapeMembers{}, false
	}
	return semtypes.ShapeMembers{BasicType: semtypes.Mapping, Mapping: mappingShapeOf(s.mapping, s.mapping.isReadonly)}, true
}

func mappingShapeOf(m *Map, immutable bool) semtypes.MappingShape {
	return semtypes.MappingShape{
		Atomic:    m.atomic,
		Immutable: immutable,
		Names:     m.Keys(),
		Get: func(name string) semtypes.Shape {
			value, ok := m.Get(name)
			if !ok {
				return nil
			}
			return shapeOf(value)
		},
	}
}

type tableShape struct{ table Table }

func (s tableShape) InherentType() semtypes.SemType {
	return s.table.SemType()
}

func (s tableShape) Members(tc semtypes.Context) (semtypes.ShapeMembers, bool) {
	if !s.table.IsReadonly() {
		return semtypes.ShapeMembers{}, false
	}
	rows := semtypes.ListShape{
		Length: s.table.Len(),
		Get:    func(index int) semtypes.Shape { return mapShape{s.table.Member(index)} },
	}
	return semtypes.ImmutableTableMembers(tc, s.table.SemType(), rows), true
}

type errorShape struct{ err *Error }

func (s errorShape) InherentType() semtypes.SemType {
	return s.err.Type
}

func (s errorShape) Members(semtypes.Context) (semtypes.ShapeMembers, bool) {
	return semtypes.ShapeMembers{BasicType: semtypes.Error, Mapping: mappingShapeOf(s.err.Detail, true)}, true
}

type objectShape struct{ object *Object }

func (s objectShape) InherentType() semtypes.SemType {
	return s.object.Type
}

func (s objectShape) Members(tc semtypes.Context) (semtypes.ShapeMembers, bool) {
	return semtypes.ObjectMembers(tc, s.object.Type, s.object.isReadonly, func(name string) semtypes.Shape {
		value, ok := s.object.Get(name)
		if !ok {
			return nil
		}
		return shapeOf(value)
	})
}
