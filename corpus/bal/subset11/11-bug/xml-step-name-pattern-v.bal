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

xmlns "urn:x" as p;

public function main() {
    xml x = xml `<r><p:e>1</p:e><f>2</f><g>3</g></r>`;
    io:println((x/<p:e|f>).length()); // @output 2
    io:println((x/<p:e|p:*>).length()); // @output 1
    io:println(x/<f|p:f|p:e|g>[1]); // @output <f>2</f>
    io:println(x/<a|b|c|d|e|f|g|h|i|j|k|l>); // @output <f>2</f><g>3</g>
}
