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

// A narrowed self is still self, so its mutable fields can be read and
// assigned inside a lock.
isolated class Box {
    private int n = 1;

    function inWorker() returns int {
        if self is Named {
            return 0;
        }
        worker w returns int {
            lock {
                self.n = 5;
                self.n += 1;
                return self.n;
            }
        }
        return wait w;
    }

    function inLambda() returns int {
        if self is Named {
            return 0;
        }
        function () returns int f = function() returns int {
            lock {
                self.n += 1;
                return self.n;
            }
        };
        return f();
    }

    function inMethod() returns int {
        if self is Named {
            return 0;
        }
        lock {
            self.n += 1;
            return self.n;
        }
    }
}

public function main() {
    Box b = new;
    io:println(b.inWorker()); // @output 6
    io:println(b.inLambda()); // @output 7
    io:println(b.inMethod()); // @output 8
}
