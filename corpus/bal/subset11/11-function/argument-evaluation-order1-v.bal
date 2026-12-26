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

type Point record {|
    int x;
|};

class Counter {
    int base;

    function init(int base) {
        self.base = base;
    }

    function mix(int a, int b = 2, int c = 3) returns int {
        return self.base * 1000 + a * 100 + b * 10 + c;
    }

    function describe(string a, string b = "-", string c = "3") returns string {
        return a + b + c;
    }

    function atPoint(Point p, int b, int c = 3) returns int {
        return p.x * 100 + b * 10 + c;
    }
}

client class Api {
    int base;

    function init(int base) {
        self.base = base;
    }

    resource function get items/[string id](int n) returns string {
        return self.base.toString() + id + n.toString();
    }
}

class Pair {
    int first;
    int second;

    function init(int first, int second) {
        self.first = first;
        self.second = second;
    }

    function sum(int extra = changeAll()) returns int {
        return self.first * 100 + self.second * 10 + extra;
    }
}

int total = 1;
Pair pair = new (1, 2);
Counter shared = new (1);
function (int a, int b = 2) returns int scale = plus;

function plus(int a, int b) returns int {
    return a * 10 + b;
}

function minus(int a, int b) returns int {
    return a * 10 - b;
}

function changeAll() returns int {
    total = 9;
    shared = new (9);
    scale = minus;
    pair = new (9, 9);
    return 7;
}

function reset() {
    total = 1;
    shared = new (1);
    scale = plus;
}

// A later argument, or a default, changes the variables that the call and its earlier arguments read.
public function main() {
    io:println(plus(total, changeAll())); // @output 17
    reset();
    io:println(shared.mix(total, c = changeAll())); // @output 1127
    reset();
    io:println(scale(changeAll())); // @output 72
    reset();
    future<int> started = start shared.mix(total, c = changeAll());
    int waited = checkpanic wait started;
    io:println(waited); // @output 1127

    reset();
    Pair created = new (total, changeAll());
    io:println(created.first); // @output 1
    pair = new (1, 2);
    io:println(pair.sum()); // @output 127

    string label = "x";
    Point point = {x: 1};
    var changeLocals = function() returns int {
        label = "changed";
        point = {x: 9};
        return 7;
    };
    Counter counter = new (1);
    io:println(counter.describe(label, c = changeLocals().toString())); // @output x-7
    point = {x: 1};
    io:println(counter.atPoint(point, changeLocals())); // @output 173
    label = "x";
    io:println(label + changeLocals().toString()); // @output x7

    Api api = new (1);
    label = "x";
    var changeApi = function() returns int {
        api = new (9);
        return changeLocals();
    };
    string found = api->/items/[label](changeApi());
    io:println(found); // @output 1x7
}
