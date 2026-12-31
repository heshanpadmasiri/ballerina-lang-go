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

package types

import (
	"fmt"
	"slices"

	"github.com/ballerina-nutcracker/ballerina/ast"
	"github.com/ballerina-nutcracker/ballerina/model"
	"github.com/ballerina-nutcracker/ballerina/semantics/internal/common"
	"github.com/ballerina-nutcracker/ballerina/semtypes"
)

// restArgParams has the parameters that a rest argument can supply.
type restArgParams struct {
	t   typeResolver
	sig model.UntypedFunctionSignature
	// types are the types of the fixed parameters, and rest is the type of the rest parameter, never if there is none.
	types []semtypes.SemType
	rest  semtypes.SemType
	// given is the number of arguments before the rest argument.
	given int
}

// resolveRestArg resolves the rest argument of a call to fn, which has the type fnTy, if args has one. fn is empty if
// the names and the defaults of the parameters are not known. argTys are the types of the other arguments. A valid
// rest argument supplies the parameters that are left, so the result also has the types of these parameters.
func resolveRestArg(t typeResolver, args []ast.BLangExpression, argTys []semtypes.SemType, chain *binding, fn model.SymbolRef, fnTy semtypes.SemType) ([]semtypes.SemType, *binding, bool) {
	arg, given := ast.RestArg(args)
	if arg == nil {
		return argTys, chain, true
	}
	params, ok := restArgParamsOf(t, arg, given, fn, fnTy)
	if !ok {
		return nil, chain, false
	}
	list, mapping := params.listType(), params.mappingType()
	contextual := semtypes.Union(list, mapping)
	constructor, ok := common.Ungrouped(arg.Expr).(*ast.BLangListConstructorExpr)
	if ok && !slices.Contains(listSpreadMembers(t, chain, constructor), true) {
		// A list constructor gives missing members a filler value. Here a parameter without a member gets its default.
		count := len(constructor.Exprs)
		if count < params.required() {
			t.semanticError(params.missingParamMessage(given+count), constructor.GetPosition())
			return nil, chain, false
		}
		contextual = params.listTypeWith(count)
	}
	result, ok := resolveActionOrExpression(t, chain, arg.Expr, contextual)
	if !ok {
		return nil, chain, false
	}
	t.setNodeType(arg, result.ty)
	cx := t.typeContext()
	if !semtypes.IsSubtype(cx, result.ty, list) && !semtypes.IsSubtype(cx, result.ty, mapping) {
		expected := semtypes.Union(list, mapping)
		if semtypes.IsSubtypeSimple(result.ty, semtypes.List) {
			expected = list
		} else if semtypes.IsSubtypeSimple(result.ty, semtypes.Mapping) {
			expected = mapping
		}
		t.semanticError(fmt.Sprintf("incompatible type for rest argument: expected '%s', got '%s'",
			semtypes.ToString(cx, expected), semtypes.ToString(cx, result.ty)), arg.GetPosition())
		return nil, chain, false
	}
	return append(argTys, params.types[min(given, len(params.types)):]...), sequentialChain(t, result.effect), true
}

// missingParamMessage describes a call that has no argument for the parameters from index first on.
func (p *restArgParams) missingParamMessage(first int) string {
	for p.omittable(first) {
		first++
	}
	if p.sig.ParamNames[first] == "" {
		return "missing required parameter"
	}
	return fmt.Sprintf("missing required parameter '%s'", p.sig.ParamNames[first])
}

func restArgParamsOf(t typeResolver, arg *ast.BLangRestArg, given int, fn model.SymbolRef, fnTy semtypes.SemType) (restArgParams, bool) {
	cx := t.typeContext()
	paramList := semtypes.FunctionParamListType(cx, fnTy)
	params := restArgParams{t: t, given: given, rest: semtypes.Never}
	sig, ok := t.functionSignature(fn)
	if !ok {
		atom := semtypes.ToListAtomicType(t.typeEnv(), paramList)
		if atom == nil && semtypes.IsEmpty(cx, paramList) {
			t.semanticError("incompatible arguments for function call", arg.GetPosition())
			return restArgParams{}, false
		}
		if atom == nil {
			t.unimplemented("rest argument is not supported when the called value does not have a single function type", arg.GetPosition())
			return restArgParams{}, false
		}
		// None of the parameters has a name or a default.
		hasRest := !semtypes.IsNever(atom.Rest())
		paramCount := atom.FixedLength()
		if hasRest {
			paramCount++
		}
		params.sig = model.NewUntypedFunctionSignature(make([]model.Param, paramCount), hasRest)
	} else {
		params.sig = sig
	}
	fixedCount := params.sig.FixedParamCount()
	params.types = make([]semtypes.SemType, fixedCount)
	for i := range params.types {
		params.types[i] = semtypes.ListMemberTypeInnerVal(cx, paramList, semtypes.IntConst(int64(i)))
	}
	if params.sig.HasRest {
		params.rest = semtypes.ListMemberTypeInnerVal(cx, paramList, semtypes.IntConst(int64(fixedCount)))
	}
	return params, true
}

// listType returns the type of the lists whose members are valid as further positional arguments.
func (p *restArgParams) listType() semtypes.SemType {
	accepted := semtypes.Never
	required := p.required()
	for count := max(len(p.types)-p.given, 0); count >= required; count-- {
		accepted = semtypes.Union(accepted, p.listTypeWith(count))
	}
	return accepted
}

// required returns the number of positional arguments needed after the given ones.
func (p *restArgParams) required() int {
	required := len(p.types)
	for required > p.given && p.omittable(required-1) {
		required--
	}
	return max(required-p.given, 0)
}

// listTypeWith returns the type of the lists with length members that are valid as further positional arguments. If
// length covers all the fixed parameters, the lists can also have members for the rest parameter.
func (p *restArgParams) listTypeWith(length int) semtypes.SemType {
	definition := semtypes.NewListDefinition()
	remaining := p.types[min(p.given, len(p.types)):]
	if length >= len(remaining) {
		return definition.Define(p.t.typeEnv(), remaining, semtypes.ListRest(p.rest))
	}
	return definition.Define(p.t.typeEnv(), remaining[:length])
}

// omittable reports whether a call may leave out the parameter at index.
func (p *restArgParams) omittable(index int) bool {
	if p.sig.IncludedRecordMetadata[index] != nil {
		return !slices.ContainsFunc(p.recordAtom(index).FieldNames(), func(name string) bool { return !p.isOptionalField(index, name) })
	}
	_, ok := p.sig.DefaultableParam(index)
	return ok
}

// isOptionalField reports whether the included record at index may be built without the named field.
func (p *restArgParams) isOptionalField(index int, name string) bool {
	record := p.recordAtom(index)
	return record.IsOptional(p.t.typeContext(), name) || slices.Contains(defaultableMappingFields(p.t, record), name)
}

func (p *restArgParams) recordAtom(index int) *semtypes.MappingAtomicType {
	return semtypes.ToMappingAtomicType(p.t.typeContext(), p.types[index])
}

// mappingType returns the type of the mappings whose fields are valid as named arguments.
func (p *restArgParams) mappingType() semtypes.SemType {
	var records []int
	for i := p.given; i < len(p.types); i++ {
		if p.sig.IncludedRecordMetadata[i] != nil {
			records = append(records, i)
		} else if p.sig.ParamNames[i] == "" && !p.omittable(i) {
			return semtypes.Never
		}
	}
	return p.mappingTypeWith(records, make([]bool, len(p.types)))
}

// mappingTypeWith returns the union of the mapping types for each way to give the included records at the
// indices undecided: as a whole, by the name of the parameter, or by the names of the fields. whole tells
// which of the other ones are given as a whole.
func (p *restArgParams) mappingTypeWith(undecided []int, whole []bool) semtypes.SemType {
	if len(undecided) == 0 {
		return p.mappingAlternative(whole)
	}
	record := undecided[0]
	accepted := p.mappingTypeWith(undecided[1:], whole)
	if p.sig.ParamNames[record] == "" {
		return accepted
	}
	whole[record] = true
	accepted = semtypes.Union(accepted, p.mappingTypeWith(undecided[1:], whole))
	whole[record] = false
	return accepted
}

func (p *restArgParams) mappingAlternative(whole []bool) semtypes.SemType {
	for i := p.given; i < len(p.types); i++ {
		if p.sig.IncludedRecordMetadata[i] == nil || whole[i] {
			continue
		}
		// The name of the parameter gives the whole record, so it cannot give a field with the same name.
		name := model.IncludedRecordFieldName(p.sig.ParamNames[i])
		if slices.Contains(p.recordAtom(i).FieldNames(), name) && !p.isOptionalField(i, name) {
			return semtypes.Never
		}
	}
	rest := p.mappingRestType(whole)
	var fields []semtypes.Field
	seen := make(map[string]bool)
	addField := func(argName string) {
		name := model.IncludedRecordFieldName(argName)
		if argName == "" || seen[name] {
			return
		}
		seen[name] = true
		ty, optional := p.namedArgType(argName, whole)
		if semtypes.IsNever(ty) && semtypes.IsNever(rest) {
			return
		}
		fields = append(fields, semtypes.FieldFrom(name, ty, false, optional))
	}
	for i := range p.types {
		addField(p.sig.ParamNames[i])
	}
	for i, metadata := range p.sig.IncludedRecordMetadata[:len(p.types)] {
		if metadata == nil {
			continue
		}
		for _, name := range p.recordAtom(i).FieldNames() {
			addField(name)
		}
	}
	definition := semtypes.NewMappingDefinition()
	return definition.Define(p.t.typeEnv(), fields, rest)
}

// namedArgType returns the type of the argument that can be given by name, and whether it can be left out. The
// type is never if there can be no such argument.
func (p *restArgParams) namedArgType(name string, whole []bool) (ty semtypes.SemType, optional bool) {
	index, result := p.sig.Index(name)
	if result != model.ParamIndexFound || index < p.given {
		return semtypes.Never, true
	}
	isRecord := p.sig.IncludedRecordMetadata[index] != nil
	isParam := name == p.sig.ParamNames[index]
	switch {
	case isRecord && isParam != whole[index]:
		return semtypes.Never, true
	case isRecord && !isParam:
		field := model.IncludedRecordFieldName(name)
		return p.recordAtom(index).FieldInnerVal(field), p.isOptionalField(index, field)
	default:
		return p.types[index], !isRecord && p.omittable(index)
	}
}

// mappingRestType returns the type of the arguments whose names belong neither to a parameter nor to a field
// of an included record. The only open included record accepts them.
func (p *restArgParams) mappingRestType(whole []bool) semtypes.SemType {
	open := -1
	for i, metadata := range p.sig.IncludedRecordMetadata[:len(p.types)] {
		if metadata == nil || !metadata.IsOpen {
			continue
		}
		if open >= 0 {
			return semtypes.Never
		}
		open = i
	}
	if open < p.given || whole[open] {
		return semtypes.Never
	}
	return p.recordAtom(open).Rest()
}
