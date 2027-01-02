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

type IntBox readonly & record {| int value; |};
type StrBox readonly & record {| string value; |};
type WideBox readonly & record {| int|string value; |};

function f(IntBox|StrBox x) returns string {
    if x is IntBox {
        return "IntBox";
    } else {
        string s = x.value;
        return s;
    }
}

public function main() {
    WideBox w = {value: 1};
    io:println(w is IntBox); // @output true
    string s = f(w);
    any a = s;
    io:println(a is string); // @output true
    io:println(a is int); // @output false
}
