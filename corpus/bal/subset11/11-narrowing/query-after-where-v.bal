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

function next(int i) returns int => i + 1;

// The left side of on, and the clauses after the join, run only for frames that pass the where clause.
function joined(int|string o) returns int[] =>
    from int x in [1, 2]
    where o is int
    join int y in [1, 2] on next(o) equals y
    select x * o;

function limited(int|string o) returns int[] =>
    from int x in [1, 2, 3]
    where o is int
    limit 2
    select x * o;

public function main() {
    io:println(joined(1)); // @output [1,2]
    io:println(joined("a")); // @output []
    io:println(limited(2)); // @output [2,4]
    io:println(limited("a")); // @output []
}
