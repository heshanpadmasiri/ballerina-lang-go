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

import "github.com/ballerina-nutcracker/ballerina/semtypes"

// Invocation is a callee together with its arguments.
//
//sumtype:decl
type Invocation interface{ invocation() }

type (
	// InvokeDirect calls a function known at compile time. A method takes its receiver as the first of Args.
	InvokeDirect struct {
		Function QualifiedName
		// Args has one operand for each parameter; the arguments of a rest parameter follow them.
		Args []BIROperand
	}

	// InvokeIndirect calls a function known only at runtime. Its arguments are matched against Type,
	// not against the parameters of the function that runs.
	InvokeIndirect struct {
		Callee Callee
		// Args are the positional arguments.
		Args []BIROperand
		// Rest is a mapping from parameter name to argument, or nil. It holds the arguments given by
		// name after an omitted one.
		Rest *BIROperand
		Type FunctionType
	}
)

func (*InvokeDirect) invocation()   {}
func (*InvokeIndirect) invocation() {}

// QualifiedName identifies a function. The name of a method is `<class>.<method>`.
type QualifiedName struct {
	Org    string
	Module string
	Name   string
}

func (q QualifiedName) String() string {
	return q.Org + "/" + q.Module + ":" + q.Name
}

// Callee is what an indirect invocation calls.
//
//sumtype:decl
type Callee interface{ callee() }

type (
	FunctionValue struct {
		Fn BIROperand
	}

	Method struct {
		Receiver BIROperand
		Name     string
	}

	// ResourceMethod is the resource method of Receiver that has the member name Member (see
	// semtypes.ResourceMemberName).
	ResourceMethod struct {
		Receiver BIROperand
		Accessor string
		Member   string
		Path     []BIROperand
	}
)

func (*FunctionValue) callee()  {}
func (*Method) callee()         {}
func (*ResourceMethod) callee() {}

type (
	// FunctionType is the type of the callee at the call site.
	FunctionType struct {
		Type semtypes.SemType
		// Params are the parameters other than the receiver, the resource path and the rest parameter.
		Params []Param
		// Scope is the number of frames up from the call site to the frame in which the type was
		// declared. The default functions of Params see the variables of that frame.
		Scope int
	}

	Param struct {
		// Name is empty for an unnamed parameter of a function type descriptor.
		Name string
		// Default produces the argument when it is omitted. It takes the named parameters before this
		// one. It is nil if the argument cannot be omitted.
		Default DefaultRef
	}
)

// DefaultRef refers to the function that produces a default value.
//
//sumtype:decl
type DefaultRef interface{ defaultRef() }

type (
	// InternalRef is an index into the Functions of the package that contains the reference.
	InternalRef struct {
		Index int
	}

	// ExternalRef is a function of an imported package.
	ExternalRef struct {
		Name QualifiedName
	}
)

func (InternalRef) defaultRef() {}
func (ExternalRef) defaultRef() {}
