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

type T record {|
    int limit;
    string 'order;
|};

const where = 3;

function conflict(int select = 1, int... by) returns int {
    return select + by.length();
}

function outer(T join) returns int => join.limit;

type join record {|
    int by;
|};

function count(int[] xs, int limit) returns int {
    match (from int x in xs select x).length() {
        0 => {
            return 0;
        }
    }
    return limit;
}

annotation record {| int[] v; |} A on function;

@A {v: from int a in [1] select a}
function conflicts() returns int|error => 2;

class C {
    int order = 1;

    function select(int x) returns int {
        self.order += x;
        return self.order;
    }
}

public function main() {
    int limit = 1;
    limit = limit + where;
    int[] order = [3, 1, 2];
    order[0] = 4;
    T by = {limit, order: "a"};
    io:println(limit, " ", order, " ", by); // @output 4 [4,1,2] {"limit":4,"order":"a"}
    io:println(conflict(select = 2)); // @output 2
    io:println(conflict(1, 2, 3)); // @output 3
    io:println(outer(by)); // @output 4
    io:println((new C()).select(4)); // @output 5

    int[] select = from int join in order
        where join > limit - 3
        order by join
        limit limit
        select join * limit;
    io:println(select); // @output [8,16]
    T[] rows = [by, {limit: 5, 'order: "b"}];
    io:println(from var where in rows order by where.limit descending select where.order); // @output ["b","a"]
    io:println(from var i in order let int outer = i where outer > 1 select outer + conflict()); // @output [5,3]
    foreach int conflict in order {
        io:println(conflict > 1 ? limit : where);
    }
    // @output 4
    // @output 3
    // @output 4

    limit = 1;
    foreach int i in from int j in order where j > limit select j {
        io:println(i);
    }
    // @output 4
    // @output 2
    order.push(7);
    io:println(order); // @output [4,1,2,7]
    join[] joins = [{by: 1}, {by: 2}];
    io:println(from join j in joins let join k = j where k.by > 1 select j); // @output [{"by":2}]
    io:println(count([1], 5)); // @output 5
    match (from int i in order select i).length() {
        4 => {
            io:println("four"); // @output four
        }
    }
    order.push(8);
    io:println(order.length()); // @output 5
    checkpanic operators();
}

function operators() returns error? {
    int limit = 2;
    boolean where = true;
    int[] xs = [1, 2, 3];
    io:println(from int i in xs where i == limit select i); // @output [2]
    io:println(from int i in xs where i != limit && where select i - limit); // @output [-1,1]
    io:println(from int i in xs where i < limit || !where select i % limit); // @output [1]
    io:println(from int i in xs where i >= limit select i * check conflicts()); // @output [4,6]
    io:println(from int order in xs collect order.length()); // @output 3
    (int|string)[] values = [1, "a"];
    io:println(from var v in values where v is int? select collect(1)); // @output [2]
    io:println(from var i in xs where <float>limit <= 2.0 && i > limit select i); // @output [3]
}

function collect(int n) returns int => n + 1;
