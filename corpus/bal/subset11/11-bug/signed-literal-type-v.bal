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

public function main() {
    -1|() a = -1;
    io:println(a); // @output -1
    -1? b = ();
    io:println(b is ()); // @output true
    -1[] c = [-1, -1];
    io:println(c); // @output [-1,-1]
    -1|2[] d = [2];
    io:println(d); // @output [2]
    -1|string? e = "s";
    io:println(e); // @output s
    +1|T[] f = 1;
    io:println(f); // @output 1
    -1 & T? g = -1;
    io:println(g); // @output -1
    -1.5[] j = [-1.5];
    io:println(j); // @output [-1.5]
    -0x1.8p1? k = -3.0;
    io:println(k); // @output -3.0
    -0x1F? h = -31;
    io:println(h); // @output -31
    -1[2] i = [-1, -1];
    io:println(i); // @output [-1,-1]
}
