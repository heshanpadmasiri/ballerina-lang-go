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

function d(int|string x) returns int {
    if x is int {
        return 1;
    } else if x is string {
        return 2;
    } else {
        boolean b = x; // @error the type test above it is always true or always false
        return b ? 3 : 4; // @error
    }
}

function e(int|string x) returns int {
    if x is int && x is string {
        boolean b = x; // @error the type test above it is always true or always false
        return b ? 1 : 2; // @error
    }
    return 0;
}

public function main() {
    io:println(d(3));
    io:println(e(3));
}
