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

// A where clause narrows what is evaluated once per row that passed it, and the
// query's own variables everywhere, because their values come from those rows.
function perRow(int|string o) returns int[] =>
    from int i in [1, 2] where o is int order by i + o limit 5 let int k = o select i + k;

function rowVariable((int|string)[] values) returns int[] =>
    from int|string v in values where v is int collect [v];

function rowVariableAfterLimit((int|string)[] values) returns int[] =>
    from int|string v in values where v is int limit 1 select v;

function rowVariableInLimit((int|string)[] values) returns int[] =>
    from int|string v in values where v is int limit v select v;

function outerBefore(int|string o) returns int {
    if o is int {
        return from int i in [1, 2] where i > 5 collect o;
    }
    return 0;
}

public function main() {
    io:println(perRow(10)); // @output [11,12]
    io:println(perRow("a")); // @output []
    io:println(rowVariable([1, "a", 2])); // @output [1,2]
    io:println(rowVariableAfterLimit(["a", 1, 2])); // @output [1]
    io:println(rowVariableInLimit(["a"])); // @output []
    io:println(outerBefore(7)); // @output 7
}
