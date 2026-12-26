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
	"sync/atomic"

	"github.com/ballerina-nutcracker/ballerina/bir"
	"github.com/ballerina-nutcracker/ballerina/runtime/extern"
	"github.com/ballerina-nutcracker/ballerina/runtime/internal/modules"
	"github.com/ballerina-nutcracker/ballerina/semtypes"
	"github.com/ballerina-nutcracker/ballerina/values"
)

// callTarget is a function found in the registry. Exactly one of birFn and native is set.
type callTarget struct {
	lookupKey string
	birFn     *bir.BIRFunction
	native    extern.NativeFunc
}

// maxCallTargets limits the search in resolveTarget. A call with more targets looks up the others each time.
const maxCallTargets = 4

// callData is what the runtime attaches to a call instruction, so that running it again skips the
// registry. Concurrent strands share it, so it is not mutated once stored.
type callData struct {
	// targets has functions that the call ran. An indirect call can run a different one each time.
	targets []callTarget
	// defaults has the function for each defaultable parameter of an indirect call.
	defaults []callTarget
}

// preparedCall is an invocation with its target and arguments resolved.
type preparedCall struct {
	target      *callTarget
	parentFrame *Frame
	args        []values.BalValue
}

func (t *callTarget) call(ctx *extern.Context, args []values.BalValue, parentFrame *Frame) values.BalValue {
	if t.birFn != nil {
		return executeFunction(ctx, t.birFn, args, parentFrame)
	}
	result, err := t.native(ctx, args)
	if err != nil {
		panicWithExternError(err)
	}
	return result
}

func lookupTarget(reg *modules.Registry, lookupKey string) (callTarget, error) {
	if builtin := reg.GetRuntimeBuiltin(lookupKey); builtin != nil {
		return callTarget{lookupKey: lookupKey, native: builtin}, nil
	}
	if fn := reg.GetBIRFunction(lookupKey); fn != nil {
		return callTarget{lookupKey: lookupKey, birFn: fn}, nil
	}
	if externFn := reg.GetNativeFunction(lookupKey); externFn != nil {
		return callTarget{lookupKey: lookupKey, native: externFn.Impl}, nil
	}
	return callTarget{}, fmt.Errorf("function not found: %s", lookupKey)
}

func execCall(ctx *extern.Context, call *bir.Call, frame *Frame) *bir.BIRBasicBlock {
	var result values.BalValue
	// This does not use prepareInvocation, because each Go call added here makes calls measurably slower.
	switch invocation := call.Invocation.(type) {
	case *bir.InvokeDirect:
		args := extractArgs(ctx, invocation.Args, frame)
		result = directTarget(ctx, invocation, &call.RuntimeData).call(ctx, args, nil)
	case *bir.InvokeIndirect:
		prepared := prepareIndirect(ctx, invocation, &call.RuntimeData, frame)
		result = prepared.target.call(ctx, prepared.args, prepared.parentFrame)
	default:
		panic(fmt.Sprintf("unexpected invocation: %T", invocation))
	}
	if call.LhsOp != nil {
		setOperandValue(ctx, call.LhsOp, frame, result)
	}
	return call.ThenBB
}

func directTarget(ctx *extern.Context, direct *bir.InvokeDirect, runtimeData *atomic.Value) *callTarget {
	if data, ok := runtimeData.Load().(*callData); ok {
		return &data.targets[0]
	}
	return resolveTarget(ctx, direct.Function.String(), runtimeData)
}

func prepareInvocation(ctx *extern.Context, invocation bir.Invocation, runtimeData *atomic.Value, frame *Frame) preparedCall {
	switch invocation := invocation.(type) {
	case *bir.InvokeDirect:
		args := extractArgs(ctx, invocation.Args, frame)
		return preparedCall{target: directTarget(ctx, invocation, runtimeData), args: args}
	case *bir.InvokeIndirect:
		return prepareIndirect(ctx, invocation, runtimeData, frame)
	default:
		panic(fmt.Sprintf("unexpected invocation: %T", invocation))
	}
}

func prepareIndirect(ctx *extern.Context, invocation *bir.InvokeIndirect, runtimeData *atomic.Value, frame *Frame) preparedCall {
	switch callee := invocation.Callee.(type) {
	case *bir.FunctionValue:
		fn := getOperandValue(ctx, &callee.Fn, frame).(*values.Function)
		args := matchArgs(ctx, invocation, 0, runtimeData, frame)
		return preparedCall{
			target:      resolveTarget(ctx, fn.LookupKey, runtimeData),
			parentFrame: parentFrameFromFunctionValue(fn),
			args:        withReceiver(fn, args),
		}
	case *bir.Method:
		receiver := getOperandValue(ctx, &callee.Receiver, frame).(*values.Object)
		args := matchArgs(ctx, invocation, 1, runtimeData, frame)
		args[0] = receiver
		lookupKey, found := receiver.MethodLookupKey(callee.Name)
		if !found {
			panic(values.NewError(semtypes.Error, "function not found: "+callee.Name, nil, "", nil))
		}
		return preparedCall{target: resolveTarget(ctx, lookupKey, runtimeData), args: args}
	case *bir.ResourceMethod:
		receiver := getOperandValue(ctx, &callee.Receiver, frame).(*values.Object)
		entry := selectedResourceEntry(ctx, receiver, callee)
		path := extractArgs(ctx, callee.Path, frame)
		args := matchArgs(ctx, invocation, 0, runtimeData, frame)
		return preparedCall{
			target: resolveTarget(ctx, entry.FunctionLookupKey, runtimeData),
			args:   buildResourceCallArgs(ctx, receiver, entry, path, args),
		}
	default:
		panic(fmt.Sprintf("unexpected callee: %T", callee))
	}
}

// resolveTarget returns the function registered under lookupKey. runtimeData keeps the first few that the
// call runs.
func resolveTarget(ctx *extern.Context, lookupKey string, runtimeData *atomic.Value) *callTarget {
	data, _ := runtimeData.Load().(*callData)
	if data != nil {
		for i := range data.targets {
			if data.targets[i].lookupKey == lookupKey {
				return &data.targets[i]
			}
		}
	}
	reg := ctx.Env.Registry.(*modules.Registry)
	if builtin := reg.GetRuntimeBuiltin(lookupKey); builtin != nil {
		// Builtins are bound to a runtime, and the instruction can run in another one later.
		return &callTarget{lookupKey: lookupKey, native: builtin}
	}
	target, err := lookupTarget(reg, lookupKey)
	if err != nil {
		panicWithExternError(err)
	}
	updated := &callData{}
	if data != nil {
		*updated = *data
	}
	if len(updated.targets) == maxCallTargets {
		return &target
	}
	updated.targets = append(slices.Clone(updated.targets), target)
	runtimeData.Store(updated)
	return &target
}

// matchArgs matches the arguments of a call against the type of the callee at the call site. The result
// starts with reserved empty elements.
func matchArgs(ctx *extern.Context, invocation *bir.InvokeIndirect, reserved int, runtimeData *atomic.Value, frame *Frame) []values.BalValue {
	args := make([]values.BalValue, reserved+max(len(invocation.Args), len(invocation.Type.Params)))
	matched := args[reserved:]
	for i := range invocation.Args {
		matched[i] = getOperandValue(ctx, &invocation.Args[i], frame)
	}
	if len(invocation.Args) < len(matched) {
		fillOmittedArgs(ctx, invocation, matched, runtimeData, frame)
	}
	return args
}

// fillOmittedArgs sets the elements of args that follow the positional arguments: to the argument given
// by name, or else to the default value.
func fillOmittedArgs(ctx *extern.Context, invocation *bir.InvokeIndirect, args []values.BalValue, runtimeData *atomic.Value, frame *Frame) {
	params := invocation.Type.Params
	var named *values.Map
	if invocation.Rest != nil {
		named = getOperandValue(ctx, invocation.Rest, frame).(*values.Map)
	}
	defaults := resolveDefaults(ctx, params, runtimeData, frame)
	scope := resolveFrame(frame, bir.AbsoluteAddress(invocation.Type.Scope, 0))
	for i := len(invocation.Args); i < len(params); i++ {
		if named != nil {
			if value, ok := named.Get(params[i].Name); ok {
				args[i] = value
				continue
			}
		}
		args[i] = defaults[i].call(ctx, defaultArgs(params[:i], args), scope)
	}
}

// defaultArgs returns the arguments of a default function, given the parameters before the defaulted one.
func defaultArgs(params []bir.Param, args []values.BalValue) []values.BalValue {
	named := make([]values.BalValue, 0, len(params))
	for i := range params {
		if params[i].Name != "" {
			named = append(named, args[i])
		}
	}
	return named
}

func resolveDefaults(ctx *extern.Context, params []bir.Param, runtimeData *atomic.Value, frame *Frame) []callTarget {
	data, _ := runtimeData.Load().(*callData)
	if data != nil && data.defaults != nil {
		return data.defaults
	}
	updated := &callData{defaults: make([]callTarget, len(params))}
	if data != nil {
		updated.targets = data.targets
	}
	for i := range params {
		if params[i].Default != nil {
			updated.defaults[i] = resolveDefault(ctx, params[i].Default, frame)
		}
	}
	runtimeData.Store(updated)
	return updated.defaults
}

func resolveDefault(ctx *extern.Context, ref bir.DefaultRef, frame *Frame) callTarget {
	reg := ctx.Env.Registry.(*modules.Registry)
	switch ref := ref.(type) {
	case bir.InternalRef:
		fn := &reg.PackageOfFunction(enclosingFunctionKey(frame)).Functions[ref.Index]
		return callTarget{lookupKey: fn.FunctionLookupKey, birFn: fn}
	case bir.ExternalRef:
		target, err := lookupTarget(reg, ref.Name.String())
		if err != nil {
			panicWithExternError(err)
		}
		return target
	default:
		panic(fmt.Sprintf("unexpected default reference: %T", ref))
	}
}

// enclosingFunctionKey returns the lookup key of the function that is running in frame. Only the
// outermost frame of a function has it.
func enclosingFunctionKey(frame *Frame) string {
	for frame.FunctionKey() == "" {
		frame = frame.Parent()
	}
	return frame.FunctionKey()
}
