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

package modules

import (
	"github.com/ballerina-nutcracker/ballerina/bir"
	"github.com/ballerina-nutcracker/ballerina/runtime/extern"
)

// Function is a function or method of one runtime. There is one for each lookup key.
type Function struct {
	lookupKey string
	module    *BIRModule
	// Descriptor is the declaration. It is nil for a native function that has none.
	Descriptor *bir.BIRFunction
	// Native is the implementation of a native function, or nil if there is none.
	Native extern.NativeFunc
}

func (f *Function) LookupKey() string {
	return f.lookupKey
}

// Module is the module that declares the function. It is nil for a native function without a declaration in BIR.
func (f *Function) Module() *BIRModule {
	return f.module
}
