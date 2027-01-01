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

public function main() {
    foreach int i in 0x1...0x3 {
        io:println(i); // @output 1
                       // @output 2
                       // @output 3
    }
    foreach int i in 0xA..<0xC {
        io:println(i); // @output 10
                       // @output 11
    }
    io:println(0x1.8p1); // @output 3.0
}
