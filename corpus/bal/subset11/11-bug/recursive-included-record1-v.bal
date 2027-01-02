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

type Node record {|
    int value = 1;
    Node? next = ();
    never excluded?;
    string...;
|};

// These refer to each other, so their members are not complete when one first uses the other.
type Request record {|
    Handler? next = ();
    int id;
    string user = "u";
|};

type Handler object {
    function serve(*Request request) returns string;
};

class Printer {
    function serve(*Request request) returns string => string `${request.id} ${request.user}`;
}

type Counter object {
    Counter? next;
    int count;
};

class StartedCounter {
    *Counter;

    function init(int count) {
        self.next = ();
        self.count = count;
    }
}

type Tree record {|
    Alias? left = ();
    int size;
|};

type Alias Tree;

function size(*Alias tree) returns int => tree.size;

function depth(*Node node) returns int {
    Node? next = node.next;
    return next is () ? 1 : 1 + depth(next);
}

function labels(*Node node) returns string => node["label"] ?: "none";

public function main() {
    io:println(depth(value = 4, next = {next: {}})); // @output 3
    Node node = {value: 2, next: {}};
    io:println(depth(node)); // @output 2
    io:println(labels(label = "a")); // @output a
    Handler handler = new Printer();
    io:println(handler.serve(id = 3)); // @output 3 u
    io:println(new Printer().serve(id = 4, user = "v")); // @output 4 v
    io:println(size(size = 5)); // @output 5
    io:println(new StartedCounter(6).count); // @output 6
}
