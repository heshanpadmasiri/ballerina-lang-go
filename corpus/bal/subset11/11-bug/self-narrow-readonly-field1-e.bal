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

// Init may assign a field of a readonly object once, but may not change the
// field's value, which is readonly.
readonly class Box {
    int[] a;

    function init() {
        self.a = [1];
        self.a[0] = 2; // @error field value of a readonly object
        if self is Named {
            return;
        }
        self.a[0] = 3; // @error field value of a readonly object
        self.a[0] += 1; // @error field value of a readonly object
    }
}

// Narrowing self to readonly makes the fields of a mutable object readonly.
class Counter {
    int n;

    function init() {
        self.n = 1;
        if self is readonly {
            self.n = 2; // @error field of a readonly object
        }
    }
}

public function main() {
    io:println(new Box().a);
    io:println(new Counter().n);
}
