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

type I int;

public function main() {
    int a = 10;
    float f = 2.0;
    I[] xs = [5];
    io:println(a / <I>f); // @output 5
    io:println(a/<I>f); // @output 5
    io:println(a / <I>xs[0]); // @output 2
    io:println(a / <I>-f); // @output -5
    io:println(a / <I|int>f * 2); // @output 10
    int|record {|int n;|} u = 2;
    io:println(a / <I><int|record {|int n;|}>u); // @output 5
}
