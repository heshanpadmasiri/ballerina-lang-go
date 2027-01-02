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

public function main() {
    xml:Element x = xml `<r><a>1</a><b>2</b></r>`;
    int|string v = 1;
    if v is int {
        io:println(x/*[v]); // @output <b>2</b>
        io:println(x/*.get(v)); // @output <b>2</b>
    }
    int? k = 0;
    io:println(x/*[k is int ? k : 1]); // @output <a>1</a>
    if k is int && (x/*[k]).length() == 1 {
        int n = k;
        io:println(n); // @output 0
    }
}
