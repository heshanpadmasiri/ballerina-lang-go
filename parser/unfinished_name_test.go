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

// A corpus file ends with a line break, so that it cannot end with the colon of an unfinished name.
func TestUnfinishedNameAtEndOfFile(t *testing.T) {
	t.Parallel()
	unit := parseInput(t, parserInput{"end.bal", "io:"})
	sites := 0
	for site := range unit.DiagnosticSites(unit.Root()) {
		sites += len(site.Diagnostics)
	}
	if sites != 1 {
		t.Errorf("there are %d errors, not 1", sites)
	}
}
