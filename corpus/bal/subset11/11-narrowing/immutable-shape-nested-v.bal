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

type T ()|[T, int]|[T, string];

type J readonly & anydata;

type P int|[P, P];

public function main() {
    J v = ();
    foreach int _ in 1 ... 40 {
        J w = v;
        v = [w, "s"];
    }
    io:println(v is T); // @output true
    J s = 1;
    foreach int _ in 1 ... 40 {
        J w = s;
        s = [w, w];
    }
    io:println(s is P); // @output true
}
