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

type T int;

function f(boolean b, int|string x, int n) {
    int[] a = x is T ? [n, 1] : [0, 0];
    io:println(a);
    int[] c = b ? x is T ? [n] : [2] : [3];
    io:println(c);
    boolean d = b ? x is T?[1] : true;
    io:println(d);
}

public function main() {
    f(true, 5, 1);
    // @output [1,1]
    // @output [1]
    // @output false
    f(false, "a", 1);
    // @output [0,0]
    // @output [3]
    // @output true
}
