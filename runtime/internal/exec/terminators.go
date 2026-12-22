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
	"github.com/ballerina-nutcracker/ballerina/model"
	"github.com/ballerina-nutcracker/ballerina/runtime/extern"
	"github.com/ballerina-nutcracker/ballerina/runtime/internal/modules"
	"github.com/ballerina-nutcracker/ballerina/semtypes"
	"github.com/ballerina-nutcracker/ballerina/values"
)

func execStartAction(ctx *extern.Context, action *bir.StartAction, frame *Frame) *bir.BIRBasicBlock {
	if ctx.HoldsLock() {
		panic(values.NewError(semtypes.Error, "attempted strand start while holding a lock", nil, "", nil))
	}
	call := bootstrapCall(ctx, action.Invocation, frame)
	spawnFrames := snapshotSpawnFrames(ctx.CallStack.(*callStack))
	spawnFrames[len(spawnFrames)-1].location = action.Pos
	future := startFuture(ctx, call, spawnFrames, action.IsIsolated, action.LhsOp.VariableDcl.GetType())
	setOperandValue(ctx, action.LhsOp, frame, future)
	return action.ThenBB
}

// bootstrapCall evaluates invocation's operands and resolves its callee on the calling strand.
func bootstrapCall(ctx *extern.Context, invocation bir.Invocation, frame *Frame) *bootstrappedCall {
	var args []values.BalValue
	var handle *InvokableHandle
	var err error
	switch invocation := invocation.(type) {
	case *bir.FunctionInvocation:
		args = callArgs(ctx, invocation.Args, invocation.Rest, frame)
		handle, err = newLookupKeyHandle(ctx.Env, invocation.LookupKey, nil)
	case *bir.FunctionValueInvocation:
		args = callArgs(ctx, invocation.Args, invocation.Rest, frame)
		fn := getOperandValue(ctx, &invocation.Function, frame).(*values.Function)
		handle, err = NewFunctionValueHandle(ctx.Env, fn)
	case *bir.MethodInvocation:
		args = extractMethodArgs(ctx, invocation, frame)
		handle, err = newLookupKeyHandle(ctx.Env, methodLookupKey(args[0].(*values.Object), invocation.Name), nil)
	case *bir.ResourceInvocation:
		receiver := getOperandValue(ctx, &invocation.Receiver, frame).(*values.Object)
		path := extractArgs(ctx, invocation.PathSegments, frame)
		args = callArgs(ctx, invocation.Args, invocation.Rest, frame)
		handle = lookupSelectedResourceMethod(ctx, receiver, invocation, path)
	default:
		panic(fmt.Sprintf("unexpected invocation type: %T", invocation))
	}
	if err != nil {
		panic(err)
	}
	return &bootstrappedCall{handle: handle, args: args}
}

func execSingleWaitAction(ctx *extern.Context, action *bir.SingleWaitAction, frame *Frame) *bir.BIRBasicBlock {
	future := getOperandValue(ctx, &action.Future, frame).(*values.Future)
	setOperandValue(ctx, action.LhsOp, frame, waitFuture(ctx, future))
	return action.ThenBB
}

func execAlternateWaitAction(ctx *extern.Context, action *bir.AlternateWaitAction, frame *Frame) *bir.BIRBasicBlock {
	futures := make([]*values.Future, len(action.Futures))
	for i := range action.Futures {
		futures[i] = getOperandValue(ctx, &action.Futures[i], frame).(*values.Future)
	}
	setOperandValue(ctx, action.LhsOp, frame, waitAnyFuture(ctx, futures))
	return action.ThenBB
}

func execMultipleWaitAction(ctx *extern.Context, action *bir.MultipleWaitAction, frame *Frame) *bir.BIRBasicBlock {
	if len(action.Futures) != len(action.FieldNames) {
		// I dont' think this can happen at runtime, if so that's a bir gen error
		panic("multiple wait field and future count mismatch")
	}
	futures := make([]*values.Future, len(action.Futures))
	for i := range action.Futures {
		futures[i] = getOperandValue(ctx, &action.Futures[i], frame).(*values.Future)
	}
	results := waitAllFutures(ctx, futures)
	entries := make([]values.MapEntry, len(results))
	for i, result := range results {
		entries[i] = values.MapEntry{Key: action.FieldNames[i], Value: result}
	}
	atomic := semtypes.ToMappingAtomicType(ctx.TypeCtx(), action.Type)
	if atomic == nil {
		panic("multiple wait result type has no mapping atomic representation")
	}
	setOperandValue(ctx, action.LhsOp, frame, values.NewMap(action.Type, atomic, false, entries))
	return action.ThenBB
}

func waitAllFutures(ctx *extern.Context, futures []*values.Future) []values.BalValue {
	results := make([]values.BalValue, len(futures))
	completed := make([]bool, len(futures))
	remaining := len(futures)
	for i, future := range futures {
		if future.Claim() {
			continue
		}
		// I am not entirely sure this is the correct behaviour. This means you can multiple wait on a given future any number of
		// of times as long as you have another fresh future.
		results[i] = values.NewError(semtypes.Error, "multiple waits on the same future is not allowed", nil, "", nil)
		completed[i] = true
		remaining--
	}
	for remaining > 0 {
		<-ctx.Yield()
		for i, future := range futures {
			if completed[i] || !future.IsComplete() {
				continue
			}
			results[i] = future.GetClaimed()
			completed[i] = true
			remaining--
		}
	}
	return results
}

func waitFuture(ctx *extern.Context, future *values.Future) values.BalValue {
	for {
		<-ctx.Yield()
		if future.IsComplete() {
			return future.Get()
		}
	}
}

func waitAnyFuture(ctx *extern.Context, futures []*values.Future) values.BalValue {
	completed := make([]bool, len(futures))
	remaining := len(futures)
	var lastError *values.Error
	for remaining > 0 {
		<-ctx.Yield()
		idx, found := earliestCompletedFuture(futures, completed)
		if !found {
			continue
		}
		future := futures[idx]
		result := future.Get()
		err, ok := result.(*values.Error)
		if !ok {
			return result
		}
		lastError = err
		for i, candidate := range futures {
			if !completed[i] && candidate == future {
				completed[i] = true
				remaining--
			}
		}
	}
	return lastError
}

func earliestCompletedFuture(futures []*values.Future, completed []bool) (int, bool) {
	earliest := 0
	found := false
	for i, future := range futures {
		if completed[i] || !future.IsComplete() {
			continue
		}
		if !found || futures[earliest].IsAfter(future) {
			earliest = i
			found = true
		}
	}
	return earliest, found
}

func execBranch(ctx *extern.Context, branchTerm *bir.Branch, frame *Frame) *bir.BIRBasicBlock {
	if getOperandValue(ctx, branchTerm.Op, frame).(bool) {
		return branchTerm.TrueBB
	}
	return branchTerm.FalseBB
}

func execFunctionCall(ctx *extern.Context, call *bir.FunctionCall, frame *Frame) *bir.BIRBasicBlock {
	args := callArgs(ctx, call.Invocation.Args, call.Invocation.Rest, frame)
	var result values.BalValue
	if call.Cached.IsSet() {
		result = executeCached(ctx, &call.Cached, args)
	} else {
		result = lookupAndExecute(ctx, &call.Cached, call.Invocation.LookupKey, call.Invocation.Name, args)
	}
	return finishCall(ctx, call.LhsOp, result, call.ThenBB, frame)
}

func execMethodCall(ctx *extern.Context, call *bir.MethodCall, frame *Frame) *bir.BIRBasicBlock {
	args := extractMethodArgs(ctx, &call.Invocation, frame)
	lookupKey := methodLookupKey(args[0].(*values.Object), call.Invocation.Name)
	var result values.BalValue
	if call.CachedLookupKey == lookupKey && call.Cached.IsSet() {
		result = executeCached(ctx, &call.Cached, args)
	} else {
		call.Cached = bir.CalleeCache{}
		call.CachedLookupKey = lookupKey
		result = lookupAndExecute(ctx, &call.Cached, lookupKey, call.Invocation.Name, args)
	}
	return finishCall(ctx, call.LhsOp, result, call.ThenBB, frame)
}

func methodLookupKey(receiver *values.Object, name model.Name) string {
	lookupKey, found := receiver.MethodLookupKey(name.Value())
	if !found {
		panic(values.NewError(semtypes.Error, "function not found: "+name.Value(), nil, "", nil))
	}
	return lookupKey
}

func executeCached(ctx *extern.Context, cached *bir.CalleeCache, args []values.BalValue) values.BalValue {
	if cached.BIRFunc != nil {
		return executeFunction(ctx, cached.BIRFunc, args, nil)
	}
	return executeNative(ctx, cached.NativeFunc, args)
}

// lookupAndExecute calls the function registered under lookupKey and records it in cache, except for runtime
// builtins, which are looked up on every call.
func lookupAndExecute(ctx *extern.Context, cache *bir.CalleeCache, lookupKey string, name model.Name, args []values.BalValue) values.BalValue {
	reg := ctx.Env.Registry.(*modules.Registry)
	if builtin := reg.GetRuntimeBuiltin(lookupKey); builtin != nil {
		return executeNative(ctx, builtin, args)
	}
	if fn := reg.GetBIRFunction(lookupKey); fn != nil {
		cache.BIRFunc = fn
		return executeFunction(ctx, fn, args, nil)
	}
	if externFn := reg.GetNativeFunction(lookupKey); externFn != nil {
		cache.NativeFunc = externFn.Impl
		return executeNative(ctx, externFn.Impl, args)
	}
	panic(values.NewError(semtypes.Error, "function not found: "+name.Value(), nil, "", nil))
}

func executeNative(ctx *extern.Context, fn extern.NativeFunc, args []values.BalValue) values.BalValue {
	result, err := fn(ctx, args)
	if err != nil {
		panicWithExternError(err)
	}
	return result
}

// finishCall stores the result of a call and returns the block the calling strand continues at.
func finishCall(ctx *extern.Context, lhsOp *bir.BIROperand, result values.BalValue, thenBB *bir.BIRBasicBlock, frame *Frame) *bir.BIRBasicBlock {
	if lhsOp != nil {
		setOperandValue(ctx, lhsOp, frame, result)
	}
	return thenBB
}

func execResourceCall(ctx *extern.Context, call *bir.ResourceCall, frame *Frame) *bir.BIRBasicBlock {
	receiver := getOperandValue(ctx, &call.Invocation.Receiver, frame).(*values.Object)
	path := extractArgs(ctx, call.Invocation.PathSegments, frame)
	method := lookupSelectedResourceMethod(ctx, receiver, &call.Invocation, path)
	args := callArgs(ctx, call.Invocation.Args, call.Invocation.Rest, frame)
	result, err := method.invoke(ctx, args)
	if err != nil {
		panicWithExternError(err)
	}
	return finishCall(ctx, call.LhsOp, result, call.ThenBB, frame)
}

// lookupSelectedResourceMethod returns the receiver's resource method whose member name is the call's.
func lookupSelectedResourceMethod(ctx *extern.Context, receiver *values.Object, call *bir.ResourceInvocation, path []values.BalValue) *InvokableHandle {
	entries, _ := receiver.ResourceEntries(call.MethodName)
	for i := range entries {
		if entries[i].MemberName != call.MemberName {
			continue
		}
		handle, err := newResourceHandle(ctx.Env, receiver, &entries[i], path)
		if err != nil {
			panic(err)
		}
		return handle
	}
	panic(fmt.Sprintf("internal error: object of type %s has no resource method %s",
		semtypes.ToString(ctx.TypeCtx(), receiver.Type), call.MemberName))
}

func resourceFnCandidates(ctx *extern.Context, receiver *values.Object, methodName string, pathVals []values.BalValue) []*values.ResourceEntry {
	candidates, ok := receiver.ResourceEntries(methodName)
	if !ok {
		return nil
	}
	shapes := make([]semtypes.SemType, len(pathVals))
	for i, v := range pathVals {
		shapes[i] = values.SemTypeForValue(v)
	}
	var matches []*values.ResourceEntry
	for i := range candidates {
		if resourcePathMatches(ctx, &candidates[i], shapes) {
			matches = append(matches, &candidates[i])
		}
	}
	return matches
}

func resourcePathMatches(ctx *extern.Context, entry *values.ResourceEntry, shapes []semtypes.SemType) bool {
	requiredLen := len(entry.PathSegments)
	if len(shapes) < requiredLen {
		return false
	}
	tyCx := ctx.TypeCtx()
	for i := range requiredLen {
		if !semtypes.IsSubtype(tyCx, shapes[i], entry.PathSegments[i].Ty) {
			return false
		}
	}
	if len(shapes) == requiredLen {
		return true
	}
	if semtypes.IsNever(entry.RestSegmentTy) {
		return false
	}
	for i := requiredLen; i < len(shapes); i++ {
		if !semtypes.IsSubtype(tyCx, shapes[i], entry.RestSegmentTy) {
			return false
		}
	}
	return true
}

func buildResourceCallArgs(ctx *extern.Context, receiver *values.Object, match *values.ResourceEntry, pathVals, argVals []values.BalValue) []values.BalValue {
	k := len(match.PathSegments)
	result := make([]values.BalValue, 0, 1+len(pathVals)+len(argVals))
	result = append(result, receiver)
	for i := range k {
		if _, isLiteral := values.LiteralPathSegment(match.PathSegments[i]); !isLiteral {
			result = append(result, pathVals[i])
		}
	}
	if !semtypes.IsNever(match.RestSegmentTy) {
		restVals := pathVals[k:]
		// FIXME: https://github.com/ballerina-nutcracker/ballerina/issues/471
		listDefn := semtypes.NewListDefinition()
		restListTy := listDefn.Define(ctx.TypeEnv(), nil, semtypes.ListRest(match.RestSegmentTy),
			semtypes.ListMutability(semtypes.CellMutabilityNone))
		atomic := semtypes.ToListAtomicType(ctx.TypeEnv(), restListTy)
		if atomic == nil {
			panic("rest segment type has no list atomic representation")
		}
		initial := make([]values.BalValue, len(restVals))
		copy(initial, restVals)
		restList := values.NewList(restListTy, atomic, true, nil, len(restVals), initial)
		result = append(result, restList)
	}
	result = append(result, argVals...)
	return result
}

func execFunctionValueCall(ctx *extern.Context, call *bir.FunctionValueCall, frame *Frame) *bir.BIRBasicBlock {
	args := callArgs(ctx, call.Invocation.Args, call.Invocation.Rest, frame)
	fnValue := getOperandValue(ctx, &call.Invocation.Function, frame).(*values.Function)
	args = withReceiver(fnValue, args)
	lookupKey := fnValue.LookupKey
	reg := ctx.Env.Registry.(*modules.Registry)
	var result values.BalValue
	if builtin := reg.GetRuntimeBuiltin(lookupKey); builtin != nil {
		result = executeNative(ctx, builtin, args)
	} else if fn := reg.GetBIRFunction(lookupKey); fn != nil {
		result = executeFunction(ctx, fn, args, parentFrameFromFunctionValue(fnValue))
	} else if externFn := reg.GetNativeFunction(lookupKey); externFn != nil {
		result = executeNative(ctx, externFn.Impl, args)
	} else {
		panic(values.NewError(semtypes.Error, "function not found: "+lookupKey, nil, "", nil))
	}
	return finishCall(ctx, call.LhsOp, result, call.ThenBB, frame)
}

// extractMethodArgs returns the receiver followed by the arguments of invocation.
func extractMethodArgs(ctx *extern.Context, invocation *bir.MethodInvocation, frame *Frame) []values.BalValue {
	if invocation.Rest != nil {
		receiver := getOperandValue(ctx, &invocation.Receiver, frame)
		return slices.Insert(callArgs(ctx, invocation.Args, invocation.Rest, frame), 0, receiver)
	}
	args := make([]values.BalValue, 1+len(invocation.Args))
	args[0] = getOperandValue(ctx, &invocation.Receiver, frame)
	extractArgsInto(ctx, args[1:], invocation.Args, frame)
	return args
}

// callArgs returns the arguments of a call: operands, then what rest binds after them.
func callArgs(ctx *extern.Context, operands []bir.BIROperand, rest *bir.RestArgument, frame *Frame) []values.BalValue {
	args := extractArgs(ctx, operands, frame)
	if rest != nil {
		args = bindRestArgument(ctx, args, rest, frame)
	}
	return args
}

func extractArgs(ctx *extern.Context, operands []bir.BIROperand, frame *Frame) []values.BalValue {
	args := make([]values.BalValue, len(operands))
	extractArgsInto(ctx, args, operands, frame)
	return args
}

func extractArgsInto(ctx *extern.Context, args []values.BalValue, operands []bir.BIROperand, frame *Frame) {
	for i := range operands {
		args[i] = getOperandValue(ctx, &operands[i], frame)
	}
}

func execPanic(ctx *extern.Context, panicTerm *bir.Panic, frame *Frame) *bir.BIRBasicBlock {
	errVal := getOperandValue(ctx, panicTerm.ErrorOp, frame)
	panic(errVal)
}
