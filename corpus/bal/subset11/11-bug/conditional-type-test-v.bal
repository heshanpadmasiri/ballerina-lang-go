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

function f(boolean b, int|string x) {
    io:println(b ? x is string : true);
    io:println(b ? x is string|boolean : x is int);
}

function g(any x, boolean b) {
    io:println(b ? x is function : true);
}

public function main() {
    f(true, 1); // @output false
    // @output false
    f(true, "a"); // @output true
    // @output true
    f(false, 1); // @output true
    // @output true
    g(f, true); // @output true
    g(1, true); // @output false
}
