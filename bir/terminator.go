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

package bir

import (
	"fmt"

	"github.com/ballerina-nutcracker/ballerina/model"
	"github.com/ballerina-nutcracker/ballerina/runtime/extern"
	"github.com/ballerina-nutcracker/ballerina/semtypes"
)

type BIRTerminator = BIRInstruction

// Invocation is what to call and with which arguments, without how the calling strand continues. Each call
// instruction holds the invocation it executes by value; StartAction holds any of them.
//
// The implementations are *FunctionInvocation, *FunctionValueInvocation, *MethodInvocation and
// *ResourceInvocation.
type Invocation interface {
	isInvocation()
}

type (
	birTerminatorBase struct {
		birInstructionBase
		ThenBB *BIRBasicBlock
	}

	Goto struct {
		birTerminatorBase
	}

	// FunctionInvocation calls a function known at compile time. Whether LookupKey names a BIR function, a native
	// function or a runtime builtin is only known at run time.
	FunctionInvocation struct {
		Name      model.Name
		CalleePkg *model.PackageID
		LookupKey string
		Args      []BIROperand
		// Rest is option (a) of the rest-argument sketch, nil when the call has no rest argument.
		Rest *RestArgument
	}

	// FunctionValueInvocation calls the function value held by Function.
	FunctionValueInvocation struct {
		Function BIROperand
		Args     []BIROperand
		Rest     *RestArgument
	}

	// MethodInvocation calls the method the receiver's class declares under Name. A remote method's Name is
	// mangled by model.RemoteMethodName. Args excludes the receiver.
	MethodInvocation struct {
		Receiver BIROperand
		Name     model.Name
		Args     []BIROperand
		Rest     *RestArgument
	}

	// ResourceInvocation calls the receiver's resource method whose object member name is MemberName
	// (semtypes.ResourceMemberName), selected at compile time. Args excludes the receiver and the path.
	ResourceInvocation struct {
		Receiver     BIROperand
		PathSegments []BIROperand
		MethodName   string
		MemberName   string
		Args         []BIROperand
		Rest         *RestArgument
	}

	// CalleeCache is the callee a call instruction resolved on an earlier execution. At most one field is set.
	CalleeCache struct {
		BIRFunc    *BIRFunction
		NativeFunc extern.NativeFunc
	}

	FunctionCall struct {
		birTerminatorBase
		Invocation FunctionInvocation
		Cached     CalleeCache
	}

	FunctionValueCall struct {
		birTerminatorBase
		Invocation FunctionValueInvocation
	}

	MethodCall struct {
		birTerminatorBase
		Invocation MethodInvocation
		Cached     CalleeCache
		// CachedLookupKey is the method lookup key Cached was resolved from. The receiver's class can differ
		// between executions, so Cached applies only to receivers that resolve to this key.
		CachedLookupKey string
	}

	ResourceCall struct {
		birTerminatorBase
		Invocation ResourceInvocation
	}

	Return struct {
		birTerminatorBase
	}

	Branch struct {
		birTerminatorBase
		Op      *BIROperand
		TrueBB  *BIRBasicBlock
		FalseBB *BIRBasicBlock
	}

	Panic struct {
		birTerminatorBase
		ErrorOp *BIROperand
	}

	LockStart struct {
		birTerminatorBase
		LockKey string
	}

	LockEnd struct {
		birTerminatorBase
		LockKey string
	}

	StartAction struct {
		birTerminatorBase
		Invocation Invocation
		IsIsolated bool
	}

	SingleWaitAction struct {
		birTerminatorBase
		Future BIROperand
	}

	AlternateWaitAction struct {
		birTerminatorBase
		Futures []BIROperand
	}

	MultipleWaitAction struct {
		birTerminatorBase
		Futures    []BIROperand
		FieldNames []string
		Type       semtypes.SemType
	}
)

var (
	_ BIRTerminator        = &Goto{}
	_ BIRAssignInstruction = &FunctionCall{}
	_ BIRAssignInstruction = &FunctionValueCall{}
	_ BIRAssignInstruction = &MethodCall{}
	_ BIRAssignInstruction = &ResourceCall{}
	_ BIRTerminator        = &Return{}
	_ BIRTerminator        = &Branch{}
	_ BIRTerminator        = &Panic{}
	_ BIRTerminator        = &LockStart{}
	_ BIRTerminator        = &LockEnd{}
	_ BIRAssignInstruction = &StartAction{}
	_ BIRAssignInstruction = &SingleWaitAction{}
	_ BIRAssignInstruction = &AlternateWaitAction{}
	_ BIRAssignInstruction = &MultipleWaitAction{}

	_ Invocation = &FunctionInvocation{}
	_ Invocation = &FunctionValueInvocation{}
	_ Invocation = &MethodInvocation{}
	_ Invocation = &ResourceInvocation{}
)

func (g *Goto) GetKind() InstructionKind {
	return InstructionKindGoto
}

func NewReturn(pos Location) *Return {
	return &Return{
		Pos: pos,
	}
}

func NewGoto(thenBB *BIRBasicBlock, pos Location) *Goto {
	return &Goto{
		Pos:    pos,
		ThenBB: thenBB,
	}
}

func (*FunctionInvocation) isInvocation()      {}
func (*FunctionValueInvocation) isInvocation() {}
func (*MethodInvocation) isInvocation()        {}
func (*ResourceInvocation) isInvocation()      {}

func (c *CalleeCache) IsSet() bool { return c.BIRFunc != nil || c.NativeFunc != nil }

func (c *FunctionCall) GetKind() InstructionKind   { return InstructionKindCall }
func (c *FunctionCall) GetLhsOperand() *BIROperand { return c.LhsOp }

func (c *FunctionValueCall) GetKind() InstructionKind   { return InstructionKindFPCall }
func (c *FunctionValueCall) GetLhsOperand() *BIROperand { return c.LhsOp }

func (c *MethodCall) GetKind() InstructionKind   { return InstructionKindMethodCall }
func (c *MethodCall) GetLhsOperand() *BIROperand { return c.LhsOp }

func (c *ResourceCall) GetKind() InstructionKind   { return InstructionKindResourceCall }
func (c *ResourceCall) GetLhsOperand() *BIROperand { return c.LhsOp }

// NewCall returns the call instruction that executes invocation, stores its result in lhsOp and continues at thenBB.
func NewCall(invocation Invocation, thenBB *BIRBasicBlock, lhsOp *BIROperand, pos Location) BIRTerminator {
	switch invocation := invocation.(type) {
	case *FunctionInvocation:
		return &FunctionCall{Pos: pos, LhsOp: lhsOp, ThenBB: thenBB, Invocation: *invocation}
	case *FunctionValueInvocation:
		return &FunctionValueCall{Pos: pos, LhsOp: lhsOp, ThenBB: thenBB, Invocation: *invocation}
	case *MethodInvocation:
		return &MethodCall{Pos: pos, LhsOp: lhsOp, ThenBB: thenBB, Invocation: *invocation}
	case *ResourceInvocation:
		return &ResourceCall{Pos: pos, LhsOp: lhsOp, ThenBB: thenBB, Invocation: *invocation}
	default:
		panic(fmt.Sprintf("unexpected invocation type: %T", invocation))
	}
}

func (r *Return) GetKind() InstructionKind {
	return InstructionKindReturn
}

func (b *Branch) GetKind() InstructionKind {
	return InstructionKindBranch
}

func (p *Panic) GetKind() InstructionKind {
	return InstructionKindPanic
}

func (l *LockStart) GetKind() InstructionKind {
	return InstructionKindLock
}

func (l *LockEnd) GetKind() InstructionKind {
	return InstructionKindUnlock
}

func NewLockStart(key string, thenBB *BIRBasicBlock, pos Location) *LockStart {
	return &LockStart{
		Pos:     pos,
		ThenBB:  thenBB,
		LockKey: key,
	}
}

func NewLockEnd(key string, thenBB *BIRBasicBlock, pos Location) *LockEnd {
	return &LockEnd{
		Pos:     pos,
		ThenBB:  thenBB,
		LockKey: key,
	}
}

func NewPanic(errorOp *BIROperand, pos Location) *Panic {
	return &Panic{
		Pos:     pos,
		ErrorOp: errorOp,
	}
}

func (s *StartAction) GetKind() InstructionKind   { return InstructionKindAsyncCall }
func (s *StartAction) GetLhsOperand() *BIROperand { return s.LhsOp }

func NewStartAction(invocation Invocation, isolated bool, thenBB *BIRBasicBlock, lhsOp *BIROperand, pos Location) *StartAction {
	return &StartAction{
		Pos:        pos,
		LhsOp:      lhsOp,
		ThenBB:     thenBB,
		Invocation: invocation,
		IsIsolated: isolated,
	}
}

func (s *SingleWaitAction) GetKind() InstructionKind   { return InstructionKindWait }
func (s *SingleWaitAction) GetLhsOperand() *BIROperand { return s.LhsOp }

func NewSingleWaitAction(future BIROperand, thenBB *BIRBasicBlock, lhsOp *BIROperand, pos Location) *SingleWaitAction {
	return &SingleWaitAction{
		Pos:    pos,
		LhsOp:  lhsOp,
		ThenBB: thenBB,
		Future: future,
	}
}

func (a *AlternateWaitAction) GetKind() InstructionKind   { return InstructionKindAlternateWait }
func (a *AlternateWaitAction) GetLhsOperand() *BIROperand { return a.LhsOp }

func NewAlternateWaitAction(futures []BIROperand, thenBB *BIRBasicBlock, lhsOp *BIROperand, pos Location) *AlternateWaitAction {
	return &AlternateWaitAction{
		Pos:     pos,
		LhsOp:   lhsOp,
		ThenBB:  thenBB,
		Futures: futures,
	}
}

func (m *MultipleWaitAction) GetKind() InstructionKind   { return InstructionKindWaitAll }
func (m *MultipleWaitAction) GetLhsOperand() *BIROperand { return m.LhsOp }

func NewMultipleWaitAction(futures []BIROperand, fieldNames []string, ty semtypes.SemType, thenBB *BIRBasicBlock, lhsOp *BIROperand, pos Location) *MultipleWaitAction {
	return &MultipleWaitAction{
		Pos:        pos,
		LhsOp:      lhsOp,
		ThenBB:     thenBB,
		Futures:    futures,
		FieldNames: fieldNames,
		Type:       ty,
	}
}

func NewBranch(op *BIROperand, trueBB, falseBB *BIRBasicBlock, pos Location) *Branch {
	return &Branch{
		Pos:     pos,
		ThenBB:  trueBB,
		Op:      op,
		TrueBB:  trueBB,
		FalseBB: falseBB,
	}
}
