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

type CodeErr error<record {| int code; |}>;

type I32Err error<record {| int:Signed32 code; |}>;

public function main() {
    CodeErr c = error("y", code = 5);
    io:println(c is I32Err); // @output true
    error empty = error("z");
    io:println(empty is error<record {}>); // @output true
    any|error v = error("x", code = 1);
    CodeErr ce = <CodeErr>v;
    io:println(ce.message()); // @output x
}
