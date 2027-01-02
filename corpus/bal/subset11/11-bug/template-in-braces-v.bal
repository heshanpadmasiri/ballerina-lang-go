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

function text(string s) returns string => s;

function valueOf(map<string> m) returns string => m.get("c");

public function main() {
    string a = string `a${{x: string `q`}.toString()}b`;
    io:println(a); // @output a{"x":"q"}b
    string b = string `1${{x: string `2${{y: string `3`}["y"]}4`}["x"]}5`;
    io:println(b); // @output 12345
    function () returns string c = function () returns string {
        return string `${text(string `{${valueOf({c: string `}`})}`)}`;
    };
    io:println(c()); // @output {}
    int[] d = [1, 2];
    d[string `${{x: string `]`}["x"]}`.length()] = 3;
    io:println(d); // @output [1,3]
}
