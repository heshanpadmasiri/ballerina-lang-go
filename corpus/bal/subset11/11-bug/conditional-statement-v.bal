// Copyright (c) 2027, WSO2 LLC. (http://www.wso2.com).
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

function f(any x, boolean b) returns int {
    boolean c = b ? x is string :b;
    int n = 0;
    while x is int? {
        n += 1;
        if n > 2 {
            break;
        }
    }
    match x is int? {
        true => {
            n += b ? 10 : 20;
        }
    }
    return c ? -n : n;
}

public function main() {
    io:println(f(1, true)); // @output 13
    io:println(f("a", true)); // @output 0
    any x = [1];
    boolean b = true;
    io:println([x is int?[1], b ? 1 : 2]); // @output [false,1]
    io:println(x is int?[1] && string:length("a") == 1); // @output false
    io:println(x is int?[1] && b ? "a" : "b"); // @output b
}
