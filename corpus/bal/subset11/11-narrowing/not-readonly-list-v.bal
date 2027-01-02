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

function g(int[] x) returns string {
    if x is readonly {
        return "ro";
    }
    x.push(1);
    int v = x.remove(0);
    return x.toString() + " " + v.toString();
}

public function main() {
    int[] & readonly ro = [7];
    io:println(g(ro)); // @output ro
    io:println(g([2])); // @output [1] 2
}
