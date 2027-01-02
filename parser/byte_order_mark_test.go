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

package parser_test

import "testing"

// A corpus file has to start with the license header, so that it cannot start with a byte order mark.
func TestByteOrderMark(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, source string
		invalid      bool
	}{
		{"alone", "\ufeff", false},
		{"before a token", "\ufeffimport ballerina/io;", false},
		{"before a comment", "\ufeff// a\nimport ballerina/io;", false},
		{"twice", "\ufeff\ufeffimport ballerina/io;", true},
		{"after white space", " \ufeffimport ballerina/io;", true},
	} {
		if invalid := hasSyntaxError(parseInput(t, parserInput{test.name, test.source})); invalid != test.invalid {
			t.Errorf("%s: invalid is %t, not %t", test.name, invalid, test.invalid)
		}
	}
}
