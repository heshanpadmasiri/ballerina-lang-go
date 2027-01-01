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

type IntOrString int|string|IntOrString[];

type Ints int|Ints[];

// The same immutable value can be reached along many paths, and from itself.
public function main() {
    IntOrString & readonly ints = [1];
    IntOrString & readonly strings = ["s"];
    foreach int _ in 0 ..< 40 {
        ints = [ints, ints];
        strings = [strings, strings];
    }
    io:println(ints is Ints, " ", strings is Ints); // @output true false

    anydata[] list = [1];
    list.push(list);
    anydata cyclic = list.cloneReadOnly();
    io:println(cyclic is Ints, " ", cyclic is string[]); // @output true false
    io:println(cyclic is [1, Ints], " ", cyclic is [1, [2, anydata]]); // @output true false

    anydata[] shared = [1];
    anydata[] member = shared;
    foreach int _ in 0 ..< 40 {
        member = [member, member];
    }
    shared.push(member);
    io:println(shared.cloneReadOnly() is Ints); // @output true
    shared.push("s");
    io:println(shared.cloneReadOnly() is Ints); // @output false
}
