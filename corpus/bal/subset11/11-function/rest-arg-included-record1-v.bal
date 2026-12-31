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
    int retries = 3;
    string mode?;
|};

type Point record {|
    int x;
    int y = 0;
|};

type Extra record {|
    boolean flag?;
    int...;
|};

type Tags record {|
    never x?;
    string name = "tag";
    int...;
|};

type Entry record {|
    int? id = ();
    never excluded?;
    string...;
|};

type Named record {|
    int size = 1;
|};

function send(string url, *Options options) returns string => string `${url} ${options.toString()}`;

function at(*Point point, *Extra extra) returns string => string `${point.toString()} ${extra.toString()}`;

function tag(int x, *Tags tags) returns string => string `${x} ${tags.toString()}`;

function describe(*Entry entry) returns string => string `${entry.id is int} ${entry["label"] ?: "none"}`;

type TagsOnly function (int, *Entry) returns string;

type X record {|
    int x = 1;
|};

type Y record {|
    int y = 1;
|};

type UnnamedRecords function (int a = 3, *X, *Y) returns int;

function weigh(int a, X x, Y y) returns int => a * 100 + x.x * 10 + y.y;

type Texts record {|
    never y?;
    string...;
|};

type Inclusive record {
    int y;
};

function split(*Texts texts, *Inclusive inclusive) => io:println(texts, " ", inclusive);

type NoKey record {|
    never k?;
    int a = 1;
    string...;
|};

type NoJ record {|
    never j?;
    int b = 2;
    string...;
|};

function exclude(*NoKey x, *NoJ y) => io:println(x, " ", y);

type OmittableUnnamed function (int = 3, *Texts) returns string;

function show(int a, Texts texts) returns string => string `${a} ${texts.toString()}`;

function numbered(int a, Entry entry) returns string => string `${a} ${entry.toString()}`;

function sized(*Named named) returns int {
    named.size += 1;
    return named.size;
}

public function main() {
    io:println(send(...["a"])); // @output a {"retries":3}
    io:println(send(...{url: "b", mode: "fast"})); // @output b {"mode":"fast","retries":3}
    io:println(send("c", ...{retries: 9})); // @output c {"retries":9}
    io:println(send("d", ...{options: {retries: 4}})); // @output d {"retries":4}
    io:println(send(...["e", {mode: "slow"}])); // @output e {"mode":"slow","retries":3}
    record {|string url; int retries?;|} request = {url: "f"};
    io:println(send(...request)); // @output f {"retries":3}

    record {|int x; boolean flag?; never point?; never extra?; int...;|} open = {x: 1, "k": 2};
    io:println(at(...open)); // @output {"x":1,"y":0} {"k":2}
    io:println(at({x: 5}, ...{flag: true})); // @output {"x":5,"y":0} {"flag":true}
    io:println(at(...{point: {x: 6}, "k": 7})); // @output {"x":6,"y":0} {"k":7}

    record {|int x; string name?; never tags?; int...;|} tagged = {x: 1, "z": 2};
    io:println(tag(...tagged)); // @output 1 {"z":2,"name":"tag"}

    io:println(describe(...{id: 1})); // @output true none
    record {|int id; never entry?; never excluded?; string...;|} args = {id: 1, "label": "b"};
    io:println(describe(...args)); // @output true b

    TagsOnly unnamed = numbered;
    io:println(unnamed(9, ...{"": "s"})); // @output 9 {"":"s","id":null}

    UnnamedRecords records = weigh;
    io:println(records(), " ", records(x = 5, y = 6)); // @output 311 356
    io:println(records(...{x: 5}), " ", records(...{"y": 6})); // @output 351 316

    // Both calls give k to the record that declares a rest field type.
    split(k = "v", y = 1); // @output {"k":"v"} {"y":1}
    split(...{"k": "v", y: 1}); // @output {"k":"v"} {"y":1}

    // Each field goes to the record that does not exclude it.
    exclude(...{"k": "v", "j": "w"}); // @output {"j":"w","a":1} {"k":"v","b":2}
    exclude(...{x: {}, "k": "v"}); // @output {"a":1} {"k":"v","b":2}
    OmittableUnnamed omittable = show;
    io:println(omittable(...{"$0": "s"})); // @output 3 {"$0":"s"}

    // Each call gets a new record.
    foreach int _ in 0 ..< 2 {
        io:println(sized(...[])); // @output 2
        // @output 2
    }
}
