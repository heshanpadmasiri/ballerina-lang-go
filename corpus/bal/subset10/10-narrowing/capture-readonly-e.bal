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

import ballerina/io;

// A closure that only reads a variable still ends its narrowing when a statement
// assigns the variable: the policy does not try to decide which closure writes.
// See capture-unassigned-v for a variable that nothing assigns.
public function main() {
    int|string x = 0;
    x = 1;
    function () reader = function () {
        io:println(x);
    };
    reader();
    if x is int {
        int y = x; // @error a read-only capture counts too
        io:println(y);
    }
}
