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

// The false branch removes exactly the values the type test accepts, so the
// members of an immutable value keep only the types the test rules out nowhere.
type R record {| readonly int|string a; |};

type RInt record {| readonly int a; |};

type E error<record {| int|string code; |}>;

type EInt error<record {| int code; |}>;

type EString error<record {| string code; |}>;

function list(readonly & [int|string] a) returns string {
    if a !is [int] {
        readonly & [string] b = a;
        return b[0];
    }
    return "int";
}

function fields(R r) returns string {
    if r !is RInt {
        record {| readonly string a; |} s = r;
        return s.a;
    }
    return "int";
}

function detail(E e) returns EString|string {
    if e !is EInt {
        EString f = e;
        return f;
    }
    return "int";
}

public function main() {
    io:println(list([1]), " ", list(["a"])); // @output int a
    io:println(fields({a: 1}), " ", fields({a: "b"})); // @output int b
    io:println(detail(error("m", code = 1)), " ", detail(error("m", code = "c"))); // @output int error("m",code="c")
}
