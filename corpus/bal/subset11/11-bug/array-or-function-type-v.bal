// Copyright (c) 2027, WSO2 LLC. (http://www.wso2.com).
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

type Handler function () returns ();

type Foo record {|
    int a;
|};

type Bar string;

function hello() {
    io:println("hello");
}

public function main() {
    Handler[]|function () h = hello;
    if h is function () {
        h(); // @output hello
    }
    Foo[]|(Bar[]|Foo) f = {a: 1};
    io:println(f); // @output {"a":1}
    Foo[1]|isolated function () g = [{a: 2}];
    io:println(g is Foo[]); // @output true
    Bar[2]|[Bar?, int] [b, c] = ["b", 3];
    io:println(b, c); // @output b3
    foreach Foo[]|function () x in [hello] {
        if x is function () {
            x(); // @output hello
        }
    }
    (Handler[]|function ())[] hs = from Handler[]|function () x in [hello]
        select x;
    io:println(hs.length()); // @output 1
}
