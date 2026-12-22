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
package exec

import (
	"fmt"
	"slices"

	"github.com/ballerina-nutcracker/ballerina/bir"
	"github.com/ballerina-nutcracker/ballerina/runtime/extern"
	"github.com/ballerina-nutcracker/ballerina/runtime/internal/modules"
	"github.com/ballerina-nutcracker/ballerina/semtypes"
	"github.com/ballerina-nutcracker/ballerina/values"
)

// bindRestArgument returns the full argument vector of a call with a rest argument: explicit, then what the operand
// supplies, then defaults in parameter order. Members beyond the fixed parameters stay flat at the end, as callees
// expect rest arguments.
func bindRestArgument(ctx *extern.Context, explicit []values.BalValue, rest *bir.RestArgument, frame *Frame) []values.BalValue {
	switch operand := getOperandValue(ctx, &rest.Operand, frame).(type) {
	case *values.List:
		args := slices.Grow(explicit, operand.Len())
		for i := range operand.Len() {
			args = append(args, operand.Get(i))
		}
		for i := len(args); i < len(rest.Params); i++ {
			args = append(args, defaultArgument(ctx, &rest.Params[i], args, nil, frame))
		}
		return args
	case *values.Map:
		remaining := remainingFields(operand, rest.Params)
		args := explicit
		for i := len(args); i < len(rest.Params); i++ {
			value, found := operand.Get(rest.Params[i].Name)
			if !found {
				value = defaultArgument(ctx, &rest.Params[i], args, remaining, frame)
			}
			args = append(args, value)
		}
		return args
	default:
		panic(fmt.Sprintf("unexpected rest argument value: %T", operand))
	}
}

// remainingFields returns the fields of operand that name no parameter. Static typing admits them only when the
// callee has an included record parameter that takes them.
func remainingFields(operand *values.Map, params []bir.RestArgumentParam) []values.MapEntry {
	var remaining []values.MapEntry
	for _, key := range operand.Keys() {
		if slices.ContainsFunc(params, func(param bir.RestArgumentParam) bool { return param.Name == key }) {
			continue
		}
		value, _ := operand.Get(key)
		remaining = append(remaining, values.MapEntry{Key: key, Value: value})
	}
	return remaining
}

// defaultArgument returns the value of param when no argument supplies it. bound holds the parameters before it and
// fields the operand's fields that name no parameter.
func defaultArgument(ctx *extern.Context, param *bir.RestArgumentParam, bound []values.BalValue, fields []values.MapEntry, frame *Frame) values.BalValue {
	switch def := param.Default.(type) {
	case *bir.FunctionDefault:
		return callDefaultClosure(ctx, &values.Function{LookupKey: def.LookupKey}, selectArgs(bound, def.Params))
	case *bir.ClosureDefault:
		closure := getOperandValue(ctx, &def.Closure, frame).(*values.Function)
		return callDefaultClosure(ctx, closure, selectArgs(bound, def.Params))
	case *bir.ValueDefault:
		return getOperandValue(ctx, &def.Value, frame)
	case *bir.IncludedRecordFields:
		return includedRecordFromFields(ctx, def, fields)
	case *bir.IncludedRecordBuilder:
		atomic := semtypes.ToMappingAtomicType(ctx.TypeCtx(), def.FieldsType)
		fieldsMap := values.NewMap(def.FieldsType, atomic, false, fields)
		return callDefaultClosure(ctx, &values.Function{LookupKey: def.LookupKey}, []values.BalValue{fieldsMap})
	case nil:
		// Static typing guarantees that the operand supplies every required parameter.
		panic("rest argument does not supply required parameter " + param.Name)
	default:
		panic(fmt.Sprintf("unexpected parameter default: %T", def))
	}
}

func selectArgs(bound []values.BalValue, params []int) []values.BalValue {
	args := make([]values.BalValue, len(params))
	for i, param := range params {
		args[i] = bound[param]
	}
	return args
}

func callDefaultClosure(ctx *extern.Context, closure *values.Function, args []values.BalValue) values.BalValue {
	result, err := Invoke(ctx, closure, args)
	if err != nil {
		panicWithExternError(err)
	}
	return result
}

func includedRecordFromFields(ctx *extern.Context, def *bir.IncludedRecordFields, fields []values.MapEntry) values.BalValue {
	entries := slices.Clone(fields)
	for _, fieldDefault := range def.Defaults {
		if slices.ContainsFunc(fields, func(field values.MapEntry) bool { return field.Key == fieldDefault.FieldName }) {
			continue
		}
		fn := ctx.Env.Registry.(*modules.Registry).GetBIRFunction(fieldDefault.FunctionLookupKey)
		entries = append(entries, values.MapEntry{Key: fieldDefault.FieldName, Value: executeFunction(ctx, fn, nil, nil)})
	}
	atomic := semtypes.ToMappingAtomicType(ctx.TypeCtx(), def.Type)
	return values.NewMap(def.Type, atomic, false, entries)
}

// execRestCall is option (b). It resolves the callee through a handle, as start does.
func execRestCall(ctx *extern.Context, call *bir.RestCall, frame *Frame) *bir.BIRBasicBlock {
	callee, explicit := resolveInvocation(ctx, call.Invocation, frame)
	args := bindRestArgument(ctx, explicit, &call.Rest, frame)
	return finishCall(ctx, call.LhsOp, callee.call(ctx, args), call.ThenBB, frame)
}

// argumentVector is what BindArguments stores in a frame slot.
type argumentVector []values.BalValue

func execBindArguments(ctx *extern.Context, bind *bir.BindArguments, frame *Frame) {
	args := bindRestArgument(ctx, extractArgs(ctx, bind.Args, frame), &bind.Rest, frame)
	setOperandValue(ctx, bind.LhsOp, frame, argumentVector(args))
}

func execBoundCall(ctx *extern.Context, call *bir.BoundCall, frame *Frame) *bir.BIRBasicBlock {
	callee, _ := resolveInvocation(ctx, call.Invocation, frame)
	args := getOperandValue(ctx, &call.Arguments, frame).(argumentVector)
	return finishCall(ctx, call.LhsOp, callee.call(ctx, args), call.ThenBB, frame)
}

// resolvedCallee is a callee and the receiver to pass before the arguments, or nil when the handle supplies its own.
type resolvedCallee struct {
	handle   *InvokableHandle
	receiver *values.Object
}

func (c resolvedCallee) call(ctx *extern.Context, args []values.BalValue) values.BalValue {
	if c.receiver != nil {
		args = slices.Insert(args, 0, values.BalValue(c.receiver))
	}
	result, err := c.handle.invoke(ctx, args)
	if err != nil {
		panicWithExternError(err)
	}
	return result
}

// resolveInvocation returns the callee of invocation and its explicit arguments.
func resolveInvocation(ctx *extern.Context, invocation bir.Invocation, frame *Frame) (resolvedCallee, []values.BalValue) {
	var callee resolvedCallee
	var args []values.BalValue
	var err error
	switch invocation := invocation.(type) {
	case *bir.FunctionInvocation:
		args = extractArgs(ctx, invocation.Args, frame)
		callee.handle, err = newLookupKeyHandle(ctx.Env, invocation.LookupKey, nil)
	case *bir.FunctionValueInvocation:
		args = extractArgs(ctx, invocation.Args, frame)
		callee.handle, err = NewFunctionValueHandle(ctx.Env, getOperandValue(ctx, &invocation.Function, frame).(*values.Function))
	case *bir.MethodInvocation:
		args = extractArgs(ctx, invocation.Args, frame)
		callee.receiver = getOperandValue(ctx, &invocation.Receiver, frame).(*values.Object)
		callee.handle, err = newLookupKeyHandle(ctx.Env, methodLookupKey(callee.receiver, invocation.Name), nil)
	case *bir.ResourceInvocation:
		args = extractArgs(ctx, invocation.Args, frame)
		receiver := getOperandValue(ctx, &invocation.Receiver, frame).(*values.Object)
		callee.handle = lookupSelectedResourceMethod(ctx, receiver, invocation, extractArgs(ctx, invocation.PathSegments, frame))
	default:
		panic(fmt.Sprintf("unexpected invocation type: %T", invocation))
	}
	if err != nil {
		panic(err)
	}
	return callee, args
}
