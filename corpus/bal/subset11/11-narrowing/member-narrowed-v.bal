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

type A readonly & record {| int|string a; |};

type B readonly & record {| int|boolean a; |};

// The members of a narrowed immutable value leave out what the test excluded. A
// mutable value keeps its member types.
public function main() {
    A|B y = {a: true};
    if y !is A {
        readonly & record {| boolean a; |} r = y;
        boolean b = y.a;
        io:println(r, " ", b); // @output {"a":true} true
    }

    readonly & [boolean] v = [false];
    if v !is [true] {
        readonly & [false] r = v;
        false first = v[0];
        var [bound] = v;
        false second = bound;
        io:println(r, " ", first, " ", second); // @output [false] false false
    }

    readonly & ([true]|[false]) w = [false];
    if w !is [true] {
        false first = w[0];
        io:println(first); // @output false
    }

    io:println(mutableList([2])); // @output [1] 2
    readonly & int[] immutable = [7];
    io:println(mutableList(immutable)); // @output readonly
}

function mutableList(int[] x) returns string {
    if x is readonly {
        return "readonly";
    }
    x.push(1);
    int removed = x.remove(0);
    return x.toString() + " " + removed.toString();
}
