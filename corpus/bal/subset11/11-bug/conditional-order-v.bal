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
    boolean asc = true;
    (int?[]|string)[] rows = [[3, ()], "x", [1, 2], [5]];
    int?[][] sorted = from var row in rows
        where row is int?[]
        order by row.length(), asc ? 1 : 2
        select row;
    io:println(sorted); // @output [[5],[3,null],[1,2]]

    int?[] xs = [3, (), 1];
    int[] values = from int? x in xs
        where x is int?
        let int y = x ?: 0
        order by asc, asc ? -y : y
        select y;
    io:println(values); // @output [3,1,0]

    io:println(from var row in rows
        where row is int?[]
        order by asc ? row.length() : 0
        select row); // @output [[5],[3,null],[1,2]]
    record {|int total; int count;|} r = {total: from var row in rows
            where row is int?[]
            let int n = row.length()
            collect [n].length(), count: 1};
    io:println(r); // @output {"total":3,"count":1}
    int count = from var row in rows
        where row is int?[]
        let int n = row.length()
        group by n
        collect asc ? [n].length() : 0;
    io:println(count); // @output 2
    io:println(from int? x in xs where x is int? collect [x].length()); // @output 3
}
