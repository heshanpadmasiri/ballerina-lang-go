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
	// InvokeDirect calls a function known at compile time.
	InvokeDirect struct {
		Function QualifiedName
		// Args has one operand for each parameter; the arguments of a rest parameter follow them.
		Args []BIROperand
	}

	// InvokeIndirect calls a function known only at runtime, or any function with a rest argument (`...expr`).
	InvokeIndirect struct {
		Callee Callee
		// Args has one operand for each parameter in the static type of the callee, other than the receiver and
		// the resource path. It is nil for an argument that the call omits. The arguments of a rest parameter
		// follow them. If there is a Rest, Args only has the arguments before it.
		Args []*BIROperand
		// Rest is the rest argument, or nil. Its value is a list of positional arguments, or a mapping with named
		// arguments.
		Rest *BIROperand
		// Params are the parameters in the static type of the callee, other than the receiver, the resource path
		// and the rest parameter. It is nil if the call has no Rest and omits no argument, or if the callee has no
		// known signature. In the second case Rest is always a list.
		Params []Param
	}
)

func (*InvokeDirect) invocation()   {}
func (*InvokeIndirect) invocation() {}

// QualifiedName identifies a function or a class. The name of a method is `<class>.<method>`.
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
	// NamedFunction is a function that is known at compile time.
	NamedFunction struct {
		Name QualifiedName
	}

	FunctionValue struct {
		Fn BIROperand
	}

	Method struct {
		Receiver BIROperand
		// Name is the result of model.RemoteMethodName for a remote method.
		Name string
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

func (*NamedFunction) callee()  {}
func (*FunctionValue) callee()  {}
func (*Method) callee()         {}
func (*ResourceMethod) callee() {}

type (
	Param struct {
		// Name is the name without a leading quote, as in the keys of a mapping in Rest. It is empty for an unnamed
		// parameter of a function type descriptor.
		Name string
		// Default produces the argument if the call omits it. It is nil if the parameter has no default, or if one
		// of Args is for the parameter. It takes the named parameters before this one.
		Default DefaultRef
		// Record is set for an included record parameter without one of Args. The rest argument can give its fields
		// by name.
		Record *IncludedRecord
	}

	IncludedRecord struct {
		Type semtypes.SemType
		// Defaults are the default values of the fields.
		Defaults   []MappingConstructorDefaultEntry
		IsReadonly bool
		// TakesExtraFields tells that the record gets the named arguments that are neither a parameter nor a field
		// of an included record. If several records do, the one that does not exclude the name gets the argument.
		TakesExtraFields bool
	}
)

// DefaultRef refers to the function that produces a default value. If the type of the callee is written inside a
// function, this is a FunctionValue, because the default can use local variables.
//
//sumtype:decl
type DefaultRef interface{ defaultRef() }

type (
	// InternalRef is an index into the Functions of the package that contains the call.
	InternalRef struct {
		Index int
	}

	// ExternalRef is a function of an imported package.
	ExternalRef struct {
		Name QualifiedName
	}
)

func (*InternalRef) defaultRef()   {}
func (*ExternalRef) defaultRef()   {}
func (*FunctionValue) defaultRef() {}
