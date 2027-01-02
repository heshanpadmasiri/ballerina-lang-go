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

type Shape object {
    function area(int scale = 2) returns int;
};

class Square {
    function area(int scale = 0) returns int {
        return 4 * scale;
    }
}

class Circle {
    function area(int scale = 0) returns int {
        return 3 * scale;
    }
}

function addOne(int value) returns int {
    return value + 1;
}

function addTwo(int value) returns int {
    return value + 2;
}

public function main() returns error? {
    int offset = 3;
    // One call runs a different function each time.
    (function (int) returns int)[] functions = [addOne, addTwo, value => value + offset];
    foreach var f in functions {
        future<int> started = start f(10);
        int value = check wait started;
        io:println(f(0), " ", value);
    }
    // @output 1 11
    // @output 2 12
    // @output 3 13

    // One call runs the method of a different class each time.
    Shape[] shapes = [new Square(), new Circle(), new Circle(), new Square()];
    foreach Shape shape in shapes {
        future<int> started = start shape.area(1);
        int value = check wait started;
        io:println(shape.area(), " ", value);
    }
    // @output 8 4
    // @output 6 3
    // @output 6 3
    // @output 8 4
}
