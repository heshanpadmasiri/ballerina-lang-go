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

// An immutable value belongs to a type when its members do, whatever type it was
// constructed with. A mutable value belongs only to the types its own type allows.
type R record {| readonly int|string a; |};

type RInt record {| readonly int a; |};

type RString record {| readonly string a; |};

type Mixed record {| readonly int|string a; int|string b; |};

type MixedInt record {| readonly int a; int|string b; |};

type MixedInts record {| readonly int a; int b; |};

type E error<record {| int|string code; |}>;

type EInt error<record {| int code; |}>;

type EString error<record {| string code; |}>;

type D distinct error<record {| int|string code; |}>;

type Member object {
    public int|string a;
};

readonly class C {
    public int|string a;

    function init(int|string a) {
        self.a = a;
    }
}

type Row record {| readonly int|string a; |};

public function main() {
    readonly & [int|string] l = [1];
    io:println(l is [int], " ", l is [string], " ", l is [1]); // @output true false true
    [int|string] m = [1];
    io:println(m is [int], " ", m is [int|string]); // @output false true
    readonly & [[int|string], int] nested = [["a"], 1];
    io:println(nested is [[string], int], " ", nested is [[int], int]); // @output true false

    readonly & map<int|string> map1 = {x: 1, y: 2};
    io:println(map1 is map<int>, " ", map1 is map<string>); // @output true false
    io:println(map1 is record {| int x; int y; |}, " ", map1 is record {| int x; |}); // @output true false

    R r = {a: 1};
    io:println(r is RInt, " ", r is RString); // @output true false
    Mixed mixed = {a: 1, b: 2};
    io:println(mixed is MixedInt, " ", mixed is MixedInts); // @output true false
    mixed.b = "x";
    io:println(mixed is MixedInt); // @output true

    E e = error("m", code = 1);
    io:println(e is EInt, " ", e is EString, " ", e is D); // @output true false false
    D d = error("m", code = 1);
    io:println(d is EInt, " ", d is EString, " ", d is D); // @output true false true

    Member o = new C(1);
    io:println(o is readonly & object { public int a; }, " ", o is object { public string a; }); // @output true false

    table<Row> & readonly t = table [{a: 1}];
    any v = t;
    io:println(v is table<RInt>, " ", v is table<RString>); // @output true false
}
