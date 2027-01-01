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

client class C {
    remote function nums() returns int[]|error => [2, 3];

    remote function one() returns int|error => 1;
}

public function main() returns error? {
    C c = new;
    int[] q = from int i in check c->nums()
        select i + 1;
    io:println(q); // @output [3,4]
    int[] r = from int i in [1, 2, 3]
        join int j in check c->nums() on i equals j
        select i;
    io:println(r); // @output [2,3]
    int?[] s = from int i in [1, 2, 3]
        outer join var j in check c->nums() on i equals j
        select j;
    io:println(s); // @output [null,2,3]
    int n = from int _ in [1, 2]
        collect check c->one();
    io:println(n); // @output 1
    future<int|error> f = start c->one();
    int w = from int _ in [1, 2]
        collect check wait f;
    io:println(w); // @output 1
}
