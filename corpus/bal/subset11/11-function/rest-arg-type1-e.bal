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

type Point record {|
    int x;
    int y = 0;
|};

type Node record {|
    int v;
    Node[] children;
|};

type Request record {|
    Handler? next = ();
    int id;
|};

type Handler object {
    function serve(*Request request) returns int;
};

type Open1 record {|
    int m?;
    int...;
|};

type Open2 record {|
    int n?;
    int...;
|};

class Plain {
}

class One {
    function init(int a) {
        _ = a;
    }
}

int[] ints = [1];
map<int> intMap = {"a": 1};
record {|int a; int b?;|} args = {a: 1};

function two(int a, int b = 5) returns int => a + b;

function rest(string label, int... values) returns int => label.length() + values.length();

function point(int a, *Point p) returns int => a + p.x + p.y;

function opens(*Open1 a, *Open2 b) returns int => a.length() + b.length();

function optionalFirst(int a = 0, *Point p) returns int => a + p.x + p.y;

type OptionalPoint record {|
    int x?;
|};

function optionalFields(*OptionalPoint p, int y = 0) returns int => p.length() + y;

function size(*Node node) returns int => node.v + node.children.length();

function requiredMayBeMissing() returns int => two(...ints); // @error

function extraFields() returns int => two(...intMap); // @error

function tooMany() returns int => two(1, 2, ...ints); // @error

function tooManyBefore() returns int => two(1, 2, 3, ...[]); // @error

function given() returns int => two(1, ...args); // @error

function neitherListNorMapping() returns int => two(...5); // @error

function listOrMapping(int[]|map<int> value) returns int => rest("a", ...value); // @error

function memberType(string[] strings) returns int => rest("a", ...strings); // @error

function constructorMemberType() returns int => two(...["a"]); // @error

function missing() returns int => rest(...[]); // @error

function missingInGroup() returns int => two(...([])); // @error

function ambiguousLength(boolean flag) returns int => two(...(flag ? [1] : [2, 3])); // @error

function missingRecord() returns int => optionalFirst(...[]); // @error

function missingRecursiveField() returns int => size(...{v: 1}); // @error

type SameName record {|
    int sameName;
|};

function sameName(*SameName sameName) returns int => sameName.sameName;

function missingFieldNamedAsParam() returns int => sameName(...{}); // @error

function missingMutualField(Handler handler) returns int => handler.serve(...{}); // @error

function spreadMayBeEmpty() returns int => two(...[...ints]); // @error

function unknownName() returns int => two(1, ...{c: 1}); // @error

function restParamName() returns int => rest("a", ...{values: [1]}); // @error

function missingField() returns int => point(1, ...{y: 1}); // @error

function recordAndField() returns int => point(1, ...{p: {x: 1}, y: 1}); // @error

function recordGiven() returns int => point(1, {x: 1}, ...{y: 1}); // @error

function ambiguousField(record {|int m; int...;|} value) returns int => opens(...value); // @error

function noInit() returns Plain => new Plain(...[1]); // @error

function initType() returns One => new One(...["a"]); // @error

function streamArg() returns stream<int> => new stream<int>(...[1]); // @error

function afterNamed() returns int => two(a = 1, ...{b: 2}); // @error

function firstArg() returns int => two("a", ...[]); // @error

function anyFunction(function f) returns any|error => f(...ints); // @error

function unnamed(function (int, int) returns int f) returns int => f(...args); // @error

function missingUnnamed(function (int, int) returns int f) returns int => f(...[1]); // @error

function recordOrFields(record {|OptionalPoint p?; int y?;|} value) returns int => optionalFields(...value); // @error
