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

import (
	"strings"
	"sync"

	"github.com/ballerina-nutcracker/ballerina/semtypes"
)

type Object struct {
	class  *ClassDef
	fields sync.Map // string -> BalValue
}

// ClassDef is the definition of a class. All objects of the class share it.
type ClassDef struct {
	typ         semtypes.SemType
	methodKeys  map[string]string
	rtable      map[string][]ResourceEntry
	annotations AnnotationValues
	isReadonly  bool
}

// NewClassDef creates the definition of a class whose objects have the type typ. methodKeys has the lookup key of the
// function for each method. The fields of an object of a readonly class may only be stored while the object is being
// initialized.
func NewClassDef(typ semtypes.SemType, methodKeys map[string]string, rtable map[string][]ResourceEntry, annotations AnnotationValues, isReadonly bool) *ClassDef {
	if annotations == nil {
		annotations = NewAnnotationValues()
	}
	return &ClassDef{typ: typ, methodKeys: methodKeys, rtable: rtable, annotations: annotations, isReadonly: isReadonly}
}

type ResourceEntry struct {
	// MemberName is the resource method's object member name (semtypes.ResourceMemberName).
	MemberName        string
	PathSegments      []ResourcePathSegmentDef
	RestSegmentTy     semtypes.SemType
	FunctionLookupKey string
}

type ResourcePathSegmentDef struct {
	// Ty is a singleton string type for literal path segments
	// and the parameter type for path-parameter segments.
	Ty semtypes.SemType
}

// LiteralPathSegment returns the literal string of seg and true if seg is a
// literal path segment, otherwise it returns false.
func LiteralPathSegment(seg ResourcePathSegmentDef) (string, bool) {
	shape := semtypes.SingleShape(seg.Ty)
	if !shape.IsPresent() {
		return "", false
	}
	s, ok := shape.Get().Value.(string)
	return s, ok
}

func NewObject(class *ClassDef, fieldValues map[string]BalValue) *Object {
	o := &Object{class: class}
	for field, value := range fieldValues {
		o.Put(field, value)
	}
	return o
}

func (o *Object) ClassDef() *ClassDef {
	return o.class
}

func (o *Object) Type() semtypes.SemType {
	return o.class.typ
}

// AnnotationValues returns the runtime-visible annotations on the object's
// class or service declaration.
func (o *Object) AnnotationValues() AnnotationValues {
	return o.class.annotations
}

func (o *Object) ResourceEntries(methodName string) ([]ResourceEntry, bool) {
	entries, ok := o.class.rtable[methodName]
	return entries, ok
}

// AllResourceMethodNames returns the accessor names (e.g. HTTP methods and
// "default") for which this object declares at least one resource method.
// The order is unspecified.
func (o *Object) AllResourceMethodNames() []string {
	names := make([]string, 0, len(o.class.rtable))
	for name := range o.class.rtable {
		names = append(names, name)
	}
	return names
}

func (o *Object) Put(field string, value BalValue) {
	o.fields.Store(field, value)
}

// IsReadonly reports whether o belongs to a readonly class.
func (o *Object) IsReadonly() bool {
	return o.class.isReadonly
}

func (o *Object) Get(field string) (BalValue, bool) {
	return o.fields.Load(field)
}

func (o *Object) MethodLookupKey(name string) (string, bool) {
	key, ok := o.class.methodKeys[name]
	return key, ok
}

// HasRemoteMethods reports whether the object declares any remote methods.
// Remote methods are recorded under "$remote$"-prefixed method keys.
func (o *Object) HasRemoteMethods() bool {
	for k := range o.class.methodKeys {
		if strings.HasPrefix(k, "$remote$") {
			return true
		}
	}
	return false
}

// RemoteMethodNames returns the names, without the "$remote$" prefix, of the
// remote methods the object declares. The order is unspecified.
func (o *Object) RemoteMethodNames() []string {
	var names []string
	for k := range o.class.methodKeys {
		if name, ok := strings.CutPrefix(k, "$remote$"); ok {
			names = append(names, name)
		}
	}
	return names
}
