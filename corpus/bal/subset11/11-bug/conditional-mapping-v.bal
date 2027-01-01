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
import ballerina/lang.array as arr;

function body(int|string? x) returns int {
    if x is int? {
        return 1;
    }
    return arr:'length([1, 2]);
}

function mapping(any x) returns boolean {
    if x is int ? {a: 1} == {a: 1} : false {
        return true;
    }
    return false;
}

public function main() {
    io:println(body(3)); // @output 1
    io:println(body("a")); // @output 2
    io:println(mapping(3)); // @output true
    io:println(mapping("a")); // @output false
    int?[] xs = [1, (), 3];
    io:println(from int? x in xs where x is int? let int? y = x select y); // @output [1,null,3]
}
