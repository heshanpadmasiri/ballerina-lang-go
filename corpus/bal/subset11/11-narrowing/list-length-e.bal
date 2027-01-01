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

// A failed test of a list that can grow against a type of another length does not give its length: the list
// `[]` of type `int[]` is not a `[]`, and has no first member.
function first(int[] x) returns int {
    if x is [] {
        return 0;
    }
    [int, int...] y = x; // @error
    return y[0];
}

function second([int, string...] x) returns string {
    if x is [int] {
        return "";
    }
    [int, string, string...] y = x; // @error
    return y[1];
}

function viaAny(any x) returns int {
    if x is int[] {
        if x is [] {
            return 0;
        }
        [int, int...] y = x; // @error
        return y[0];
    }
    return -1;
}

function exhaustive(int[] x) returns int {
    if x is [] {
        return 0;
    }
    if x is [int, int...] {
        return 1;
    }
    string y = x; // @error
    return y.length();
}
