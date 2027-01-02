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
	calleeKindNamedFunction
)

type defaultRefKind uint8

const (
	defaultRefKindNone defaultRefKind = iota
	defaultRefKindInternal
	defaultRefKindExternal
	defaultRefKindFunctionValue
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
		bw.writeIndirectArgs(buf, invocation.Args)
		bw.writeOptionalOperand(buf, invocation.Rest)
		bw.writeParams(buf, invocation.Params)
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
		return &bir.InvokeIndirect{
			Callee: br.readCallee(varMap),
			Args:   br.readIndirectArgs(varMap),
			Rest:   br.readOptionalOperand(varMap),
			Params: br.readParams(varMap),
		}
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
	case *bir.NamedFunction:
		write(buf, calleeKindNamedFunction)
		bw.writeQualifiedName(buf, callee.Name)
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
	case calleeKindNamedFunction:
		return &bir.NamedFunction{Name: br.readQualifiedName()}
	default:
		panic(fmt.Sprintf("unsupported callee kind: %d", kind))
	}
}

func (bw *birWriter) writeIndirectArgs(buf *bytes.Buffer, args []*bir.BIROperand) {
	bw.writeLength(buf, len(args))
	for _, arg := range args {
		bw.writeOptionalOperand(buf, arg)
	}
}

func (br *birReader) readIndirectArgs(varMap map[int32]*bir.BIRLocalVariableDcl) []*bir.BIROperand {
	args := make([]*bir.BIROperand, br.readLength())
	for i := range args {
		args[i] = br.readOptionalOperand(varMap)
	}
	return args
}

func (bw *birWriter) writeOptionalOperand(buf *bytes.Buffer, operand *bir.BIROperand) {
	write(buf, operand != nil)
	if operand != nil {
		bw.writeOperand(buf, operand)
	}
}

func (br *birReader) readOptionalOperand(varMap map[int32]*bir.BIRLocalVariableDcl) *bir.BIROperand {
	var given bool
	br.read(&given)
	if !given {
		return nil
	}
	return br.readOperand(varMap)
}

func (bw *birWriter) writeParams(buf *bytes.Buffer, params []bir.Param) {
	bw.writeLength(buf, len(params))
	for _, param := range params {
		bw.writeStringCPEntry(buf, param.Name)
		bw.writeDefaultRef(buf, param.Default)
		write(buf, param.Record != nil)
		if param.Record != nil {
			bw.writeType(buf, param.Record.Type)
			bw.writeFieldDefaults(buf, param.Record.Defaults)
			write(buf, param.Record.IsReadonly)
			write(buf, param.Record.TakesExtraFields)
		}
	}
}

func (br *birReader) readParams(varMap map[int32]*bir.BIRLocalVariableDcl) []bir.Param {
	count := br.readLength()
	if count == 0 {
		return nil
	}
	params := make([]bir.Param, count)
	for i := range params {
		params[i] = bir.Param{Name: string(br.readStringCPEntry()), Default: br.readDefaultRef(varMap)}
		var isRecord bool
		br.read(&isRecord)
		if isRecord {
			record := &bir.IncludedRecord{Type: br.readType(), Defaults: br.readFieldDefaults()}
			br.read(&record.IsReadonly)
			br.read(&record.TakesExtraFields)
			params[i].Record = record
		}
	}
	return params
}

func (bw *birWriter) writeDefaultRef(buf *bytes.Buffer, ref bir.DefaultRef) {
	switch ref := ref.(type) {
	case nil:
		write(buf, defaultRefKindNone)
	case *bir.InternalRef:
		write(buf, defaultRefKindInternal)
		bw.writeLength(buf, ref.Index)
	case *bir.ExternalRef:
		write(buf, defaultRefKindExternal)
		bw.writeQualifiedName(buf, ref.Name)
	case *bir.FunctionValue:
		write(buf, defaultRefKindFunctionValue)
		bw.writeOperand(buf, &ref.Fn)
	default:
		panic(fmt.Sprintf("unsupported default reference type: %T", ref))
	}
}

func (br *birReader) readDefaultRef(varMap map[int32]*bir.BIRLocalVariableDcl) bir.DefaultRef {
	var kind defaultRefKind
	br.read(&kind)
	switch kind {
	case defaultRefKindNone:
		return nil
	case defaultRefKindInternal:
		return &bir.InternalRef{Index: int(br.readLength())}
	case defaultRefKindExternal:
		return &bir.ExternalRef{Name: br.readQualifiedName()}
	case defaultRefKindFunctionValue:
		return &bir.FunctionValue{Fn: *br.readOperand(varMap)}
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
