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

	"github.com/ballerina-nutcracker/ballerina/runtime/extern"
	"github.com/ballerina-nutcracker/ballerina/runtime/internal/modules"
	"github.com/ballerina-nutcracker/ballerina/values"
)

// methodTarget is the function that a method call found for an object of class.
type methodTarget struct {
	class *values.ClassDef
	fn    *modules.Function
}

// callFunction calls fn, and panics if a native function returns an error.
func callFunction(ctx *extern.Context, fn *modules.Function, args []values.BalValue, parentFrame *Frame) values.BalValue {
	result, err := invokeFunction(ctx, fn, args, parentFrame)
	if err != nil {
		panicWithExternError(err)
	}
	return result
}

func lookupFunction(env *extern.Env, lookupKey string) (*modules.Function, error) {
	fn := env.Registry.(*modules.Registry).Function(lookupKey)
	if fn == nil {
		return nil, fmt.Errorf("function not found: %s", lookupKey)
	}
	return fn, nil
}

func mustLookupFunction(ctx *extern.Context, lookupKey string) *modules.Function {
	fn, err := lookupFunction(ctx.Env, lookupKey)
	if err != nil {
		panicWithExternError(err)
	}
	return fn
}
