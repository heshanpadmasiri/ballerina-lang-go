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

type Mapper object {
    function map(int k) returns int;
};

class Box {
    *Mapper;
    int v = 2;

    function map(int k) returns int {
        return self.v * k;
    }

    function join(string sep) returns string {
        return "a" + sep + "b";
    }

    function start() returns string {
        return "go";
    }
}

public function main() {
    Box b = new;
    io:println(b.join("-")); // @output a-b
    io:println(b.start()); // @output go
    Mapper m = b;
    io:println(m.map(4)); // @output 8
}
