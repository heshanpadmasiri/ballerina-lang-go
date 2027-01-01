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

// A list that can grow belongs to a type by its inherent type, whatever its length is at the time. A failed
// test against a type of another length therefore says nothing about the length.
function describe(int[] x) returns string {
    if x is [] {
        return "empty tuple";
    }
    if x is [int] {
        return "tuple of one";
    }
    return "list of " + x.length().toString();
}

// An immutable list belongs to a type by its value, so the test does give its length.
function first(readonly & int[] x) returns int {
    if x is [] {
        return -1;
    }
    [int, int...] y = x;
    return y[0];
}

// Two tuple types of different lengths are different inherent types.
function second([int]|[int, int] x) returns int {
    if x is [int] {
        return -1;
    }
    [int, int] y = x;
    return y[1];
}

public function main() {
    int[] none = [];
    int[] one = [1];
    [int] tuple = [1];
    io:println(describe(none)); // @output list of 0
    io:println(describe(one)); // @output list of 1
    io:println(describe(tuple)); // @output tuple of one
    io:println(first([])); // @output -1
    io:println(first([4])); // @output 4
    [int, int] pair = [5, 6];
    io:println(second(tuple)); // @output -1
    io:println(second(pair)); // @output 6
}
