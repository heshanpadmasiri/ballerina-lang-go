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

int[] values = [1];
record {|int a; int b?; int c?;|} args = {a: 1};

function trace(string label, int value) returns int {
    io:println(label);
    return value;
}

function three(int a, int b = trace("default b", 2), int c = trace("default c", 3)) returns int[] => [a, b, c];

function grow() returns int {
    values.push(9);
    args.c = 100;
    return 5;
}

function late(int a, int b = grow(), int c = 7) returns int[] => [a, b, c];

function reset() returns int {
    values = [];
    return 0;
}

function count(int first, int... rest) returns int => first + rest.length();

public function main() {
    int[] result = three(trace("first", 1), ...[trace("second", 8)]);
    // @output first
    // @output second
    // @output default c
    io:println(result); // @output [1,8,3]
    result = three(...{c: trace("c", 4), a: trace("a", 5)});
    // @output c
    // @output a
    // @output default b
    io:println(result); // @output [5,2,4]

    // A default does not change the arguments that were given.
    io:println(late(...args)); // @output [1,5,7]
    io:println(late(...args)); // @output [1,5,100]
    io:println(count(0, ...values)); // @output 3
    io:println(count(reset(), ...values)); // @output 0

    // The variable is read before the rest argument assigns to it.
    int x = 1;
    var assign = function() returns int[] {
        x = 50;
        return [2, 3];
    };
    io:println(count(x, ...assign())); // @output 3
}
