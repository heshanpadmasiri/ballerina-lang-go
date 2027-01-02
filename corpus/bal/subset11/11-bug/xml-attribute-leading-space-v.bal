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

public function main() {
    int i = 1;
    xml:Element x = xml `<a b=" x" d=" " f
  =

    "y"/>`;
    map<string> attributes = x.getAttributes();
    io:println(attributes["b"] == " x"); // @output true
    io:println(attributes["d"] == " "); // @output true
    io:println(attributes["f"]); // @output y
    xml y = xml `<a b=" ${i}"/>`;
    io:println(y); // @output <a b=" 1"/>
    io:println(xml `<a b=' x'/>`); // @output <a b=" x"/>
}
