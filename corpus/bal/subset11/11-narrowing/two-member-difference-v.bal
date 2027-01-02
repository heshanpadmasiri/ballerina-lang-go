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

type Pair readonly & record {|
    int|string a;
    int|string b;
|};

type IntPair readonly & record {|
    int a;
    int b;
|};

function f(Pair p) returns string {
    if p is IntPair {
        return "ints";
    }
    // Either member can be the one that is not an int, so neither gets a narrower type.
    int|string a = p.a;
    int|string b = p.b;
    return a.toString() + b.toString();
}

public function main() {
    io:println(f({a: 1, b: 2})); // @output ints
    io:println(f({a: 1, b: "x"})); // @output 1x
}
