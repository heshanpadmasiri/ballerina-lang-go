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
	"sync/atomic"

	"github.com/ballerina-nutcracker/ballerina/bir"
	"github.com/ballerina-nutcracker/ballerina/runtime/extern"
	"github.com/ballerina-nutcracker/ballerina/runtime/internal/modules"
	"github.com/ballerina-nutcracker/ballerina/semtypes"
	"github.com/ballerina-nutcracker/ballerina/values"
)

// methodTarget is the function that a method call found for an object of class.
type methodTarget struct {
	class  *values.ClassDef
	invoke values.InvokeFunc
}

// preparedCall is a function with the arguments to call it with.
type preparedCall struct {
	invoke values.InvokeFunc
	args   []values.BalValue
}

// callFunction calls a function, and panics if a native function returns an error.
func callFunction(ctx *extern.Context, invoke values.InvokeFunc, args []values.BalValue) values.BalValue {
	result, err := invoke(ctx, args)
	if err != nil {
		panicWithExternError(err)
	}
	return result
}

func lookupFunction(env *extern.Env, lookupKey string) (*modules.Function, error) {
	fn := env.Registry.(*modules.Registry).Function(lookupKey)
	if fn == nil {
		return nil, fmt.Errorf("function not found: %s", lookupKey)
	}
	return fn, nil
}

func mustLookupFunction(ctx *extern.Context, lookupKey string) *modules.Function {
	fn, err := lookupFunction(ctx.Env, lookupKey)
	if err != nil {
		panicWithExternError(err)
	}
	return fn
}

func execCall(ctx *extern.Context, call *bir.Call, frame *Frame) *bir.BIRBasicBlock {
	prepared := prepareCall(ctx, call.Invocation, &call.RuntimeData, frame)
	result := callFunction(ctx, prepared.invoke, prepared.args)
	if call.LhsOp != nil {
		setOperandValue(ctx, call.LhsOp, frame, result)
	}
	return call.ThenBB
}

// prepareCall finds the function that invocation calls and evaluates the arguments. runtimeData caches the function of a
// direct call, and the function and the class of a method call.
func prepareCall(ctx *extern.Context, invocation bir.Invocation, runtimeData *atomic.Value, frame *Frame) preparedCall {
	switch invocation := invocation.(type) {
	case *bir.InvokeDirect:
		args := extractArgs(ctx, invocation.Args, frame)
		invoke, found := runtimeData.Load().(values.InvokeFunc)
		if !found {
			invoke = newClosure(mustLookupFunction(ctx, invocation.Function.String()), nil)
			runtimeData.Store(invoke)
		}
		return preparedCall{invoke: invoke, args: args}
	case *bir.InvokeIndirect:
		switch callee := invocation.Callee.(type) {
		case *bir.FunctionValue:
			value := getOperandValue(ctx, &callee.Fn, frame).(*values.Function)
			args := indirectArgs(ctx, invocation, 0, frame)
			return preparedCall{invoke: value.Invoke, args: args}
		case *bir.Method:
			receiver := getOperandValue(ctx, &callee.Receiver, frame).(*values.Object)
			args := indirectArgs(ctx, invocation, 1, frame)
			args[0] = receiver
			target, found := runtimeData.Load().(*methodTarget)
			if !found || target.class != receiver.ClassDef() {
				lookupKey, declared := receiver.MethodLookupKey(callee.Name)
				if !declared {
					panic(values.NewError(semtypes.Error, "function not found: "+callee.Name, nil, "", nil))
				}
				target = &methodTarget{class: receiver.ClassDef(), invoke: newClosure(mustLookupFunction(ctx, lookupKey), nil)}
				runtimeData.Store(target)
			}
			return preparedCall{invoke: target.invoke, args: args}
		case *bir.ResourceMethod:
			receiver := getOperandValue(ctx, &callee.Receiver, frame).(*values.Object)
			entry := selectedResourceEntry(ctx, receiver, callee)
			path := extractArgs(ctx, callee.Path, frame)
			args := indirectArgs(ctx, invocation, 0, frame)
			invoke := newClosure(mustLookupFunction(ctx, entry.FunctionLookupKey), nil)
			return preparedCall{invoke: invoke, args: buildResourceCallArgs(ctx, receiver, entry, path, args)}
		default:
			panic(fmt.Sprintf("unexpected callee: %T", callee))
		}
	default:
		panic(fmt.Sprintf("unexpected invocation: %T", invocation))
	}
}

// indirectArgs returns the arguments of a call, with the default values for the ones that it omits. The result
// starts with reserved empty elements.
func indirectArgs(ctx *extern.Context, invocation *bir.InvokeIndirect, reserved int, frame *Frame) []values.BalValue {
	args := make([]values.BalValue, reserved+len(invocation.Args))
	given := args[reserved:]
	for i, arg := range invocation.Args {
		if arg != nil {
			given[i] = getOperandValue(ctx, arg, frame)
		}
	}
	for i, param := range invocation.Params {
		if invocation.Args[i] == nil {
			given[i] = defaultValue(ctx, param.Default, defaultArgs(invocation.Params[:i], given), frame)
		}
	}
	return args
}

// defaultValue calls the function that ref refers to. frame is the one of the call that omits the argument.
func defaultValue(ctx *extern.Context, ref bir.DefaultRef, args []values.BalValue, frame *Frame) values.BalValue {
	switch ref := ref.(type) {
	case *bir.InternalRef:
		fn := enclosingFunction(frame).Module().Function(ref.Index)
		return callFunction(ctx, newClosure(fn, nil), args)
	case *bir.ExternalRef:
		return callFunction(ctx, newClosure(mustLookupFunction(ctx, ref.Name.String()), nil), args)
	case *bir.FunctionValue:
		fn := getOperandValue(ctx, &ref.Fn, frame).(*values.Function)
		return callFunction(ctx, fn.Invoke, args)
	default:
		panic(fmt.Sprintf("unexpected default reference: %T", ref))
	}
}

// defaultArgs returns the arguments of a default function: the ones for the named parameters before the defaulted one
// (see model.UntypedFunctionSignature.DefaultClosureParams).
func defaultArgs(params []bir.Param, args []values.BalValue) []values.BalValue {
	named := make([]values.BalValue, 0, len(params))
	for i := range params {
		if params[i].Name != "" {
			named = append(named, args[i])
		}
	}
	return named
}

// enclosingFunction returns the function that is running in frame, which can be the frame of a block inside it.
func enclosingFunction(frame *Frame) *modules.Function {
	for frame.Function() == nil {
		frame = frame.Parent()
	}
	return frame.Function()
}
