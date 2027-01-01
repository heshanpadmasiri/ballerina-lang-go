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

import ballerina/crypto;
import ballerina/io;
import ballerina/lang.'int as ints;

type F function (int) returns map<int>;

function id(int v) returns int => v;

function no(int i) returns map<int> => {a: i - 1};

function call(F f) returns boolean => f(1) == {a: 1};

public function main() {
    boolean b = true;
    function (int) returns int f = b ? x => x + 1 : id;
    io:println(f(3)); // @output 4
    f = !b ? id : x => x * 2;
    io:println(f(3)); // @output 6
    (function (int) returns int)? maybe = ();
    f = maybe ?: x => x * 5;
    io:println(f(3)); // @output 15
    f = b ? (x) => x > 2 ? x : 0 : id;
    io:println(f(3), " ", f(1)); // @output 3 0
    f = !b ? x => x : !b ? id : (x) => x - 1;
    io:println(f(3)); // @output 2
    function () returns int g = b ? () => 7 : () => 8;
    io:println(g()); // @output 7
    function (int, int) returns int h = !b ? (x, y) => x - y : (x, y) => x + y;
    io:println(h(1, 2)); // @output 3
    match f(3) {
        2 if b ? b : b => {
            io:println("guard"); // @output guard
        }
    }
    boolean? none = ();
    match f(3) {
        2 if none ?: b => {
            io:println("guard"); // @output guard
        }
    }
    f = b ? id:x => x + 1;
    io:println(f(3)); // @output 3
    f = !b ? id:x => x + 1;
    io:println(f(3)); // @output 4
    match 1 {
        1 if !b?b:b => {
            io:println("guard"); // @output guard
        }
    }
    match 1 {
        1 if none ?: call(b ? x => {a: x} : no) && b => {
            io:println("arrow in guard"); // @output arrow in guard
        }
    }
    match 1 {
        1 if call(x => {a: x}) ? b : b => {
            io:println("arrow before the end"); // @output arrow before the end
        }
    }
    match 1 {
        1 if call(function (int i) returns map<int> {
            match i {
                1 if none ?: b => {
                    return {a: i};
                }
            }
            return {};
        }) ? b : b => {
            io:println("nested guard"); // @output nested guard
        }
    }
    f = b ? function (int i) returns ints:Signed32 => i < 0 ? 1 : 7 : id;
    io:println(f(3)); // @output 7
    string s = "x";
    f = b ? function (int i) returns int {
        match s {
            crypto:RSA => {
                return 5;
            }
        }
        return i + 3;
    } : id;
    io:println(f(3)); // @output 6
    match 1 {
        1 if !b ? b?b:b : s != crypto:RSA => {
            io:println("qualified name"); // @output qualified name
        }
    }
    match id(1) {
        1 if b ? b : b => {
            io:println("first clause"); // @output first clause
        }
        2 => {
            io:println("second clause");
        }
    }
    match id(1) {
        1 if b ? no !== function (int i) returns map<int> => {a: i} : b => {
            io:println("mapping before the end"); // @output mapping before the end
        }
        +1 => {
            io:println("positive");
        }
    }
    match id(1) {
        1 if b ? b : b => {
            io:println("before a sign"); // @output before a sign
        }
        -1 => {
            io:println("negative");
        }
    }
}
