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
    xml _ = xml `<a xmlns:xmlns="u"/>`; // @error
    xml _ = xml `<a xmlns:xml="u"/>`; // @error
    xml _ = xml `<a xmlns:xml="u">${i}</a>`; // @error
    xml _ = xml `<a xmlns:p="http://www.w3.org/2000/xmlns/"/>`; // @error
    xml _ = xml `<a xmlns:p="http://www.w3.org/2000/xmlns&#47;"/>`; // @error
    xml _ = xml `<a xmlns="http://www.w3.org/2000/xmlns/"/>`; // @error
    xml _ = xml `<a xmlns:p="u&v"/>`; // @error
    xml _ = xml `<a xmlns:p="${i}" p:b="1"/>`; // @error
    xml _ = xml `<a xmlns:p="http://www.w3.org/XML/1998/namespace"/>`; // @error
    xml _ = xml `<a xmlns:p="">${i}</a>`; // @error
    xml _ = xml `<a xmlns:xml="http://www.w3.org/XML/1998/namespace" xmlns=""/>`;
}
