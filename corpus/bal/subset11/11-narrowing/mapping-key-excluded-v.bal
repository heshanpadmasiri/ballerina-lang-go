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

type Response record {
    boolean active;
    string scope?;
};

// A key that is not one of the excluded names can be any other name.
public function main() {
    Response response = {active: false};
    string key = "extra";
    json value = 1;
    if key != "active" && key != "scope" {
        response[key] = value;
    }
    io:println(response); // @output {"active":false,"extra":1}

    map<json> m = {};
    if key != "active" {
        m[key] = 1;
    }
    io:println(m); // @output {"extra":1}

    record {| int a; int b; string c; |} r = {a: 1, b: 2, c: "s"};
    string name = "b";
    if name != "c" {
        int? n = r[name];
        io:println(n); // @output 2
    }
}
