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

string owner = "none";

service class Greeter {
    *http:Service;

    resource function get owner() returns string {
        return owner;
    }
}

// Returns the owners that the service sees when its listener is started by a call and by a start action.
public function servedOwners(string newOwner, int port) returns string[]|error {
    owner = newOwner;
    http:Listener called = check new (port);
    check called.attach(new Greeter(), "/");
    check called.'start();
    http:Listener started = check new (port + 1);
    check started.attach(new Greeter(), "/");
    future<error?> starting = start started.'start();
    check wait starting;
    string[] owners = [check askOwner(port), check askOwner(port + 1)];
    check called.immediateStop();
    check started.immediateStop();
    return owners;
}

function askOwner(int port) returns string|error {
    http:Client greeter = check new ("http://localhost:" + port.toString());
    return greeter->get("/owner");
}
