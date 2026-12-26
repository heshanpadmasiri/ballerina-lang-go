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

class Runner {
    function run(int s = 0) returns int {
        return s + 1;
    }
}

// The default is used only through the type of the field.
class Holder {
    object {
        function run(int s = 3) returns int;
    } runner = new Runner();
}

function applyRunner(function (Runner) returns int f) returns int {
    return f(new Runner());
}

function applyFunction(function (function (int, int) returns int) returns int f) returns int {
    return f(function(int a, int b) returns int => a * b);
}

public function main() {
    Holder holder = new;
    io:println(holder.runner.run(1)); // @output 2
    io:println(holder.runner.run()); // @output 4

    int offset = 8;
    io:println(applyRunner(function(object {function run(int s = offset) returns int;} r) returns int {
        return r.run(1) * 100 + r.run();
    })); // @output 209
    io:println(applyFunction(function(function (int a, int b = offset) returns int f) returns int {
        return f(4, 2) * 100 + f(4);
    })); // @output 832

    runWorker(); // @output 406

    Runner[] runners = [new];
    any[] values = [new Runner()];
    // The type is written in the from clause.
    io:println(from object {function run(int s = 3) returns int;} r in runners select r.run(1) * 100 + r.run()); // @output [204]
    // The type is written in a let clause, before the order by clause ends the first loop.
    io:println(from int i in [2, 1]
        let object {function run(int s = i * 10) returns int;} r = new Runner()
        order by i
        select r.run()); // @output [11,21]
    // The type is written in a join clause.
    io:println(from int i in [1, 2]
        join object {function run(int s = i * 10) returns int;} r in runners on 1 equals r.run(0)
        select r.run()); // @output [11,21]
    // The type is written in a where clause, and the method is called in a nested query after the order by clause.
    io:println(from any v in values
        where v is object {function run(int s = offset) returns int;}
        order by offset
        select from int i in [1, 2]
            select v.run() + i); // @output [[10,11]]
    // The type is written in a nested query, and the method is called after both queries.
    var rows = from int i in [1]
        where i > 0
        select from any v in values
            select <object {function run(int s = offset) returns int;}>v;
    io:println(rows[0][0].run()); // @output 9

    stream<object {function run(int s = 3) returns int;}> runnerStream = runners.toStream();
    var next = runnerStream.next();
    if next !is () {
        io:println(next.value.run(1) * 100 + next.value.run()); // @output 204
    }

    Factory factory = new;
    io:println(factory.create().run(1) * 100 + factory.create().run()); // @output 205
}

class Factory {
    function create() returns object {function run(int s = 4) returns int;} {
        return new Runner();
    }
}

function runWorker() {
    int offset = 5;
    worker A returns object {function run(int s = offset) returns int;} {
        return new Runner();
    }
    var runner = wait A;
    io:println(runner.run(3) * 100 + runner.run());
}
