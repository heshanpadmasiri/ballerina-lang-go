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

type Row record {|
    readonly int id;
|};

type Tables record {|
    table<Row> key?;
|};

function same(table<Row> key) returns table<Row> => key;

public function main() {
    table<Row> key = table [{id: 1}, {id: 2}];
    io:println(same(key)); // @output [{"id":1},{"id":2}]
    table<Row> key(id) rows = table key(id) [{id: 3}];
    io:println(rows); // @output [{"id":3}]
    Tables tables = {key};
    io:println(tables?.key); // @output [{"id":1},{"id":2}]
    printAll([key, rows], 2);
    // @output 2 [{"id":1},{"id":2}]
    // @output 2 [{"id":3}]
    print(key, 1); // @output 1 [{"id":1},{"id":2}]
}

function printAll(table<Row>[] tables, int n) {
    foreach table<Row> key in tables {
        io:println(n, " ", key);
    }
}

function print(table<Row> key, int n) {
    io:println(n, " ", key);
}

function empty() returns table<Row> {
    table<Row> key;
    key = table [];
    return key;
}
