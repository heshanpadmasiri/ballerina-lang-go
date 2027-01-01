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

// After the test fails, the value can still be a sequence such as `<a/>x`, which is not a text.
function text(xml<xml:Element|xml:Text> x) returns xml:Text {
    if x is xml:Element {
        return xml ``;
    }
    return x; // @error
}

function rest(xml x) returns xml<xml:Comment|xml:ProcessingInstruction> {
    if x is xml<xml:Element> {
        return xml ``;
    }
    if x is xml<xml:Text> {
        return xml ``;
    }
    return x; // @error
}
