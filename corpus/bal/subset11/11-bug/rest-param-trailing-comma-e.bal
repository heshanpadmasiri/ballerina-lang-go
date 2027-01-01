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

type R record {|
    int x;
|};

type F function (int... args, ); // @error

function f(int a, int... args, ) { // @error
    _ = [a, args];
}

function g(int... args, , ) { // @error
    _ = args;
}

function h(int a = 1, ) { // @error
    _ = a;
}

function i(int a = 1, , ) { // @error
    _ = a;
}

function j(*R r, ) { // @error
    _ = r;
}

function k(int a = 1, , int b = 2) { // @error
    _ = [a, b];
}

public function main() {
    j(x = 1);
    k();
    g(1);
    h();
    i();
    f(1);
    var _ = function (int... args, ) { // @error
        _ = args;
    };
}
