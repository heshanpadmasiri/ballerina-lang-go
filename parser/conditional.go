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

package parser

import (
	"github.com/ballerina-nutcracker/ballerina/cst"
	"github.com/ballerina-nutcracker/ballerina/cst/build"
)

// After a name, `:` is a part of a qualified name or of a conditional expression:
//
//	c ? m:f() : b       c ? a : b       c ? x is T : b
//
// A qualified name has no whitespace around its `:`. So with whitespace it is that of a conditional expression, if one
// is open in the same brackets. Without, as in `c ? a:b`, it is read as a qualified name first, and
// parseConditionalExpression takes that apart if it does not find another `:`.

// isConditionalColon tells if the next token is the `:` of a conditional expression and not of a qualified name that
// starts with prefix, the token before it.
func (b *ballerinaParser) isConditionalColon(prefix build.TransientNode) bool {
	colon := b.peek()
	if colon.Kind() != cst.COLON_TOKEN || len(b.openConditionals) == 0 {
		return false
	}
	if b.hasTrailingMinutiae(prefix) || b.hasTrailingMinutiae(colon) {
		open := b.openConditionals[len(b.openConditionals)-1]
		return isInSameBrackets(b.builder.Source(), open, b.builder.TextRange(colon).StartOffset)
	}
	switch b.peekN(2).Kind() {
	case cst.IDENTIFIER_TOKEN, cst.COLON_TOKEN:
		return false
	case cst.MAP_KEYWORD:
		return b.peekN(3).Kind() == cst.LT_TOKEN
	default:
		return true
	}
}

// isInSameBrackets tells if no bracket opens between pos and end and closes after end. A bracket that is not closed does
// not count.
func isInSameBrackets(src string, pos, end int) bool {
	for pos = skipMinutiae(src, pos); pos < end; pos = skipMinutiae(src, pos) {
		token, next := sourceTokenAt(src, pos)
		if closed, ok := afterOpeningBracket(src, pos, token); ok {
			next = closed
		}
		pos = next
	}
	return pos == end
}

// afterOpeningBracket returns the offset after the bracket that closes the token at pos. ok is false if the token is no
// opening bracket, or is not closed.
func afterOpeningBracket(src string, pos int, token sourceToken) (next int, ok bool) {
	switch token {
	case sourceOpenBrace, sourceOpenBracket, sourceOpenParen:
		return afterBracket(src, pos)
	case sourceOther:
		if src[pos] == openBrace { // `{|`
			return afterBracket(src, pos)
		}
	default:
	}
	return pos, false
}
