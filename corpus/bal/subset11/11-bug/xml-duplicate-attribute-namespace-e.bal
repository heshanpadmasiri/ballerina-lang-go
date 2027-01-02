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

xmlns "http://a.b" as p;
xmlns "http://a.b" as q;
xmlns "http://c.d" as r;

public function main() {
    xml _ = xml `<a p:b="1" q:b="2"/>`; // @error
    xml _ = xml `<a xmlns:s="http://a.b" p:b="1" s:b="2"/>`; // @error
    xml _ = xml `<a p:b="1" r:b="2" b="3"/>`;
    xmlns "" as s; // @error
    xml _ = xml `<a s:b="1" b="2"/>`;
}
