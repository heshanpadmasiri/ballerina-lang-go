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

type Args record {|
    int a;
    int b?;
|};

function scaled(int a, int b = 2, int... rest) returns string => string `${a} ${b} ${rest.toString()}`;

function add(int a, int b = 5, int c = a + b) returns int[] => [a, b, c];

function total(string label, int... values) returns string => string `${label} ${values.toString()}`;

function quoted(int 'int, string 'type = "t") returns string => string `${'int} ${'type}`;

function none() returns string => "none";

function mayFail(int a) returns int|error => a < 0 ? error("negative") : a;

public function main() returns error? {
    [int] one = [1];
    io:println(add(...one)); // @output [1,5,6]
    [int, int] two = [1, 2];
    io:println(add(...two)); // @output [1,2,3]
    io:println(add(9, ...one)); // @output [9,1,10]
    io:println(add(1, 2, 3, ...[])); // @output [1,2,3]
    io:println(add(...[1, 2, 3])); // @output [1,2,3]

    Args args = {a: 1};
    io:println(add(...args)); // @output [1,5,6]
    args.b = 7;
    io:println(add(...args)); // @output [1,7,8]
    io:println(add(...{c: 3, a: 4})); // @output [4,5,3]
    io:println(add(1, ...{c: 3})); // @output [1,5,3]
    map<never> empty = {};
    io:println(add(1, ...empty)); // @output [1,5,6]

    int[] xs = [1, 2, 3];
    io:println(total("a", ...xs)); // @output a [1,2,3]
    io:println(total("b", 7, 8, ...xs)); // @output b [7,8,1,2,3]
    readonly & int[] fixed = [4];
    io:println(total("c", ...fixed)); // @output c [4]
    int[2] pair = [5, 6];
    io:println(total("d", ...pair)); // @output d [5,6]
    [string, int...] all = ["e", 7];
    io:println(total(...all)); // @output e [7]
    io:println(total(...["f"])); // @output f []
    io:println(total(...{label: "g"})); // @output g []
    io:println(...xs); // @output 123

    io:println(quoted(...{'int: 4})); // @output 4 t
    io:println(quoted(...{'int: 4, 'type: "k"})); // @output 4 k
    io:println(none(...[]), " ", none(...{})); // @output none none

    io:println(check mayFail(...one)); // @output 1
    [int]|[int, int] either = xs.length() > 1 ? two : one;
    io:println(add(...either)); // @output [1,2,3]
    io:println(add(...([1]))); // @output [1,5,6]
    io:println(total(...["h", ...xs])); // @output h [1,2,3]
    int[] noInts = [];
    io:println(scaled(...[1, ...noInts])); // @output 1 2 []
    io:println(scaled(...[...one])); // @output 1 2 []
    io:println(total("i", ...(xs.length() > 5 ? [1] : []))); // @output i []
    io:println(total("j", ...(xs.length() < 5 ? [1] : [2, 3]))); // @output j [1]
    record {|int b;|} second = {b: 6};
    io:println(add(...{a: 1, ...second})); // @output [1,6,7]
    int[] doubled = from int[1] x in [[1], [2]]
        select add(...x)[2];
    io:println(doubled); // @output [6,7]
}
