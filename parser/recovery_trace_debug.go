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

package parser

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/ballerina-nutcracker/ballerina/context"
	"github.com/ballerina-nutcracker/ballerina/cst"
	"github.com/ballerina-nutcracker/ballerina/cst/build"
	"github.com/ballerina-nutcracker/ballerina/parser/common"
	"github.com/ballerina-nutcracker/ballerina/tools/diagnostics"
	"github.com/ballerina-nutcracker/ballerina/tools/text"
)

// These keep the trace short.
const (
	// maxTracedFrames is how many of the innermost open constructs are shown. Few rules look at more.
	maxTracedFrames = 4
	// maxTracedNames is how many paths with a poor outcome are named.
	maxTracedNames = 5
	// maxTracedText is how many bytes of a token are shown.
	maxTracedText = 30
)

// RecoveryTrace parses content like GetSyntaxTree and returns what recovery decided at each error that went
// through it.
// corpus/README.md describes the format.
//
//funcusage:test-hook the recovery fixtures of the corpus have it as a golden
func RecoveryTrace(ctx *context.CompilerContext, fileName string, content string) string {
	ctx.DiagnosticEnv().RegisterFile(fileName, text.TextDocumentFromText(content))
	parser := newSourceParser(ctx, fileName, content)
	parser.createXMLParser()
	trace := &recoveryTrace{}
	for _, search := range []*abstractParserErrorHandlerMethods{
		&parser.errorHandler.(*ballerinaParserErrorHandler).abstractParserErrorHandlerMethods,
		&parser.xmlParser.errorHandler.(*xmlParserErrorHandler).abstractParserErrorHandlerMethods,
	} {
		search.trace.to = trace
		search.followAll = true // otherwise the trace would not have the real score of a path that cannot win
	}
	parser.Parse()
	return trace.String()
}

// searchTrace passes what an error handler does on to a recoveryTrace, unless to is nil.
type searchTrace struct {
	to *recoveryTrace
}

func (s searchTrace) start(reader *tokenReader, ctx common.ParserRuleContext, token build.TransientNode, ctxStack []common.ParserRuleContext) {
	if s.to != nil {
		s.to.start(reader, ctx, token, ctxStack)
	}
}

// skipSearch says that the parser inserts what is missing without a search.
func (s searchTrace) skipSearch() {
	if s.to != nil {
		s.to.note = "not searched"
	}
}

// keepEndOfFile says that a token is inserted because the end of the file would be removed again and again.
func (s searchTrace) keepEndOfFile() {
	if s.to != nil {
		s.to.override("removing the end of the file does not help")
	}
}

// giveUp says that the token is removed because there is no fix, or because the parser has asked too often.
func (s searchTrace) giveUp(tooManyTries bool) {
	switch {
	case s.to == nil:
	case tooManyTries:
		s.to.override("too many tries")
	default:
		s.to.override("no path found")
	}
}

// skipInsertion says that the token is removed without the insertion that the search would do first.
func (s searchTrace) skipInsertion(insertion *solution) {
	if s.to != nil {
		s.to.note = "without inserting " + insertion.Ctx.String() + " first"
	}
}

// endSearch says that a panic with the value reason has ended the search.
func (s searchTrace) endSearch(reason any, tooManySteps bool) {
	switch {
	case s.to == nil:
	case tooManySteps:
		s.to.note = "search given up: too many steps"
	default:
		s.to.note = fmt.Sprintf("search given up: %v", reason)
	}
}

// isTraced is false for the sub-searches: only the search from the syntax error itself is at level 1.
func (s searchTrace) isTraced(nesting int) bool {
	return s.to != nil && nesting == 1
}

// tryAlternative records the result of an alternative. result is nil if the path was abandoned.
func (s searchTrace) tryAlternative(nesting int, rule common.ParserRuleContext, result *recoveryResult) {
	if s.isTraced(nesting) {
		s.to.add(rule.String(), result)
	}
}

// takeAlternative says that rule is the best alternative so far.
func (s searchTrace) takeAlternative(nesting int, rule common.ParserRuleContext) {
	if s.isTraced(nesting) {
		s.to.won = rule.String()
	}
}

// tryFixes records the results of inserting ctx and of removing the token.
func (s searchTrace) tryFixes(nesting int, ctx common.ParserRuleContext, insertion, deletion *recoveryResult) {
	if s.isTraced(nesting) {
		s.to.add("insert "+ctx.String(), insertion)
		s.to.add("remove", deletion)
		s.to.tried[len(s.to.tried)-1].removed++
	}
}

func (s searchTrace) choose(fix *solution) {
	if s.to != nil {
		s.to.choose(fix)
	}
}

// recoveryTrace describes the decisions of the error handlers that pass them on to it.
type recoveryTrace struct {
	decisions []tracedDecision
	// place, tried, won and note belong to the current decision.
	place string
	// atDocumentation is set if the next token is documentation.
	atDocumentation bool
	// tried holds what the search has tried first, in place of the token where it started.
	tried []triedPath
	// won is the alternative that the search took, or empty if it did not get to a choice.
	won string
	// note says why the result is not that of the search.
	note string
}

// tracedDecision is a decision, and how often the parser asked for it in a row.
type tracedDecision struct {
	text  string
	times int
}

func (t *recoveryTrace) String() string {
	var sb strings.Builder
	for _, decision := range t.decisions {
		sb.WriteString(decision.text)
		if decision.times > 1 {
			fmt.Fprintf(&sb, " (%d times)", decision.times)
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}

// triedPath is a way to go on after a syntax error, and how far it got.
type triedPath struct {
	name string
	// matches and removed count the tokens that fit and the tokens that had to be removed.
	matches int
	removed int
	// abandoned is set if the search could not follow the path to its end.
	abandoned bool
}

func (p triedPath) outcome() string {
	switch {
	case p.abandoned:
		return "dead end"
	case p.removed > 0:
		return fmt.Sprintf("%d matched, %d removed", p.matches, p.removed)
	default:
		return fmt.Sprintf("%d matched", p.matches)
	}
}

// add records a path that the search tried. result is nil if the path was abandoned.
func (t *recoveryTrace) add(name string, result *recoveryResult) {
	if result == nil {
		t.tried = append(t.tried, triedPath{name: name, abandoned: true})
		return
	}
	t.tried = append(t.tried, triedPath{name: name, matches: result.matches, removed: result.removeFixes})
}

// start begins a decision about token, which does not fit ctx.
func (t *recoveryTrace) start(reader *tokenReader, ctx common.ParserRuleContext, token build.TransientNode, ctxStack []common.ParserRuleContext) {
	t.tried, t.won, t.note = t.tried[:0], "", ""
	// The parser may ask about a token that recovery has just inserted. It is not in the source, and the search
	// starts at the token after it.
	next := reader.Peek()
	t.atDocumentation = next.Kind() == cst.DOCUMENTATION_STRING
	name := tokenName(reader, next)
	if token.IsMissing() && token.Kind() != cst.EOF_TOKEN {
		name += " after inserted " + tokenName(reader, token)
	}
	offset := reader.builder.TextRange(next).StartOffset
	env := reader.ctx.DiagnosticEnv()
	location := diagnostics.NewLocation(env, reader.fileName, offset, offset)
	t.place = fmt.Sprintf("%d:%d %s at %s", env.StartLine(location)+1, env.StartColumn(location)+1, name, ctx)
	for i := range min(len(ctxStack), maxTracedFrames) {
		separator := " < "
		if i == 0 {
			separator = " in "
		}
		t.place += separator + ctxStack[len(ctxStack)-1-i].String()
	}
}

// override says that the result of the search does not count, and why.
func (t *recoveryTrace) override(reason string) {
	t.won, t.note = "", reason
}

// choose ends the decision with fix, which says what the parser does.
func (t *recoveryTrace) choose(fix *solution) {
	if fix.Action == actionRemove && t.atDocumentation {
		// The search skips documentation, so what it tried is about the tokens after it.
		t.tried = t.tried[:0]
		t.override("documentation cannot be here")
	}
	text := t.place + "\n" + t.describeTried() + "  => "
	switch fix.Action {
	case actionInsert:
		text += "insert " + fix.Ctx.String()
	case actionRemove:
		text += "remove"
	case actionKeep:
		text += "keep"
	}
	if t.won != "" && (fix.Action != actionInsert || t.won != fix.Ctx.String()) {
		text += " for " + t.won
	}
	if t.note != "" {
		text += " (" + t.note + ")"
	}
	if last := len(t.decisions) - 1; last >= 0 && t.decisions[last].text == text {
		t.decisions[last].times++
		return
	}
	t.decisions = append(t.decisions, tracedDecision{text, 1})
}

// describeTried has a line for each outcome, the best first. Of a long line that is not the first one, it only
// says how many paths there are.
func (t *recoveryTrace) describeTried() string {
	slices.SortStableFunc(t.tried, func(a, b triedPath) int {
		return cmp.Or(compareBool(a.abandoned, b.abandoned), cmp.Compare(b.matches, a.matches), cmp.Compare(a.removed, b.removed))
	})
	var sb strings.Builder
	for start := 0; start < len(t.tried); {
		outcome := t.tried[start].outcome()
		var names []string
		for _, path := range t.tried[start:] {
			if path.outcome() != outcome {
				break
			}
			names = append(names, path.name)
		}
		text := strings.Join(names, ", ")
		if start > 0 && len(names) > maxTracedNames {
			text = fmt.Sprintf("%d others", len(names))
		}
		fmt.Fprintf(&sb, "  %s: %s\n", outcome, text)
		start += len(names)
	}
	return sb.String()
}

func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	default:
		return -1
	}
}

func tokenName(reader *tokenReader, token build.TransientNode) string {
	if token.Kind() == cst.EOF_TOKEN {
		if _, ok := reader.lexer.(*xmlLexer); ok {
			return "end of template"
		}
		return "end of file"
	}
	text := reader.builder.Text(token)
	if text == "" {
		return token.Kind().String()
	}
	if len(text) > maxTracedText {
		return fmt.Sprintf("%q...", strings.ToValidUTF8(text[:maxTracedText], ""))
	}
	return fmt.Sprintf("%q", text)
}
