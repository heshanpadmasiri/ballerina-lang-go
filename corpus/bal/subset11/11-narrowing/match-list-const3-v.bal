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

const A = [1, 2];

function f((int|string)[] x) returns string {
    if x is int[] {
        return "int[]";
    }
    match x {
        A => {
            return "A";
        }
        _ => {
            return "other";
        }
    }
}

function g(int[] x) returns string {
    if x is readonly {
        return "readonly";
    }
    match x {
        A => {
            return "A";
        }
        _ => {
            return "other";
        }
    }
}

public function main() {
    (int|string)[] a = [1, 2];
    io:println(f(a)); // @output A
    io:println(f([1, "a"])); // @output other
    io:println(g([1, 2])); // @output A
    io:println(g([1])); // @output other
}
