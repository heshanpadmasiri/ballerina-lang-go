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

type Foo record {|
    int a;
|};

type Bar string;

type Pair [Bar, int];

public function main() {
    Foo|(Bar[]) x = ["a"];
    io:println(x); // @output ["a"]
    Foo|[Bar?] y = [()];
    io:println(y); // @output [null]
    Foo|(Bar[])[] z = [["b"], ["c"]];
    io:println(z); // @output [["b"],["c"]]
    Foo|(Foo) {a} = {a: 1};
    io:println(a); // @output 1
    Foo|(Bar?) v;
    v = "d";
    io:println(v); // @output d
    Pair|([int?, Bar]) [b, _] = ["a", 1];
    io:println(b); // @output a
    Foo|(Bar[])|map<Bar> w = {c: "e"};
    io:println(w); // @output {"c":"e"}
    Foo|[Bar?] & readonly u = ["f"];
    io:println(u); // @output ["f"]
}
