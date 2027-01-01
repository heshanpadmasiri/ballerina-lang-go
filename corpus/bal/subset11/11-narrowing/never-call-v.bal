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

// A statement that evaluates an expression of type never does not complete, so the
// narrowing of the other paths is the one that continues.
function stop() returns never {
    panic error("stop");
}

function afterIf(int|string x) returns string {
    if x is int {
        stop();
    }
    return x;
}

function afterElse(int|string x) returns string {
    if x is string {
        io:println("string");
    } else {
        stop();
    }
    return x;
}

function afterCheckpanic(int|string x) returns string {
    if x is int {
        checkpanic error("stop");
    }
    return x;
}

function inLoop(int|string x) returns int {
    int|string y = x;
    if y is int {
        foreach int i in 0 ..< 2 {
            if i == 5 {
                y = "s";
                stop();
            }
        }
        return y;
    }
    return 0;
}

public function main() {
    io:println(afterIf("a")); // @output a
    io:println(afterElse("b"));
    // @output string
    // @output b
    io:println(afterCheckpanic("c")); // @output c
    io:println(inLoop(3)); // @output 3
}
