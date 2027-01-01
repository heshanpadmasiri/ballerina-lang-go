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

type Pair [int|string, int];

// Any assignment after the declaration makes a captured variable lose its
// narrowing, whatever form the assignment has and wherever it is.
public function main() {
    int|string a = 1;
    if a is int {
        function () returns int f = function () returns int {
            return a; // @error a is assigned below
        };
        io:println(f());
    }
    a = "s";

    int|string b = 1;
    Pair pair = ["s", 1];
    int n;
    [b, n] = pair;
    if b is int {
        function () returns int f = function () returns int {
            return b; // @error a destructuring assignment assigns b
        };
        io:println(f() + n);
    }

    int|string c = 1;
    function () setter = function () {
        c = "s";
    };
    if c is int {
        setter();
        int y = c; // @error setter assigns c
        io:println(y);
    }

    int|string d;
    d = 1;
    if d is int {
        function () returns int f = function () returns int {
            return d; // @error d has no initializer, so a statement assigns it
        };
        io:println(f());
    }
}
