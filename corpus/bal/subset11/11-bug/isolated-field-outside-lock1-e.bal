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

isolated int total = 0;

isolated class Counter {
    private int n = 7;

    isolated function next() returns int {
        lock {
            self.n += 1;
            return self.n;
        }
    }
}

// A field that is not final, or whose type is not a subtype of
// readonly|isolated object {}, still needs a lock and is restricted in it.
isolated class Box {
    final Counter c = new;
    private Counter notFinal = new;
    private final int[] mutable = [1];
    private int n = 1;

    function outside() returns int {
        return self.notFinal.next() // @error not final
            + self.mutable.length(); // @error mutable type
    }

    function narrowed() returns int {
        if self is Named {
            return 0;
        }
        return self.notFinal.next() // @error not final
            + self.mutable.length(); // @error mutable type
    }

    function twoRestricted() {
        lock {
            self.n = self.c.next();
            total = 1; // @error second restricted variable
        }
    }
}

public function main() {
    Box b = new;
    io:println(b.outside() + b.narrowed());
    b.twoRestricted();
}
