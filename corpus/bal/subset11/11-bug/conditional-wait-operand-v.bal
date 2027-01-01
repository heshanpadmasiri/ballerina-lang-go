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

function s(int i) returns int {
    return i;
}

public function main() {
    future<int> f1 = start s(1);
    future<int> f2 = start s(2);
    future<int>? none = ();
    boolean t = false;
    var r = wait {x: t ? f1 : f2, y: none ?: f1};
    io:println(r); // @output {"x":2,"y":1}
    future<int> f3 = start s(3);
    future<int> f4 = start s(4);
    int|error a = wait t ? f3 : f4;
    io:println(a); // @output 4
    int|error b = wait none ?: f3;
    io:println(b); // @output 3
}
