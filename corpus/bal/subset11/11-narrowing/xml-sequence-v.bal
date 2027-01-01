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

// A sequence of two or more items is none of the item types, so the tests against them can all fail.
function kind(xml x) returns string {
    if x is xml:Element {
        return "element";
    }
    if x is xml:Text {
        return "text";
    }
    if x is xml:Comment|xml:ProcessingInstruction {
        return "other item";
    }
    if x is xml<xml:Element> {
        return "elements";
    }
    return "mixed";
}

public function main() {
    io:println(kind(xml `<a/>`)); // @output element
    io:println(kind(xml `abc`)); // @output text
    io:println(kind(xml ``)); // @output text
    io:println(kind(xml `<!--c-->`)); // @output other item
    io:println(kind(xml `<a/><b/>`)); // @output elements
    io:println(kind(xml `<a/>x`)); // @output mixed
}
