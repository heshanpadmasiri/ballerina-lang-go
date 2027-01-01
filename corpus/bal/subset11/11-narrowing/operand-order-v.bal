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

// Operands are evaluated from left to right. A variable read by one operand keeps
// its value and its narrowed type when a later operand assigns the variable.
function run(function () returns int f) returns int {
    return f();
}

function traced(string name, int value) returns int {
    io:println(name);
    return value;
}

function show(any a, any b) {
    io:println(a, " ", b);
}

function add(int a, int b) returns int {
    return a + b;
}

class Counter {
    int n;

    function init(int n, int ignored) {
        self.n = n;
        _ = ignored;
    }

    function plus(int k) returns int {
        return self.n + k;
    }
}

int moduleVar = 1;

function setModuleVar() returns int {
    moduleVar = 2;
    return 0;
}

function call() {
    int|string x = 1;
    if x is int {
        io:println(add(x, run(function () returns int { // @output 2
            x = "s";
            return 1;
        })));
    }
}

function addition() {
    int|string x = 1;
    if x is int {
        io:println(x + run(function () returns int { // @output 2
            x = "s";
            return 1;
        }));
    }
}

function listConstructor() {
    int|string x = 1;
    if x is int {
        int[] l = [x, run(function () returns int {
            x = "s";
            return 1;
        })];
        io:println(l); // @output [1,1]
    }
}

function mappingConstructor() {
    int|string x = 1;
    if x is int {
        map<int> m = {a: x, b: run(function () returns int {
            x = "s";
            return 1;
        })};
        io:println(m); // @output {"a":1,"b":1}
    }
}

function objectConstructor() {
    int|string x = 1;
    if x is int {
        Counter c = new (x, run(function () returns int {
            x = "s";
            return 1;
        }));
        io:println(c.n); // @output 1
    }
}

public function main() {
    call();
    addition();
    listConstructor();
    mappingConstructor();
    objectConstructor();
    int|string x = 1;
    io:println(string `${x} ${run(function () returns int { // @output 1 0
        x = "s";
        return 0;
    })}`);

    string s = "a";
    show(s, run(function () returns int { // @output a 0
        s = "b";
        return 0;
    }));

    int[] list = [1, 2];
    io:println(list[run(function () returns int { // @output 2
        list = [3, 4];
        return 1;
    })]);
    // In an assignment the value is evaluated first, and the key before the container.
    int[] original = list;
    list[run(function () returns int {
        list = [5, 6];
        return 1;
    })] = 9;
    io:println(original, " ", list); // @output [3,4] [5,9]
    original = list;
    list[run(function () returns int {
        list = [7, 8];
        return 1;
    })] += 10;
    io:println(original, " ", list); // @output [5,9] [7,18]
    original = list;
    list[0] += run(function () returns int {
        list = [0, 0];
        return 1;
    });
    io:println(original, " ", list); // @output [8,18] [0,0]
    string value = "value";
    string[] values = ["", ""];
    values[run(function () returns int {
        value = "other";
        return 1;
    })] = value;
    io:println(values); // @output ["","value"]
    int|string number = 1;
    map<int> numbers = {};
    if number is int {
        numbers[run(function () returns int {
            number = "s";
            return 1;
        }).toString()] = number;
    }
    io:println(numbers); // @output {"1":1}
    int[][] rows = [[0, 0], [0, 0]];
    rows[traced("outer", 1)][traced("inner", 0)] = traced("value", 5);
    // @output value
    // @output inner
    // @output outer
    rows[traced("outer", 1)][traced("inner", 0)] += 1;
    // @output inner
    // @output outer
    io:println(rows); // @output [[0,0],[6,0]]

    Counter counter = new (1, 0);
    io:println(counter.plus(run(function () returns int { // @output 1
        counter = new (100, 0);
        return 0;
    })));

    function (int) returns int f = k => k + 1;
    io:println(f(run(function () returns int { // @output 1
        f = k => k + 100;
        return 0;
    })));

    show(moduleVar, setModuleVar()); // @output 1 0

    string message = "before";
    error e = error(message, code = run(function () returns int {
        message = "after";
        return 0;
    }));
    io:println(e.message()); // @output before
}
