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
	"strings"
	"unicode/utf8"

	"github.com/ballerina-nutcracker/ballerina/cst"
)

// The functions here read the source text ahead of the parser, for example from a bracket to the one that closes it.
// The token buffer cannot do that: brackets and expressions can hold any number of tokens. No tokens are made, so nothing is
// allocated. TestSourceScan checks that they see the same brackets and tokens as the lexer.

// sourceToken is the kind of a token as far as the rules that read ahead need it.
type sourceToken uint8

const (
	// sourceOther is a token that no rule asks for: a literal, a keyword or an invalid character.
	sourceOther sourceToken = iota
	sourceEOF
	sourceName
	sourceErrorKeyword
	sourceOpenBrace
	sourceOpenBracket
	sourceOpenParen
	// sourceClose is any closing bracket.
	sourceClose
	sourceComma
	sourceColon
	sourceSemicolon
	sourceEqual
	sourceEllipsis
	sourceQuestion
	// sourcePipeOrAnd is `|` or `&`: a type operator, or a binary operator.
	sourcePipeOrAnd
	// sourceAccess is an operator for access to a member: `.`, `?.`, `.@`, `->` or `->>`.
	sourceAccess
	// sourceOperator is any other operator that can follow an expression, `=>` among them.
	sourceOperator
)

// bracketGroup is what matchBracket finds out about a bracket and what is in it.
type bracketGroup struct {
	// close is the offset of the closing bracket.
	close int
	// comma is set if there is one directly inside the brackets, not in a nested pair.
	comma bool
	// block is set if the brackets are the braces of a block. Only scanBracket with stopInBlock sets it.
	block bool
}

// matchBracket finds the bracket that closes the one at pos. It gives up if there is none, or if a `;` that is not in
// braces shows that the statement ends before it.
//
//shallow:allow only readBraces needs the flag
func matchBracket(src string, pos int) (bracketGroup, bool) {
	return scanBracket(src, pos, false)
}

// scanBracket is matchBracket, except that with stopInBlock it stops as soon as a `;` directly inside the brackets
// shows that they are those of a block.
func scanBracket(src string, pos int, stopInBlock bool) (bracketGroup, bool) {
	var group bracketGroup
	assignment, mapping := false, false
	inLet := false      // the `=` of a let expression or clause is not one of an assignment
	typeParameters := 0 // how many `<` are open
	closer := byte(closeParanthesis)
	switch src[pos] {
	case openBracket:
		closer = closeBracket
	case openBrace:
		closer = closeBrace
	}
	depth, braces := 0, 0
	for pos < len(src) {
		switch src[pos] {
		case openParanthesis, openBracket:
			depth++
		case openBrace:
			depth++
			braces++
		case closeParanthesis, closeBracket, closeBrace:
			depth--
			if src[pos] == closeBrace {
				braces--
			}
			if depth == 0 {
				group.close = pos
				group.block = stopInBlock && assignment && !mapping // `{ x = 1 }` without its `;`
				return group, src[pos] == closer
			}
		case comma:
			if depth == 1 {
				group.comma = true
				mapping = mapping || !assignment && !inLet && typeParameters == 0
			}
		case semicolon:
			if braces <= 0 {
				return group, false
			}
			// A mapping has none, but it can be that of the statement if the `}` is missing.
			if stopInBlock && depth == 1 && !mapping {
				group.block = true
				return group, false
			}
		case equal:
			assignment = assignment || depth == 1 && !inLet && isAssignmentSign(src, pos)
		case 'l':
			inLet = inLet || stopInBlock && depth == 1 && isLet(src, pos)
		case lt:
			if depth == 1 {
				typeParameters++
			}
		case gt:
			if depth == 1 && typeParameters > 0 && src[pos-1] != minus && src[pos-1] != equal {
				typeParameters--
			}
		default:
			next, open := skipOpaque(src, pos)
			depth += open
			braces += open
			pos = next
			continue
		}
		pos++
	}
	return group, false
}

// isLet tells if the `l` at pos starts the word let.
func isLet(src string, pos int) bool {
	if !strings.HasPrefix(src[pos:], "let") || nameEnd(src, pos) != pos+len("let") {
		return false
	}
	before, _ := utf8.DecodeLastRuneInString(src[:pos])
	return !isIdentifierFollowingChar(before) && before != singleQuote
}

// isAssignmentSign tells if the `=` at pos is not a part of `==`, `=>`, `<=`, `>=` or `!=`.
func isAssignmentSign(src string, pos int) bool {
	next := byteAt(src, pos+1)
	return next != equal && next != gt && !strings.ContainsRune("=<>!", rune(src[pos-1]))
}

// skipOpaque returns the offset after what starts at pos and has no brackets that count: a string, a comment, a
// template, a natural expression, an escape in an identifier, or a single character. For open see skipTemplate.
func skipOpaque(src string, pos int) (next int, open int) {
	switch src[pos] {
	case doubleQuote:
		return skipString(src, pos), 0
	case backtick:
		return skipTemplate(src, pos+1)
	case slash:
		if byteAt(src, pos+1) == slash {
			return lineEnd(src, pos), 0
		}
	case hash:
		return lineEnd(src, pos), 0
	case backslash:
		return skipEscape(src, pos), 0
	case 'n':
		if isNaturalExpression(src, pos) {
			return skipNatural(src, pos), 0
		}
	}
	return pos + 1, 0
}

// isNaturalExpression tells if the `n` at pos starts the word natural that is not the name of a function, a method
// or a worker.
func isNaturalExpression(src string, pos int) bool {
	if !strings.HasPrefix(src[pos:], natural) || nameEnd(src, pos) != pos+len(natural) {
		return false
	}
	if char, _ := utf8.DecodeLastRuneInString(src[:pos]); isIdentifierFollowingChar(char) || char == singleQuote {
		return false
	}
	before := strings.TrimRight(src[:pos], " \t\r\n")
	isMethod := strings.HasSuffix(before, ".") && !strings.HasSuffix(before, "...")
	return !isMethod && !strings.HasSuffix(before, "function") && !strings.HasSuffix(before, "worker")
}

// isBodyAfterNatural tells if the `{` at pos starts the body of a statement and not a prompt. Before it there is the word
// natural in the head of the statement. After a prompt comes the body, or the rest of an expression. Both ends are
// found by counting braces only, to read each of them once.
func isBodyAfterNatural(src string, pos int) bool {
	return !isInExpressionAt(src, bracesEnd(src, pos, false)) || !isInExpressionAt(src, bracesEnd(src, pos, true))
}

// isInExpressionAt tells if what follows pos can come after a prompt in the head of a statement.
func isInExpressionAt(src string, pos int) bool {
	pos = skipMinutiae(src, pos)
	switch token, next := sourceTokenAt(src, pos); token {
	case sourceOpenBrace, sourceOpenBracket, sourceAccess, sourceOperator, sourcePipeOrAnd, sourceQuestion:
		return true
	default:
		return strings.HasPrefix(src[pos:next], "..") // a range operator
	}
}

// bracesEnd returns the offset after the brace that closes the one at pos. If all is false, a `{` in between counts only
// in an interpolation, as in a prompt.
func bracesEnd(src string, pos int, all bool) int {
	open := 0
	for ; pos < len(src); pos++ {
		switch src[pos] {
		case openBrace:
			if all || open != 1 || src[pos-1] == dollar {
				open++
			}
		case closeBrace:
			if open--; open == 0 {
				return pos + 1
			}
		default:
		}
	}
	return pos
}

// isInStatementHeadAt tells if what is before pos, back to the last brace or semicolon, is the head of a statement.
func isInStatementHeadAt(src string, pos int) bool {
	start := skipMinutiae(src, strings.LastIndexAny(src[:pos], "{};")+1)
	end := nameEnd(src, start)
	if keywordKind(src[start:end]) == cst.ELSE_KEYWORD {
		start = skipMinutiae(src, end)
		end = nameEnd(src, start)
	}
	switch keywordKind(src[start:end]) {
	case cst.IF_KEYWORD, cst.WHILE_KEYWORD, cst.FOREACH_KEYWORD, cst.MATCH_KEYWORD:
		return true
	default:
		return false
	}
}

// skipNatural returns the offset after the arguments and the prompt that can follow the word natural, which starts at
// pos.
func skipNatural(src string, pos int) int {
	after := pos + len(natural)
	token, next := sourceTokenAt(src, after)
	if token == sourceOpenParen {
		group, ok := matchBracket(src, next-1)
		if !ok {
			return len(src)
		}
		after = group.close + 1
		token, next = sourceTokenAt(src, after)
	}
	if token != sourceOpenBrace || isInStatementHeadAt(src, pos) && isBodyAfterNatural(src, next-1) {
		return after
	}
	return skipPrompt(src, next)
}

// skipPrompt returns the offset after the prompt whose text starts at pos. It is text up to a `}`, except for its
// interpolations.
func skipPrompt(src string, pos int) int {
	for pos < len(src) {
		switch {
		case src[pos] == closeBrace:
			return pos + 1
		case src[pos] == dollar && byteAt(src, pos+1) == openBrace:
			pos, _ = skipInterpolation(src, pos+2)
		case src[pos] == backslash:
			pos = min(pos+2, len(src))
		default:
			pos++
		}
	}
	return pos
}

// skipTemplate returns the offset after the template whose text starts at pos. If the lexer ends the template too
// early, open is how many braces are open there: it takes a backtick in braces in an interpolation for the end of all
// templates around it.
func skipTemplate(src string, pos int) (next int, open int) {
	for pos < len(src) {
		switch {
		case src[pos] == backtick:
			return pos + 1, 0
		case src[pos] == dollar && byteAt(src, pos+1) == openBrace:
			pos, open = skipInterpolation(src, pos+2)
			if open > 0 {
				return pos, open
			}
		default:
			pos++
		}
	}
	return pos, 0
}

// skipInterpolation returns the offset after the `}` of the interpolation whose expression starts at pos. For open see
// skipTemplate.
func skipInterpolation(src string, pos int) (next int, open int) {
	braces := 0
	for pos < len(src) {
		switch src[pos] {
		case openBrace:
			braces++
			pos++
		case closeBrace:
			pos++
			if braces == 0 {
				return pos, 0
			}
			braces--
		case backtick:
			if braces > 0 {
				return pos + 1, braces + 1
			}
			fallthrough
		default:
			pos, open = skipOpaque(src, pos)
			if open > 0 {
				return pos, open + braces + 1
			}
		}
	}
	return pos, 0
}

// skipString returns the offset after the string literal at pos. A literal without an end stops at the line end.
func skipString(src string, pos int) int {
	pos++
	for pos < len(src) {
		switch src[pos] {
		case newline, carriageReturn:
			return pos
		case doubleQuote:
			return pos + 1
		case backslash:
			if next := byteAt(src, pos+1); next == doubleQuote || next == backslash {
				pos++
			}
		}
		pos++
	}
	return pos
}

// skipEscape returns the offset after the escape in an identifier that starts with the backslash at pos.
func skipEscape(src string, pos int) int {
	switch byteAt(src, pos+1) {
	case newline, carriageReturn, tab:
		return pos + 1
	case 'u':
		if byteAt(src, pos+2) == openBrace {
			pos += 3
			digits := pos
			for isHexDigit(rune(byteAt(src, pos))) {
				pos++
			}
			if pos > digits && byteAt(src, pos) == closeBrace {
				pos++
			}
			return pos // `\u{}` ends before the `}`
		}
	}
	_, size := utf8.DecodeRuneInString(src[min(pos+1, len(src)):])
	return pos + 1 + size
}

func lineEnd(src string, pos int) int {
	for pos < len(src) && src[pos] != newline && src[pos] != carriageReturn {
		pos++
	}
	return pos
}

// skipMinutiae returns the offset of the first token at or after pos.
func skipMinutiae(src string, pos int) int {
	for pos < len(src) {
		switch src[pos] {
		case space, tab, formFeed, carriageReturn, newline:
			pos++
		case slash:
			if byteAt(src, pos+1) != slash {
				return pos
			}
			pos = lineEnd(src, pos)
		default:
			return pos
		}
	}
	return pos
}

// byteAt returns the byte at pos, or 0 after the end of the source.
func byteAt(src string, pos int) byte {
	if pos < len(src) {
		return src[pos]
	}
	return 0
}

// sourceTokenAt returns the kind of the first token at or after pos, and the offset after it. The offset can be too
// small for sourceAccess and sourceOperator, and for a sourceOther that is a number or an operator.
func sourceTokenAt(src string, pos int) (kind sourceToken, next int) {
	pos = skipMinutiae(src, pos)
	if pos == len(src) {
		return sourceEOF, pos
	}
	second, third := byteAt(src, pos+1), byteAt(src, pos+2)
	switch src[pos] {
	case openBrace:
		if second == pipe {
			return sourceOther, pos + 2 // the only sourceOther that is a bracket
		}
		return sourceOpenBrace, pos + 1
	case openBracket:
		return sourceOpenBracket, pos + 1
	case openParanthesis:
		return sourceOpenParen, pos + 1
	case closeBrace, closeBracket, closeParanthesis:
		return sourceClose, pos + 1
	case comma:
		return sourceComma, pos + 1
	case colon:
		return sourceColon, pos + 1
	case semicolon:
		return sourceSemicolon, pos + 1
	case equal:
		if second == equal || second == gt {
			return sourceOperator, pos + 2
		}
		return sourceEqual, pos + 1
	case dot:
		switch {
		case second == dot && third == dot:
			return sourceEllipsis, pos + 3
		case second == dot && third == lt, second == lt:
			return sourceOperator, pos + 2
		case '0' <= second && second <= '9':
			return sourceOther, pos + 1
		}
		return sourceAccess, pos + 1
	case questionMark:
		switch {
		case second == colon:
			return sourceOperator, pos + 2
		case second == dot && third != dot:
			return sourceAccess, pos + 2
		}
		return sourceQuestion, pos + 1
	case pipe:
		switch second {
		case pipe:
			return sourceOperator, pos + 2
		case closeBrace:
			return sourceClose, pos + 2
		}
		return sourcePipeOrAnd, pos + 1
	case bitwiseAnd:
		if second == bitwiseAnd {
			return sourceOperator, pos + 2
		}
		return sourcePipeOrAnd, pos + 1
	case minus:
		if second == gt {
			return sourceAccess, pos + 2
		}
		return sourceOperator, pos + 1
	case lt:
		if second == minus && (third < '0' || third > '9') {
			return sourceOther, pos + 2
		}
		return sourceOperator, pos + 1
	case plus, asterisk, slash, percent, gt, bitwiseXor:
		return sourceOperator, pos + 1
	case exclamationMark:
		if second == equal {
			return sourceOperator, pos + 2
		}
		if second == 'i' && third == 's' && nameEnd(src, pos+1) == pos+3 {
			return sourceOperator, pos + 3
		}
		return sourceOther, pos + 1
	case singleQuote:
		return sourceName, nameEnd(src, pos+1)
	}
	next = nameEnd(src, pos)
	if first, _ := utf8.DecodeRuneInString(src[pos:]); next == pos || !isIdentifierInitialChar(first) && first != backslash {
		if src[pos] == '0' && (second == 'x' || second == 'X') && byteAt(src, next) == dot && isHexDigit(rune(byteAt(src, next+1))) {
			next = nameEnd(src, next+1) // `0x1.Ap1`
		}
		literalEnd, _ := skipOpaque(src, pos)
		return sourceOther, max(next, literalEnd)
	}
	switch kind := keywordKind(src[pos:next]); {
	case kind == cst.IDENTIFIER_TOKEN, canBeName(kind):
		return sourceName, next // for the latter see clauseWordAt
	case kind == cst.ERROR_KEYWORD:
		return sourceErrorKeyword, next
	case kind == cst.IS_KEYWORD:
		return sourceOperator, next
	default:
		return sourceOther, next
	}
}

// nameEnd returns the offset after the characters of a name that start at pos.
func nameEnd(src string, pos int) int {
	for pos < len(src) {
		if src[pos] == backslash {
			pos = skipEscape(src, pos)
			continue
		}
		char, size := utf8.DecodeRuneInString(src[pos:])
		if !isIdentifierFollowingChar(char) {
			break
		}
		pos += size
	}
	return pos
}
