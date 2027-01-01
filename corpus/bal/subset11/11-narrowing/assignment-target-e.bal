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

// The value of an assignment is evaluated before the target, and the key before the
// container. A closure they create can assign a variable the target then reads.
function run(function () returns int f) returns int => f();

type Rec record {|
    int n;
|};

public function main() {
    int[]|string byKey = [0, 0];
    if byKey is int[] {
        byKey[run(function () returns int { // @error
            byKey = "s";
            return 1;
        })] = 7;
    }

    int[]|string byValue = [0, 0];
    if byValue is int[] {
        byValue[0] = run(function () returns int { // @error
            byValue = "s";
            return 1;
        });
    }

    Rec|string byField = {n: 0};
    if byField is Rec {
        byField.n = run(function () returns int { // @error
            byField = "s";
            return 1;
        });
    }

    int[]|string compound = [0, 0];
    if compound is int[] {
        compound[run(function () returns int { // @error
            compound = "s";
            return 1;
        })] += 1;
    }

    int[][]|string nested = [[0], [0]];
    if nested is int[][] {
        nested[run(function () returns int { // @error
            nested = "s";
            return 1;
        })][0] += 1;
    }
    io:println(byKey, byValue, byField, compound, nested);
}
