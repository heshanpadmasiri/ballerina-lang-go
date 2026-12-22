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
	"reflect"
	"slices"
	"testing"

	"github.com/ballerina-nutcracker/ballerina/bir"
	"github.com/ballerina-nutcracker/ballerina/model"
	"github.com/ballerina-nutcracker/ballerina/platform/pal"
	"github.com/ballerina-nutcracker/ballerina/runtime/extern"
	runtimeframe "github.com/ballerina-nutcracker/ballerina/runtime/internal/frame"
	"github.com/ballerina-nutcracker/ballerina/runtime/internal/modules"
	"github.com/ballerina-nutcracker/ballerina/semtypes"
	"github.com/ballerina-nutcracker/ballerina/values"
)

// restFixture runs hand-built BIR, since the front end does not produce rest arguments. The frame slots are:
// 0 the result, 1 the value 1, 2 the operand, 3 the receiver, 4 a function value, 5 a default closure, 6 the
// argument vector of option (c).
type restFixture struct {
	ctx   *extern.Context
	frame *Frame
	reg   *modules.Registry
	trace []string
}

func slot(i int) bir.BIROperand {
	return bir.BIROperand{VariableDcl: &bir.BIRLocalVariableDcl{}, Address: bir.RelativeAddress(i)}
}

func newRestFixture(operand func(env semtypes.Env) values.BalValue) *restFixture {
	f := &restFixture{reg: modules.NewRegistry(map[string]extern.NativeFunc{})}
	env := extern.InitEnv(pal.Platform{}, semtypes.CreateTypeEnv(), f.reg, extern.DispatchHandles{}, extern.MetadataHandles{})
	f.ctx = extern.CreateContext(env)
	f.ctx.CallStack = &callStack{}
	f.native("callee", func(args []values.BalValue) values.BalValue { return slices.Clone(args) })
	f.native("defC", func(args []values.BalValue) values.BalValue { return args[0].(int64) + args[1].(int64) })
	f.native("defD", func(args []values.BalValue) values.BalValue { return int64(100) + args[2].(int64) })
	receiver := values.NewObject(semtypes.Object, nil, map[string]string{"m": "o/m:callee"},
		map[string][]values.ResourceEntry{"get": {{MemberName: "$get", RestSegmentTy: semtypes.Never, FunctionLookupKey: "o/m:callee"}}},
		values.NewAnnotationValues(), false)
	f.frame = runtimeframe.New(7, nil)
	f.frame.SetLocal(1, int64(1))
	f.frame.SetLocal(2, operand(env.TypeEnv))
	f.frame.SetLocal(3, receiver)
	f.frame.SetLocal(4, &values.Function{LookupKey: "o/m:callee", Receiver: receiver})
	f.frame.SetLocal(5, &values.Function{LookupKey: "o/m:defD"})
	return f
}

func (f *restFixture) native(name string, impl func([]values.BalValue) values.BalValue) {
	f.reg.RegisterExternFunction("o", "m", name, func(_ *extern.Context, args []values.BalValue) (values.BalValue, error) {
		f.trace = append(f.trace, name)
		return impl(args), nil
	})
}

func listOf(members ...int64) func(semtypes.Env) values.BalValue {
	return func(env semtypes.Env) values.BalValue {
		defn := semtypes.NewListDefinition()
		ty := defn.Define(env, nil, semtypes.ListRest(semtypes.Int))
		initial := make([]values.BalValue, len(members))
		for i, member := range members {
			initial[i] = member
		}
		return values.NewList(ty, semtypes.ToListAtomicType(env, ty), false, nil, len(initial), initial)
	}
}

func intMapType(env semtypes.Env) semtypes.SemType {
	defn := semtypes.NewMappingDefinition()
	return defn.Define(env, nil, semtypes.Int)
}

func mapOf(entries ...values.MapEntry) func(semtypes.Env) values.BalValue {
	return func(env semtypes.Env) values.BalValue {
		ty := intMapType(env)
		return values.NewMap(ty, semtypes.ToMappingAtomicType(semtypes.ContextFrom(env), ty), false, entries)
	}
}

// restOf describes (a, b, c = a + b, d = 100 + c). The default of d is a closure held in a local variable.
func restOf() bir.RestArgument {
	return bir.RestArgument{Operand: slot(2), Params: []bir.RestArgumentParam{
		{Name: "a"},
		{Name: "b"},
		{Name: "c", Default: &bir.FunctionDefault{LookupKey: "o/m:defC", Params: []int{0, 1}}},
		{Name: "d", Default: &bir.ClosureDefault{Closure: slot(5), Params: []int{0, 1, 2}}},
	}}
}

func invocationsOf(args []bir.BIROperand, rest *bir.RestArgument) map[string]bir.Invocation {
	return map[string]bir.Invocation{
		"function":      &bir.FunctionInvocation{Name: "callee", LookupKey: "o/m:callee", Args: args, Rest: rest},
		"functionValue": &bir.FunctionValueInvocation{Function: slot(4), Args: args, Rest: rest},
		"method":        &bir.MethodInvocation{Receiver: slot(3), Name: "m", Args: args, Rest: rest},
		"resource":      &bir.ResourceInvocation{Receiver: slot(3), MethodName: "get", MemberName: "$get", Args: args, Rest: rest},
	}
}

func TestRestArgumentOptions(t *testing.T) {
	operands := []struct {
		name  string
		value func(semtypes.Env) values.BalValue
		args  []int64
		trace []string
	}{
		{"list fills defaults", listOf(2), []int64{1, 2, 3, 103}, []string{"defC", "defD", "callee"}},
		{"list with surplus", listOf(2, 3, 4, 5, 6), []int64{1, 2, 3, 4, 5, 6}, []string{"callee"}},
		{"mapping skips a default", mapOf(values.MapEntry{Key: "d", Value: int64(9)}, values.MapEntry{Key: "b", Value: int64(2)}), []int64{1, 2, 3, 9}, []string{"defC", "callee"}},
	}
	explicit := []bir.BIROperand{slot(1)}
	result, thenBB := slot(0), &bir.BIRBasicBlock{}
	options := map[string]func(f *restFixture, kind string) any{
		"a descriptor": func(f *restFixture, kind string) any {
			rest := restOf()
			execTerminator(f.ctx, bir.NewCall(invocationsOf(explicit, &rest)[kind], thenBB, &result, bir.Location{}), f.frame)
			return f.frame.Local(0)
		},
		"a descriptor, start": func(f *restFixture, kind string) any {
			rest := restOf()
			call := bootstrapCall(f.ctx, invocationsOf(explicit, &rest)[kind], f.frame)
			return invokeBootstrappedCall(f.ctx, call)
		},
		"b separate instruction": func(f *restFixture, kind string) any {
			execRestCall(f.ctx, &bir.RestCall{Invocation: invocationsOf(explicit, nil)[kind], Rest: restOf(), LhsOp: &result, ThenBB: thenBB}, f.frame)
			return f.frame.Local(0)
		},
		"c bind before call": func(f *restFixture, kind string) any {
			vector := slot(6)
			execBindArguments(f.ctx, &bir.BindArguments{Args: explicit, Rest: restOf(), LhsOp: &vector}, f.frame)
			execBoundCall(f.ctx, &bir.BoundCall{Invocation: invocationsOf(nil, nil)[kind], Arguments: vector, LhsOp: &result, ThenBB: thenBB}, f.frame)
			return f.frame.Local(0)
		},
	}
	for option, run := range options {
		for kind := range invocationsOf(nil, nil) {
			for _, operand := range operands {
				t.Run(fmt.Sprintf("%s/%s/%s", option, kind, operand.name), func(t *testing.T) {
					f := newRestFixture(operand.value)
					got := run(f, kind).([]values.BalValue)
					var want []values.BalValue
					if kind != "function" {
						want = append(want, f.frame.Local(3))
					}
					for _, arg := range operand.args {
						want = append(want, arg)
					}
					if !reflect.DeepEqual(got, want) {
						t.Errorf("arguments: got %v, want %v", got, want)
					}
					if !slices.Equal(f.trace, operand.trace) {
						t.Errorf("order: got %v, want %v", f.trace, operand.trace)
					}
				})
			}
		}
	}
}

// constantFunction returns a BIR function without parameters that returns value.
func constantFunction(name string, value values.BalValue) bir.BIRFunction {
	result := slot(0)
	return bir.BIRFunction{
		Name: model.Name(name), FunctionLookupKey: name, LocalVars: make([]bir.BIRLocalVariableDcl, 1),
		BasicBlocks: []bir.BIRBasicBlock{{
			Instructions: []bir.BIRNonTerminator{bir.NewConstantLoad(&result, value, bir.Location{})},
			Terminator:   bir.NewReturn(bir.Location{}),
		}},
	}
}

// TestRestArgumentIncludedRecord calls (a, b, *R r) where R is record {| int p = 7; int q; |} with {b: 2, q: 5}.
func TestRestArgumentIncludedRecord(t *testing.T) {
	for _, option := range []string{"fields as data", "builder closure"} {
		t.Run(option, func(t *testing.T) {
			f := newRestFixture(mapOf(values.MapEntry{Key: "q", Value: int64(5)}, values.MapEntry{Key: "b", Value: int64(2)}))
			f.reg.RegisterModule(nil, &modules.BIRModule{Pkg: &bir.BIRPackage{Functions: []bir.BIRFunction{constantFunction("R.p", int64(7))}}})
			recordTy := intMapType(f.ctx.TypeEnv())
			fields := &bir.IncludedRecordFields{Type: recordTy, Defaults: []bir.MappingConstructorDefaultEntry{{FieldName: "p", FunctionLookupKey: "R.p"}}}
			f.native("buildR", func(args []values.BalValue) values.BalValue {
				given := args[0].(*values.Map)
				q, _ := given.Get("q")
				return includedRecordFromFields(f.ctx, fields, []values.MapEntry{{Key: "q", Value: q}})
			})
			var record bir.ParamDefault = fields
			if option == "builder closure" {
				record = &bir.IncludedRecordBuilder{LookupKey: "o/m:buildR", FieldsType: recordTy}
			}
			rest := bir.RestArgument{Operand: slot(2), Params: []bir.RestArgumentParam{{Name: "a"}, {Name: "b"}, {Name: "r", Default: record}}}
			args := callArgs(f.ctx, []bir.BIROperand{slot(1)}, &rest, f.frame)
			built := args[2].(*values.Map)
			p, _ := built.Get("p")
			q, _ := built.Get("q")
			if len(args) != 3 || args[1] != values.BalValue(int64(2)) || p != values.BalValue(int64(7)) || q != values.BalValue(int64(5)) || len(built.Keys()) != 2 {
				t.Errorf("got %v with record {p: %v, q: %v}", args, p, q)
			}
		})
	}
}
