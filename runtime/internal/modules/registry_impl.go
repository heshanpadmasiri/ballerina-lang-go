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
	birFunctions        map[string]*bir.BIRFunction
	functionDescriptors map[string]*bir.BIRFunction
	classes             map[string]*values.ClassDef
	nativeFunctions     map[string]*ExternFunction
	runtimeBuiltins     map[string]extern.NativeFunc
	modules             map[string]*BIRModule
}

func NewRegistry(builtins map[string]extern.NativeFunc) *Registry {
	return &Registry{
		birFunctions:        make(map[string]*bir.BIRFunction),
		functionDescriptors: make(map[string]*bir.BIRFunction),
		classes:             make(map[string]*values.ClassDef),
		nativeFunctions:     make(map[string]*ExternFunction),
		runtimeBuiltins:     builtins,
		modules:             make(map[string]*BIRModule),
	}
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
		for i := range m.Pkg.Functions {
			fn := &m.Pkg.Functions[i]
			r.registerFunctionDescriptor(fn)
		}
		for i := range m.Pkg.ClassDefs {
			classDef := &m.Pkg.ClassDefs[i]
			r.classes[classDef.LookupKey] = buildClass(classDef)
			for _, fn := range classDef.VTable {
				r.registerFunctionDescriptor(fn)
			}
			for _, entries := range classDef.RTable {
				for i := range entries {
					r.registerFunctionDescriptor(entries[i].Fn)
				}
			}
		}
	}
	if id != nil && !id.IsUnnamed() {
		r.modules[moduleKey(id)] = m
	}
	return m
}

func (r *Registry) registerFunctionDescriptor(fn *bir.BIRFunction) {
	r.functionDescriptors[fn.FunctionLookupKey] = fn
	if !fn.Flags.Has(model.FlagNative) {
		r.birFunctions[fn.FunctionLookupKey] = fn
	}
}

func (r *Registry) GetModule(pkgId *model.PackageID) *BIRModule {
	return r.modules[moduleKey(pkgId)]
}

func (r *Registry) GetModuleByName(orgName, moduleName string) *BIRModule {
	return r.modules[orgName+"/"+moduleName]
}

func (r *Registry) RegisterExternFunction(orgName string, moduleName string, funcName string, impl extern.NativeFunc) {
	externFn := &ExternFunction{
		Name: funcName,
		Impl: impl,
	}
	moduleKey := orgName + "/" + moduleName
	qualifiedName := moduleKey + ":" + funcName
	r.nativeFunctions[qualifiedName] = externFn
	r.nativeFunctions[funcName] = externFn
}

// Class returns the class with a lookup key, or nil if there is none.
func (r *Registry) Class(lookupKey string) *values.ClassDef {
	return r.classes[lookupKey]
}

func (r *Registry) GetBIRFunction(funcName string) *bir.BIRFunction {
	return r.birFunctions[funcName]
}

func (r *Registry) GetFunctionDescriptor(funcName string) *bir.BIRFunction {
	return r.functionDescriptors[funcName]
}

func (r *Registry) GetNativeFunction(funcName string) *ExternFunction {
	return r.nativeFunctions[funcName]
}

func (r *Registry) GetRuntimeBuiltin(lookupKey string) extern.NativeFunc {
	return r.runtimeBuiltins[lookupKey]
}
