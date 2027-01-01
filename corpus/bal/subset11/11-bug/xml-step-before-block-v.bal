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
    xml x = xml `<r><a>1</a><b/><a>2</a></r>`;
    foreach var e in x/<a> {
        io:println(e);
    }
    // @output <a>1</a>
    // @output <a>2</a>
    if x/<b> is xml:Element {
        io:println("one b"); // @output one b
    }
    while x == x/<a> {
        break;
    }
}
