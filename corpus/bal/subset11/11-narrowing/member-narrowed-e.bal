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

function neverMember(int[] x) returns string {
    if x is readonly {
        return "";
    }
    return x.remove(0); // @error a mutable int[] still holds ints
}

function partlyReadonly((int|string)[] x) returns string {
    if x is readonly & int[] {
        return "";
    }
    return x.remove(0); // @error
}

function notInts((int|string)[] x) returns string {
    if x is int[] {
        return "";
    }
    return x.remove(0); // @error a list that can hold strings can still hold ints
}

function readonlyNotInts(readonly & (int|string)[] x) returns string {
    if x is int[] {
        return "";
    }
    return x[0]; // @error only one member has to be a string
}

function mutableMember([boolean] v) returns false {
    if v is [true] {
        return false;
    }
    return v[0]; // @error
}

function bound([int|string] v) returns int {
    if v is [string] {
        return 0;
    }
    var [b] = v;
    return b; // @error
}

function boundUnion([int|string]|[int|boolean] v) returns boolean {
    if v is [int|string] {
        return false;
    }
    var [b] = v;
    return b; // @error
}

public function main() {
    [int|boolean] l = [true];
    io:println(boundUnion(l));
    io:println(neverMember([1]), partlyReadonly([1]), notInts([1]), readonlyNotInts([1, "a"]));
    io:println(mutableMember([true]), bound(["s"]));
}
