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
	"fmt"
	"unicode/utf8"

	"github.com/ballerina-nutcracker/ballerina/context"
	"github.com/ballerina-nutcracker/ballerina/tools/diagnostics"
)

// isPlainSourceByte tells for each byte if it is an ASCII character that a source can have. These are all but the
// ones below U+0020 that are not white space.
var isPlainSourceByte = func() (plain [256]bool) {
	for c := range utf8.RuneSelf {
		plain[c] = c >= space
	}
	for _, c := range []byte{tab, newline, carriageReturn, formFeed} {
		plain[c] = true
	}
	return plain
}()

// checkCodePoints reports the first place where the source is not UTF-8 or has a code point that the specification
// disallows. The lexer does not reject them in strings, templates and comments.
func checkCodePoints(ctx *context.CompilerContext, fileName string, source string) {
	for pos := 0; pos < len(source); {
		if isPlainSourceByte[source[pos]] {
			pos++
			continue
		}
		char, size := utf8.DecodeRuneInString(source[pos:])
		var message string
		switch {
		case isInvalidByte(source[pos:]):
			message = "source is not valid UTF-8"
			for isInvalidByte(source[pos+size:]) {
				size++
			}
		case isDisallowedCodePoint(char):
			message = fmt.Sprintf("code point %U is not allowed in a source", char)
		default:
			pos += size
			continue
		}
		ctx.SyntaxError(message, diagnostics.NewLocation(ctx.DiagnosticEnv(), fileName, pos, pos+size))
		return
	}
}

// isInvalidByte tells if the text starts with a byte that is not part of a character in UTF-8.
func isInvalidByte(text string) bool {
	char, size := utf8.DecodeRuneInString(text)
	return char == utf8.RuneError && size == 1
}

// isDisallowedCodePoint is for the characters that isPlainSourceByte is false for: a control character or a
// non-character. A surrogate is not valid UTF-8.
func isDisallowedCodePoint(char rune) bool {
	return char < 0xA0 || 0xFDD0 <= char && char <= 0xFDEF || char&0xFFFE == 0xFFFE
}
