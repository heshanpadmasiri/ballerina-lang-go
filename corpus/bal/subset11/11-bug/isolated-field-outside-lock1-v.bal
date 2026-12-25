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

// A final field of an isolated object type is an isolated field, so it needs no
// lock, and it does not count as a lock's restricted variable next to another.
isolated class Box {
    final Counter c = new;
    final Counter|(readonly & int[]) mixed = [1, 2];
    private int n = 1;

    function plain() returns int {
        return self.c.next();
    }

    function narrowed() returns int {
        if self is Named {
            return 0;
        }
        return self.c.next();
    }

    function inWorker() returns int {
        worker w returns int {
            return self.c.next();
        }
        return wait w;
    }

    function inLambda() returns int {
        function () returns int f = function() returns int {
            return self.c.next();
        };
        return f();
    }

    function onlyFieldInLock() returns int {
        lock {
            return self.c.next();
        }
    }

    function withOtherField() returns int {
        lock {
            self.n += self.c.next();
            return self.n;
        }
    }

    function withModuleVar() returns int {
        if self is Named {
            return 0;
        }
        lock {
            total = self.c.next();
            return total;
        }
    }

    function isArray() returns boolean {
        return self.mixed is int[];
    }
}

public function main() {
    Box b = new;
    io:println(b.plain()); // @output 8
    io:println(b.narrowed()); // @output 9
    io:println(b.inWorker()); // @output 10
    io:println(b.inLambda()); // @output 11
    io:println(b.onlyFieldInLock()); // @output 12
    io:println(b.withOtherField()); // @output 14
    io:println(b.withModuleVar()); // @output 14
    io:println(b.isArray()); // @output true
}
