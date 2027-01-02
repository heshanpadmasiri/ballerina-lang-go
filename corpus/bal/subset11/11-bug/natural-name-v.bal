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

function natural(int n) returns boolean => n > 0;

function f(boolean natural) returns map<int> {
    if natural {
        return {a: 1};
    }
    return {};
}

function show(map<int> m) {
    io:println(m);
}

public function main() {
    int i = 1;
    if i > 1 {
        i = 0;
    } else if natural(i) {
        show({a: i}); // @output {"a":1}
    }
    while natural(i) {
        show({b: i}); // @output {"b":1}
        i -= 1;
    }
    match natural(i) {
        false => {
            show({c: i}); // @output {"c":0}
        }
    }
    i = 5;
    if natural(i) {
        string s = {d: i}.toString();
        io:println(s); // @output {"d":5}
    }
    if natural(i) {
        if i > 5 {
        }
        i = 6;
    }
    {
        show({e: i}); // @output {"e":6}
    }
    io:println(f(true)); // @output {"a":1}
}
