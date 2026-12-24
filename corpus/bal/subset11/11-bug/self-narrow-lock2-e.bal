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

isolated int[] shared = [];

// In a non-isolated class self behaves like a parameter inside a lock, so its
// mutable state cannot be moved into an isolated variable through a narrowed
// self.
class Box {
    int[] a = [1];

    function inMethod() {
        if self is Named {
            return;
        }
        lock {
            shared = self.a; // @error mutable variable
        }
    }

    function inWorker() {
        if self is Named {
            return;
        }
        worker w {
            lock {
                shared = self.a; // @error mutable variable
            }
        }
        wait w;
    }

    function inLambda() {
        if self is Named {
            return;
        }
        function () f = function() {
            lock {
                shared = self.a; // @error mutable variable
            }
        };
        f();
    }
}

public function main() {
    Box b = new;
    b.inMethod();
    b.inWorker();
    b.inLambda();
    b.a.push(2);
    lock {
        io:println(shared.length());
    }
}
