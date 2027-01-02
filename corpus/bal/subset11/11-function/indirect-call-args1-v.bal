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

function trace(string label, int value) returns int {
    io:println(label);
    return value;
}

class Counter {
    function add(int a, int b = trace("b", a + 1), int c = trace("c", a + b)) returns int {
        return a * 100 + b * 10 + c;
    }
}

client class Api {
    resource function get items/[int id](int size = trace("size", 3), int page = trace("page", size + 1)) returns int {
        return id * 100 + size * 10 + page;
    }
}

class Formatter {
    function format(string a, int b, int c = 3) returns string {
        return a + b.toString() + c.toString();
    }
}

function total(int a, int b, int c) returns int {
    return a * 100 + b * 10 + c;
}

public function main() {
    Counter counter = new;
    // The arguments given in the call are evaluated before the defaults.
    io:println(counter.add(1));
    // @output b
    // @output c
    // @output 123
    io:println(counter.add(1, c = trace("given", 9)));
    // @output given
    // @output b
    // @output 129
    io:println(counter.add(1, 5));
    // @output c
    // @output 156

    // A later argument does not change an earlier one.
    string label = "a";
    var changeLabel = function() returns int {
        label = "z";
        return 1;
    };
    io:println(new Formatter().format(label, changeLabel())); // @output a13

    Api api = new;
    int found = api->/items/[4](page = 7);
    // @output size
    io:println(found); // @output 437

    // The defaults come from the type of the variable that is called, not from the function it holds.
    int offset = 1;
    function (int, int b = offset, int c = b + offset) returns int f = total;
    io:println(f(1)); // @output 112
    offset = 2;
    io:println(f(1)); // @output 124
    io:println(f(1, c = 8)); // @output 128

    foreach int i in 1 ... 2 {
        function (int a = i, int b = a + offset, int c = b) returns int g = total;
        if offset > 0 {
            var nested = function () returns int {
                return g(c = 0);
            };
            io:println(nested());
        }
        future<int> started = start g(b = 0);
        int result = checkpanic wait started;
        io:println(result);
    }
    // @output 130
    // @output 100
    // @output 240
    // @output 200
}
