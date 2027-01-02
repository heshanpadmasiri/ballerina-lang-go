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

type Op function (int a, int b = 100, int... rest) returns int;

type Options record {|
    int scale = 10;
|};

function plus(int a, int b = 5, int... rest) returns int => a + b + rest.length();

function times(int a, int b = 6, int... rest) returns int => a * b + rest.length();

Op op = plus;

function pick(boolean first) returns function (int a, int b = 40) returns int => first ? plus : times;

function apply(function (int, int...) returns int f, int[] values) returns int => f(1, ...values);

public function main() {
    [int] one = [2];
    // The defaults are the ones of the type at the call, not of the function that runs.
    io:println(op(...one)); // @output 102
    op = times;
    io:println(op(...one)); // @output 200
    foreach boolean first in [true, false] {
        var f = pick(first);
        io:println(f(...one)); // @output 42
        // @output 80
    }
    io:println(op(1, ...{b: 3})); // @output 3
    io:println(apply(function(int a, int... rest) returns int => a + rest.length(), [7, 8])); // @output 3

    int base = 10;
    function (int a, int b = base + a) returns int local = function(int a, int b) returns int => a * 100 + b;
    base = 20;
    io:println(local(...one)); // @output 222
    var nested = function() returns int => local(...one);
    base = 30;
    io:println(nested()); // @output 232

    function (*Options options) returns int scaled = function(Options options) returns int => options.scale;
    io:println(scaled(...{})); // @output 10
    io:println(scaled(...{scale: 1})); // @output 1
}
