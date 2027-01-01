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
		// the resource path. The arguments of a rest parameter follow them.
		Args []BIROperand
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
