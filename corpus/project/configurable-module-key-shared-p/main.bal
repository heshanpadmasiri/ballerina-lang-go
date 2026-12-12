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

// A root-module variable named like a submodule of the program has the key
// [package.module] that names the submodule's table. When the table is present
// and the variable's type admits a mapping, the shared key is an error rather
// than the variable's value.

import ballerina/io;
import testorg/modshared.db;

configurable map<int> db = {}; // @panic

public function main() {
    io:println(db);
    io:println(db:x);
}
