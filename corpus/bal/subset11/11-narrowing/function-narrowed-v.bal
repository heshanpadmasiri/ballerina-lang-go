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

type IntFn function (int) returns int;

type StrFn function (string) returns int;

type IntResult function () returns int;

type StringResult function () returns string;

// What a narrowed function takes and returns follows from the types that remain.
function call(IntFn|StrFn f) returns int {
    if f is function (int) returns int {
        return f(3);
    }
    StrFn g = f;
    return f("abc") + g("abcd");
}

function result(IntResult|StringResult f) returns string {
    if f is IntResult {
        return "int";
    }
    return f();
}

public function main() {
    io:println(call(function (string s) returns int => s.length())); // @output 7
    io:println(call(function (int i) returns int => i * 2)); // @output 6
    io:println(result(() => "s")); // @output s
}
