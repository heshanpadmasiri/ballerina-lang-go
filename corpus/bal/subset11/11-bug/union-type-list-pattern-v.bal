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

type T [int];

type U [string];

type P [int, int];

public function main() {
    T|U v = [1];
    T|U [a] = v;
    io:println(a); // @output 1
    T & readonly [c] = [3];
    io:println(c); // @output 3
    T t = [4];
    T|U[] & readonly e = t;
    io:println(e); // @output [4]
    int d = 6;
    d |= 1;
    d &= 5;
    io:println(d); // @output 5
    P p = [7, 8];
    P|[int, string] [f, g] = p;
    io:println(f); // @output 7
    io:println(g); // @output 8
}
