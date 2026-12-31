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

package parser_test

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
)

// structDumper writes a value with every field it reaches, exported or not. ast.PrettyPrinter is not
// enough to compare ASTs, because it leaves out flags, literal kinds and whether a record is open.
type structDumper struct {
	sb strings.Builder
	// offsets has the place in sb of each pointer met, so that a shared or cyclic one is dumped once.
	offsets map[dumpedPointer]int
	// labels numbers the places that a later pointer refers to. Only those have a number, because
	// numbering every pointer would make one more node change the rest of the dump.
	labels map[int]int
}

type dumpedPointer struct {
	address uintptr
	typ     reflect.Type
}

// dumpStruct returns the dump of value. It is the same for equal values and leaves out zero fields.
func dumpStruct(value any) string {
	dumper := structDumper{offsets: map[dumpedPointer]int{}, labels: map[int]int{}}
	dumper.dump(reflect.ValueOf(value), 0)
	dumper.sb.WriteString("\n")
	return dumper.labelled()
}

// labelled returns the dump with the labels put in their places.
func (d *structDumper) labelled() string {
	text := d.sb.String()
	var sb strings.Builder
	written := 0
	for _, offset := range slices.Sorted(maps.Keys(d.labels)) {
		fmt.Fprintf(&sb, "%s&%d ", text[written:offset], d.labels[offset])
		written = offset
	}
	return sb.String() + text[written:]
}

func (d *structDumper) dump(value reflect.Value, depth int) {
	switch value.Kind() {
	case reflect.Invalid:
		d.sb.WriteString("nil")
	case reflect.Interface:
		d.dump(value.Elem(), depth)
	case reflect.Pointer:
		if value.IsNil() {
			d.sb.WriteString("nil")
			return
		}
		pointer := dumpedPointer{value.Pointer(), value.Type()}
		if offset, ok := d.offsets[pointer]; ok {
			if d.labels[offset] == 0 {
				d.labels[offset] = len(d.labels) + 1
			}
			fmt.Fprintf(&d.sb, "@%d", d.labels[offset])
			return
		}
		d.offsets[pointer] = d.sb.Len()
		d.sb.WriteString("*")
		d.dump(value.Elem(), depth)
	case reflect.Struct:
		d.sb.WriteString(value.Type().String())
		for i := range value.NumField() {
			if field := value.Field(i); !field.IsZero() {
				d.newline(depth + 1)
				d.sb.WriteString(value.Type().Field(i).Name + ": ")
				d.dump(field, depth+1)
			}
		}
	case reflect.Slice, reflect.Array:
		fmt.Fprintf(&d.sb, "[%d]", value.Len())
		for i := range value.Len() {
			d.newline(depth + 1)
			d.dump(value.Index(i), depth+1)
		}
	case reflect.Map:
		d.dumpMap(value, depth)
	case reflect.Func, reflect.Chan, reflect.UnsafePointer:
		d.sb.WriteString(value.Type().String())
	case reflect.String:
		fmt.Fprintf(&d.sb, "%q", value.String())
	default:
		// The type tells apart equal numbers of different types in an interface.
		fmt.Fprintf(&d.sb, "%s %v", value.Type(), value)
	}
}

// dumpMap writes the entries in the order of their keys. Keys are scalars or structs of scalars.
func (d *structDumper) dumpMap(value reflect.Value, depth int) {
	keys := value.MapKeys()
	slices.SortFunc(keys, func(a, b reflect.Value) int {
		return strings.Compare(fmt.Sprint(a), fmt.Sprint(b))
	})
	fmt.Fprintf(&d.sb, "map[%d]", len(keys))
	for _, key := range keys {
		d.newline(depth + 1)
		fmt.Fprintf(&d.sb, "%v: ", key)
		d.dump(value.MapIndex(key), depth+1)
	}
}

func (d *structDumper) newline(depth int) {
	d.sb.WriteString("\n" + strings.Repeat(" ", depth))
}
