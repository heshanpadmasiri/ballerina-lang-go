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

function f(1|2|string x) returns string {
    match x {
        1 if x + 1 == 2 => {
            return "one";
        }
        _ if x is int => {
            int n = x;
            return "int " + n.toString();
        }
        _ => {
            string s = x;
            return "string " + s;
        }
    }
}

public function main() {
    io:println(f(1)); // @output one
    io:println(f(2)); // @output int 2
    io:println(f("a")); // @output string a
}
