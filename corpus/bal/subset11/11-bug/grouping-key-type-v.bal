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
import ballerina/lang.'int as ints;

type U int;

public function main() {
    int[] xs = [1, 2, 3, 4];
    io:println(from int i in xs group by U k = i % 2 select [k, [i]]); // @output [[1,[1,3]],[0,[2,4]]]
    io:println(from int i in xs group by U? k = i % 2 select [k, [i]]); // @output [[1,[1,3]],[0,[2,4]]]
    io:println(from int i in xs group by U|string k = i % 2 select [k, [i]]); // @output [[1,[1,3]],[0,[2,4]]]
    io:println(from int i in xs group by U[] k = [i % 2] select [k, [i]]); // @output [[[1],[1,3]],[[0],[2,4]]]
    io:println(from int i in xs group by ints:Signed8 k = 1 select [k, [i]]); // @output [[1,[1,2,3,4]]]
    io:println(from int i in xs group by U & readonly k = i % 2 select [k, [i]]); // @output [[1,[1,3]],[0,[2,4]]]
    io:println(from int i in xs let int k = i % 2 group by k select [k, [i]]); // @output [[1,[1,3]],[0,[2,4]]]
}
