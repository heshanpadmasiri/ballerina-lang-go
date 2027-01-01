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

type R record {| int foo; string b; int a; |};

public function main() {
    R r = {foo: 1, b: "s", a: 2};
    string key = "b";
    if key != "a" {
        int? n = r[key]; // @error key can be b
        io:println(n);
    }
    if key != "foo" {
        () n = r[key]; // @error
        io:println(n);
    }
    if key !is "a"|"foo" {
        int? n = r[key]; // @error
        io:println(n);
    }
}
