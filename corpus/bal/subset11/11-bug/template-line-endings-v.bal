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
    string a = string `a
b${1}
c`;
    io:println(a.toBytes()); // @output [97,10,98,10,49,10,99]
    xml b = xml `<a b="c
d">e
fg&#13;</a>`;
    io:println(b.toString().toBytes().indexOf(13)); // @output 16
    io:println((xml `a
b&#13;`).toString().toBytes()); // @output [97,10,98,13]
    io:println((xml `<!--a
b-->`).toString().toBytes()); // @output [60,33,45,45,97,10,98,45,45,62]
    io:println((xml `<?a b
c?>`).toString().toBytes()); // @output [60,63,97,32,98,10,99,63,62]
    int i = 1;
    io:println((xml `<?p x
y?>${i}<!--z
-->`).toString().toBytes()); // @output [60,63,112,32,120,10,121,63,62,49,60,33,45,45,122,10,45,45,62]
    io:println((xml `&#13;x
y`).toString().toBytes()); // @output [13,120,10,121]
}
