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

//go:build debug

package parser_test

import (
	"strings"
	"testing"

	"github.com/ballerina-nutcracker/ballerina/context"
	"github.com/ballerina-nutcracker/ballerina/parser"
	"github.com/ballerina-nutcracker/ballerina/semtypes"
)

// The corpus has traces for the rest. It cannot have this source: its errors are after the last line, where no
// @error marker fits.
func TestRecoveryTraceAtEndOfFile(t *testing.T) {
	t.Parallel()
	cx := context.NewCompilerContext(context.NewCompilerEnvironment(semtypes.CreateTypeEnv(), context.TraceOff))
	trace := parser.RecoveryTrace(cx, "eof.bal", "function f() {\n    [(T)[1]]\n")
	for _, want := range []string{
		"3:1 end of file after inserted \"]\" at BRACKETED_LIST_RHS in ",
		"\n  => remove (no path found)\n",
		"\n  => insert SEMICOLON (removing the end of the file does not help)\n",
	} {
		if !strings.Contains(trace, want) {
			t.Errorf("the trace does not contain %q:\n%s", want, trace)
		}
	}
}
