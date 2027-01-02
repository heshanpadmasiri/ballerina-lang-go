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

public function main() {
    int i = 1;
    xml _ = xml `<a b="1" b="2"/>`; // @error
    xml _ = xml `<a b="${i}" b="2"></a>`; // @error
    xml _ = xml `<a xmlns:p="u" xmlns:q="u" p:b="1" q:b="2"/>`; // @error
    xml _ = xml `<a xmlns:p="u"><b xmlns:q="u" p:b="1" q:b="2">${i}</b></a>`; // @error
    xml _ = xml `<a xmlns:p="u&amp;v" xmlns:q="u&#38;v" p:b="1" q:b="2"/>`; // @error
    xml _ = xml `<a xmlns:p="u" b="1" p:b="2"><b b="3"/></a>`;
    xml _ = xml `<a xmlns:p="u" xmlns:q="v"><b xmlns:p="v"/><b p:b="1" q:b="2"/></a>`;
    xml _ = xml `<a xmlns:p="u" xmlns:q="v"><b xmlns:p="v" xmlns:q="u" p:b="1" q:b="2"/></a>`;
    xml _ = xml `<a xmlns:p="u" xmlns:q="u"><b xmlns:p="" p:b="1" q:b="2"/></a>`; // @error
}
