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

// A mutable list belongs to int[] only if it can never hold anything but int, so no reference can add a string to it.
function narrow((int|string)[]|string x, function () change) returns string {
    if x is int[] {
        error? e = trap change();
        int sum = 0;
        foreach int i in x {
            sum += i;
        }
        return string `int[] ${sum} ${e is error}`;
    }
    error? e = trap change();
    return string `not int[] ${e is error}`;
}

public function main() {
    (int|string)[] wide = [1, 2];
    io:println(narrow(wide, function () {
        wide.push("s");
    })); // @output not int[] false

    int[] ints = [1, 2];
    (int|string)[] alias = ints;
    io:println(narrow(ints, function () {
        alias.push("s");
    })); // @output int[] 3 true
}
