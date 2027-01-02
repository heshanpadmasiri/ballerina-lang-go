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
	"fmt"
	"runtime/debug"
	"slices"

	debugcommon "github.com/ballerina-nutcracker/ballerina/common"
	"github.com/ballerina-nutcracker/ballerina/cst"
	"github.com/ballerina-nutcracker/ballerina/cst/build"
	"github.com/ballerina-nutcracker/ballerina/parser/common"
)

func logRecoveredPanic(location string, recovered any) {
	debugcommon.DebugWriteLazy(debugcommon.DEBUG_ERROR_RECOVERY, func() string {
		stackTrace := debug.Stack()
		return fmt.Sprintf("[parser] recovered panic in %s: %v\n[parser] stack trace:\n%s", location, recovered, stackTrace)
	})
}

// ============================================================================
// Solution struct - represents a fix for a parser error
// ============================================================================

type solution struct {
	Ctx       common.ParserRuleContext
	Action    action
	TokenText string
	TokenKind cst.SyntaxKind
	Depth     int
	// next is the fix below this one in the recoveryResult that the solution was pushed to.
	next *solution
	// nodes is set only on a solution that is applied. Recovery builds many candidate solutions
	// and applies few, so the nodes are kept out of the candidates.
	nodes *solutionNodes
}

// solutionNodes holds the nodes of an applied solution: the token it removed, and the token it
// inserted or the token after the removed one.
type solutionNodes struct {
	recoveredNode, removedToken build.Ref
}

// RecoveredNode returns the token an applied solution inserted, or the token after the one it
// removed; it returns the zero Ref for a solution that was not applied.
func (s *solution) RecoveredNode() build.Ref {
	if s.nodes == nil {
		return build.Ref{}
	}
	return s.nodes.recoveredNode
}

// RemovedToken returns the token an applied solution removed; it returns the zero Ref for a
// solution that removed none.
func (s *solution) RemovedToken() build.Ref {
	if s.nodes == nil {
		return build.Ref{}
	}
	return s.nodes.removedToken
}

func (s *solution) ToString() string {
	actionStr := "UNKNOWN"
	switch s.Action {
	case actionInsert:
		actionStr = "INSERT"
	case actionRemove:
		actionStr = "REMOVE"
	case actionKeep:
		actionStr = "KEEP"
	}
	return actionStr + "'" + s.TokenText + "'"
}

// ============================================================================
// Result struct - holds results of error recovery attempts
// ============================================================================

type recoveryResult struct {
	matches     int
	removeFixes int
	// fixes is the top of the stack of fixes, which are linked through solution.next.
	fixes    *solution
	fixCount int
	solution *solution
}

func (r *recoveryResult) peekFix() *solution {
	return r.fixes
}

func (r *recoveryResult) popFix() *solution {
	sol := r.fixes
	if sol == nil {
		return nil
	}
	r.fixes = sol.next
	r.fixCount--
	if sol.Action == actionRemove {
		r.removeFixes--
	}
	return sol
}

func (r *recoveryResult) pushFix(sol *solution) {
	if sol.Action == actionRemove {
		r.removeFixes++
	}
	sol.next = r.fixes
	r.fixes = sol
	r.fixCount++
}

// arena hands out pointers to elements of fixed-size chunks. After a reset it hands out the same elements
// again, so a pointer must not be used past the next one.
type arena[T any] struct {
	chunks [][]T
	used   int
}

const (
	arenaChunkSize = 512
	// arenaRetainedChunks is the number of chunks that a reset keeps.
	arenaRetainedChunks = 64
)

func (a *arena[T]) new(value T) *T {
	if a.used == len(a.chunks)*arenaChunkSize {
		a.chunks = append(a.chunks, make([]T, arenaChunkSize))
	}
	element := &a.chunks[a.used/arenaChunkSize][a.used%arenaChunkSize]
	a.used++
	*element = value
	return element
}

func (a *arena[T]) reset() {
	if len(a.chunks) > arenaRetainedChunks {
		clear(a.chunks[arenaRetainedChunks:])
		a.chunks = a.chunks[:arenaRetainedChunks]
	}
	a.used = 0
}

// ============================================================================
// Constants
// ============================================================================

var (
	lookaheadLimit       = 4
	resolutionItterLimit = 7
	completionItterLimit = 15
)

// endOfFileFixes are the tokens that endOfFileFix tries, in this order, if the rule does not accept the one it asks
// for. Each one ends some construct.
var endOfFileFixes = []struct {
	ctx  common.ParserRuleContext
	kind cst.SyntaxKind
}{
	{common.PARSER_RULE_CONTEXT_SEMICOLON, cst.SEMICOLON_TOKEN},
	{common.PARSER_RULE_CONTEXT_CLOSE_BRACE, cst.CLOSE_BRACE_TOKEN},
	{common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS, cst.CLOSE_PAREN_TOKEN},
	{common.PARSER_RULE_CONTEXT_CLOSE_BRACKET, cst.CLOSE_BRACKET_TOKEN},
	{common.PARSER_RULE_CONTEXT_GT, cst.GT_TOKEN},
	{common.PARSER_RULE_CONTEXT_VARIABLE_NAME, cst.IDENTIFIER_TOKEN},
}

// maxEndOfFileRemovals is how often a rule may remove the end of the file before endOfFileFix steps in.
const maxEndOfFileRemovals = 2

// These bound the recovery from one syntax error, so that a rule which leads back to itself cannot make it
// endless. The corpus sources and mutants stay far below them: they need fewer than 5,000 steps and 19 open
// sub-searches, and only nested query expressions are known to add to the latter. A search that exceeds a
// limit takes the best path it has found, or removes the token if there is none.
const (
	// maxSearchSteps bounds the rules that a search visits.
	maxSearchSteps = 5_000_000
	// maxSearchNesting bounds the sub-searches that are open at once. A rule that leads back to itself
	// through its alternatives would otherwise overflow the stack, which ends the process.
	maxSearchNesting = 1000
)

// ============================================================================
// AbstractParserErrorHandlerBase - Base struct with fields
// ============================================================================

type abstractParserErrorHandlerBase struct {
	tokenReader        *tokenReader
	ctxStack           []common.ParserRuleContext
	previousTokenIndex int
	itterCount         int
	budget             searchBudget
	// trace records the decisions for RecoveryTrace. It is empty in a release build.
	trace searchTrace
	// searchStack holds the context stacks of the search: a sub-search works on a copy of its caller's
	// stack, right above it.
	searchStack []common.ParserRuleContext
	// results and solutions hold what the search from one syntax error creates.
	results   arena[recoveryResult]
	solutions arena[solution]
	memo      searchMemo
	stackUse  stackUse
	// needed is how many tokens the current sub-search must match to lead to a better path than the best one so
	// far. If it cannot, its result has fewer matches than that, but otherwise means nothing. The sub-search may also
	// end before a dead end for which a full search would abandon the alternative.
	needed int
	// followAll is set if each path is followed to its end, also if it cannot be the best one.
	followAll bool
	// maxSteps is maxSearchSteps, except in the test of the memo.
	maxSteps int
	// checkMemo is set only in the test of the memo. The search then runs each sub-search that it remembers
	// again, and passes both results.
	checkMemo func(remembered, result *recoveryResult)
	// endOfFileRemovals counts, for each rule and context stack depth, the fixes that removed the end of the file.
	endOfFileRemovals map[endOfFileRule]int
}

func newAbstractParserErrorHandlerBase(tokenReader *tokenReader) abstractParserErrorHandlerBase {
	return abstractParserErrorHandlerBase{
		tokenReader:        tokenReader,
		ctxStack:           make([]common.ParserRuleContext, 0),
		previousTokenIndex: -1,
		itterCount:         0,
		maxSteps:           maxSearchSteps,
	}
}

// resetState clears the context stack and the recovery state, for parsing another input.
func (b *abstractParserErrorHandlerBase) resetState() {
	b.ctxStack = b.ctxStack[:0]
	b.previousTokenIndex = -1
	b.itterCount = 0
	b.endOfFileRemovals = nil
}

// countSearchStep abandons every path that is still open once the search has taken maxSteps.
func (b *abstractParserErrorHandlerBase) countSearchStep() {
	b.budget.steps++
	if b.budget.steps > b.maxSteps {
		abandonPath("too many steps")
	}
}

type endOfFileRule struct {
	ctx   common.ParserRuleContext
	depth int
}

func (b *abstractParserErrorHandlerBase) countEndOfFileRemoval(ctx common.ParserRuleContext) int {
	if b.endOfFileRemovals == nil {
		b.endOfFileRemovals = map[endOfFileRule]int{}
	}
	rule := endOfFileRule{ctx, len(b.ctxStack)}
	b.endOfFileRemovals[rule]++
	return b.endOfFileRemovals[rule]
}

// searchBudget counts what the current recovery search has used of its limits.
type searchBudget struct {
	steps   int
	nesting int
}

// enter counts one more open sub-search. The caller restores nesting when the sub-search ends.
func (s *searchBudget) enter() {
	s.nesting++
	if s.nesting > maxSearchNesting {
		abandonPath("too many nested sub-searches")
	}
}

// ============================================================================
// AbstractParserErrorHandler - Main interface
// ============================================================================

// abstractParserErrorHandler is what the search needs from the handler of one grammar.
type abstractParserErrorHandler interface {
	HasAlternativePaths(context common.ParserRuleContext) bool
	SeekMatch(context common.ParserRuleContext, lookahead int, currentDepth int, isEntryPoint bool) *recoveryResult
	GetNextRule(context common.ParserRuleContext, nextLookahead int) common.ParserRuleContext
	GetExpectedTokenKind(context common.ParserRuleContext) cst.SyntaxKind
	GetInsertSolution(context common.ParserRuleContext) *solution
}

// ============================================================================
// AbstractParserErrorHandlerMethods - Default method implementations
// ============================================================================

type abstractParserErrorHandlerMethods struct {
	abstractParserErrorHandlerBase
	Self abstractParserErrorHandler
}

// abandonedPath is the panic value of abandonPath. It says why, for the recovery trace.
type abandonedPath string

// abandonPath gives up the path that the recovery search is on, because a rule on it cannot continue
// in the current context. The search tries paths that the source may not follow, so this is not a
// compiler error. It does not return: the enclosing search recovers the panic and tries its next path.
func abandonPath(reason string) {
	//nolint:forbidigo // the panic never leaves the search, and unwinding is how a path deep in it ends
	panic(abandonedPath(reason))
}

// newSolution returns a solution that lasts until the next search. Recover copies the one it returns.
func (m *abstractParserErrorHandlerMethods) newSolution(action action, ctx common.ParserRuleContext, tokenKind cst.SyntaxKind, tokenText string, depth int) *solution {
	return m.solutions.new(solution{
		Action:    action,
		Ctx:       ctx,
		TokenText: tokenText,
		TokenKind: tokenKind,
		Depth:     depth,
	})
}

// newResult returns a result without fixes that lasts until the next search.
func (m *abstractParserErrorHandlerMethods) newResult(matches int) *recoveryResult {
	return m.results.new(recoveryResult{matches: matches})
}

// Recover finds and applies the fix for a syntax error at nextToken, where currentCtx was expected.
func (m *abstractParserErrorHandlerMethods) Recover(currentCtx common.ParserRuleContext, nextToken build.Ref, isCompletion bool) (result *solution) {
	m.logStart("Recover", currentCtx, nextToken, isCompletion)

	m.budget = searchBudget{}
	m.needed = 0
	m.results.reset()
	m.solutions.reset()
	m.memo.reset()
	currentTokenIndex := m.tokenReader.GetCurrentTokenIndex()
	if currentTokenIndex == m.previousTokenIndex {
		m.itterCount++
	} else {
		m.itterCount = 0
		m.previousTokenIndex = currentTokenIndex
	}
	m.trace.start(m.tokenReader, currentCtx, nextToken, m.ctxStack)
	var fix *solution
	if isCompletion && (m.itterCount < completionItterLimit) {
		fix = m.getCompletion(currentCtx, nextToken)
		m.trace.skipSearch()
	} else if m.itterCount < resolutionItterLimit {
		fix = m.getResolution(currentCtx, nextToken)
	}
	if fix == nil || fix.Action == actionRemove {
		if endFix := m.endOfFileFix(currentCtx); endFix != nil {
			fix = endFix
			m.trace.keepEndOfFile()
		}
	}
	if fix != nil {
		m.trace.choose(fix)
		chosen := *fix
		chosen.next = nil
		m.applyFix(&chosen)
		result = &chosen
		m.logEnd("Recover", result, currentCtx, nextToken, isCompletion)
		return result
	}
	// Fail safe. This means we can't find a path to recover.
	if isCompletion {
		if m.itterCount == completionItterLimit {
			debugcommon.DebugWriteLazy(debugcommon.DEBUG_ERROR_RECOVERY, func() string { return "fail safe reached" })
		}
	} else {
		if m.itterCount == resolutionItterLimit {
			debugcommon.DebugWriteLazy(debugcommon.DEBUG_ERROR_RECOVERY, func() string { return "fail safe reached" })
		}
	}
	fix = m.getFailSafeSolution(currentCtx, nextToken)
	m.trace.giveUp(m.itterCount >= resolutionItterLimit)
	m.trace.choose(fix)
	result = fix
	m.logEnd("Recover", result, currentCtx, nextToken, isCompletion)
	return result
}

// endOfFileFix returns a token to insert where the parser is about to remove the end of the file once more
// for the same rule. Removing any other token brings the parser closer to the end, but the end of the file
// is still there after its removal, so a rule that accepts none of the fixes it gets would never return.
// The first one is the token that the rule asks for. It returns nil while the removal is harmless.
func (m *abstractParserErrorHandlerMethods) endOfFileFix(currentCtx common.ParserRuleContext) *solution {
	if m.tokenReader.Peek().Kind() != cst.EOF_TOKEN {
		return nil
	}
	tries := m.countEndOfFileRemoval(currentCtx) - maxEndOfFileRemovals - 1
	if tries < 0 {
		return nil
	}
	tries %= len(endOfFileFixes) + 1
	if tries == 0 {
		if kind := m.Self.GetExpectedTokenKind(currentCtx); kind != cst.NONE && kind != cst.EOF_TOKEN {
			return m.newSolution(actionInsert, currentCtx, kind, currentCtx.String(), -1)
		}
		tries++
	}
	fix := endOfFileFixes[tries-1]
	return m.newSolution(actionInsert, fix.ctx, fix.kind, fix.ctx.String(), -1)
}

func (m *abstractParserErrorHandlerMethods) getResolution(currentCtx common.ParserRuleContext, nextToken build.Ref) *solution {
	m.logStart("getResolution", currentCtx, nextToken)
	bestMatch := m.seekMatchStart(currentCtx)
	m.validateSolution(bestMatch, currentCtx, nextToken)
	var sol *solution
	if bestMatch.matches > 0 {
		sol = bestMatch.solution
	}
	return sol
}

func (m *abstractParserErrorHandlerMethods) getFailSafeSolution(currentCtx common.ParserRuleContext, nextToken build.Ref) *solution {
	return &solution{
		Action:    actionRemove,
		Ctx:       currentCtx,
		TokenText: m.tokenReader.builder.Text(nextToken),
		TokenKind: nextToken.Kind(),
		Depth:     -1,
		nodes:     &solutionNodes{removedToken: m.ConsumeInvalidToken()},
	}
}

func (m *abstractParserErrorHandlerMethods) validateSolution(bestMatch *recoveryResult, currentCtx common.ParserRuleContext, nextToken build.Ref) {
	sol := bestMatch.solution
	if (sol == nil) || (sol.Action == actionRemove) {
		return
	}
	if (sol.Action == actionKeep) && (nextToken.Kind() == cst.DOCUMENTATION_STRING) {
		bestMatch.solution = m.newSolution(actionRemove, currentCtx, cst.DOCUMENTATION_STRING, currentCtx.String(), -1)
	}
	if (sol.Action != actionInsert) || (bestMatch.fixCount < 2) {
		return
	}
	firstFix := bestMatch.popFix()
	secondFix := bestMatch.peekFix()
	bestMatch.pushFix(firstFix)
	if (secondFix.Action == actionRemove) && (secondFix.Depth == 1) {
		bestMatch.solution = secondFix
		m.trace.skipInsertion(firstFix)
	}
}

func (m *abstractParserErrorHandlerMethods) getCompletion(context common.ParserRuleContext, nextToken build.Ref) *solution {
	tempCtxStack := m.ctxStack
	m.ctxStack = m.getCtxStackSnapshot()
	var sol *solution
	func() {
		// TODO: check if we panic inside this method
		defer func() {
			if r := recover(); r != nil {
				logRecoveredPanic("getCompletion", r)
				sol = m.getResolution(context, nextToken)
			}
		}()
		sol = m.Self.GetInsertSolution(context)
	}()

	m.ctxStack = tempCtxStack
	return sol
}

func (m *abstractParserErrorHandlerMethods) ConsumeInvalidToken() (result build.Ref) {
	m.logStart("ConsumeInvalidToken")
	result = m.tokenReader.Read()
	m.logEnd("ConsumeInvalidToken", result)
	return result
}

func (m *abstractParserErrorHandlerMethods) applyFix(fix *solution) {
	switch fix.Action {
	case actionRemove:
		removed := m.ConsumeInvalidToken()
		fix.nodes = &solutionNodes{removedToken: removed, recoveredNode: m.tokenReader.Peek()}
		fix.TokenKind = m.tokenReader.Peek().Kind()
	case actionInsert:
		fix.nodes = &solutionNodes{recoveredNode: m.handleMissingToken(fix)}
	case actionKeep:
		// No fix to apply.
	}
}

func (m *abstractParserErrorHandlerMethods) handleMissingToken(fix *solution) build.Ref {
	return m.tokenReader.builder.AddDiagnostic(m.tokenReader.builder.MissingToken(fix.TokenKind), fix.Ctx.GetErrorCode())
}

func (m *abstractParserErrorHandlerMethods) getCtxStackSnapshot() []common.ParserRuleContext {
	ctxStack := m.ctxStack
	snapshot := make([]common.ParserRuleContext, len(ctxStack))
	copy(snapshot, ctxStack)
	return snapshot
}

func (m *abstractParserErrorHandlerMethods) seekMatchStart(currentCtx common.ParserRuleContext) (bestMatch *recoveryResult) {
	m.logStart("seekMatchStart", currentCtx)
	tempCtxStack := m.ctxStack
	// The buffer has room for the deepest search seen on a stack of this size. A copy that does not fit is
	// allocated by append.
	if size := 32 * (len(tempCtxStack) + 16); cap(m.searchStack) < size {
		m.searchStack = make([]common.ParserRuleContext, 0, 2*size)
	}
	m.ctxStack = append(m.searchStack[:0], tempCtxStack...)
	func() {
		defer func() {
			if r := recover(); r != nil {
				logRecoveredPanic("seekMatchStart", r)
				bestMatch = m.newResult(lookaheadLimit - 1)
				bestMatch.solution = m.newSolution(actionRemove, currentCtx, cst.SyntaxKind(0), currentCtx.String(), -1)
				m.trace.endSearch(r, m.budget.steps > m.maxSteps)
			}
		}()
		bestMatch = m.seekMatchInSubTree(currentCtx, 1, 0, true)
	}()
	m.ctxStack = tempCtxStack

	m.logEnd("seekMatchStart", bestMatch, currentCtx)
	return bestMatch
}

func (m *abstractParserErrorHandlerMethods) seekMatchInSubTree(currentCtx common.ParserRuleContext, lookahead int, currentDepth int, isEntryPoint bool) (result *recoveryResult) {
	m.logStart("seekMatchInSubTree", currentCtx, lookahead, currentDepth, isEntryPoint)
	if lookaheadLimit-currentDepth < m.needed {
		result = m.newResult(0)
		m.logEnd("seekMatchInSubTree", result, currentCtx, lookahead, currentDepth, isEntryPoint)
		return result
	}
	tempCtxStack := m.ctxStack
	args := searchArgs{ctx: currentCtx, depth: uint8(currentDepth), isEntryPoint: isEntryPoint, lookahead: int32(lookahead)}
	known := m.memo.find(args, m.needed, tempCtxStack)
	if known != nil && m.checkMemo == nil {
		m.stackUse.include(known.use(len(tempCtxStack)))
		result = m.results.new(known.result)
		m.logEnd("seekMatchInSubTree", result, currentCtx, lookahead, currentDepth, isEntryPoint)
		return result
	}
	callerUse := m.stackUse
	m.stackUse = newStackUse(len(tempCtxStack))
	// Nothing above the caller's stack is in use, and the sub-search cannot reach below its own copy.
	m.ctxStack = append(tempCtxStack[len(tempCtxStack):], tempCtxStack...)
	m.budget.enter()
	result = m.Self.SeekMatch(currentCtx, lookahead, currentDepth, isEntryPoint)
	m.budget.nesting--
	m.ctxStack = tempCtxStack
	if known != nil {
		if known.result.matches >= m.needed || result.matches >= m.needed {
			m.checkMemo(&known.result, result)
		}
	} else {
		m.memo.remember(args, m.needed, tempCtxStack, m.stackUse, result)
	}
	callerUse.include(m.stackUse)
	m.stackUse = callerUse
	m.logEnd("seekMatchInSubTree", result, currentCtx, lookahead, currentDepth, isEntryPoint)
	return result
}

func (m *abstractParserErrorHandlerMethods) StartContext(context common.ParserRuleContext) {
	m.logStart("StartContext", context)
	ctxStack := m.ctxStack
	m.ctxStack = append(ctxStack, context)
	m.logEnd("StartContext", nil, context)
}

func (m *abstractParserErrorHandlerMethods) EndContext() {
	m.logStart("EndContext")
	ctxStack := m.ctxStack
	m.stackUse.remove(len(ctxStack) - 1)
	m.ctxStack = ctxStack[:len(ctxStack)-1]
	m.logEnd("EndContext", nil)
}

func (m *abstractParserErrorHandlerMethods) SwitchContext(context common.ParserRuleContext) {
	m.logStart("SwitchContext", context)
	ctxStack := m.ctxStack
	m.stackUse.remove(len(ctxStack) - 1)
	ctxStack[len(ctxStack)-1] = context
	m.logEnd("SwitchContext", nil)
}

func (m *abstractParserErrorHandlerMethods) GetParentContext() (result common.ParserRuleContext) {
	m.logStart("GetParentContext")
	ctxStack := m.ctxStack
	m.stackUse.read(len(ctxStack) - 1)
	result = ctxStack[len(ctxStack)-1]
	m.logEnd("GetParentContext", result)
	return result
}

func (m *abstractParserErrorHandlerMethods) GetGrandParentContext() (result common.ParserRuleContext) {
	m.logStart("GetGrandParentContext")
	ctxStack := m.ctxStack
	m.stackUse.read(len(ctxStack) - 2)
	result = ctxStack[len(ctxStack)-2]
	m.logEnd("GetGrandParentContext", result)
	return result
}

func (m *abstractParserErrorHandlerMethods) HasAncestorContext(context common.ParserRuleContext) (result bool) {
	m.logStart("HasAncestorContext", context)
	m.stackUse.all = true
	result = slices.Contains(m.ctxStack, context)
	m.logEnd("HasAncestorContext", result, context)
	return result
}

func (m *abstractParserErrorHandlerMethods) GetContextStack() (result []common.ParserRuleContext) {
	m.logStart("GetContextStack")
	m.stackUse.all = true
	result = m.ctxStack
	m.logEnd("GetContextStack", result)
	return result
}

func (m *abstractParserErrorHandlerMethods) seekInAlternativesPaths(lookahead int, currentDepth int, currentMatches int, alternativeRules []common.ParserRuleContext, isEntryPoint bool) (result *recoveryResult) {
	m.logStart("seekInAlternativesPaths", lookahead, currentDepth, currentMatches, alternativeRules, isEntryPoint)
	var bestMatch *recoveryResult
	nesting, needed := m.budget.nesting, m.needed

	for _, rule := range alternativeRules {
		tempCtxStack, use := m.ctxStack, m.stackUse
		m.needed = needed - currentMatches
		if bestMatch != nil && !m.followAll {
			m.needed = max(m.needed, matchesToBeat(bestMatch))
		}
		result := m.seekAlternative(rule, lookahead, currentDepth, isEntryPoint)
		m.ctxStack = tempCtxStack
		m.budget.nesting, m.needed = nesting, needed

		m.trace.tryAlternative(nesting, rule, result)
		if result == nil {
			// What the abandoned search has used is lost.
			m.stackUse = use
			m.stackUse.all = true
			continue
		}
		if m.hasFoundBestAlternative(result) {
			m.trace.takeAlternative(nesting, rule)
			result = m.getFinalResult(currentMatches, result)
			m.logEnd("seekInAlternativesPaths", result, lookahead, currentDepth, currentMatches, alternativeRules, isEntryPoint)
			return result
		}
		if bestMatch == nil || isBetterMatch(result, bestMatch) {
			bestMatch = result
			m.trace.takeAlternative(nesting, rule)
		}
	}
	if bestMatch == nil {
		abandonPath("no alternative can be followed")
	}
	result = m.getFinalResult(currentMatches, bestMatch)
	m.logEnd("seekInAlternativesPaths", result, lookahead, currentDepth, currentMatches, alternativeRules, isEntryPoint)
	return result
}

// seekAlternative searches one alternative. It returns nil if the path had to be abandoned.
func (m *abstractParserErrorHandlerMethods) seekAlternative(rule common.ParserRuleContext, lookahead int, currentDepth int, isEntryPoint bool) (result *recoveryResult) {
	defer func() {
		if r := recover(); r != nil {
			logRecoveredPanic("seekAlternative", r)
			result = nil
		}
	}()
	return m.seekMatchInSubTree(rule, lookahead, currentDepth, isEntryPoint)
}

// isBetterMatch reports whether the result of an alternative is better than that of an earlier one. More
// matches are better, then fewer removed tokens, then inserting a token over removing one.
func isBetterMatch(result, earlier *recoveryResult) bool {
	switch {
	case result.matches != earlier.matches:
		return result.matches > earlier.matches
	case result.removeFixes != earlier.removeFixes:
		return result.removeFixes < earlier.removeFixes
	case earlier.removeFixes == 0:
		return false
	default:
		return earlier.peekFix().Action == actionRemove && result.peekFix().Action == actionInsert
	}
}

// matchesToBeat returns how many matches a later alternative needs to be taken instead of best.
func matchesToBeat(best *recoveryResult) int {
	needed := best.matches
	if best.removeFixes == 0 {
		needed++ // isBetterMatch prefers the earlier one of two such results
	}
	return min(needed, lookaheadLimit-1) // enough for hasFoundBestAlternative
}

func (m *abstractParserErrorHandlerMethods) hasFoundBestAlternative(result *recoveryResult) bool {
	if result.matches < (lookaheadLimit - 1) {
		return false
	}
	if result.solution == nil {
		return true
	}
	return (result.solution.Action != actionRemove)
}

func (m *abstractParserErrorHandlerMethods) getFinalResult(currentMatches int, bestMatch *recoveryResult) (result *recoveryResult) {
	m.logStart("getFinalResult", currentMatches, bestMatch)
	bestMatch.matches += currentMatches
	result = bestMatch
	m.logEnd("getFinalResult", result, currentMatches, bestMatch)
	return result
}

func (m *abstractParserErrorHandlerMethods) fixAndContinue(currentCtx common.ParserRuleContext, lookahead int, currentDepth int, matchingRulesCount int, isEntryPoint bool) (result *recoveryResult) {
	m.logStart("fixAndContinue", currentCtx, lookahead, currentDepth, matchingRulesCount, isEntryPoint)
	m.needed -= matchingRulesCount
	fixedPathResult := m.fixAndContinueCore(currentCtx, lookahead, currentDepth)
	m.needed += matchingRulesCount
	if isEntryPoint {
		fixedPathResult.solution = fixedPathResult.peekFix()
	} else {
		fixedPathResult.solution = m.newSolution(actionKeep, currentCtx, m.Self.GetExpectedTokenKind(currentCtx), currentCtx.String(), -1)
	}
	result = m.getFinalResult(matchingRulesCount, fixedPathResult)
	m.logEnd("fixAndContinue", result, currentCtx, lookahead, currentDepth, matchingRulesCount, isEntryPoint)
	return result
}

func (m *abstractParserErrorHandlerMethods) fixAndContinueCore(currentCtx common.ParserRuleContext, lookahead int, currentDepth int) (fixedPathResult *recoveryResult) {
	m.logStart("fixAndContinueCore", currentCtx, lookahead, currentDepth)
	deletionResult := m.seekMatchInSubTree(currentCtx, lookahead+1, currentDepth+1, false)
	nextCtx := m.Self.GetNextRule(currentCtx, lookahead)
	insertionResult := m.seekMatchInSubTree(nextCtx, lookahead, currentDepth+1, false)
	m.trace.tryFixes(m.budget.nesting, currentCtx, insertionResult, deletionResult)
	var action *solution

	if (insertionResult.matches == 0) && (deletionResult.matches == 0) {
		action = m.newSolution(actionInsert, currentCtx, m.Self.GetExpectedTokenKind(currentCtx), currentCtx.String(), currentDepth)
		insertionResult.pushFix(action)
		fixedPathResult = insertionResult
	} else if insertionResult.matches == deletionResult.matches {
		if insertionResult.removeFixes <= (deletionResult.removeFixes + 1) {
			action = m.newSolution(actionInsert, currentCtx, m.Self.GetExpectedTokenKind(currentCtx), currentCtx.String(), currentDepth)
			insertionResult.pushFix(action)
			fixedPathResult = insertionResult
		} else {
			token := m.tokenReader.PeekN(lookahead)
			action = m.newSolution(actionRemove, currentCtx, token.Kind(), m.tokenReader.builder.Text(token), currentDepth)
			deletionResult.pushFix(action)
			fixedPathResult = deletionResult
		}
	} else if insertionResult.matches > deletionResult.matches {
		action = m.newSolution(actionInsert, currentCtx, m.Self.GetExpectedTokenKind(currentCtx), currentCtx.String(), currentDepth)
		insertionResult.pushFix(action)
		fixedPathResult = insertionResult
	} else {
		token := m.tokenReader.PeekN(lookahead)
		action = m.newSolution(actionRemove, currentCtx, token.Kind(), m.tokenReader.builder.Text(token), currentDepth)
		deletionResult.pushFix(action)
		fixedPathResult = deletionResult
	}
	m.logEnd("fixAndContinueCore", fixedPathResult, currentCtx, lookahead, currentDepth)
	return fixedPathResult
}

type ballerinaParserErrorHandler struct {
	abstractParserErrorHandlerMethods
}

func newBallerinaParserErrorHandlerFromTokenReader(tokenReader *tokenReader) *ballerinaParserErrorHandler {
	b := &ballerinaParserErrorHandler{}
	b.abstractParserErrorHandlerBase = newAbstractParserErrorHandlerBase(tokenReader)
	b.Self = b
	return b
}

func (b *ballerinaParserErrorHandler) SeekMatch(currentCtx common.ParserRuleContext, lookahead int, currentDepth int, isEntryPoint bool) (result *recoveryResult) {
	b.logStart("SeekMatch", currentCtx, lookahead, currentDepth, isEntryPoint)
	matchingRulesCount := 0
	for currentDepth < lookaheadLimit {
		b.countSearchStep()
		lookahead = b.getNextLookahead(lookahead)
		if lookahead > maxSearchLookahead {
			break
		}
		accepts, isToken := b.grammarAccepts(currentCtx, b.tokenReader.PeekN(lookahead))
		if !isToken && b.HasAlternativePaths(currentCtx) {
			result = b.seekMatchInAlternativePaths(currentCtx, lookahead, currentDepth, matchingRulesCount,
				isEntryPoint)
			b.logEnd("SeekMatch", result, currentCtx, lookahead, currentDepth, isEntryPoint)
			return result
		}
		if isToken {
			if !accepts {
				result = b.fixAndContinue(currentCtx, lookahead, currentDepth, matchingRulesCount, isEntryPoint)
				b.logEnd("SeekMatch", result, currentCtx, lookahead, currentDepth, isEntryPoint)
				return result
			}
			currentDepth++
			matchingRulesCount++
			lookahead++
			isEntryPoint = false
		}
		currentCtx = b.GetNextRule(currentCtx, lookahead)
	}
	result = b.newResult(matchingRulesCount)
	result.solution = b.newSolution(actionKeep, currentCtx, cst.NONE, currentCtx.String(), -1)
	b.logEnd("SeekMatch", result, currentCtx, lookahead, currentDepth, isEntryPoint)
	return result
}

// maxSearchLookahead is the last token that a search looks at. The rules look up to two tokens further, and the ring must
// have room for them.
const maxSearchLookahead = ringSize - 2

// getNextLookahead returns the position of the first token from lookahead on that is not documentation. The search
// ignores documentation.
func (b *ballerinaParserErrorHandler) getNextLookahead(lookahead int) int {
	for lookahead <= maxSearchLookahead && b.tokenReader.PeekN(lookahead).Kind() == cst.DOCUMENTATION_STRING {
		lookahead++
	}
	return lookahead
}

func (b *ballerinaParserErrorHandler) HasAlternativePaths(currentCtx common.ParserRuleContext) bool {
	return grammarCompletion(currentCtx) != common.PARSER_RULE_CONTEXT_NONE
}

func (b *ballerinaParserErrorHandler) seekMatchInAlternativePaths(currentCtx common.ParserRuleContext, lookahead int, currentDepth int, matchingRulesCount int, isEntryPoint bool) (result *recoveryResult) {
	b.logStart("seekMatchInAlternativePaths", currentCtx, lookahead, currentDepth, matchingRulesCount, isEntryPoint)
	nextToken := b.tokenReader.PeekN(lookahead)
	if nextToken.Kind() == grammarSkip(currentCtx) {
		b.needed -= matchingRulesCount
		result := b.seekMatchInSubTree(currentCtx, lookahead+1, currentDepth+1, isEntryPoint)
		b.needed += matchingRulesCount
		result.pushFix(b.newSolution(actionRemove, currentCtx, nextToken.Kind(), b.tokenReader.builder.Text(nextToken), currentDepth))
		result = b.getFinalResult(matchingRulesCount, result)
		b.logEnd("seekMatchInAlternativePaths", result, currentCtx, lookahead, currentDepth, matchingRulesCount, isEntryPoint)
		return result
	}
	alternatives := b.grammarAlternatives(currentCtx, lookahead)
	if alternatives == nil {
		abandonPath("no alternatives for " + currentCtx.String() + " in " + b.GetParentContext().String())
	}
	result = b.seekInAlternativesPaths(lookahead, currentDepth, matchingRulesCount, alternatives, isEntryPoint)
	b.logEnd("seekMatchInAlternativePaths", result, currentCtx, lookahead, currentDepth, matchingRulesCount, isEntryPoint)
	return result
}

func (b *ballerinaParserErrorHandler) GetInsertSolution(ctx common.ParserRuleContext) *solution {
	for {
		b.countSearchStep()
		kind := b.GetExpectedTokenKind(ctx)
		if kind != cst.NONE {
			return b.newSolution(actionInsert, ctx, kind, ctx.String(), -1)
		}
		if completion := grammarCompletion(ctx); completion != common.PARSER_RULE_CONTEXT_NONE {
			ctx = completion
		} else {
			ctx = b.GetNextRule(ctx, 1)
		}
	}
}

// GetNextRule returns the context that comes after currentCtx, and starts and ends contexts on the way there.
func (b *ballerinaParserErrorHandler) GetNextRule(currentCtx common.ParserRuleContext, nextLookahead int) common.ParserRuleContext {
	next, found := b.grammarNextRule(currentCtx, nextLookahead)
	if !found {
		abandonPath("nothing follows " + currentCtx.String() + " in " + b.GetParentContext().String())
	}
	return next
}

// GetExpectedTokenKind returns the kind of the token that is made up for ctx, cst.NONE if ctx is not a token.
func (b *ballerinaParserErrorHandler) GetExpectedTokenKind(ctx common.ParserRuleContext) cst.SyntaxKind {
	return grammarInsertKind(ctx)
}
