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

// The checks of these parameters wait until the records are complete.
type Node record {|
    Visitor? next = ();
    int a;
|};

type Visitor object {
    function visit(int a, *Node node); // @error
};

type Visit function (int a, *Node node); // @error

type Holder record {|
    function (int a, *Node node) visit; // @error
|};

type NestedHolder record {|
    *Holder;
|};

type Pair [function (int a, *Node node), int]|int; // @error

type NotRecord function (*int node); // @error

class Printer {
    function (int a, *Node node) visit; // @error

    function init(function (int, Node) visit) {
        self.visit = visit;
    }
}
