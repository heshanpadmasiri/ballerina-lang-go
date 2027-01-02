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

type T int;

const T[] A = [1, 2];
const T? B = 3;
const T|string C = "c";
const T & readonly D = 4;
const T[2]|string E = [5, 6];
const ints:Signed32[] F = [7];
const ints:Signed32? G = 8;

public function main() {
    io:println([A, B, C, D, E]); // @output [[1,2],3,"c",4,[5,6]]
    io:println([F, G]); // @output [[7],8]
}
