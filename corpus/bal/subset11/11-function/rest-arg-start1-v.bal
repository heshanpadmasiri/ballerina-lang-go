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

class Multiplier {
    int factor = 10;

    function apply(int a, int b = a + 1) returns int => a * b * self.factor;
}

function sum(int a, int b = 5, int... rest) returns int {
    int result = a + b;
    foreach int value in rest {
        result += value;
    }
    return result;
}

public function main() returns error? {
    int[] xs = [1, 2, 3];
    future<int> first = start sum(1, ...xs);
    xs.push(100);
    int result = check wait first;
    io:println(result); // @output 7

    [int] one = [2];
    Multiplier multiplier = new;
    future<int> second = start multiplier.apply(...one);
    result = check wait second;
    io:println(result); // @output 60

    function (int a, int b = 30) returns int f = sum;
    future<int> third = start f(...one);
    result = check wait third;
    io:println(result); // @output 32

    worker summing returns int {
        return sum(...one);
    }
    result = wait summing;
    io:println(result); // @output 7
}
