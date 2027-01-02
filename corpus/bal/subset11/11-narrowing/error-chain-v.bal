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

type Detail record {
    map<string|string[]> headers?;
    anydata body?;
};

type StatusCodeError distinct error<Detail>;
type C4 distinct StatusCodeError;
type C5 distinct StatusCodeError;
type E0 distinct C4;
type E1 distinct C5;
type E2 distinct C4;
type E3 distinct C5;
type E4 distinct C4;
type E5 distinct C5;
type E6 distinct C4;
type E7 distinct C5;
type E8 distinct C4;
type E9 distinct C5;
type E10 distinct C4;
type E11 distinct C5;
type E12 distinct C4;
type E13 distinct C5;
type E14 distinct C4;
type E15 distinct C5;
type E16 distinct C4;
type E17 distinct C5;
type E18 distinct C4;
type E19 distinct C5;
type E20 distinct C4;
type E21 distinct C5;
type E22 distinct C4;
type E23 distinct C5;
type E24 distinct C4;
type E25 distinct C5;
type E26 distinct C4;
type E27 distinct C5;
type E28 distinct C4;
type E29 distinct C5;
type E30 distinct C4;
type E31 distinct C5;
type E32 distinct C4;
type E33 distinct C5;
type E34 distinct C4;
type E35 distinct C5;
type E36 distinct C4;
type E37 distinct C5;
type E38 distinct C4;
type E39 distinct C5;

function code(error err) returns int {
    if err is E0 {
        return 400;
    } else if err is E1 {
        return 401;
    } else if err is E2 {
        return 402;
    } else if err is E3 {
        return 403;
    } else if err is E4 {
        return 404;
    } else if err is E5 {
        return 405;
    } else if err is E6 {
        return 406;
    } else if err is E7 {
        return 407;
    } else if err is E8 {
        return 408;
    } else if err is E9 {
        return 409;
    } else if err is E10 {
        return 410;
    } else if err is E11 {
        return 411;
    } else if err is E12 {
        return 412;
    } else if err is E13 {
        return 413;
    } else if err is E14 {
        return 414;
    } else if err is E15 {
        return 415;
    } else if err is E16 {
        return 416;
    } else if err is E17 {
        return 417;
    } else if err is E18 {
        return 418;
    } else if err is E19 {
        return 419;
    } else if err is E20 {
        return 420;
    } else if err is E21 {
        return 421;
    } else if err is E22 {
        return 422;
    } else if err is E23 {
        return 423;
    } else if err is E24 {
        return 424;
    } else if err is E25 {
        return 425;
    } else if err is E26 {
        return 426;
    } else if err is E27 {
        return 427;
    } else if err is E28 {
        return 428;
    } else if err is E29 {
        return 429;
    } else if err is E30 {
        return 430;
    } else if err is E31 {
        return 431;
    } else if err is E32 {
        return 432;
    } else if err is E33 {
        return 433;
    } else if err is E34 {
        return 434;
    } else if err is E35 {
        return 435;
    } else if err is E36 {
        return 436;
    } else if err is E37 {
        return 437;
    } else if err is E38 {
        return 438;
    } else if err is E39 {
        return 439;
    }
    return 500;
}

public function main() {
    io:println(code(error E1("x"))); // @output 401
    io:println(code(error("x"))); // @output 500
}
