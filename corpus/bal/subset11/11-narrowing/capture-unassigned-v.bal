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

// A variable that no statement assigns keeps its narrowing in and after a closure
// that captures it: nothing can change its value.
public function main() {
    int|string x = 1;
    if x is int {
        function () returns int f = function () returns int {
            return x;
        };
        int y = x;
        io:println(f() + y); // @output 2
    }
    function () reader = function () {
        io:println(x);
    };
    reader(); // @output 1
    if x is int {
        int y = x + 1;
        io:println(y); // @output 2
    }
    foreach int i in 0 ..< 1 {
        if x is int {
            function () returns int g = () => x + i;
            io:println(g()); // @output 1
        }
    }
}
