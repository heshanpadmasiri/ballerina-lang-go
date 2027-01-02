// Copyright (c) 2026, WSO2 LLC. (http://www.wso2.com).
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

function firstString(int|string first) returns string {
    int|string x = first;
    while x is int {
        x = x > 2 ? "done" : x + 1;
    }
    string s = x;
    return s;
}

function afterBreak(int|string first) returns string|int {
    int|string x = first;
    while x is int {
        if x == 2 {
            break;
        }
        x = x + 1;
    }
    int|string s = x;
    return s;
}

public function main() {
    io:println(firstString(0)); // @output done
    io:println(firstString("a")); // @output a
    io:println(afterBreak(0)); // @output 2
}
