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

//go:build !debug

package parser

import (
	"github.com/ballerina-nutcracker/ballerina/cst/build"
	"github.com/ballerina-nutcracker/ballerina/parser/common"
)

// searchTrace records nothing in a release build. recovery_trace_debug.go has the one that does.
type searchTrace struct{}

func (searchTrace) start(*tokenReader, common.ParserRuleContext, build.TransientNode, []common.ParserRuleContext) {
}

func (searchTrace) skipSearch() {}

func (searchTrace) keepEndOfFile() {}

func (searchTrace) giveUp(bool) {}

func (searchTrace) skipInsertion(*solution) {}

func (searchTrace) endSearch(any, bool) {}

func (searchTrace) tryAlternative(int, common.ParserRuleContext, *recoveryResult) {}

func (searchTrace) takeAlternative(int, common.ParserRuleContext) {}

func (searchTrace) tryFixes(int, common.ParserRuleContext, *recoveryResult, *recoveryResult) {}

func (searchTrace) choose(*solution) {}
