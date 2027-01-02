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

import ballerina/http;
import ballerina/io;

// Sends a POST request with fewer bytes than its Content-Length, and returns the status code and the error message
// of the response.
function postTruncatedBody(int port, string path) returns string|error = external;

service /upload on new http:Listener(19227) {
    resource function post .(http:Request req) returns string|error {
        return req.getTextPayload();
    }
}

public function testMain() returns error? {
    io:println(check postTruncatedBody(19227, "/upload")); // @output 400: failed to read request body: unexpected EOF
}
