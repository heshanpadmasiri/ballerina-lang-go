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

package modules

import (
	"github.com/ballerina-nutcracker/ballerina/bir"
	"github.com/ballerina-nutcracker/ballerina/model"
	"github.com/ballerina-nutcracker/ballerina/runtime/extern"
	"github.com/ballerina-nutcracker/ballerina/values"
)

type Registry struct {
	functions map[string]*Function
	classes   map[string]*values.ClassDef
	modules   map[string]*BIRModule
}

func NewRegistry(builtins map[string]extern.NativeFunc) *Registry {
	r := &Registry{
		functions: make(map[string]*Function),
		classes:   make(map[string]*values.ClassDef),
		modules:   make(map[string]*BIRModule),
	}
	for lookupKey, impl := range builtins {
		r.registerNative(lookupKey, impl)
	}
	return r
}

// buildClass converts a class definition's methods, resources, and annotations into the form that its objects share.
func buildClass(def *bir.BIRClassDef) *values.ClassDef {
	methodKeys := make(map[string]string, len(def.VTable))
	for methodName, method := range def.VTable {
		methodKeys[methodName] = method.FunctionLookupKey
	}
	rtable := make(map[string][]values.ResourceEntry, len(def.RTable))
	for methodName, entries := range def.RTable {
		copied := make([]values.ResourceEntry, len(entries))
		for i, entry := range entries {
			segs := make([]values.ResourcePathSegmentDef, len(entry.PathSegments))
			for j, seg := range entry.PathSegments {
				segs[j] = values.ResourcePathSegmentDef{Ty: seg.Ty}
			}
			copied[i] = values.ResourceEntry{
				MemberName:        entry.MemberName,
				PathSegments:      segs,
				RestSegmentTy:     entry.RestSegmentTy,
				FunctionLookupKey: entry.Fn.FunctionLookupKey,
			}
		}
		rtable[methodName] = copied
	}
	return values.NewClassDef(def.Type, methodKeys, rtable, def.Annotations, def.IsReadonly)
}

func moduleKey(pkgId *model.PackageID) string {
	return pkgId.OrgName.Value() + "/" + pkgId.PkgName.Value()
}

func (r *Registry) RegisterModule(id *model.PackageID, m *BIRModule) *BIRModule {
	if m.Pkg != nil {
		m.functions = make([]*Function, len(m.Pkg.Functions))
		for i := range m.Pkg.Functions {
			m.functions[i] = r.registerFunction(m, &m.Pkg.Functions[i])
		}
		for i := range m.Pkg.ClassDefs {
			classDef := &m.Pkg.ClassDefs[i]
			r.classes[classDef.LookupKey] = buildClass(classDef)
			for _, fn := range classDef.VTable {
				r.registerFunction(m, fn)
			}
			for _, entries := range classDef.RTable {
				for i := range entries {
					r.registerFunction(m, entries[i].Fn)
				}
			}
		}
	}
	if id != nil && !id.IsUnnamed() {
		r.modules[moduleKey(id)] = m
	}
	return m
}

func (r *Registry) registerFunction(m *BIRModule, descriptor *bir.BIRFunction) *Function {
	fn := r.functionFor(descriptor.FunctionLookupKey)
	fn.Descriptor = descriptor
	fn.module = m
	return fn
}

func (r *Registry) registerNative(lookupKey string, impl extern.NativeFunc) {
	r.functionFor(lookupKey).Native = impl
}

// functionFor returns the function with a lookup key, and creates it if this is the first time that a declaration
// or an implementation of it is registered.
func (r *Registry) functionFor(lookupKey string) *Function {
	fn := r.functions[lookupKey]
	if fn == nil {
		fn = &Function{lookupKey: lookupKey}
		r.functions[lookupKey] = fn
	}
	return fn
}

func (r *Registry) GetModule(pkgId *model.PackageID) *BIRModule {
	return r.modules[moduleKey(pkgId)]
}

func (r *Registry) GetModuleByName(orgName, moduleName string) *BIRModule {
	return r.modules[orgName+"/"+moduleName]
}

func (r *Registry) RegisterExternFunction(orgName string, moduleName string, funcName string, impl extern.NativeFunc) {
	r.registerNative(bir.QualifiedName{Org: orgName, Module: moduleName, Name: funcName}.String(), impl)
}

// Class returns the class with a lookup key, or nil if there is none.
func (r *Registry) Class(lookupKey string) *values.ClassDef {
	return r.classes[lookupKey]
}

// Function returns the function with a lookup key, or nil if there is none.
func (r *Registry) Function(lookupKey string) *Function {
	return r.functions[lookupKey]
}
