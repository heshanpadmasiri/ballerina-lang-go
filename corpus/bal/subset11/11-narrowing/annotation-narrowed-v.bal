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

annotation record {| int x; |} P on field, parameter, return;

const annotation record {| int x; |} V on source var;

// The value of an annotation on a local type descriptor, function or variable uses
// the narrowed types of the place where it is written.
function ofParameter(int? p) returns int {
    if p is int {
        record {| @P {x: p} int b; |} r = {b: p};
        return r.b;
    }
    return 0;
}

public function main() {
    int? k = 5;
    if k is int {
        record {| @P {x: k} int b; |} r = {b: k};
        io:println(r.b); // @output 5

        function (int) returns int f = function (@P {x: k} int a) returns @P {x: k} int {
            return a;
        };
        io:println(f(6)); // @output 6

        @V {x: 1}
        int n = k;
        io:println(n); // @output 5
    }
    io:println(ofParameter(7)); // @output 7
}
