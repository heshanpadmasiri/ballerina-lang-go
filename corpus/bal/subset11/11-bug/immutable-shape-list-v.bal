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

type Closed record {|
    int a;
|};

public function main() {
    int[] & readonly ra = [1, 2];
    any v1 = ra;
    io:println(v1 is [int, int]); // @output true
    map<int> & readonly rm = {a: 1};
    any v2 = rm;
    io:println(v2 is Closed); // @output true
    [int, int] t = <[int, int]>v1;
    io:println(t); // @output [1,2]
}
