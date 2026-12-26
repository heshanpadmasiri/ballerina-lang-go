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

package codec

import (
	"bytes"
	"fmt"

	"github.com/ballerina-nutcracker/ballerina/bir"
)

type invocationKind uint8

const (
	invocationKindDirect invocationKind = iota
	invocationKindIndirect
)

type calleeKind uint8

const (
	calleeKindFunctionValue calleeKind = iota
	calleeKindMethod
	calleeKindResourceMethod
)

type defaultRefKind uint8

const (
	defaultRefKindNone defaultRefKind = iota
	defaultRefKindInternal
	defaultRefKindExternal
)

func (bw *birWriter) writeInvocation(buf *bytes.Buffer, invocation bir.Invocation) {
	switch invocation := invocation.(type) {
	case *bir.InvokeDirect:
		write(buf, invocationKindDirect)
		bw.writeQualifiedName(buf, invocation.Function)
		bw.writeOperands(buf, invocation.Args)
	case *bir.InvokeIndirect:
		write(buf, invocationKindIndirect)
		bw.writeCallee(buf, invocation.Callee)
		bw.writeOperands(buf, invocation.Args)
		write(buf, invocation.Rest != nil)
		if invocation.Rest != nil {
			bw.writeOperand(buf, invocation.Rest)
		}
		bw.writeFunctionType(buf, invocation.Type)
	default:
		panic(fmt.Sprintf("unsupported invocation type: %T", invocation))
	}
}

func (br *birReader) readInvocation(varMap map[int32]*bir.BIRLocalVariableDcl) bir.Invocation {
	var kind invocationKind
	br.read(&kind)
	switch kind {
	case invocationKindDirect:
		return &bir.InvokeDirect{Function: br.readQualifiedName(), Args: br.readOperands(varMap)}
	case invocationKindIndirect:
		callee := br.readCallee(varMap)
		args := br.readOperands(varMap)
		var hasRest bool
		br.read(&hasRest)
		var rest *bir.BIROperand
		if hasRest {
			rest = br.readOperand(varMap)
		}
		return &bir.InvokeIndirect{Callee: callee, Args: args, Rest: rest, Type: br.readFunctionType()}
	default:
		panic(fmt.Sprintf("unsupported invocation kind: %d", kind))
	}
}

func (bw *birWriter) writeCallee(buf *bytes.Buffer, callee bir.Callee) {
	switch callee := callee.(type) {
	case *bir.FunctionValue:
		write(buf, calleeKindFunctionValue)
		bw.writeOperand(buf, &callee.Fn)
	case *bir.Method:
		write(buf, calleeKindMethod)
		bw.writeOperand(buf, &callee.Receiver)
		bw.writeStringCPEntry(buf, callee.Name)
	case *bir.ResourceMethod:
		write(buf, calleeKindResourceMethod)
		bw.writeOperand(buf, &callee.Receiver)
		bw.writeStringCPEntry(buf, callee.Accessor)
		bw.writeStringCPEntry(buf, callee.Member)
		bw.writeOperands(buf, callee.Path)
	default:
		panic(fmt.Sprintf("unsupported callee type: %T", callee))
	}
}

func (br *birReader) readCallee(varMap map[int32]*bir.BIRLocalVariableDcl) bir.Callee {
	var kind calleeKind
	br.read(&kind)
	switch kind {
	case calleeKindFunctionValue:
		return &bir.FunctionValue{Fn: *br.readOperand(varMap)}
	case calleeKindMethod:
		return &bir.Method{Receiver: *br.readOperand(varMap), Name: string(br.readStringCPEntry())}
	case calleeKindResourceMethod:
		return &bir.ResourceMethod{
			Receiver: *br.readOperand(varMap),
			Accessor: string(br.readStringCPEntry()),
			Member:   string(br.readStringCPEntry()),
			Path:     br.readOperands(varMap),
		}
	default:
		panic(fmt.Sprintf("unsupported callee kind: %d", kind))
	}
}

func (bw *birWriter) writeFunctionType(buf *bytes.Buffer, ty bir.FunctionType) {
	bw.writeType(buf, ty.Type)
	bw.writeLength(buf, len(ty.Params))
	for _, param := range ty.Params {
		bw.writeStringCPEntry(buf, param.Name)
		bw.writeDefaultRef(buf, param.Default)
	}
	bw.writeLength(buf, ty.Scope)
}

func (br *birReader) readFunctionType() bir.FunctionType {
	ty := br.readType()
	params := make([]bir.Param, br.readLength())
	for i := range params {
		params[i] = bir.Param{Name: string(br.readStringCPEntry()), Default: br.readDefaultRef()}
	}
	return bir.FunctionType{Type: ty, Params: params, Scope: int(br.readLength())}
}

func (bw *birWriter) writeDefaultRef(buf *bytes.Buffer, ref bir.DefaultRef) {
	switch ref := ref.(type) {
	case nil:
		write(buf, defaultRefKindNone)
	case bir.InternalRef:
		write(buf, defaultRefKindInternal)
		bw.writeLength(buf, ref.Index)
	case bir.ExternalRef:
		write(buf, defaultRefKindExternal)
		bw.writeQualifiedName(buf, ref.Name)
	default:
		panic(fmt.Sprintf("unsupported default reference type: %T", ref))
	}
}

func (br *birReader) readDefaultRef() bir.DefaultRef {
	var kind defaultRefKind
	br.read(&kind)
	switch kind {
	case defaultRefKindNone:
		return nil
	case defaultRefKindInternal:
		return bir.InternalRef{Index: int(br.readLength())}
	case defaultRefKindExternal:
		return bir.ExternalRef{Name: br.readQualifiedName()}
	default:
		panic(fmt.Sprintf("unsupported default reference kind: %d", kind))
	}
}

func (bw *birWriter) writeQualifiedName(buf *bytes.Buffer, name bir.QualifiedName) {
	bw.writeStringCPEntry(buf, name.Org)
	bw.writeStringCPEntry(buf, name.Module)
	bw.writeStringCPEntry(buf, name.Name)
}

func (br *birReader) readQualifiedName() bir.QualifiedName {
	return bir.QualifiedName{
		Org:    string(br.readStringCPEntry()),
		Module: string(br.readStringCPEntry()),
		Name:   string(br.readStringCPEntry()),
	}
}

func (bw *birWriter) writeOperands(buf *bytes.Buffer, operands []bir.BIROperand) {
	bw.writeLength(buf, len(operands))
	for i := range operands {
		bw.writeOperand(buf, &operands[i])
	}
}

func (br *birReader) readOperands(varMap map[int32]*bir.BIRLocalVariableDcl) []bir.BIROperand {
	operands := make([]bir.BIROperand, br.readLength())
	for i := range operands {
		operands[i] = *br.readOperand(varMap)
	}
	return operands
}
