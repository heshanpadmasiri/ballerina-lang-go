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

	// InvokeIndirect calls a function known only at runtime.
	InvokeIndirect struct {
		Callee Callee
		// Args has one operand for each parameter in the static type of the callee, other than the receiver and
		// the resource path. It is nil for an argument that the call omits. The arguments of a rest parameter
		// follow them.
		Args []*BIROperand
		// Params are the parameters in the static type of the callee, other than the receiver, the resource path
		// and the rest parameter. It is nil if the call omits no argument, because only defaults need it.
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

func (*FunctionValue) callee()  {}
func (*Method) callee()         {}
func (*ResourceMethod) callee() {}

type Param struct {
	// Name is empty for an unnamed parameter of a function type descriptor.
	Name string
	// Default produces the argument if the call omits it, and is nil otherwise. It takes the named parameters
	// before this one.
	Default DefaultRef
}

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
