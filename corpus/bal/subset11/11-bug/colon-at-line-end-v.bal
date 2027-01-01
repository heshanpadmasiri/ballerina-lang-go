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

type R record {|
    int b;
|};

function pick(boolean c, any v, int x, int y) returns int {
    int first = c ? x :
        y;
    int second = c ? x:
        y;
    int nested = c ? v is R ? x : // a comment
        y : x;
    int typed = v is R ? x :

        y;
    return first * 1000 + second * 100 + nested * 10 + typed;
}

public function main() {
    map<int> m = {a:
        1};
    io:println(m); // @output {"a":1}
    io:println(pick(true, 0, 1, 2)); // @output 1122
    io:println(pick(false, {b: 1}, 1, 2)); // @output 2212
}
