// Copyright (c) 2025, WSO2 LLC. (http://www.wso2.com).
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
	compilercontext "github.com/ballerina-nutcracker/ballerina/context"
	"github.com/ballerina-nutcracker/ballerina/cst"
	"github.com/ballerina-nutcracker/ballerina/cst/build"
	"github.com/ballerina-nutcracker/ballerina/tools/diagnostics"
)

// failedToken is the end-of-file token returned after an internal error.
//
//shallow:allow names the token four internal-error paths return
func failedToken(builder *build.Builder) build.Ref {
	return builder.Token(cst.EOF_TOKEN, 0, 0, 0, 0)
}

type tokenReader struct {
	lexer             tokenLexer
	currentToken      build.Ref
	ring              tokenRing
	currentTokenIndex int
	builder           *build.Builder
	ctx               *compilercontext.CompilerContext
	fileName          string
	location          diagnostics.Location
}

func createTokenReader(ctx *compilercontext.CompilerContext, fileName string, lexer tokenLexer, builder *build.Builder) *tokenReader {
	location := diagnostics.NewLocation(ctx.DiagnosticEnv(), fileName, 0, 0)
	t := &tokenReader{
		lexer:    lexer,
		builder:  builder,
		ctx:      ctx,
		fileName: fileName,
		location: location,
	}
	t.reset()
	return t
}

// reset discards the read and buffered tokens, for reading the lexer's next input.
func (t *tokenReader) reset() {
	t.currentToken = build.Ref{}
	t.currentTokenIndex = 0
	t.ring.first = 0
	t.ring.size = 0
}

func (t *tokenReader) internalError(message string) {
	t.ctx.InternalError(message, t.location)
}

func (t *tokenReader) Read() build.Ref {
	if t.ring.size > 0 {
		t.currentToken = t.ring.take()
	} else {
		t.currentToken = t.lexer.NextToken()
	}
	t.currentTokenIndex++
	return t.currentToken
}

func (t *tokenReader) Peek() build.Ref {
	if t.ring.size == 0 {
		t.ring.add(t.lexer.NextToken())
	}
	return t.ring.tokens[t.ring.first]
}

func (t *tokenReader) PeekN(n int) build.Ref {
	if n < 1 || n > ringSize {
		t.internalError("PeekN is called with an n out of range")
		return failedToken(t.builder)
	}
	for t.ring.size < n {
		t.ring.add(t.lexer.NextToken())
	}
	return *t.ring.at(n - 1)
}

// StartStatement tells that the next token is the first one of a statement or a declaration, or the brace that ends a
// block of them in a statement. A query before it has ended, so the tokens that were already read have no keyword of its
// clauses.
func (t *tokenReader) StartStatement() {
	t.Peek()
	for i := range t.ring.size {
		token := t.ring.at(i)
		switch kind := token.Kind(); kind {
		case cst.FROM_KEYWORD, cst.OPEN_PAREN_TOKEN, cst.OPEN_BRACKET_TOKEN, cst.OPEN_BRACE_TOKEN,
			cst.OPEN_BRACE_PIPE_TOKEN, cst.SEMICOLON_TOKEN:
			return // what follows can be in another query
		case cst.CLOSE_PAREN_TOKEN, cst.CLOSE_BRACKET_TOKEN, cst.CLOSE_BRACE_TOKEN, cst.CLOSE_BRACE_PIPE_TOKEN:
			if i > 0 {
				return
			}
		default:
			if canBeName(kind) {
				if isOperandMissing(kind, cst.NONE, t.builder.Source(), t.builder.TextRange(*token).EndOffset) {
					return // it cannot be a name, so this is the rest of a broken query
				}
				*token = t.builder.Rekind(*token, cst.IDENTIFIER_TOKEN)
			}
		}
	}
	t.lexer.EndQuery()
}

func (t *tokenReader) Head() build.Ref {
	return t.currentToken
}

func (t *tokenReader) StartMode(mode parserMode) {
	t.lexer.StartMode(mode)
}

func (t *tokenReader) SwitchMode(mode parserMode) {
	t.lexer.SwitchMode(mode)
}

func (t *tokenReader) EndMode() {
	t.lexer.EndMode()
}

func (t *tokenReader) GetCurrentMode() parserMode {
	return t.lexer.GetCurrentMode()
}

func (t *tokenReader) GetCurrentTokenIndex() int {
	return t.currentTokenIndex
}

const ringSize = 20

// tokenRing holds the tokens that were peeked and not read yet, as references to their entries in the builder. The
// tokens of a large file pass through it without an allocation.
type tokenRing struct {
	tokens [ringSize]build.Ref
	// first is the index of the next token to read, if size is not 0.
	first, size int
}

// at returns the ith token from the next one to read.
func (r *tokenRing) at(i int) *build.Ref {
	index := r.first + i
	if index >= ringSize {
		index -= ringSize
	}
	return &r.tokens[index]
}

// add adds a token after the others. There must be room for it.
func (r *tokenRing) add(token build.Ref) {
	*r.at(r.size) = token
	r.size++
}

func (r *tokenRing) take() build.Ref {
	token := r.tokens[r.first]
	r.first++
	if r.first == ringSize {
		r.first = 0
	}
	r.size--
	return token
}
