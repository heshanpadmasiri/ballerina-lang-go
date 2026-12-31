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
	"github.com/ballerina-nutcracker/ballerina/cst"
	"github.com/ballerina-nutcracker/ballerina/cst/build"
)

// A statement that starts with a name and a bracket can be a declaration, an assignment or an expression:
//
//	T[n] x = v;     xs[i] = v;       xs[i].foo();
//
// What is in the brackets does not always tell, but the token after them does. The functions here read the source up
// to that token, so that the statement is parsed as what it is from its first token on.

// statementReading says what a statement is.
type statementReading uint8

const (
	// readingUnknown is for a statement with an error where the rules cannot tell, and for one that they are not
	// for. The parser then starts with what is common to all readings and decides later.
	readingUnknown statementReading = iota
	readingDeclaration
	// readingExpression is a statement that starts with an expression: a call, an action or an assignment.
	readingExpression
)

// parseStatementByReading parses the statement at the next token if it starts with a name and brackets and what
// follows them tells what it is.
func (b *ballerinaParser) parseStatementByReading(annots build.TransientNode, qualifiers []build.TransientNode) (statement build.TransientNode, ok bool) {
	reading := b.readStatement(b.builder.ListLen(b.getAnnotations(annots)) > 0)
	if reading == readingUnknown {
		return build.TransientNode{}, false
	}
	b.reportInvalidQualifierList(qualifiers)
	switch reading {
	case readingDeclaration:
		declaration, _ := b.parseVariableDeclInner(b.getAnnotations(annots), build.TransientNode{}, nil, nil, false)
		return declaration, true
	default:
		return b.parseStatementStartWithExpr(b.getAnnotations(annots)), true
	}
}

// readStatement finds the brackets after the name that the statement starts with.
func (b *ballerinaParser) readStatement(annotated bool) statementReading {
	if b.peek().Kind() == cst.OPEN_BRACKET_TOKEN {
		return readingUnknown
	}
	pos, ok := b.bracketAt(b.afterOptionalName(1), cst.OPEN_BRACKET_TOKEN)
	if !ok {
		return readingUnknown
	}
	before := probablyVariable
	if annotated {
		before = onlyType // an assignment has no annotations
	}
	return readAfterGroups(b.builder.Source(), pos, before, true)
}

// bracketAt returns the offset of the token at the given position if it is the opening bracket.
func (b *ballerinaParser) bracketAt(at int, opening cst.SyntaxKind) (pos int, ok bool) {
	token := b.peekN(at)
	if token.Kind() != opening || token.IsMissing() {
		return 0, false
	}
	return b.builder.TextRange(token).StartOffset, true
}

// afterOptionalName returns the position of the token after the name or qualified name at the given one, or the given
// one if there is no name.
func (b *ballerinaParser) afterOptionalName(at int) int {
	if !b.isPredeclaredIdentifier(b.peekN(at).Kind()) {
		return at
	}
	if b.peekN(at+1).Kind() == cst.COLON_TOKEN && b.peekN(at+2).Kind() == cst.IDENTIFIER_TOKEN {
		return at + 3
	}
	return at + 1
}

// typeOrVariable is what comes before the `[...]` that readAfterGroups reads. It decides how to read `=` after them.
type typeOrVariable uint8

const (
	// onlyType is not followed by the key of a member.
	onlyType typeOrVariable = iota
	// probablyVariable can be a type, but `m[a] = v;` is read as an assignment.
	probablyVariable
)

// readAfterGroups skips the `[...]` at pos, if any, and reads what follows them. They are array dimensions, keys of
// members or a list binding pattern. canBeType tells if what comes before them can be a type.
func readAfterGroups(src string, pos int, before typeOrVariable, canBeType bool) statementReading {
	groups := 0
	var last groupReading
	for {
		next, inside := sourceTokenAt(src, pos)
		if next != sourceOpenBracket {
			break
		}
		group, ok := matchBracket(src, inside-1)
		if !ok {
			return readingUnknown
		}
		if groups > 0 && !last.isDimension {
			canBeType = false
		}
		last = readGroup(src, inside-1, group)
		canBeType = canBeType && (last.isDimension || last.isPattern)
		if last.isDimension && !last.isKey {
			before = onlyType // `T[]`
		}
		groups++
		pos = group.close + 1
	}
	next, after := sourceTokenAt(src, pos)
	typed := readingDeclaration
	if !canBeType {
		typed = readingUnknown // the error can be in the brackets or after them
	}
	switch next {
	case sourceName, sourceErrorKeyword, sourceOpenBrace, sourceQuestion:
		return typed
	case sourcePipeOrAnd:
		if next, _ := sourceTokenAt(src, after); next == sourceEqual {
			return readingExpression // `|=` or `&=`
		}
		return typed
	case sourceEqual:
		switch {
		case canBeType && last.isPattern && (before != probablyVariable || !last.isKey):
			return readingDeclaration
		case before == onlyType:
			return readingUnknown
		default:
			return readingExpression
		}
	case sourceSemicolon:
		if groups > 0 && canBeType {
			return readingDeclaration // without a name: `T[n];`
		}
		return readingExpression
	case sourceAccess, sourceOperator, sourceEllipsis:
		return readingExpression
	default:
		return readingUnknown
	}
}

// groupReading tells what a `[...]` after a type or a variable can be.
type groupReading struct {
	isDimension bool
	isPattern   bool
	// isKey is false for what cannot be the key of a member: `[]`, `[*]`, `[_]` or `[...a]`. It is also false for
	// `t[a, b] = v;`, which could be an assignment to the member of a table with two keys. It is read as a declaration.
	isKey bool
}

func readGroup(src string, open int, group bracketGroup) groupReading {
	first, next := sourceTokenAt(src, open+1)
	reading := groupReading{isDimension: isDimension(src, open+1)}
	reading.isKey = !reading.isDimension || src[next-1] != asterisk
	if _, ok := skipBindingPattern(src, open); ok {
		reading.isPattern = true
		reading.isKey = first != sourceClose && !group.comma && !isOnlyPattern(src, open+1, group.close)
	} else if isWildcard(src, open+1) {
		// A `_` with an error after it, unless it is the parameter of a function.
		after, _ := sourceTokenAt(src, next)
		reading.isPattern = after != sourceOperator
		reading.isKey = !reading.isPattern
	}
	return reading
}

// isDimension tells if the group whose content starts at pos can be an array dimension: it is empty or has a `*`, a
// number or a name.
func isDimension(src string, pos int) bool {
	start := skipMinutiae(src, pos)
	next, after := sourceTokenAt(src, pos)
	switch {
	case next == sourceClose:
		return true
	case byteAt(src, start) == asterisk, isDigit(rune(byteAt(src, start))):
		next, _ = sourceTokenAt(src, after)
	case next == sourceName:
		if next, after = sourceTokenAt(src, after); next == sourceColon {
			_, after = sourceTokenAt(src, after)
			next, _ = sourceTokenAt(src, after)
		}
	default:
		return false
	}
	return next == sourceClose
}

// isOnlyPattern tells if the members from pos to end of a list binding pattern have something that no expression has: a
// `_`, or a `...a` directly in the list or in an error binding pattern.
func isOnlyPattern(src string, pos, end int) bool {
	for pos < end {
		if isWildcard(src, pos) {
			return true
		}
		token, next := sourceTokenAt(src, pos)
		if token == sourceEllipsis {
			_, next = sourceTokenAt(src, next)
			if closer := skipMinutiae(src, next); closer == end || src[closer] == closeParanthesis {
				return true
			}
		}
		pos = next
	}
	return false
}

// isWildcard tells if the token at or after pos is `_`.
func isWildcard(src string, pos int) bool {
	token, next := sourceTokenAt(src, pos)
	return token == sourceName && src[skipMinutiae(src, pos):next] == "_"
}

// skipBindingPattern returns the offset after the binding pattern at pos. ok is false if there is none, or one with a
// syntax error.
func skipBindingPattern(src string, pos int) (next int, ok bool) {
	token, next := sourceTokenAt(src, pos)
	switch token {
	case sourceName:
		return next, true
	case sourceOpenBracket, sourceOpenBrace:
		return skipPatternMembers(src, next, token)
	case sourceErrorKeyword:
		return skipErrorPattern(src, next)
	default:
		return pos, false
	}
}

// skipErrorPattern returns the offset after the error binding pattern whose `error` ends at pos.
func skipErrorPattern(src string, pos int) (next int, ok bool) {
	token, next := sourceTokenAt(src, pos)
	if token == sourceName {
		if token, next = sourceTokenAt(src, next); token == sourceColon {
			_, next = sourceTokenAt(src, next)
			token, next = sourceTokenAt(src, next)
		}
	}
	if token != sourceOpenParen {
		return pos, false
	}
	return skipPatternMembers(src, next, token)
}

// skipPatternMembers returns the offset after the bracket that closes the pattern whose members start at pos. open is
// the kind of its opening bracket. The last member can be `...name`.
func skipPatternMembers(src string, pos int, open sourceToken) (next int, ok bool) {
	if token, next := sourceTokenAt(src, pos); token == sourceClose {
		return next, true
	}
	positional := true
	for index := 0; ; index++ {
		token, next := sourceTokenAt(src, pos)
		isRest := token == sourceEllipsis
		switch {
		case isRest:
			token, pos = sourceTokenAt(src, next)
			ok = token == sourceName
		case open == sourceOpenBracket:
			pos, ok = skipBindingPattern(src, pos)
		case open == sourceOpenBrace:
			// `name: pattern` or `name`
			pos, ok = skipPatternAfterName(src, pos, sourceColon)
		case positional && token == sourceErrorKeyword && index == 1:
			// The cause. A message comes before it, and `name = pattern` after it.
			pos, ok = skipErrorPattern(src, next)
		default:
			pos, ok = skipPatternAfterName(src, pos, sourceEqual)
			if ok && pos == next {
				ok = positional && index < 2 // a message or a cause
			} else {
				positional = false
			}
		}
		if !ok {
			return pos, false
		}
		token, pos = sourceTokenAt(src, pos)
		if token == sourceClose {
			return pos, true
		}
		if token != sourceComma || isRest {
			return pos, false
		}
	}
}

// skipPatternAfterName returns the offset after a name and, if separator follows it, a binding pattern.
func skipPatternAfterName(src string, pos int, separator sourceToken) (next int, ok bool) {
	token, next := sourceTokenAt(src, pos)
	if token != sourceName {
		return pos, false
	}
	if token, value := sourceTokenAt(src, next); token == separator {
		return skipBindingPattern(src, value)
	}
	return next, true
}
