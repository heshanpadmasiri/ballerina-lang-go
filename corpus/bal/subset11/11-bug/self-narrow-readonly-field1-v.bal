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

type Named object {
    function name() returns string;
};

// The first assignment to a final field in init may use a narrowed self.
readonly class Box {
    int[] a;

    function init() {
        if self is Named {
            self.a = [1];
        } else {
            self.a = [2];
        }
    }
}

// A write into the field's value through an unnarrowed self panics only when it
// runs.
readonly class Unwritten {
    int[] a = [1];

    function init(boolean write) {
        if write {
            self.a[0] = 2;
        }
    }
}

class Counter {
    final int n;
    int[] a = [1];

    function init() {
        if self is readonly {
            self.n = 1;
        } else {
            self.n = 2;
            self.a[0] = 3;
        }
    }
}

public function main() {
    io:println(new Box().a); // @output [2]
    io:println(new Unwritten(false).a); // @output [1]
    Counter c = new;
    io:println(c.n); // @output 2
    io:println(c.a); // @output [3]
}
