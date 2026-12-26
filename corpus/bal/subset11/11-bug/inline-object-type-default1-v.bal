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
    function run(int steps = 0) returns int {
        return steps + 1;
    }
}

public function main() {
    int offset = 20;
    any value = new Runner();
    if value is object { function run(int steps = 3) returns int; } {
        io:println(value.run()); // @output 4
        io:println(value.run(5)); // @output 6
    }
    var runner = <object { function run(int steps = offset) returns int; }>value;
    io:println(runner.run()); // @output 21
    offset = 30;
    io:println(runner.run()); // @output 31
    var pair = <[object { function run(int steps = 8) returns int; }, int]>[new Runner(), 1];
    io:println(pair[0].run()); // @output 9
}
