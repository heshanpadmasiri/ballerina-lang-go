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
import ballerina/lang.'float as floats;

public function main() {
    int[] xs = [2, 3];
    int[] ys = [1];
    ys.push(...xs);
    ys.push(4, ...xs);
    io:println(ys); // @output [1,2,3,4,2,3]
    ys.push(...ys);
    io:println(ys.length()); // @output 12
    float[] fs = [1.5, 2.5];
    io:println(floats:max(...fs)); // @output 2.5
    io:println(floats:sum(1.0, ...fs)); // @output 5.0
}
