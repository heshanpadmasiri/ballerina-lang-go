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

package parser

import (
	"slices"

	"github.com/ballerina-nutcracker/ballerina/parser/common"
)

// searchMemo holds the results of the sub-searches of one recovery search. Many paths of a search lead to
// the same sub-search, and its result depends only on its arguments, the tokens ahead, which do not change
// during a search, and the part of the context stack that it reads. The stackUse of the sub-search says
// which part that is.
type searchMemo struct {
	// latest has, for each set of arguments, the sub-search that was remembered last.
	latest   map[searchArgs]*rememberedSearch
	searches arena[rememberedSearch]
	// stacks backs the stack slices of searches.
	stacks []common.ParserRuleContext
}

type searchArgs struct {
	ctx          common.ParserRuleContext
	depth        uint8
	isEntryPoint bool
	lookahead    int32
}

type rememberedSearch struct {
	// stack is the top of the context stack, as far as the sub-search used it. If usedAll is set, it is the
	// whole stack.
	stack   []common.ParserRuleContext
	usedAll bool
	// needed is the value for the sub-search. If the result has fewer matches, it only says that there are too few.
	needed int
	result recoveryResult
	// earlier is the search with the same arguments that was remembered before this one.
	earlier *rememberedSearch
}

// use returns what the search has used of a stack of the given size.
func (s *rememberedSearch) use(size int) stackUse {
	return stackUse{replacedFrom: size, lowestUsed: size - len(s.stack), all: s.usedAll}
}

// maxRememberedStacks bounds the length of stacks. Only searches in very deeply nested sources reach it,
// where each sub-search may use the whole stack.
const maxRememberedStacks = 1 << 20

func (s *searchMemo) reset() {
	if len(s.stacks) >= maxRememberedStacks {
		*s = searchMemo{}
		return
	}
	clear(s.latest)
	s.searches.reset()
	s.stacks = s.stacks[:0]
}

// find returns the remembered search that has the same result on the given stack, or nil. If the result has fewer
// than needed matches, the one of the remembered search has too, but it can be another one.
func (s *searchMemo) find(args searchArgs, needed int, stack []common.ParserRuleContext) *rememberedSearch {
	for search := s.latest[args]; search != nil; search = search.earlier {
		if search.result.matches < search.needed && needed < search.needed {
			continue
		}
		below := len(stack) - len(search.stack)
		if below < 0 || (search.usedAll && below > 0) {
			continue
		}
		if slices.Equal(stack[below:], search.stack) {
			return search
		}
	}
	return nil
}

func (s *searchMemo) remember(args searchArgs, needed int, stack []common.ParserRuleContext, use stackUse, result *recoveryResult) {
	if len(s.stacks) >= maxRememberedStacks {
		return
	}
	if s.latest == nil {
		s.latest = map[searchArgs]*rememberedSearch{}
	}
	if !use.all {
		stack = stack[use.lowestUsed:]
	}
	start := len(s.stacks)
	s.stacks = append(s.stacks, stack...)
	s.latest[args] = s.searches.new(rememberedSearch{
		stack:   s.stacks[start:],
		usedAll: use.all,
		needed:  needed,
		result:  *result,
		earlier: s.latest[args],
	})
}

// stackUse records which part of the context stack that a sub-search was given it has used. Every read of
// the stack during a search goes through the methods of abstractParserErrorHandlerMethods, which record it.
//
// The sub-search changes only the top of its copy of the stack. So the elements it was given and has not
// replaced are those below replacedFrom, the smallest size that its copy has had.
type stackUse struct {
	replacedFrom int
	// lowestUsed is the index of the lowest given element that was read or removed. The result is the same
	// for each stack with the same elements from there to the top.
	lowestUsed int
	// all is set if the result may depend on the elements further down or on the size of the stack too.
	all bool
}

func newStackUse(size int) stackUse {
	return stackUse{replacedFrom: size, lowestUsed: size}
}

// read records that the element at index was read. An index below zero means that the sub-search found the
// end of the stack.
func (u *stackUse) read(index int) {
	if index < 0 {
		u.all = true
	} else if index < u.replacedFrom {
		u.lowestUsed = min(u.lowestUsed, index)
	}
}

// remove records that the element at index, the top of the stack, was removed or replaced.
func (u *stackUse) remove(index int) {
	u.read(index)
	u.replacedFrom = min(u.replacedFrom, index)
}

// include adds what a sub-search has used of the copy of the stack it was given.
func (u *stackUse) include(sub stackUse) {
	u.all = u.all || sub.all
	u.read(sub.lowestUsed)
}
