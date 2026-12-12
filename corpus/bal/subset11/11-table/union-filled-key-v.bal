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

type FixedRow record {|
    readonly int[2] k;
|};

type Keyed record {|
    table<FixedRow> key(k) t;
|};

type Unkeyed record {|
    table<FixedRow> t;
|};

// The key `[1]` is filled to `[1, 0]` when it is folded inside the trial of
// `Keyed` (spec 6.7.1), so the keys are equal and only `Unkeyed` is applicable
// (spec 6.7.3).
public function main() {
    Keyed|Unkeyed v = {t: table [{k: [1]}, {k: [1, 0]}]};
    io:println(v); // @output {"t":[{"k":[1,0]},{"k":[1,0]}]}
}
