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

const L = [1, 2];
const M = {a: 1};

// A mutable value that equals a structured constant keeps its own type: the
// match says nothing about the members it gets later.
function grow(int[]|string v) returns int[]|string {
    match v {
        L => {
            if v is readonly {
                [1, 2] exact = v;
                return exact.toString();
            }
            v.push(3);
            return v;
        }
        "s" => {
            return v;
        }
        _ => {
            return "other";
        }
    }
}

function update(map<int>|int v) {
    match v {
        M => {
            if v !is readonly {
                v["a"] = 5;
            }
        }
    }
}

// An earlier clause takes every immutable value with the members of L.
function afterL(readonly & [1|2, 2] v) returns int {
    match v {
        L => {
            return 1;
        }
        _ => {
            2 first = v[0];
            return first;
        }
    }
}

public function main() {
    io:println(grow([1, 2])); // @output [1,2,3]
    io:println(grow(L)); // @output [1,2]
    io:println(grow([1])); // @output other
    io:println(grow("s")); // @output s
    map<int> m = {a: 1};
    update(m);
    io:println(m); // @output {"a":5}
    io:println(afterL([1, 2]), " ", afterL([2, 2])); // @output 1 2
}
