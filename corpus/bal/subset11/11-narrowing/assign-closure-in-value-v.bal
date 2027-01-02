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

function run(function () returns int f) returns int => f();

public function main() {
    int[] b = [0, 0];
    int? x = 1;
    if x is int {
        // The closure only reads x, so x stays narrowed.
        b[x] = run(function () returns int => x + 1);
        b[x] += x;
    }
    io:println(b); // @output [0,3]

    int? z = 1;
    if z is int {
        // The right side reads z before the call, and the left side does not read it.
        b[0] = z + run(function () returns int {
            z = ();
            return 1;
        });
    }
    io:println(b); // @output [2,3]

    int? w = 3;
    if w is int {
        b[0] += w * run(function () returns int {
            w = ();
            return 1;
        });
    }
    io:println(b); // @output [5,3]
}
