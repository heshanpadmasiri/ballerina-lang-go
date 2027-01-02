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

type Options record {|
    boolean flag = false;
|};

class Counter {
    int n;

    function init(int n = 5, *Options options) {
        self.n = options.flag ? n : -n;
    }

    function add(int a, int b = a + 6, int... rest) returns int {
        self.n += 1;
        return self.n * 100 + a * 10 + b + rest.length();
    }
}

class Plain {
    int value = 9;
}

class Checked {
    function init(boolean valid) returns error? {
        if !valid {
            return error("not valid");
        }
    }
}

class Named {
    string name;

    function init(string name, int... rest) {
        self.name = string `${name}${rest.length()}`;
    }
}

type Adder object {
    function add(int a, int b, int... rest) returns int;
};

client class Remote {
    remote function call(string path, int count = 3) returns string => string `${path}${count}`;

    resource function get items/[int id](string query = "q", int... rest) returns string =>
        string `${id}${query}${rest.toString()}`;
}

public function main() {
    [int] one = [1];
    Counter counter = new (...[7, {flag: true}]);
    io:println(counter.add(...one)); // @output 817
    io:println(counter.add(...one)); // @output 917
    io:println(counter.add(1, 2, ...[3, 4])); // @output 1014
    Counter other = new Counter(...{flag: true, n: 2});
    io:println(other.n); // @output 2
    Counter defaults = new (...[]);
    io:println(defaults.n); // @output -5
    Plain plain = new (...[]);
    io:println(plain.value); // @output 9
    Checked|error checked = new Checked(...[false]);
    io:println(checked is error); // @output true
    Plain|Named either = new (...["n", 1, 2]);
    io:println(either is Named ? either.name : ""); // @output n2

    Adder adder = counter;
    io:println(adder.add(...[1, 2, 3])); // @output 1113

    Remote remoteClient = new;
    string result = remoteClient->call(...["p"]);
    io:println(result); // @output p3
    result = remoteClient->call(...{count: 9, path: "z"});
    io:println(result); // @output z9
    result = remoteClient->/items/[4].get(...["w", 1, 2]);
    io:println(result); // @output 4w[1,2]
    result = remoteClient->/items/[5].get(...{query: "r"});
    io:println(result); // @output 5r[]
}
