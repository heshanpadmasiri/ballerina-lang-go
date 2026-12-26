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

class Runner {
    function run(int s = 0) returns int {
        return s + 1;
    }
}

var runners = from int i in [1, 2]
    select <object {function run(int s = i) returns int;}>new Runner(); // @error the default uses a variable of a module-level query

class Client {
    function run() returns int {
        return runners[0].run();
    }
}

public function main() {
    io:println(new Client().run());
}
