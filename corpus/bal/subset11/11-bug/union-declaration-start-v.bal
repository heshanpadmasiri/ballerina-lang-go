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
    T|[1.5e+3 & (float & anydata)] a = [1500.0];
    "a"[2]|(T[]) b = ["a", "a"];
    1[2]|(string[]) c = [1, 1];
    io:println(a, b, c); // @output [1500.0]["a","a"][1,1]
    T|(T[])|0x1.8p-1 d = 0.75;
    T|-1|function () e = -1;
    io:println(d, " ", e is int); // @output 0.75 true
}
