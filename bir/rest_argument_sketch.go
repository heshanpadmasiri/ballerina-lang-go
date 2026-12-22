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

// Design sketch for rest arguments, f(1, ...xs) and f(...rec). birgen, the codec and the pretty printer do not
// know these types.

type (
	// RestArgument binds the value of Operand, a list or a mapping, to the parameters the explicit arguments leave
	// unbound. Everything but the operand comes from the static type of the callee.
	RestArgument struct {
		Operand BIROperand
		// Params are the callee's fixed parameters in order, without the receiver.
		Params []RestArgumentParam
	}

	RestArgumentParam struct {
		Name string
		// Default supplies the parameter when the operand does not. It is nil for a required parameter.
		Default ParamDefault
	}

	// ParamDefault is how a parameter gets its value when no argument supplies it.
	ParamDefault interface {
		isParamDefault()
	}

	// FunctionDefault calls the default closure registered under LookupKey with the parameters at Params.
	FunctionDefault struct {
		LookupKey string
		Params    []int
	}

	// ClosureDefault calls the default closure held by Closure with the parameters at Params. Function types
	// declared inside a function have such defaults, since they can capture its variables.
	ClosureDefault struct {
		Closure BIROperand
		Params  []int
	}

	// ValueDefault is a value known before the call: an inferred typedesc.
	ValueDefault struct {
		Value BIROperand
	}

	// IncludedRecordFields builds the record of an included record parameter from the mapping fields that name no
	// parameter, then from Defaults. Included records, option 1: record type and field defaults as data.
	IncludedRecordFields struct {
		Type     semtypes.SemType
		Defaults []MappingConstructorDefaultEntry
	}

	// IncludedRecordBuilder passes those fields, as a map<any|error>, to a closure that returns the record.
	// Included records, option 2: a builder closure emitted by desugar.
	IncludedRecordBuilder struct {
		LookupKey  string
		FieldsType semtypes.SemType
	}

	// RestCall is option (b): rest-argument calls have their own instruction.
	RestCall struct {
		birTerminatorBase
		Invocation Invocation
		Rest       RestArgument
	}

	// BindArguments is option (c): it binds Rest after Args and stores the argument vector in LhsOp. The vector is
	// not a Ballerina value; only BoundCall may read it.
	BindArguments struct {
		birInstructionBase
		Args []BIROperand
		Rest RestArgument
	}

	// BoundCall is option (c): it calls Invocation, whose Args must be empty, with the vector held by Arguments.
	BoundCall struct {
		birTerminatorBase
		Invocation Invocation
		Arguments  BIROperand
	}
)

var (
	_ ParamDefault = &FunctionDefault{}
	_ ParamDefault = &ClosureDefault{}
	_ ParamDefault = &ValueDefault{}
	_ ParamDefault = &IncludedRecordFields{}
	_ ParamDefault = &IncludedRecordBuilder{}
)

func (*FunctionDefault) isParamDefault()       {}
func (*ClosureDefault) isParamDefault()        {}
func (*ValueDefault) isParamDefault()          {}
func (*IncludedRecordFields) isParamDefault()  {}
func (*IncludedRecordBuilder) isParamDefault() {}
