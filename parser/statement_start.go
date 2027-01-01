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
	"github.com/ballerina-nutcracker/ballerina/parser/common"
)

// A statement that starts with a bracket, or with a name and a bracket, can be a declaration, an assignment, a
// destructuring assignment, an expression or a block:
//
//	T[n] x = v;     xs[i] = v;       [T, U] x = v;     [a, b] = v;
//	(T|U) x = v;    (x).foo();       {a, b} = v;       { foo(); }
//
// What is in the brackets does not always tell, but the token after them does. The functions here read the source up
// to that token, so that the statement is parsed as what it is from its first token on.
//
// The same goes for a name or a literal and a `|` or `&`, as in `T|(U[]) x = v;` and `a | b[i + 1] -> w;`.
//
// A statement that starts with a signed literal, as in `-1? x = v;`, is a declaration, unless it sends a message.

// statementReading says what a statement is.
type statementReading uint8

const (
	// readingUnknown is for a statement with an error where the rules cannot tell, and for one that they are not
	// for. The parser then starts with what is common to all readings and decides later.
	readingUnknown statementReading = iota
	readingDeclaration
	// readingExpression is a statement that starts with an expression: a call, an action or an assignment.
	readingExpression
	// readingDestructuring is an assignment to a binding pattern.
	readingDestructuring
	readingBlock
)

// parseStatementByReading parses the statement at the next token if it starts with an unfinished name, or if it
// starts with brackets or a signed literal and what follows them tells what it is.
func (b *ballerinaParser) parseStatementByReading(annots build.Ref, qualifiers []build.Ref) (statement build.Ref, ok bool) {
	kind := b.peek().Kind()
	if b.startsUnfinishedName() {
		return b.parseUnfinishedNameStatement(annots, qualifiers), true
	}
	reading := b.readStatement(kind, b.builder.ListLen(b.getAnnotations(annots)) > 0)
	if reading == readingUnknown {
		return build.Ref{}, false
	}
	if kind == cst.OBJECT_KEYWORD && reading == readingExpression {
		// The qualifiers belong to the object constructor.
		b.startContext(common.PARSER_RULE_CONTEXT_AMBIGUOUS_STMT)
		expr := b.parseTerminalExpressionInner(b.getAnnotations(annots), qualifiers, false, true)
		expr = b.parseExpressionRhsInner(operatorPrecedenceDefault, expr, false, true, false)
		return b.parseStatementStartWithExprRhs(expr), true
	}
	if kind == cst.OPEN_BRACE_TOKEN {
		b.reportInvalidStatementAnnots(annots, qualifiers)
		annots = build.Ref{}
	}
	b.reportInvalidQualifierList(qualifiers)
	switch reading {
	case readingDeclaration:
		declaration, _ := b.parseVariableDeclInner(b.getAnnotations(annots), build.Ref{}, nil, nil, false)
		return declaration, true
	case readingDestructuring:
		b.startContext(common.PARSER_RULE_CONTEXT_ASSIGNMENT_STMT)
		return b.parseAssignmentStmtRhs(b.parseBindingPattern()), true
	case readingBlock:
		return b.parseBlockNode(), true
	default:
		return b.parseStatementStartWithExpr(b.getAnnotations(annots)), true
	}
}

// parseUnfinishedNameStatement parses a statement with only a prefix and a `:`. The name is not written yet, so what is
// on the next line is another statement.
func (b *ballerinaParser) parseUnfinishedNameStatement(annots build.Ref, qualifiers []build.Ref) build.Ref {
	b.reportInvalidStatementAnnots(annots, qualifiers)
	b.reportInvalidQualifierList(qualifiers)
	name := b.parseQualifiedIdentifier(common.PARSER_RULE_CONTEXT_VARIABLE_REF)
	semicolon := b.builder.AddDiagnostic(b.builder.MissingToken(cst.SEMICOLON_TOKEN), &common.ERROR_MISSING_SEMICOLON_TOKEN)
	statement := b.builder.CreateExpressionStatementNode(cst.INVALID_EXPRESSION_STATEMENT, name, semicolon)
	return b.builder.AddDiagnostic(statement, &common.ERROR_INVALID_EXPRESSION_STATEMENT)
}

// readStatement tells what the statement that starts with a token of the given kind is.
func (b *ballerinaParser) readStatement(kind cst.SyntaxKind, annotated bool) statementReading {
	src := b.builder.Source()
	afterFirst := b.afterOptionalName(1)
	isLiteralType := isSingletonTypeDescStart(kind, b.peekN(2))
	if isLiteralType {
		afterFirst = 2
		if kind == cst.PLUS_TOKEN || kind == cst.MINUS_TOKEN {
			afterFirst = 3
		}
	}
	if operator := b.peekN(afterFirst); operator.Kind() == cst.PIPE_TOKEN || operator.Kind() == cst.BITWISE_AND_TOKEN {
		reading := readUnion(src, b.builder.TextRange(operator).StartOffset)
		if reading != readingUnknown || afterFirst != 3 {
			return reading
		}
	}
	switch kind {
	case cst.OPEN_BRACKET_TOKEN:
		if pos, ok := b.bracketAt(1, kind); ok {
			return readTupleOrList(src, pos)
		}
	case cst.OPEN_PAREN_TOKEN:
		if pos, ok := b.bracketAt(1, kind); ok {
			before := probablyType
			if annotated {
				before = onlyType
			}
			return readParenthesized(src, pos, before)
		}
	case cst.OPEN_BRACE_TOKEN:
		if pos, ok := b.bracketAt(1, kind); ok {
			return readBraces(src, pos)
		}
	case cst.ERROR_KEYWORD:
		if pos, ok := b.bracketAt(b.afterOptionalName(2), cst.OPEN_PAREN_TOKEN); ok {
			return readErrorConstructor(src, pos)
		}
	case cst.OBJECT_KEYWORD:
		if pos, ok := b.bracketAt(b.afterOptionalName(2), cst.OPEN_BRACE_TOKEN); ok {
			return readObject(src, pos)
		}
	case cst.PLUS_TOKEN, cst.MINUS_TOKEN:
		if isIntOrFloat(b.peekN(2)) && b.isValidTypeContinuationToken(b.peekN(3)) &&
			continuesType(src, b.builder.TextRange(b.peekN(3)).StartOffset) {
			return readingDeclaration
		}
	default:
	}
	if pos, ok := b.bracketAt(afterFirst, cst.OPEN_BRACKET_TOKEN); ok {
		before := probablyVariable
		if annotated || isLiteralType {
			before = onlyType // an assignment has no annotations
		}
		return readAfterGroups(src, pos, before, true)
	}
	return readingUnknown
}

// readUnion is for a statement that starts with a name or a literal and the `|` or `&` at pos. It finds the
// declarations with a type in brackets or a binding pattern other than a name, as `T|(U[]) x = v;`, and the members
// with a key that an array type cannot have, as `a | b[i + 1] -> w;`. For others the first tokens are enough.
func readUnion(src string, pos int) statementReading {
	notExpression := false // a type was found that the parser does not read as an expression first
	newStatement := false
	for previous := sourcePipeOrAnd; ; {
		start := skipMinutiae(src, pos)
		token, next := sourceTokenAt(src, start)
		operandStart := previous == sourcePipeOrAnd || previous == sourceColon
		switch {
		case !operandStart && startsVariable(src, start):
			if token == sourceOpenBracket {
				return readAfterGroups(src, start, probablyType, true)
			}
			return readingDeclaration
		case token == sourceName && !operandStart:
			newStatement = true // after a declaration without its `=` or `;`
		case token == sourceName, token == sourceColon, token == sourcePipeOrAnd:
		case token == sourceQuestion && !operandStart:
		case byteAt(src, next) == colon && isPredeclaredPrefix(keywordKind(src[start:next])):
		case token == sourceOpenParen && operandStart, token == sourceOpenBracket:
			closed, ok := afterBracket(src, start)
			if !ok {
				return readingUnknown
			}
			if operandStart && !canHoldTypes(src, start) || !operandStart && !isDimension(src, next) {
				if continuesType(src, closed) {
					return readingUnknown
				}
				return readingExpression // `a | b[i + 1] -> w;`
			}
			notExpression = notExpression || operandStart
			token, next = sourceClose, closed
		case !operandStart && !newStatement &&
			(token == sourceAccess || token == sourceOperator || token == sourceOpenParen && previous == sourceName):
			return readingExpression // `a | b -> w;`, `a | -1 + b -> w;` or `a | f() -> w;`
		case token == sourceOther && isLiteral(src, start, next):
		case operandStart && startsNumber(src, start):
			next = numberEnd(src, start)
		case operandStart && (byteAt(src, start) == minus || byteAt(src, start) == plus) && startsNumber(src, next):
			next = numberEnd(src, next)
			notExpression = true
		case notExpression && operandStart && isIdentifierInitialChar(rune(byteAt(src, start))) &&
			!startsExpression(keywordKind(src[start:next])) && continuesType(src, start): // `readonly` or `map<T>`
			return readingDeclaration
		case operandStart && !newStatement && isExpressionAt(src, start): // `a | -b -> w;`
			return readingExpression
		default:
			return readingUnknown
		}
		previous, pos = token, next
	}
}

// isLiteral tells if the token from start to end is a literal other than a number that can be a type.
func isLiteral(src string, start, end int) bool {
	switch src[start:end] {
	case "null", "true", "false":
		return true
	default:
		return src[start] == doubleQuote
	}
}

// startsNumber tells if there is a number at pos.
func startsNumber(src string, pos int) bool {
	return isDigit(rune(byteAt(src, pos))) || byteAt(src, pos) == dot && isDigit(rune(byteAt(src, pos+1)))
}

// numberEnd returns the offset after the number at pos.
func numberEnd(src string, pos int) int {
	start := pos
	if src[pos] != dot {
		_, pos = sourceTokenAt(src, pos)
	}
	if byteAt(src, pos) == dot && isDigit(rune(byteAt(src, pos+1))) {
		pos = nameEnd(src, pos+1)
	}
	sign := byteAt(src, pos)
	exponent := byte('e')
	if byteAt(src, start+1)|0x20 == 'x' {
		exponent = 'p'
	}
	hasExponent := src[pos-1]|0x20 == exponent
	if hasExponent && (sign == minus || sign == plus) && isDigit(rune(byteAt(src, pos+1))) {
		return nameEnd(src, pos+1) // `1.5e-3` or `0x1p-3`
	}
	return pos
}

// startsVariable tells if the token at pos, which comes after a type, starts a binding pattern with `=` after it, or a
// name with `;` after it.
func startsVariable(src string, pos int) bool {
	token, _ := sourceTokenAt(src, pos)
	if token == sourceOpenBracket {
		return isAssignedAfterGroups(src, pos)
	}
	after, ok := skipBindingPattern(src, pos)
	if !ok {
		return false
	}
	next, _ := sourceTokenAt(src, after)
	return next == sourceEqual || next == sourceSemicolon && token == sourceName
}

// isAssignedAfterGroups tells if a `=` follows the `[...]` at pos.
func isAssignedAfterGroups(src string, pos int) bool {
	for {
		token, next := sourceTokenAt(src, pos)
		if token != sourceOpenBracket {
			return token == sourceEqual
		}
		closed, ok := afterBracket(src, next-1)
		if !ok {
			return false
		}
		pos = closed
	}
}

// continuesType tells if what follows a signed literal at pos can be the rest of a type. Before the `=` or the end of the
// statement an expression has a `->`, as it sends a message, and maybe a comparison or a `let`.
func continuesType(src string, pos int) bool {
	for {
		start := skipMinutiae(src, pos)
		token, next := sourceTokenAt(src, start)
		switch token {
		case sourceEqual, sourceSemicolon, sourceClose, sourceEOF:
			return true
		case sourceAccess:
			return false
		case sourceOperator:
			if byteAt(src, next) == equal { // `<=`, `>=` or `===`
				return false
			}
		case sourceOpenBrace, sourceOpenBracket, sourceOpenParen, sourceOther:
			if src[start:next] == "let" {
				return false
			}
			if closed, ok := afterOpeningBracket(src, start, token); ok {
				next = closed
			} else if token != sourceOther {
				return false
			}
		default:
		}
		pos = next
	}
}

// isExpressionAt tells if the operand at pos and what follows it can only be an expression: there is an operator that
// a type does not have, a `->` or an access to a member. An operand right after another one is in the next statement, as
// for a declaration without its `=` or `;`.
func isExpressionAt(src string, pos int) bool {
	for operandStart := true; ; {
		start := skipMinutiae(src, pos)
		token, next := sourceTokenAt(src, start)
		ok := true
		keyword := keywordKind(src[start:next])
		switch {
		case token == sourceOpenParen, token == sourceOpenBracket, operandStart && token == sourceOpenBrace:
			next, ok = afterBracket(src, start) // an operand, a call, a key or a dimension
			operandStart = false
		case token == sourcePipeOrAnd, token == sourceColon:
			operandStart = true
		case !operandStart:
			return token == sourceAccess || token == sourceOperator
		case token == sourceEOF:
			return false
		case token == sourceOperator && src[start] == lt:
			next, ok = afterCast(src, next)
		case token == sourceOperator, src[start] == exclamationMark, src[start] == negation:
		case token == sourceName, isLiteral(src, start, next), byteAt(src, next) == colon && isPredeclaredPrefix(keyword):
			operandStart = false
		case startsNumber(src, start):
			next, operandStart = numberEnd(src, start), false
		case startsExpression(keyword), byteAt(src, skipMinutiae(src, next)) == backtick:
			return true
		default: // the keyword of a type or of the next statement
			return keyword == cst.ERROR_KEYWORD && byteAt(src, skipMinutiae(src, next)) == openParanthesis
		}
		if !ok {
			return false
		}
		pos = next
	}
}

// afterCast returns the offset after the `>` that closes the `<` before pos. ok is false if there is none in the
// statement.
func afterCast(src string, pos int) (next int, ok bool) {
	for depth := 1; depth > 0; pos = next {
		start := skipMinutiae(src, pos)
		var token sourceToken
		token, next = sourceTokenAt(src, start)
		switch token {
		case sourceOpenBrace, sourceOpenBracket, sourceOpenParen, sourceOther:
			if closed, ok := afterOpeningBracket(src, start, token); ok {
				next = closed
			} else if token != sourceOther {
				return next, false
			}
		case sourceSemicolon, sourceClose, sourceEOF:
			return next, false
		case sourceOperator:
			switch src[start] {
			case lt:
				depth++
			case gt:
				depth--
			}
		default:
		}
	}
	return pos, true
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

// readTupleOrList is for a statement that starts with `[`: a tuple type, a list constructor or a list binding pattern.
func readTupleOrList(src string, pos int) statementReading {
	group, ok := matchBracket(src, pos)
	if !ok {
		return readingUnknown
	}
	next, _ := sourceTokenAt(src, group.close+1)
	if next == sourceEqual {
		return readPattern(src, pos)
	}
	// `[T] [a] = v;` cannot be an assignment to a member, a list constructor is not a variable.
	return readAfterGroups(src, group.close+1, onlyType, canHoldTypes(src, pos))
}

// readParenthesized is for a statement that starts with `(`: a type or an expression in parentheses.
func readParenthesized(src string, pos int, before typeOrVariable) statementReading {
	group, ok := matchBracket(src, pos)
	if !ok {
		return readingUnknown
	}
	if next, _ := sourceTokenAt(src, group.close+1); next == sourceEqual {
		return readingExpression
	}
	return readAfterGroups(src, group.close+1, before, canHoldTypes(src, pos))
}

// canHoldTypes is for brackets at the start of a statement. It returns false if there is something in them that a type
// cannot have, such as an operator, an access to a member or a call. It does not find everything.
func canHoldTypes(src string, open int) bool {
	_, ok := skipPossibleTypes(src, open)
	return ok
}

// skipPossibleTypes returns the offset after the brackets at open. ok is false if they hold something that a type
// cannot have.
func skipPossibleTypes(src string, open int) (next int, ok bool) {
	beforePrevious, previous := sourceOther, sourceOpenParen
	typeParameters := 0 // how many `<` are open
	for pos := open + 1; ; {
		start := skipMinutiae(src, pos)
		token, next := sourceTokenAt(src, pos)
		isStart := previous == sourceOpenParen || previous == sourcePipeOrAnd || previous == sourceComma
		ok := true
		switch token {
		case sourceClose, sourceEOF:
			return next, true
		case sourceAccess:
			ok = false
		case sourceComma:
			ok = src[open] == openBracket || typeParameters > 0
		case sourceOperator:
			switch src[start] {
			case lt:
				// `map<T>` or `table<T> key<U>`
				ok = !isStart && (previous != sourceName || beforePrevious == sourceOperator) && byteAt(src, next) != equal
				typeParameters++
				token = sourceOpenParen // what follows starts a type
			case gt:
				ok = typeParameters > 0
				typeParameters--
			case plus, minus:
				ok = isStart
			default:
				ok = false
			}
		case sourceOpenParen:
			switch previous {
			case sourceOther: // `function (T)`
				next, ok = afterBracket(src, start)
			case sourceErrorKeyword:
				ok = false
			case sourceName:
				next, ok = afterBracket(src, start)
				ok = ok && beforePrevious == sourceOperator // `table<T> key(a)`
			default:
				next, ok = skipPossibleTypes(src, start)
				token = sourceClose // a `[` after it is a dimension
			}
		case sourceOpenBracket:
			if isStart {
				next, ok = skipPossibleTypes(src, start) // a tuple type
				break
			}
			ok = isDimension(src, next)
			next, _ = afterBracket(src, start)
		case sourceOpenBrace:
			next, ok = afterBracket(src, start)
		case sourceOther:
			switch {
			case src[start] == openBrace: // `{| T a; |}`
				next, ok = afterBracket(src, start)
			case src[start] == at: // `@A T`
				pos = skipAnnotation(src, next)
				continue
			case isIdentifierInitialChar(rune(src[start])):
				keyword := keywordKind(src[start:next])
				ok = !startsExpression(keyword)
				if keyword == cst.RETURNS_KEYWORD {
					token = sourceOpenParen // what follows starts a type
				}
			case startsNumber(src, start):
				next = numberEnd(src, start)
			default:
				ok = src[start] != exclamationMark && src[start] != negation
			}
		default:
		}
		if !ok {
			return next, false
		}
		beforePrevious, previous, pos = previous, token, next
	}
}

// skipAnnotation returns the offset after the annotation whose name starts at pos.
func skipAnnotation(src string, pos int) int {
	_, pos = sourceTokenAt(src, pos)
	if token, next := sourceTokenAt(src, pos); token == sourceColon {
		_, pos = sourceTokenAt(src, next)
	}
	if token, next := sourceTokenAt(src, pos); token == sourceOpenBrace {
		if next, ok := afterBracket(src, next-1); ok {
			return next
		}
	}
	return pos
}

// afterBracket returns the offset after the bracket that closes the one at open.
func afterBracket(src string, open int) (next int, ok bool) {
	group, ok := matchBracket(src, open)
	return group.close + 1, ok
}

// startsExpression tells if a keyword is one that an expression can start with and a type cannot.
func startsExpression(keyword cst.SyntaxKind) bool {
	switch keyword {
	case cst.CHECK_KEYWORD, cst.CHECKPANIC_KEYWORD, cst.TYPEOF_KEYWORD, cst.TRAP_KEYWORD, cst.NEW_KEYWORD, cst.LET_KEYWORD,
		cst.FROM_KEYWORD:
		return true
	default:
		return false
	}
}

// typeOrVariable is what comes before the `[...]` that readAfterGroups reads. It decides how to read `=` after them.
type typeOrVariable uint8

const (
	// onlyType is not followed by the key of a member.
	onlyType typeOrVariable = iota
	// probablyType can be a variable, but `(T) [a] = v;` is read as a declaration.
	probablyType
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
		if !continuesType(src, after) {
			if !canBeType || isExpressionAt(src, after) {
				return readingExpression // `a[i + 1] | b <= c -> w;` or `a[i] | f() -> w;`
			}
			return readingUnknown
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

// readErrorConstructor is for a statement that starts with `error(` or `error T(`. pos is that of the `(`.
func readErrorConstructor(src string, pos int) statementReading {
	group, ok := matchBracket(src, pos)
	if !ok {
		return readingUnknown
	}
	switch next, _ := sourceTokenAt(src, group.close+1); next {
	case sourceAccess, sourceOperator, sourceOpenBracket, sourceSemicolon:
		return readingExpression
	default:
		return readingUnknown // `error(m) = e;` among others, which the parser expects without a rule
	}
}

// readObject is for a statement that starts with `object {`: a type or a constructor. pos is that of the `{`.
func readObject(src string, pos int) statementReading {
	group, ok := matchBracket(src, pos)
	if !ok {
		return readingUnknown
	}
	switch next, _ := sourceTokenAt(src, group.close+1); next {
	case sourceAccess, sourceOperator:
		return readingExpression
	default:
		return readingUnknown
	}
}

// readBraces is for a statement that starts with `{`: a block, a mapping constructor or a mapping binding pattern.
func readBraces(src string, pos int) statementReading {
	if next, _ := sourceTokenAt(src, pos+1); next == sourceOpenBrace {
		return readingBlock // a mapping starts with a name
	}
	group, ok := scanBracket(src, pos, true)
	if group.block {
		return readingBlock // even without a `}`
	}
	if !ok {
		return readingUnknown
	}
	switch next, _ := sourceTokenAt(src, group.close+1); next {
	case sourceEqual:
		return readPattern(src, pos)
	case sourceAccess:
		return readingExpression
	default:
		// A block without `;`, such as `{ if a { } }`, or an error. The first token tells them apart.
		return readingUnknown
	}
}

// readPattern is for brackets with `=` after them. If they are not a binding pattern, the statement has an error, and
// readingUnknown gets the better message for it.
func readPattern(src string, pos int) statementReading {
	if _, ok := skipBindingPattern(src, pos); ok {
		return readingDestructuring
	}
	return readingUnknown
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
