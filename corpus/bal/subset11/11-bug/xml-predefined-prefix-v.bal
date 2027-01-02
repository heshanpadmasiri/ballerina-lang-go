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

import ballerina/io;
import ballerina/lang.'xml as xmllib;

public function main() {
    xmllib:Element e = xml `<a xml:lang="en"><b xml:space="preserve"/></a>`;
    io:println(e); // @output <a xml:lang="en"><b xml:space="preserve"/></a>
    io:println(e.getAttributes()); // @output {"{http://www.w3.org/XML/1998/namespace}lang":"en"}
    io:println(xml `<a xmlns:xml="http://www.w3.org/XML/1998/namespace" xml:lang="en"/>`); // @output <a xml:lang="en"/>
    string lang = "de";
    io:println(xml `<a xml:lang="${lang}"><b xml:lang="en"/></a>`); // @output <a xml:lang="de"><b xml:lang="en"/></a>
    xml x = xml `<r><xml:a/><b/></r>`;
    io:println(x/<'xml:a>, (x/*).<'xml:a>); // @output <xml:a/><xml:a/>
    xmlns "http://www.w3.org/XML/1998/namespace" as 'xml;
    io:println(children(x), x/<'xml:a>); // @output <xml:a/><xml:a/>
}

function children(xml x, xml named = x/<'xml:a>) returns xml {
    if named.length() > 0 {
        return x/<'xml:a>;
    }
    return named;
}
