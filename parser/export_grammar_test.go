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
	"fmt"
	"slices"
	"strings"

	"github.com/ballerina-nutcracker/ballerina/context"
	"github.com/ballerina-nutcracker/ballerina/cst"
	"github.com/ballerina-nutcracker/ballerina/cst/build"
	"github.com/ballerina-nutcracker/ballerina/parser/common"
	"github.com/ballerina-nutcracker/ballerina/semtypes"
	"github.com/ballerina-nutcracker/ballerina/tools/text"
)

// recoveryState is a point of a recovery search: the context it is at and the context stack.
type recoveryState struct {
	ctx   common.ParserRuleContext
	stack []common.ParserRuleContext
}

func (s recoveryState) String() string {
	return s.ctx.String() + " on " + fmt.Sprint(s.stack)
}

// recoveryStateKey stands for all states that differ only far down the context stack.
type recoveryStateKey struct {
	ctx            common.ParserRuleContext
	top            [3]common.ParserRuleContext
	insideFuncType bool
}

func (s recoveryState) key() recoveryStateKey {
	key := recoveryStateKey{ctx: s.ctx, insideFuncType: slices.Contains(s.stack, common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC)}
	copy(key.top[:], s.stack[max(0, len(s.stack)-len(key.top)):])
	return key
}

// ruleStep is what the handler does in a state.
type ruleStep struct {
	abandoned    bool
	next         common.ParserRuleContext
	alternatives []common.ParserRuleContext
	stack        []common.ParserRuleContext
}

func (s ruleStep) equal(other ruleStep) bool {
	return s.abandoned == other.abandoned && s.next == other.next &&
		slices.Equal(s.alternatives, other.alternatives) && slices.Equal(s.stack, other.stack)
}

// fixedLexer returns the same tokens for each search, and counts how many were read.
type fixedLexer struct {
	tokenLexer
	builder *build.Builder
	kinds   [2]cst.SyntaxKind
	read    int
	// spelling is the text of the first token.
	spelling string
}

// probeSource holds every word that a token can be.
var probeSource = func() string {
	source := " x "
	for _, kind := range tokenKinds() {
		source += kind.StrValue() + " "
	}
	return source
}()

func (l *fixedLexer) NextToken() build.TransientNode {
	kind := cst.INVALID_TOKEN
	if l.read < len(l.kinds) {
		kind = l.kinds[l.read]
	}
	l.read++
	start := strings.Index(probeSource, " "+l.spelling+" ") + 1
	return l.builder.Token(kind, start, start+len(l.spelling), 0, 0)
}

// ruleProbe asks the handler for single steps of a search.
type ruleProbe struct {
	*ballerinaParserErrorHandler
	lexer *fixedLexer
	// visited holds the rules at which the handler wanted to start a sub-search.
	visited []common.ParserRuleContext
}

func (p *ruleProbe) SeekMatch(ctx common.ParserRuleContext, _ int, _ int, _ bool) *recoveryResult {
	p.visited = append(p.visited, ctx)
	return &recoveryResult{}
}

// searchObserver passes on the state in which each sub-search starts.
type searchObserver struct {
	*ballerinaParserErrorHandler
	observe func(recoveryState)
}

func (o *searchObserver) SeekMatch(ctx common.ParserRuleContext, lookahead int, currentDepth int, isEntryPoint bool) *recoveryResult {
	o.observe(recoveryState{ctx, slices.Clone(o.ctxStack)})
	return o.ballerinaParserErrorHandler.SeekMatch(ctx, lookahead, currentDepth, isEntryPoint)
}

// searchedStates parses the input, and calls observe for each state in which a sub-search starts.
func searchedStates(name, source string, observe func(recoveryState)) {
	cx := context.NewCompilerContext(context.NewCompilerEnvironment(semtypes.CreateTypeEnv(), context.TraceOff))
	cx.DiagnosticEnv().RegisterFile(name, text.TextDocumentFromText(source))
	builder := build.NewBuilder(name, source)
	lexer := newLexer(cx, name, text.CharReaderFromText(source), builder)
	parser := newBallerinaParserFromTokenReader(createTokenReader(cx, name, lexer, builder))
	handler := parser.errorHandler.(*ballerinaParserErrorHandler)
	handler.Self = &searchObserver{handler, observe}
	parser.Parse()
}

func newRuleProbe() *ruleProbe {
	cx := context.NewCompilerContext(context.NewCompilerEnvironment(semtypes.CreateTypeEnv(), context.TraceOff))
	cx.DiagnosticEnv().RegisterFile("probe.bal", text.TextDocumentFromText(probeSource))
	builder := build.NewBuilder("probe.bal", probeSource)
	lexer := &fixedLexer{builder: builder, spelling: "x"}
	probe := &ruleProbe{
		ballerinaParserErrorHandler: newBallerinaParserErrorHandlerFromTokenReader(createTokenReader(cx, "probe.bal", lexer, builder)),
		lexer:                       lexer,
	}
	probe.Self = probe
	return probe
}

func (p *ruleProbe) step(state recoveryState, tokens [2]cst.SyntaxKind, step func(common.ParserRuleContext) ruleStep) (result ruleStep) {
	p.lexer.kinds, p.lexer.read = tokens, 0
	p.tokenReader.reset()
	p.memo.reset()
	p.results.reset()
	p.budget = searchBudget{}
	p.visited = nil
	p.ctxStack = append(make([]common.ParserRuleContext, 0, len(state.stack)+8), state.stack...)
	defer func() {
		if recover() != nil {
			result = ruleStep{abandoned: true}
		}
	}()
	result = step(state.ctx)
	result.stack = p.ctxStack
	return result
}

func (p *ruleProbe) handWritten(ctx common.ParserRuleContext) ruleStep {
	if p.hasHandWrittenAlternatives(ctx) {
		p.seekInHandWrittenAlternatives(ctx, 1, 0, 0, false)
		return ruleStep{alternatives: p.visited}
	}
	return ruleStep{next: p.handWrittenNextRule(ctx, 1)}
}

func (p *ruleProbe) generated(ctx common.ParserRuleContext) ruleStep {
	if alternatives := p.grammarAlternatives(ctx); alternatives != nil {
		return ruleStep{alternatives: alternatives}
	}
	next, found := p.grammarNextRule(ctx, 1)
	return ruleStep{next: next, abandoned: !found}
}

// sharedRules are in the grammar only for some context stacks.
var sharedRules = []common.ParserRuleContext{
	common.PARSER_RULE_CONTEXT_OPEN_PARENTHESIS,
	common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS,
	common.PARSER_RULE_CONTEXT_OPEN_BRACE,
	common.PARSER_RULE_CONTEXT_CLOSE_BRACE,
	common.PARSER_RULE_CONTEXT_COMMA,
	common.PARSER_RULE_CONTEXT_SEMICOLON,
	common.PARSER_RULE_CONTEXT_ASSIGN_OP,
	common.PARSER_RULE_CONTEXT_ELLIPSIS,
	common.PARSER_RULE_CONTEXT_ASTERISK,
	common.PARSER_RULE_CONTEXT_VARIABLE_NAME,
	common.PARSER_RULE_CONTEXT_ANNOTATIONS,
	common.PARSER_RULE_CONTEXT_ANNOTATION_END,
	common.PARSER_RULE_CONTEXT_END_OF_TYPE_DESC,
	common.PARSER_RULE_CONTEXT_EXPRESSION_RHS,
}

// GrammarComparison compares the code generated from the recovery grammar with the hand-written rules. It goes
// from the states in which the searches for the added inputs start, along the hand-written rules, to every state
// that they lead to. States are taken to be the same if they agree in the top three frames. If a step looks at the next token or at the one after it, it is
// compared for every kind of that token. The second token is varied after an identifier and an invalid token.
type GrammarComparison struct {
	probe *ruleProbe
	seen  map[recoveryStateKey]bool
	queue []recoveryState
	// covered holds the rules that are in the grammar for some stack.
	covered map[common.ParserRuleContext]bool
	// unanswered holds a difference for each rule for which the generated code had no answer in some state.
	unanswered  map[common.ParserRuleContext]string
	compared    int
	Differences []string
}

func NewGrammarComparison() *GrammarComparison {
	return &GrammarComparison{
		probe:      newRuleProbe(),
		seen:       make(map[recoveryStateKey]bool),
		covered:    make(map[common.ParserRuleContext]bool),
		unanswered: make(map[common.ParserRuleContext]string),
	}
}

func (c *GrammarComparison) push(state recoveryState) {
	if key := state.key(); !c.seen[key] {
		c.seen[key] = true
		c.queue = append(c.queue, state)
	}
}

// AddInput adds the states in which the searches for an input start.
func (c *GrammarComparison) AddInput(name, source string) {
	searchedStates(name, source, c.push)
}

func (c *GrammarComparison) Run() {
	// No search goes here, only the end of the input does.
	c.push(recoveryState{common.PARSER_RULE_CONTEXT_FUNC_DEF_OR_FUNC_TYPE, []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_COMP_UNIT}})
	defer c.finish()
	kinds := tokenKinds()
	for len(c.queue) > 0 {
		state := c.queue[len(c.queue)-1]
		c.queue = c.queue[:len(c.queue)-1]
		if c.visit(state, [2]cst.SyntaxKind{cst.INVALID_TOKEN, cst.INVALID_TOKEN}) == 0 {
			continue
		}
		for _, first := range kinds {
			tokensRead := c.visit(state, [2]cst.SyntaxKind{first, cst.INVALID_TOKEN})
			if tokensRead < 2 || first != cst.INVALID_TOKEN && first != cst.IDENTIFIER_TOKEN {
				continue
			}
			for _, second := range kinds {
				c.visit(state, [2]cst.SyntaxKind{first, second})
			}
		}
	}
}

func (c *GrammarComparison) finish() {
	for ctx := common.PARSER_RULE_CONTEXT_COMP_UNIT; ctx.String() != ""; ctx++ {
		inGrammar := grammarInsertKind(ctx) != cst.NONE || grammarCompletion(ctx) != common.PARSER_RULE_CONTEXT_NONE
		if inGrammar && !c.covered[ctx] {
			c.Differences = append(c.Differences, ctx.String()+" was not compared")
		}
	}
	for ctx := range c.covered {
		c.compareRule(ctx)
		if difference := c.unanswered[ctx]; difference != "" {
			c.Differences = append(c.Differences, difference)
		}
	}
}

// visit compares one step and queues the states after it. It returns how many tokens the step has read.
func (c *GrammarComparison) visit(state recoveryState, tokens [2]cst.SyntaxKind) (tokensRead int) {
	handWritten := c.probe.step(state, tokens, c.probe.handWritten)
	tokensRead = c.probe.lexer.read
	if handWritten.alternatives == nil && !handWritten.abandoned {
		c.push(recoveryState{handWritten.next, handWritten.stack})
	}
	for _, alternative := range handWritten.alternatives {
		c.push(recoveryState{alternative, state.stack})
	}
	generated := c.probe.step(state, tokens, c.probe.generated)
	tokensRead = max(tokensRead, c.probe.lexer.read)
	difference := func() string {
		return fmt.Sprintf("%s before %v:\nhand-written %v\ngenerated    %v", state, tokens, handWritten, generated)
	}
	switch {
	case !generated.abandoned:
		c.covered[state.ctx] = true
		c.compared++
		if !generated.equal(handWritten) {
			c.Differences = append(c.Differences, difference())
		}
	case !handWritten.abandoned && c.unanswered[state.ctx] == "" && !slices.Contains(sharedRules, state.ctx):
		c.unanswered[state.ctx] = difference()
	default:
	}
	return tokensRead
}

// compareRule compares what does not depend on the state: which tokens a rule accepts and which one it inserts.
func (c *GrammarComparison) compareRule(ctx common.ParserRuleContext) {
	p := c.probe
	if generated, handWritten := grammarInsertKind(ctx), p.handWrittenExpectedTokenKind(ctx); generated != handWritten {
		c.Differences = append(c.Differences, fmt.Sprintf("%s inserts %s, not %s", ctx, generated, handWritten))
	}
	if completion := grammarCompletion(ctx); completion != common.PARSER_RULE_CONTEXT_NONE != p.hasHandWrittenAlternatives(ctx) ||
		completion != common.PARSER_RULE_CONTEXT_NONE && completion != p.handWrittenShortestAlternative(ctx) {
		c.Differences = append(c.Differences, fmt.Sprintf("%s takes %s at the end of the input", ctx, completion))
	}
	if _, isToken := p.grammarAccepts(ctx, p.tokenReader.Peek()); !isToken {
		return
	}
	for _, kind := range tokenKinds() {
		c.compareAccepts(ctx, kind, "x")
		c.compareAccepts(ctx, cst.IDENTIFIER_TOKEN, kind.StrValue())
	}
}

func (c *GrammarComparison) compareAccepts(ctx common.ParserRuleContext, kind cst.SyntaxKind, spelling string) {
	c.probe.lexer.spelling = spelling
	defer func() { c.probe.lexer.spelling = "x" }()
	if !strings.Contains(probeSource, " "+spelling+" ") {
		return // not spelled like an identifier
	}
	c.probe.lexer.kinds, c.probe.lexer.read = [2]cst.SyntaxKind{kind, cst.INVALID_TOKEN}, 0
	c.probe.tokenReader.reset()
	token := c.probe.tokenReader.Peek()
	accepts, _ := c.probe.grammarAccepts(ctx, token)
	if handWritten, _ := c.probe.handWrittenAccepts(ctx, token); accepts != handWritten {
		c.Differences = append(c.Differences, fmt.Sprintf("%s accepts %s %q: %t, not %t", ctx, kind, spelling, accepts, handWritten))
	}
}

func (c *GrammarComparison) Summary() string {
	return fmt.Sprintf("%d states, %d steps of %d rules compared", len(c.seen), c.compared, len(c.covered))
}

func tokenKinds() []cst.SyntaxKind {
	var kinds []cst.SyntaxKind
	for kind := cst.SyntaxKind(0); kind <= cst.INVALID_TOKEN; kind++ {
		kinds = append(kinds, kind)
	}
	return append(kinds, cst.EOF_TOKEN)
}
