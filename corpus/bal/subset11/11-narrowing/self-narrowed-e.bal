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

// Narrowing self does not lift the rules for its fields.
class Box {
    final int n = 1;

    function set() {
        if self !is Named {
            self.n = 2; // @error n is final
        }
    }
}

isolated class IsolatedBox {
    private int n = 1;

    isolated function get() returns int {
        if self !is Named {
            return self.n; // @error access outside a lock
        }
        return 0;
    }
}

public function main() {
    Box b = new;
    b.set();
    io:println(b.n, new IsolatedBox().get());
}
