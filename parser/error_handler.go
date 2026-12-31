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
	recoveredNode, removedToken build.TransientNode
}

// RecoveredNode returns the token an applied solution inserted, or the token after the one it
// removed; it returns the zero TransientNode for a solution that was not applied.
func (s *solution) RecoveredNode() build.TransientNode {
	if s.nodes == nil {
		return build.TransientNode{}
	}
	return s.nodes.recoveredNode
}

// RemovedToken returns the token an applied solution removed; it returns the zero TransientNode for a
// solution that removed none.
func (s *solution) RemovedToken() build.TransientNode {
	if s.nodes == nil {
		return build.TransientNode{}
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

// endOfFileFixes are the tokens that endOfFileFix tries, in this order. Each one ends some construct.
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
// endless. The corpus sources and mutants stay far below them: they need fewer than 5,000 steps and 21 open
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
func (m *abstractParserErrorHandlerMethods) Recover(currentCtx common.ParserRuleContext, nextToken build.TransientNode, isCompletion bool) (result *solution) {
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
	var fix *solution
	if isCompletion && (m.itterCount < completionItterLimit) {
		fix = m.getCompletion(currentCtx, nextToken)
	} else if m.itterCount < resolutionItterLimit {
		fix = m.getResolution(currentCtx, nextToken)
	}
	if fix == nil || fix.Action == actionRemove {
		if endFix := m.endOfFileFix(currentCtx); endFix != nil {
			fix = endFix
		}
	}
	if fix != nil {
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
	result = m.getFailSafeSolution(currentCtx, nextToken)
	m.logEnd("Recover", result, currentCtx, nextToken, isCompletion)
	return result
}

// endOfFileFix returns a token to insert where the parser is about to remove the end of the file once more
// for the same rule. Removing any other token brings the parser closer to the end, but the end of the file
// is still there after its removal, so a rule that accepts none of the fixes it gets would never return.
// It returns nil while the removal is harmless.
func (m *abstractParserErrorHandlerMethods) endOfFileFix(currentCtx common.ParserRuleContext) *solution {
	if m.tokenReader.Peek().Kind() != cst.EOF_TOKEN {
		return nil
	}
	tries := m.countEndOfFileRemoval(currentCtx) - maxEndOfFileRemovals - 1
	if tries < 0 {
		return nil
	}
	fix := endOfFileFixes[tries%len(endOfFileFixes)]
	return m.newSolution(actionInsert, fix.ctx, fix.kind, fix.ctx.String(), -1)
}

func (m *abstractParserErrorHandlerMethods) getResolution(currentCtx common.ParserRuleContext, nextToken build.TransientNode) *solution {
	m.logStart("getResolution", currentCtx, nextToken)
	bestMatch := m.seekMatchStart(currentCtx)
	m.validateSolution(bestMatch, currentCtx, nextToken)
	var sol *solution
	if bestMatch.matches > 0 {
		sol = bestMatch.solution
	}
	return sol
}

func (m *abstractParserErrorHandlerMethods) getFailSafeSolution(currentCtx common.ParserRuleContext, nextToken build.TransientNode) *solution {
	return &solution{
		Action:    actionRemove,
		Ctx:       currentCtx,
		TokenText: m.tokenReader.builder.Text(nextToken),
		TokenKind: nextToken.Kind(),
		Depth:     -1,
		nodes:     &solutionNodes{removedToken: m.ConsumeInvalidToken()},
	}
}

func (m *abstractParserErrorHandlerMethods) validateSolution(bestMatch *recoveryResult, currentCtx common.ParserRuleContext, nextToken build.TransientNode) {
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
	}
}

func (m *abstractParserErrorHandlerMethods) getCompletion(context common.ParserRuleContext, nextToken build.TransientNode) *solution {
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

func (m *abstractParserErrorHandlerMethods) ConsumeInvalidToken() (result build.TransientNode) {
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

func (m *abstractParserErrorHandlerMethods) handleMissingToken(fix *solution) build.TransientNode {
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

		if result == nil {
			// What the abandoned search has used is lost.
			m.stackUse = use
			m.stackUse.all = true
			continue
		}
		if m.hasFoundBestAlternative(result) {
			result = m.getFinalResult(currentMatches, result)
			m.logEnd("seekInAlternativesPaths", result, lookahead, currentDepth, currentMatches, alternativeRules, isEntryPoint)
			return result
		}
		if bestMatch == nil || isBetterMatch(result, bestMatch) {
			bestMatch = result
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

var (
	funcTypeOrDefOptionalReturns                   = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_RETURNS_KEYWORD, common.PARSER_RULE_CONTEXT_FUNC_BODY_OR_TYPE_DESC_RHS}
	funcBodyOrTypeDescRhs                          = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_FUNC_BODY, common.PARSER_RULE_CONTEXT_MODULE_LEVEL_AMBIGUOUS_FUNC_TYPE_DESC_RHS}
	funcDefOptionalReturns                         = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_RETURNS_KEYWORD, common.PARSER_RULE_CONTEXT_FUNC_BODY}
	methodDeclOptionalReturns                      = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_RETURNS_KEYWORD, common.PARSER_RULE_CONTEXT_SEMICOLON}
	funcBody                                       = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_FUNC_BODY_BLOCK, common.PARSER_RULE_CONTEXT_EXTERNAL_FUNC_BODY}
	externalFuncBodyOptionalAnnots                 = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ANNOTATIONS, common.PARSER_RULE_CONTEXT_EXTERNAL_KEYWORD}
	annonFuncOptionalReturns                       = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_RETURNS_KEYWORD, common.PARSER_RULE_CONTEXT_ANON_FUNC_BODY}
	anonFuncBody                                   = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_FUNC_BODY_BLOCK, common.PARSER_RULE_CONTEXT_EXPLICIT_ANON_FUNC_EXPR_BODY_START}
	funcTypeOptionalReturns                        = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_RETURNS_KEYWORD, common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC_END}
	funcTypeOrAnonFuncOptionalReturns              = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_RETURNS_KEYWORD, common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC_RHS_OR_ANON_FUNC_BODY}
	funcTypeDescRhsOrAnonFuncBody                  = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ANON_FUNC_BODY, common.PARSER_RULE_CONTEXT_STMT_LEVEL_AMBIGUOUS_FUNC_TYPE_DESC_RHS}
	workerNameRhs                                  = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_RETURNS_KEYWORD, common.PARSER_RULE_CONTEXT_BLOCK_STMT}
	statements                                     = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLOSE_BRACE, common.PARSER_RULE_CONTEXT_ASSIGNMENT_STMT, common.PARSER_RULE_CONTEXT_VAR_DECL_STMT, common.PARSER_RULE_CONTEXT_IF_BLOCK, common.PARSER_RULE_CONTEXT_WHILE_BLOCK, common.PARSER_RULE_CONTEXT_CALL_STMT, common.PARSER_RULE_CONTEXT_PANIC_STMT, common.PARSER_RULE_CONTEXT_CONTINUE_STATEMENT, common.PARSER_RULE_CONTEXT_BREAK_STATEMENT, common.PARSER_RULE_CONTEXT_RETURN_STMT, common.PARSER_RULE_CONTEXT_MATCH_STMT, common.PARSER_RULE_CONTEXT_EXPRESSION_STATEMENT, common.PARSER_RULE_CONTEXT_LOCK_STMT, common.PARSER_RULE_CONTEXT_NAMED_WORKER_DECL, common.PARSER_RULE_CONTEXT_FORK_STMT, common.PARSER_RULE_CONTEXT_FOREACH_STMT, common.PARSER_RULE_CONTEXT_XML_NAMESPACE_DECLARATION, common.PARSER_RULE_CONTEXT_TRANSACTION_STMT, common.PARSER_RULE_CONTEXT_RETRY_STMT, common.PARSER_RULE_CONTEXT_ROLLBACK_STMT, common.PARSER_RULE_CONTEXT_DO_BLOCK, common.PARSER_RULE_CONTEXT_FAIL_STATEMENT, common.PARSER_RULE_CONTEXT_BLOCK_STMT}
	assignmentStmtRhs                              = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ASSIGN_OP, common.PARSER_RULE_CONTEXT_COMPOUND_BINARY_OPERATOR}
	varDeclRhs                                     = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ASSIGN_OP, common.PARSER_RULE_CONTEXT_SEMICOLON}
	topLevelNode                                   = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_EOF, common.PARSER_RULE_CONTEXT_TOP_LEVEL_NODE_WITHOUT_METADATA, common.PARSER_RULE_CONTEXT_DOC_STRING, common.PARSER_RULE_CONTEXT_ANNOTATIONS}
	topLevelNodeWithoutMetadata                    = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_EOF, common.PARSER_RULE_CONTEXT_TOP_LEVEL_NODE_WITHOUT_MODIFIER, common.PARSER_RULE_CONTEXT_PUBLIC_KEYWORD}
	topLevelNodeWithoutModifier                    = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_EOF, common.PARSER_RULE_CONTEXT_FUNC_DEF, common.PARSER_RULE_CONTEXT_MODULE_VAR_DECL, common.PARSER_RULE_CONTEXT_MODULE_CLASS_DEFINITION, common.PARSER_RULE_CONTEXT_SERVICE_DECL, common.PARSER_RULE_CONTEXT_LISTENER_DECL, common.PARSER_RULE_CONTEXT_MODULE_TYPE_DEFINITION, common.PARSER_RULE_CONTEXT_CONSTANT_DECL, common.PARSER_RULE_CONTEXT_ANNOTATION_DECL, common.PARSER_RULE_CONTEXT_XML_NAMESPACE_DECLARATION, common.PARSER_RULE_CONTEXT_MODULE_ENUM_DECLARATION, common.PARSER_RULE_CONTEXT_IMPORT_DECL}
	funcDefStart                                   = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_FUNCTION_KEYWORD, common.PARSER_RULE_CONTEXT_FUNC_DEF_FIRST_QUALIFIER}
	funcDefWithoutFirstQualifier                   = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_FUNCTION_KEYWORD, common.PARSER_RULE_CONTEXT_FUNC_DEF_SECOND_QUALIFIER}
	typeOrVarName                                  = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_VARIABLE_NAME, common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TYPE_BINDING_PATTERN}
	fieldDescriptorRhs                             = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_SEMICOLON, common.PARSER_RULE_CONTEXT_QUESTION_MARK, common.PARSER_RULE_CONTEXT_ASSIGN_OP}
	fieldOrRestDesciptorRhs                        = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_VARIABLE_NAME, common.PARSER_RULE_CONTEXT_ELLIPSIS}
	recordBodyStart                                = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLOSED_RECORD_BODY_START, common.PARSER_RULE_CONTEXT_OPEN_BRACE}
	recordBodyEnd                                  = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLOSED_RECORD_BODY_END, common.PARSER_RULE_CONTEXT_CLOSE_BRACE}
	typeDescriptors                                = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_SIMPLE_TYPE_DESC_IDENTIFIER, common.PARSER_RULE_CONTEXT_TYPE_REFERENCE, common.PARSER_RULE_CONTEXT_SIMPLE_TYPE_DESCRIPTOR, common.PARSER_RULE_CONTEXT_OBJECT_TYPE_DESCRIPTOR, common.PARSER_RULE_CONTEXT_RECORD_TYPE_DESCRIPTOR, common.PARSER_RULE_CONTEXT_MAP_TYPE_DESCRIPTOR, common.PARSER_RULE_CONTEXT_PARAMETERIZED_TYPE, common.PARSER_RULE_CONTEXT_TUPLE_TYPE_DESC_START, common.PARSER_RULE_CONTEXT_STREAM_KEYWORD, common.PARSER_RULE_CONTEXT_TABLE_KEYWORD, common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC, common.PARSER_RULE_CONTEXT_CONSTANT_EXPRESSION, common.PARSER_RULE_CONTEXT_PARENTHESISED_TYPE_DESC_START}
	typeDescriptorWithoutIsolated                  = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC, common.PARSER_RULE_CONTEXT_OBJECT_TYPE_DESCRIPTOR}
	classDescriptor                                = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_TYPE_REFERENCE, common.PARSER_RULE_CONTEXT_STREAM_KEYWORD}
	recordFieldOrRecordEnd                         = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_RECORD_BODY_END, common.PARSER_RULE_CONTEXT_RECORD_FIELD}
	recordFieldStart                               = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_RECORD_FIELD, common.PARSER_RULE_CONTEXT_ASTERISK, common.PARSER_RULE_CONTEXT_ANNOTATIONS}
	recordFieldWithoutMetadata                     = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ASTERISK, common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_RECORD_FIELD}
	argStartOrArgListEnd                           = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ARG_LIST_END, common.PARSER_RULE_CONTEXT_ARG_START}
	argStart                                       = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_VARIABLE_NAME, common.PARSER_RULE_CONTEXT_ELLIPSIS, common.PARSER_RULE_CONTEXT_EXPRESSION}
	argEnd                                         = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ARG_LIST_END, common.PARSER_RULE_CONTEXT_COMMA}
	namedOrPositionalArgRhs                        = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ARG_END, common.PARSER_RULE_CONTEXT_ASSIGN_OP}
	optionalFieldInitializer                       = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ASSIGN_OP, common.PARSER_RULE_CONTEXT_SEMICOLON}
	onFailOptionalBindingPattern                   = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_BLOCK_STMT, common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TYPE_BINDING_PATTERN}
	groupingKeyListElement                         = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_VARIABLE_NAME, common.PARSER_RULE_CONTEXT_TYPE_DESC_BEFORE_IDENTIFIER_IN_GROUPING_KEY}
	groupingKeyListElementEnd                      = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_GROUP_BY_CLAUSE_END, common.PARSER_RULE_CONTEXT_COMMA}
	classMemberOrObjectMemberStart                 = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ASTERISK, common.PARSER_RULE_CONTEXT_OBJECT_FUNC_OR_FIELD, common.PARSER_RULE_CONTEXT_CLOSE_BRACE, common.PARSER_RULE_CONTEXT_DOC_STRING, common.PARSER_RULE_CONTEXT_ANNOTATIONS}
	objectConstructorMemberStart                   = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_OBJECT_FUNC_OR_FIELD, common.PARSER_RULE_CONTEXT_CLOSE_BRACE, common.PARSER_RULE_CONTEXT_DOC_STRING, common.PARSER_RULE_CONTEXT_ANNOTATIONS}
	classMemberOrObjectMemberWithoutMeta           = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_OBJECT_FUNC_OR_FIELD, common.PARSER_RULE_CONTEXT_ASTERISK, common.PARSER_RULE_CONTEXT_CLOSE_BRACE}
	objectConsMemberWithoutMeta                    = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_OBJECT_FUNC_OR_FIELD, common.PARSER_RULE_CONTEXT_CLOSE_BRACE}
	objectFuncOrField                              = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_OBJECT_FUNC_OR_FIELD_WITHOUT_VISIBILITY, common.PARSER_RULE_CONTEXT_OBJECT_MEMBER_VISIBILITY_QUAL}
	objectFuncOrFieldWithoutVisibility             = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_OBJECT_FIELD_START, common.PARSER_RULE_CONTEXT_OBJECT_METHOD_START}
	objectFieldQualifier                           = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_TYPE_DESC_BEFORE_IDENTIFIER, common.PARSER_RULE_CONTEXT_FINAL_KEYWORD}
	objectMethodStart                              = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_FUNC_DEF, common.PARSER_RULE_CONTEXT_OBJECT_METHOD_FIRST_QUALIFIER}
	objectMethodWithoutFirstQualifier              = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_FUNC_DEF, common.PARSER_RULE_CONTEXT_OBJECT_METHOD_SECOND_QUALIFIER}
	objectMethodWithoutSecondQualifier             = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_FUNC_DEF, common.PARSER_RULE_CONTEXT_OBJECT_METHOD_THIRD_QUALIFIER}
	objectMethodWithoutThirdQualifier              = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_FUNC_DEF, common.PARSER_RULE_CONTEXT_OBJECT_METHOD_FOURTH_QUALIFIER}
	objectTypeStart                                = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_OBJECT_KEYWORD, common.PARSER_RULE_CONTEXT_FIRST_OBJECT_TYPE_QUALIFIER}
	objectTypeWithoutFirstQualifier                = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_OBJECT_KEYWORD, common.PARSER_RULE_CONTEXT_SECOND_OBJECT_TYPE_QUALIFIER}
	objectConstructorStart                         = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_OBJECT_KEYWORD, common.PARSER_RULE_CONTEXT_FIRST_OBJECT_CONS_QUALIFIER}
	objectConsWithoutFirstQualifier                = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_OBJECT_KEYWORD, common.PARSER_RULE_CONTEXT_SECOND_OBJECT_CONS_QUALIFIER}
	objectConstructorRhs                           = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_OPEN_BRACE, common.PARSER_RULE_CONTEXT_TYPE_REFERENCE}
	elseBody                                       = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_IF_BLOCK, common.PARSER_RULE_CONTEXT_OPEN_BRACE}
	elseBlock                                      = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ELSE_KEYWORD, common.PARSER_RULE_CONTEXT_STATEMENT}
	callStatement                                  = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CHECKING_KEYWORD, common.PARSER_RULE_CONTEXT_VARIABLE_REF, common.PARSER_RULE_CONTEXT_EXPRESSION}
	importPrefixDecl                               = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_AS_KEYWORD, common.PARSER_RULE_CONTEXT_SEMICOLON}
	importDeclOrgOrModuleNameRhs                   = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_SLASH, common.PARSER_RULE_CONTEXT_AFTER_IMPORT_MODULE_NAME}
	afterImportModuleName                          = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_AS_KEYWORD, common.PARSER_RULE_CONTEXT_DOT, common.PARSER_RULE_CONTEXT_SEMICOLON}
	returnRhs                                      = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_SEMICOLON, common.PARSER_RULE_CONTEXT_EXPRESSION}
	expressionStart                                = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_BASIC_LITERAL, common.PARSER_RULE_CONTEXT_NIL_LITERAL, common.PARSER_RULE_CONTEXT_VARIABLE_REF, common.PARSER_RULE_CONTEXT_ACCESS_EXPRESSION, common.PARSER_RULE_CONTEXT_TYPE_CAST, common.PARSER_RULE_CONTEXT_BRACED_EXPRESSION, common.PARSER_RULE_CONTEXT_TABLE_CONSTRUCTOR_OR_QUERY_EXPRESSION, common.PARSER_RULE_CONTEXT_LIST_CONSTRUCTOR, common.PARSER_RULE_CONTEXT_LET_EXPRESSION, common.PARSER_RULE_CONTEXT_TEMPLATE_START, common.PARSER_RULE_CONTEXT_XML_KEYWORD, common.PARSER_RULE_CONTEXT_STRING_KEYWORD, common.PARSER_RULE_CONTEXT_BASE16_KEYWORD, common.PARSER_RULE_CONTEXT_BASE64_KEYWORD, common.PARSER_RULE_CONTEXT_ANON_FUNC_EXPRESSION, common.PARSER_RULE_CONTEXT_ERROR_KEYWORD, common.PARSER_RULE_CONTEXT_NEW_KEYWORD, common.PARSER_RULE_CONTEXT_START_KEYWORD, common.PARSER_RULE_CONTEXT_FLUSH_KEYWORD, common.PARSER_RULE_CONTEXT_LEFT_ARROW_TOKEN, common.PARSER_RULE_CONTEXT_WAIT_KEYWORD, common.PARSER_RULE_CONTEXT_COMMIT_KEYWORD, common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR, common.PARSER_RULE_CONTEXT_ERROR_CONSTRUCTOR, common.PARSER_RULE_CONTEXT_TRANSACTIONAL_KEYWORD, common.PARSER_RULE_CONTEXT_TYPEOF_EXPRESSION, common.PARSER_RULE_CONTEXT_TRAP_KEYWORD, common.PARSER_RULE_CONTEXT_UNARY_EXPRESSION, common.PARSER_RULE_CONTEXT_CHECKING_KEYWORD, common.PARSER_RULE_CONTEXT_MAPPING_CONSTRUCTOR, common.PARSER_RULE_CONTEXT_RE_KEYWORD, common.PARSER_RULE_CONTEXT_NATURAL_EXPRESSION}
	firstMappingFieldStart                         = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_MAPPING_FIELD, common.PARSER_RULE_CONTEXT_CLOSE_BRACE}
	mappingFieldStart                              = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_SPECIFIC_FIELD, common.PARSER_RULE_CONTEXT_ELLIPSIS, common.PARSER_RULE_CONTEXT_COMPUTED_FIELD_NAME, common.PARSER_RULE_CONTEXT_READONLY_KEYWORD}
	specificField                                  = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_MAPPING_FIELD_NAME, common.PARSER_RULE_CONTEXT_STRING_LITERAL_TOKEN}
	specificFieldRhs                               = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_COLON, common.PARSER_RULE_CONTEXT_MAPPING_FIELD_END}
	mappingFieldEnd                                = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLOSE_BRACE, common.PARSER_RULE_CONTEXT_COMMA}
	constDeclRhs                                   = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_TYPE_NAME_OR_VAR_NAME, common.PARSER_RULE_CONTEXT_ASSIGN_OP}
	arrayLength                                    = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLOSE_BRACKET, common.PARSER_RULE_CONTEXT_DECIMAL_INTEGER_LITERAL_TOKEN, common.PARSER_RULE_CONTEXT_HEX_INTEGER_LITERAL_TOKEN, common.PARSER_RULE_CONTEXT_ASTERISK, common.PARSER_RULE_CONTEXT_VARIABLE_REF}
	paramList                                      = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS, common.PARSER_RULE_CONTEXT_REQUIRED_PARAM}
	parameterStart                                 = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_PARAMETER_START_WITHOUT_ANNOTATION, common.PARSER_RULE_CONTEXT_ANNOTATIONS}
	parameterStartWithoutAnnotation                = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_PARAM, common.PARSER_RULE_CONTEXT_ASTERISK}
	requiredParamNameRhs                           = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_PARAM_END, common.PARSER_RULE_CONTEXT_ASSIGN_OP}
	paramEnd                                       = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_COMMA, common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS}
	stmtStartWithExprRhs                           = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_SEMICOLON, common.PARSER_RULE_CONTEXT_ASSIGN_OP, common.PARSER_RULE_CONTEXT_RIGHT_ARROW, common.PARSER_RULE_CONTEXT_COMPOUND_BINARY_OPERATOR}
	exprStmtRhs                                    = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_SEMICOLON, common.PARSER_RULE_CONTEXT_ASSIGN_OP, common.PARSER_RULE_CONTEXT_RIGHT_ARROW, common.PARSER_RULE_CONTEXT_COMPOUND_BINARY_OPERATOR}
	expressionStatementStart                       = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CHECKING_KEYWORD, common.PARSER_RULE_CONTEXT_OPEN_PARENTHESIS, common.PARSER_RULE_CONTEXT_START_KEYWORD, common.PARSER_RULE_CONTEXT_FLUSH_KEYWORD}
	annotDeclOptionalType                          = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ANNOTATION_TAG, common.PARSER_RULE_CONTEXT_TYPE_DESC_BEFORE_IDENTIFIER}
	constDeclType                                  = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_TYPE_DESC_BEFORE_IDENTIFIER, common.PARSER_RULE_CONTEXT_VARIABLE_NAME}
	annotDeclRhs                                   = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ANNOTATION_TAG, common.PARSER_RULE_CONTEXT_ON_KEYWORD, common.PARSER_RULE_CONTEXT_SEMICOLON}
	annotOptionalAttachPoints                      = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ON_KEYWORD, common.PARSER_RULE_CONTEXT_SEMICOLON}
	attachPoint                                    = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_SOURCE_KEYWORD, common.PARSER_RULE_CONTEXT_ATTACH_POINT_IDENT}
	attachPointIdent                               = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_SINGLE_KEYWORD_ATTACH_POINT_IDENT, common.PARSER_RULE_CONTEXT_OBJECT_IDENT, common.PARSER_RULE_CONTEXT_SERVICE_IDENT, common.PARSER_RULE_CONTEXT_RECORD_IDENT}
	serviceIdentRhs                                = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_REMOTE_IDENT, common.PARSER_RULE_CONTEXT_ATTACH_POINT_END}
	attachPointEnd                                 = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_COMMA, common.PARSER_RULE_CONTEXT_SEMICOLON}
	xmlNamespacePrefixDecl                         = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_AS_KEYWORD, common.PARSER_RULE_CONTEXT_SEMICOLON}
	constantExpression                             = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_BASIC_LITERAL, common.PARSER_RULE_CONTEXT_VARIABLE_REF, common.PARSER_RULE_CONTEXT_PLUS_TOKEN, common.PARSER_RULE_CONTEXT_MINUS_TOKEN, common.PARSER_RULE_CONTEXT_NIL_LITERAL}
	listConstructorFirstMember                     = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLOSE_BRACKET, common.PARSER_RULE_CONTEXT_LIST_CONSTRUCTOR_MEMBER}
	listConstructorMember                          = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_EXPRESSION, common.PARSER_RULE_CONTEXT_ELLIPSIS}
	typeCastParam                                  = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_ANGLE_BRACKETS, common.PARSER_RULE_CONTEXT_ANNOTATIONS}
	typeCastParamRhs                               = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_ANGLE_BRACKETS, common.PARSER_RULE_CONTEXT_GT}
	tableKeywordRhs                                = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_KEY_SPECIFIER, common.PARSER_RULE_CONTEXT_TABLE_CONSTRUCTOR}
	rowListRhs                                     = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLOSE_BRACKET, common.PARSER_RULE_CONTEXT_MAPPING_CONSTRUCTOR}
	tableRowEnd                                    = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_COMMA, common.PARSER_RULE_CONTEXT_CLOSE_BRACKET}
	keySpecifierRhs                                = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS, common.PARSER_RULE_CONTEXT_VARIABLE_NAME}
	tableKeyRhs                                    = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_COMMA, common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS}
	letVarDeclStart                                = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TYPE_BINDING_PATTERN, common.PARSER_RULE_CONTEXT_ANNOTATIONS}
	streamTypeFirstParamRhs                        = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_COMMA, common.PARSER_RULE_CONTEXT_GT}
	templateMember                                 = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_TEMPLATE_STRING, common.PARSER_RULE_CONTEXT_INTERPOLATION_START_TOKEN, common.PARSER_RULE_CONTEXT_TEMPLATE_END}
	templateStringRhs                              = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_INTERPOLATION_START_TOKEN, common.PARSER_RULE_CONTEXT_TEMPLATE_END}
	keyConstraintsRhs                              = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_OPEN_PARENTHESIS, common.PARSER_RULE_CONTEXT_LT}
	functionKeywordRhs                             = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_FUNC_NAME, common.PARSER_RULE_CONTEXT_FUNC_TYPE_FUNC_KEYWORD_RHS}
	funcTypeFuncKeywordRhsStart                    = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC_END, common.PARSER_RULE_CONTEXT_OPEN_PARENTHESIS}
	typeDescRhs                                    = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_END_OF_TYPE_DESC, common.PARSER_RULE_CONTEXT_ARRAY_TYPE_DESCRIPTOR, common.PARSER_RULE_CONTEXT_OPTIONAL_TYPE_DESCRIPTOR, common.PARSER_RULE_CONTEXT_PIPE, common.PARSER_RULE_CONTEXT_BITWISE_AND_OPERATOR}
	tableTypeDescRhs                               = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_KEY_KEYWORD, common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS}
	newKeywordRhs                                  = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ARG_LIST_OPEN_PAREN, common.PARSER_RULE_CONTEXT_CLASS_DESCRIPTOR_IN_NEW_EXPR, common.PARSER_RULE_CONTEXT_EXPRESSION_RHS}
	tableConstructorOrQueryStart                   = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_TABLE_KEYWORD, common.PARSER_RULE_CONTEXT_STREAM_KEYWORD, common.PARSER_RULE_CONTEXT_QUERY_EXPRESSION, common.PARSER_RULE_CONTEXT_MAP_KEYWORD}
	tableConstructorOrQueryRhs                     = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_TABLE_CONSTRUCTOR, common.PARSER_RULE_CONTEXT_QUERY_EXPRESSION}
	queryPipelineRhs                               = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_QUERY_EXPRESSION_RHS, common.PARSER_RULE_CONTEXT_INTERMEDIATE_CLAUSE, common.PARSER_RULE_CONTEXT_QUERY_ACTION_RHS}
	intermediateClauseStart                        = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_WHERE_CLAUSE, common.PARSER_RULE_CONTEXT_FROM_CLAUSE, common.PARSER_RULE_CONTEXT_LET_CLAUSE, common.PARSER_RULE_CONTEXT_JOIN_CLAUSE, common.PARSER_RULE_CONTEXT_ORDER_BY_CLAUSE, common.PARSER_RULE_CONTEXT_LIMIT_CLAUSE, common.PARSER_RULE_CONTEXT_GROUP_BY_CLAUSE}
	resultClause                                   = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_SELECT_CLAUSE, common.PARSER_RULE_CONTEXT_COLLECT_CLAUSE}
	bracedExprOrAnonFuncParamRhs                   = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS, common.PARSER_RULE_CONTEXT_COMMA}
	annotationRefRhs                               = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ANNOTATION_END, common.PARSER_RULE_CONTEXT_MAPPING_CONSTRUCTOR}
	inferParamEndOrParenthesisEnd                  = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS, common.PARSER_RULE_CONTEXT_EXPR_FUNC_BODY_START}
	optionalPeerWorker                             = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_PEER_WORKER_NAME, common.PARSER_RULE_CONTEXT_EXPRESSION_RHS}
	typeDescInTupleRhs                             = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLOSE_BRACKET, common.PARSER_RULE_CONTEXT_COMMA, common.PARSER_RULE_CONTEXT_ELLIPSIS}
	tupleTypeMemberRhs                             = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLOSE_BRACKET, common.PARSER_RULE_CONTEXT_COMMA}
	listConstructorMemberEnd                       = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLOSE_BRACKET, common.PARSER_RULE_CONTEXT_COMMA}
	nilOrParenthesisedTypeDescRhs                  = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS, common.PARSER_RULE_CONTEXT_TYPE_DESCRIPTOR}
	bindingPattern                                 = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_BINDING_PATTERN_STARTING_IDENTIFIER, common.PARSER_RULE_CONTEXT_MAPPING_BINDING_PATTERN, common.PARSER_RULE_CONTEXT_LIST_BINDING_PATTERN, common.PARSER_RULE_CONTEXT_ERROR_BINDING_PATTERN}
	listBindingPatternsStart                       = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_LIST_BINDING_PATTERN_MEMBER, common.PARSER_RULE_CONTEXT_CLOSE_BRACKET}
	listBindingPatternContents                     = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_BINDING_PATTERN, common.PARSER_RULE_CONTEXT_REST_BINDING_PATTERN}
	listBindingPatternMemberEnd                    = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLOSE_BRACKET, common.PARSER_RULE_CONTEXT_COMMA}
	mappingBindingPatternMember                    = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_REST_BINDING_PATTERN, common.PARSER_RULE_CONTEXT_FIELD_BINDING_PATTERN}
	mappingBindingPatternEnd                       = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_COMMA, common.PARSER_RULE_CONTEXT_CLOSE_BRACE}
	fieldBindingPatternEnd                         = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_COMMA, common.PARSER_RULE_CONTEXT_COLON, common.PARSER_RULE_CONTEXT_CLOSE_BRACE}
	errorBindingPatternErrorKeywordRhs             = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_OPEN_PARENTHESIS, common.PARSER_RULE_CONTEXT_TYPE_REFERENCE}
	errorArgListBindingPatternStart                = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_SIMPLE_BINDING_PATTERN, common.PARSER_RULE_CONTEXT_ERROR_FIELD_BINDING_PATTERN, common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS}
	errorMessageBindingPatternEnd                  = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ERROR_MESSAGE_BINDING_PATTERN_END_COMMA, common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS}
	errorMessageBindingPatternRhs                  = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ERROR_CAUSE_SIMPLE_BINDING_PATTERN, common.PARSER_RULE_CONTEXT_ERROR_BINDING_PATTERN, common.PARSER_RULE_CONTEXT_ERROR_FIELD_BINDING_PATTERN}
	errorFieldBindingPattern                       = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_NAMED_ARG_BINDING_PATTERN, common.PARSER_RULE_CONTEXT_REST_BINDING_PATTERN}
	errorFieldBindingPatternEnd                    = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS, common.PARSER_RULE_CONTEXT_COMMA}
	remoteOrResourceCallOrAsyncSendRhs             = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_DEFAULT_WORKER_NAME_IN_ASYNC_SEND, common.PARSER_RULE_CONTEXT_RESOURCE_METHOD_CALL_SLASH_TOKEN, common.PARSER_RULE_CONTEXT_PEER_WORKER_NAME, common.PARSER_RULE_CONTEXT_METHOD_NAME}
	remoteCallOrAsyncSendEnd                       = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ARG_LIST_OPEN_PAREN, common.PARSER_RULE_CONTEXT_SEMICOLON}
	receiveWorkers                                 = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_SINGLE_OR_ALTERNATE_WORKER, common.PARSER_RULE_CONTEXT_MULTI_RECEIVE_WORKERS}
	singleOrAlternateWorkerSeparator               = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_SINGLE_OR_ALTERNATE_WORKER_END, common.PARSER_RULE_CONTEXT_PIPE}
	receiveField                                   = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_PEER_WORKER_NAME, common.PARSER_RULE_CONTEXT_RECEIVE_FIELD_NAME}
	receiveFieldEnd                                = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLOSE_BRACE, common.PARSER_RULE_CONTEXT_COMMA}
	waitKeywordRhs                                 = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_MULTI_WAIT_FIELDS, common.PARSER_RULE_CONTEXT_ALTERNATE_WAIT_EXPRS}
	waitFieldNameRhs                               = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_COLON, common.PARSER_RULE_CONTEXT_WAIT_FIELD_END}
	waitFieldEnd                                   = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLOSE_BRACE, common.PARSER_RULE_CONTEXT_COMMA}
	waitFutureExprEnd                              = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ALTERNATE_WAIT_EXPR_LIST_END, common.PARSER_RULE_CONTEXT_PIPE}
	enumMemberStart                                = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ENUM_MEMBER_NAME, common.PARSER_RULE_CONTEXT_DOC_STRING, common.PARSER_RULE_CONTEXT_ANNOTATIONS}
	enumMemberRhs                                  = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ASSIGN_OP, common.PARSER_RULE_CONTEXT_ENUM_MEMBER_END}
	enumMemberEnd                                  = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_COMMA, common.PARSER_RULE_CONTEXT_CLOSE_BRACE}
	memberAccessKeyExprEnd                         = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_COMMA, common.PARSER_RULE_CONTEXT_CLOSE_BRACKET}
	rollbackRhs                                    = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_SEMICOLON, common.PARSER_RULE_CONTEXT_EXPRESSION}
	retryKeywordRhs                                = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_LT, common.PARSER_RULE_CONTEXT_RETRY_TYPE_PARAM_RHS}
	retryTypeParamRhs                              = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ARG_LIST_OPEN_PAREN, common.PARSER_RULE_CONTEXT_RETRY_BODY}
	retryBody                                      = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_BLOCK_STMT, common.PARSER_RULE_CONTEXT_TRANSACTION_STMT}
	listBpOrTupleTypeMember                        = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_TYPE_DESCRIPTOR, common.PARSER_RULE_CONTEXT_LIST_BINDING_PATTERN_MEMBER}
	listBpOrTupleTypeDescRhs                       = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ASSIGN_OP, common.PARSER_RULE_CONTEXT_VARIABLE_NAME}
	bracketedListMemberEnd                         = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_COMMA, common.PARSER_RULE_CONTEXT_CLOSE_BRACKET}
	bracketedListMember                            = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_EXPRESSION, common.PARSER_RULE_CONTEXT_BINDING_PATTERN}
	listBindingMemberOrArrayLength                 = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLOSE_BRACKET, common.PARSER_RULE_CONTEXT_BINDING_PATTERN, common.PARSER_RULE_CONTEXT_ARRAY_LENGTH_START}
	bracketedListRhs                               = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ASSIGN_OP, common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS_OR_BP_RHS, common.PARSER_RULE_CONTEXT_EXPRESSION_RHS}
	bindingPatternOrVarRefRhs                      = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_VARIABLE_REF_RHS, common.PARSER_RULE_CONTEXT_ASSIGN_OP, common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS_OR_BP_RHS}
	typeDescRhsOrBpRhs                             = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS_IN_TYPED_BP, common.PARSER_RULE_CONTEXT_LIST_BINDING_PATTERN_RHS}
	xmlNavigateExpr                                = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_XML_FILTER_EXPR, common.PARSER_RULE_CONTEXT_XML_STEP_EXPR}
	xmlNamePatternRhs                              = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_GT, common.PARSER_RULE_CONTEXT_PIPE}
	xmlAtomicNamePatternStart                      = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ASTERISK, common.PARSER_RULE_CONTEXT_XML_ATOMIC_NAME_IDENTIFIER}
	xmlAtomicNameIdentifierRhs                     = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ASTERISK, common.PARSER_RULE_CONTEXT_IDENTIFIER}
	xmlStepStart                                   = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_SLASH_ASTERISK_TOKEN, common.PARSER_RULE_CONTEXT_DOUBLE_SLASH_DOUBLE_ASTERISK_LT_TOKEN, common.PARSER_RULE_CONTEXT_SLASH_LT_TOKEN}
	xmlStepExtend                                  = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_XML_STEP_EXTEND_END, common.PARSER_RULE_CONTEXT_DOT, common.PARSER_RULE_CONTEXT_DOT_LT_TOKEN, common.PARSER_RULE_CONTEXT_MEMBER_ACCESS_KEY_EXPR}
	xmlStepStartEnd                                = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_EXPRESSION_RHS, common.PARSER_RULE_CONTEXT_XML_STEP_EXTENDS}
	matchPatternListMemberRhs                      = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_MATCH_PATTERN_END, common.PARSER_RULE_CONTEXT_PIPE}
	optionalMatchGuard                             = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_RIGHT_DOUBLE_ARROW, common.PARSER_RULE_CONTEXT_IF_KEYWORD}
	matchPatternStart                              = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CONSTANT_EXPRESSION, common.PARSER_RULE_CONTEXT_VAR_KEYWORD, common.PARSER_RULE_CONTEXT_MAPPING_MATCH_PATTERN, common.PARSER_RULE_CONTEXT_LIST_MATCH_PATTERN, common.PARSER_RULE_CONTEXT_ERROR_MATCH_PATTERN}
	listMatchPatternsStart                         = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_LIST_MATCH_PATTERN_MEMBER, common.PARSER_RULE_CONTEXT_CLOSE_BRACKET}
	listMatchPatternMember                         = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_MATCH_PATTERN_START, common.PARSER_RULE_CONTEXT_REST_MATCH_PATTERN}
	listMatchPatternMemberRhs                      = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_COMMA, common.PARSER_RULE_CONTEXT_CLOSE_BRACKET}
	fieldMatchPatternsStart                        = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_FIELD_MATCH_PATTERN_MEMBER, common.PARSER_RULE_CONTEXT_CLOSE_BRACE}
	fieldMatchPatternMember                        = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_VARIABLE_NAME, common.PARSER_RULE_CONTEXT_REST_MATCH_PATTERN}
	fieldMatchPatternMemberRhs                     = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_COMMA, common.PARSER_RULE_CONTEXT_CLOSE_BRACE}
	errorMatchPatternOrConstPattern                = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_OPEN_PARENTHESIS, common.PARSER_RULE_CONTEXT_MATCH_PATTERN_RHS}
	errorMatchPatternErrorKeywordRhs               = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_OPEN_PARENTHESIS, common.PARSER_RULE_CONTEXT_TYPE_REFERENCE}
	errorArgListMatchPatternStart                  = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CONSTANT_EXPRESSION, common.PARSER_RULE_CONTEXT_VAR_KEYWORD, common.PARSER_RULE_CONTEXT_ERROR_FIELD_MATCH_PATTERN, common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS}
	errorMessageMatchPatternEnd                    = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ERROR_MESSAGE_MATCH_PATTERN_END_COMMA, common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS}
	errorMessageMatchPatternRhs                    = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ERROR_CAUSE_MATCH_PATTERN, common.PARSER_RULE_CONTEXT_ERROR_MATCH_PATTERN, common.PARSER_RULE_CONTEXT_ERROR_FIELD_MATCH_PATTERN}
	errorFieldMatchPattern                         = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_NAMED_ARG_MATCH_PATTERN, common.PARSER_RULE_CONTEXT_REST_MATCH_PATTERN}
	errorFieldMatchPatternRhs                      = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_COMMA, common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS}
	namedArgMatchPatternRhs                        = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_NAMED_ARG_MATCH_PATTERN, common.PARSER_RULE_CONTEXT_REST_MATCH_PATTERN}
	orderKeyListEnd                                = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ORDER_CLAUSE_END, common.PARSER_RULE_CONTEXT_COMMA}
	listBpOrListConstructorMember                  = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_LIST_BINDING_PATTERN_MEMBER, common.PARSER_RULE_CONTEXT_LIST_CONSTRUCTOR_FIRST_MEMBER}
	tupleTypeDescOrListConstMember                 = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_TYPE_DESCRIPTOR, common.PARSER_RULE_CONTEXT_LIST_CONSTRUCTOR_FIRST_MEMBER}
	joinClauseStart                                = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_JOIN_KEYWORD, common.PARSER_RULE_CONTEXT_OUTER_KEYWORD}
	mappingBpOrMappingConstructorMember            = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_MAPPING_BINDING_PATTERN_MEMBER, common.PARSER_RULE_CONTEXT_MAPPING_FIELD}
	listenersListEnd                               = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_BLOCK, common.PARSER_RULE_CONTEXT_COMMA}
	funcTypeDescStart                              = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_FUNCTION_KEYWORD, common.PARSER_RULE_CONTEXT_FUNC_TYPE_FIRST_QUALIFIER}
	funcTypeDescStartWithoutFirstQual              = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_FUNCTION_KEYWORD, common.PARSER_RULE_CONTEXT_FUNC_TYPE_SECOND_QUALIFIER}
	moduleClassDefinitionStart                     = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLASS_KEYWORD, common.PARSER_RULE_CONTEXT_FIRST_CLASS_TYPE_QUALIFIER}
	classDefWithoutFirstQualifier                  = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLASS_KEYWORD, common.PARSER_RULE_CONTEXT_SECOND_CLASS_TYPE_QUALIFIER}
	classDefWithoutSecondQualifier                 = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLASS_KEYWORD, common.PARSER_RULE_CONTEXT_THIRD_CLASS_TYPE_QUALIFIER}
	classDefWithoutThirdQualifier                  = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLASS_KEYWORD, common.PARSER_RULE_CONTEXT_FOURTH_CLASS_TYPE_QUALIFIER}
	regularCompoundStmtRhs                         = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_STATEMENT, common.PARSER_RULE_CONTEXT_ON_FAIL_CLAUSE}
	namedWorkerDeclStart                           = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_WORKER_KEYWORD, common.PARSER_RULE_CONTEXT_TRANSACTIONAL_KEYWORD}
	serviceDeclStart                               = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_SERVICE_KEYWORD, common.PARSER_RULE_CONTEXT_SERVICE_DECL_QUALIFIER}
	optionalServiceDeclType                        = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_SERVICE, common.PARSER_RULE_CONTEXT_OPTIONAL_ABSOLUTE_PATH}
	optionalAbsolutePath                           = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ABSOLUTE_RESOURCE_PATH, common.PARSER_RULE_CONTEXT_STRING_LITERAL_TOKEN, common.PARSER_RULE_CONTEXT_ON_KEYWORD}
	absoluteResourcePathStart                      = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_SLASH, common.PARSER_RULE_CONTEXT_ABSOLUTE_PATH_SINGLE_SLASH}
	absoluteResourcePathEnd                        = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_SLASH, common.PARSER_RULE_CONTEXT_SERVICE_DECL_RHS}
	serviceDeclOrVarDecl                           = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_OPTIONAL_ABSOLUTE_PATH, common.PARSER_RULE_CONTEXT_SERVICE_VAR_DECL_RHS}
	optionalRelativePath                           = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_OPEN_PARENTHESIS, common.PARSER_RULE_CONTEXT_RELATIVE_RESOURCE_PATH}
	funcDefOrTypeDescRhs                           = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_OPEN_PARENTHESIS, common.PARSER_RULE_CONTEXT_RELATIVE_RESOURCE_PATH, common.PARSER_RULE_CONTEXT_SEMICOLON, common.PARSER_RULE_CONTEXT_ASSIGN_OP}
	relativeResourcePathStart                      = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_DOT, common.PARSER_RULE_CONTEXT_RESOURCE_PATH_SEGMENT}
	resourcePathSegment                            = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_PATH_SEGMENT_IDENT, common.PARSER_RULE_CONTEXT_RESOURCE_PATH_PARAM}
	pathParamOptionalAnnots                        = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_PATH_PARAM, common.PARSER_RULE_CONTEXT_ANNOTATIONS}
	pathParamEllipsis                              = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_OPTIONAL_PATH_PARAM_NAME, common.PARSER_RULE_CONTEXT_ELLIPSIS}
	optionalPathParamName                          = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_VARIABLE_NAME, common.PARSER_RULE_CONTEXT_CLOSE_BRACKET}
	relativeResourcePathEnd                        = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_RESOURCE_ACCESSOR_DEF_OR_DECL_RHS, common.PARSER_RULE_CONTEXT_SLASH}
	configVarDeclRhs                               = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_EXPRESSION, common.PARSER_RULE_CONTEXT_QUESTION_MARK}
	errorConstructorRhs                            = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ARG_LIST_OPEN_PAREN, common.PARSER_RULE_CONTEXT_TYPE_REFERENCE}
	optionalTypeParameter                          = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_LT, common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS}
	mapTypeOrTypeRef                               = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_COLON, common.PARSER_RULE_CONTEXT_LT}
	objectTypeOrTypeRef                            = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_COLON, common.PARSER_RULE_CONTEXT_OBJECT_TYPE_OBJECT_KEYWORD_RHS}
	streamTypeOrTypeRef                            = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_COLON, common.PARSER_RULE_CONTEXT_LT}
	tableTypeOrTypeRef                             = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_COLON, common.PARSER_RULE_CONTEXT_ROW_TYPE_PARAM}
	parameterizedTypeOrTypeRef                     = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_COLON, common.PARSER_RULE_CONTEXT_OPTIONAL_TYPE_PARAMETER}
	typeDescRhsOrTypeRef                           = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_COLON, common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS}
	transactionStmtRhsOrTypeRef                    = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_TYPE_REF_COLON, common.PARSER_RULE_CONTEXT_TRANSACTION_STMT_TRANSACTION_KEYWORD_RHS}
	tableConsOrQueryExprOrVarRef                   = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_VAR_REF_COLON, common.PARSER_RULE_CONTEXT_EXPRESSION_START_TABLE_KEYWORD_RHS}
	queryExprOrVarRef                              = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_VAR_REF_COLON, common.PARSER_RULE_CONTEXT_QUERY_CONSTRUCT_TYPE_RHS}
	errorConsExprOrVarRef                          = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_VAR_REF_COLON, common.PARSER_RULE_CONTEXT_ERROR_CONS_ERROR_KEYWORD_RHS}
	qualifiedIdentifier                            = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_QUALIFIED_IDENTIFIER_START_IDENTIFIER, common.PARSER_RULE_CONTEXT_QUALIFIED_IDENTIFIER_PREDECLARED_PREFIX}
	moduleVarDeclStart                             = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_VAR_DECL_STMT, common.PARSER_RULE_CONTEXT_MODULE_VAR_FIRST_QUAL}
	moduleVarWithoutFirstQual                      = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_VAR_DECL_STMT, common.PARSER_RULE_CONTEXT_MODULE_VAR_SECOND_QUAL}
	moduleVarWithoutSecondQual                     = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_VAR_DECL_STMT, common.PARSER_RULE_CONTEXT_MODULE_VAR_THIRD_QUAL}
	exprStartOrInferredTypedescDefaultStart        = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_EXPRESSION, common.PARSER_RULE_CONTEXT_INFERRED_TYPEDESC_DEFAULT_START_LT}
	typeCastParamStartOrInferredTypedescDefaultEnd = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_TYPE_CAST_PARAM_START, common.PARSER_RULE_CONTEXT_INFERRED_TYPEDESC_DEFAULT_END_GT}
	endOfParamsOrNextParamStart                    = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS, common.PARSER_RULE_CONTEXT_COMMA}
	paramStart                                     = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_PARAM, common.PARSER_RULE_CONTEXT_ANNOTATIONS}
	paramRhs                                       = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_VARIABLE_NAME, common.PARSER_RULE_CONTEXT_REST_PARAM_RHS}
	funcTypeParamRhs                               = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_PARAM_END, common.PARSER_RULE_CONTEXT_PARAM_RHS}
	annotationDeclStart                            = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ANNOTATION_KEYWORD, common.PARSER_RULE_CONTEXT_CONST_KEYWORD}
	optionalResourceAccessPath                     = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_RESOURCE_ACCESS_PATH_SEGMENT, common.PARSER_RULE_CONTEXT_OPTIONAL_RESOURCE_ACCESS_METHOD}
	resourceAccessPathSegment                      = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_IDENTIFIER, common.PARSER_RULE_CONTEXT_OPEN_BRACKET}
	computedSegmentOrRestSegment                   = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_EXPRESSION, common.PARSER_RULE_CONTEXT_ELLIPSIS}
	resourceAccessSegmentRhs                       = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_SLASH, common.PARSER_RULE_CONTEXT_OPTIONAL_RESOURCE_ACCESS_METHOD}
	optionalResourceAccessMethod                   = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_DOT, common.PARSER_RULE_CONTEXT_OPTIONAL_RESOURCE_ACCESS_ACTION_ARG_LIST}
	optionalResourceAccessActionArgList            = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ARG_LIST_OPEN_PAREN, common.PARSER_RULE_CONTEXT_ACTION_END}
	optionalTopLevelSemicolon                      = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_TOP_LEVEL_NODE, common.PARSER_RULE_CONTEXT_SEMICOLON}
	tupleMember                                    = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ANNOTATIONS, common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TUPLE}
	naturalExpressionStart                         = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_NATURAL_KEYWORD, common.PARSER_RULE_CONTEXT_CONST_KEYWORD}
	optionalParenthesizedArgList                   = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ARG_LIST_OPEN_PAREN, common.PARSER_RULE_CONTEXT_OPEN_BRACE}
)

func newBallerinaParserErrorHandlerFromTokenReader(tokenReader *tokenReader) *ballerinaParserErrorHandler {
	b := &ballerinaParserErrorHandler{}
	b.abstractParserErrorHandlerBase = newAbstractParserErrorHandlerBase(tokenReader)
	b.Self = b
	return b
}

func (b *ballerinaParserErrorHandler) isEndOfObjectTypeNode(nextLookahead int) bool {
	nextToken := b.tokenReader.PeekN(nextLookahead)
	switch nextToken.Kind() {
	case cst.CLOSE_BRACE_TOKEN,
		cst.EOF_TOKEN,
		cst.CLOSE_BRACE_PIPE_TOKEN,
		cst.TYPE_KEYWORD,
		cst.SERVICE_KEYWORD:
		return true
	default:
		nextNextToken := b.tokenReader.PeekN(nextLookahead + 1)
		switch nextNextToken.Kind() {
		case cst.CLOSE_BRACE_TOKEN,
			cst.EOF_TOKEN,
			cst.CLOSE_BRACE_PIPE_TOKEN,
			cst.TYPE_KEYWORD,
			cst.SERVICE_KEYWORD:
			return true
		default:
			return false
		}
	}
}

func (b *ballerinaParserErrorHandler) SeekMatch(currentCtx common.ParserRuleContext, lookahead int, currentDepth int, isEntryPoint bool) (result *recoveryResult) {
	b.logStart("SeekMatch", currentCtx, lookahead, currentDepth, isEntryPoint)
	matchingRulesCount := 0
	for currentDepth < lookaheadLimit {
		b.countSearchStep()
		lookahead = b.getNextLookahead(lookahead)
		accepts, isToken := b.accepts(currentCtx, b.tokenReader.PeekN(lookahead))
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

// accepts reports whether token can stand for ctx. isToken is false if ctx does not stand for a token.
func (b *ballerinaParserErrorHandler) accepts(ctx common.ParserRuleContext, token build.TransientNode) (accepts bool, isToken bool) {
	if accepts, isToken := b.grammarAccepts(ctx, token); isToken {
		return accepts, isToken
	}
	return b.handWrittenAccepts(ctx, token)
}

func (b *ballerinaParserErrorHandler) handWrittenAccepts(ctx common.ParserRuleContext, token build.TransientNode) (accepts bool, isToken bool) {
	switch ctx {
	case common.PARSER_RULE_CONTEXT_EOF:
		return token.Kind() == cst.EOF_TOKEN, true
	case common.PARSER_RULE_CONTEXT_FUNC_NAME,
		common.PARSER_RULE_CONTEXT_CLASS_NAME,
		common.PARSER_RULE_CONTEXT_VARIABLE_NAME,
		common.PARSER_RULE_CONTEXT_TYPE_NAME,
		common.PARSER_RULE_CONTEXT_IMPORT_ORG_OR_MODULE_NAME,
		common.PARSER_RULE_CONTEXT_IMPORT_MODULE_NAME,
		common.PARSER_RULE_CONTEXT_MAPPING_FIELD_NAME,
		common.PARSER_RULE_CONTEXT_QUALIFIED_IDENTIFIER_START_IDENTIFIER,
		common.PARSER_RULE_CONTEXT_SIMPLE_TYPE_DESC_IDENTIFIER,
		common.PARSER_RULE_CONTEXT_IDENTIFIER,
		common.PARSER_RULE_CONTEXT_ANNOTATION_TAG,
		common.PARSER_RULE_CONTEXT_NAMESPACE_PREFIX,
		common.PARSER_RULE_CONTEXT_WORKER_NAME,
		common.PARSER_RULE_CONTEXT_IMPLICIT_ANON_FUNC_PARAM,
		common.PARSER_RULE_CONTEXT_METHOD_NAME,
		common.PARSER_RULE_CONTEXT_RECEIVE_FIELD_NAME,
		common.PARSER_RULE_CONTEXT_WAIT_FIELD_NAME,
		common.PARSER_RULE_CONTEXT_FIELD_BINDING_PATTERN_NAME,
		common.PARSER_RULE_CONTEXT_XML_ATOMIC_NAME_IDENTIFIER,
		common.PARSER_RULE_CONTEXT_SIMPLE_BINDING_PATTERN,
		common.PARSER_RULE_CONTEXT_ERROR_CAUSE_SIMPLE_BINDING_PATTERN,
		common.PARSER_RULE_CONTEXT_PATH_SEGMENT_IDENT,
		common.PARSER_RULE_CONTEXT_MODULE_ENUM_NAME,
		common.PARSER_RULE_CONTEXT_ENUM_MEMBER_NAME,
		common.PARSER_RULE_CONTEXT_NAMED_ARG_BINDING_PATTERN:
		return token.Kind() == cst.IDENTIFIER_TOKEN, true
	case common.PARSER_RULE_CONTEXT_IMPORT_PREFIX:
		return token.Kind() == cst.IDENTIFIER_TOKEN || isPredeclaredPrefix(token.Kind()), true
	case common.PARSER_RULE_CONTEXT_QUALIFIED_IDENTIFIER_PREDECLARED_PREFIX:
		return isPredeclaredPrefix(token.Kind()), true
	case common.PARSER_RULE_CONTEXT_OPEN_PARENTHESIS,
		common.PARSER_RULE_CONTEXT_PARENTHESISED_TYPE_DESC_START,
		common.PARSER_RULE_CONTEXT_ARG_LIST_OPEN_PAREN:
		return token.Kind() == cst.OPEN_PAREN_TOKEN, true
	case common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS,
		common.PARSER_RULE_CONTEXT_ARG_LIST_CLOSE_PAREN:
		return token.Kind() == cst.CLOSE_PAREN_TOKEN, true
	case common.PARSER_RULE_CONTEXT_SIMPLE_TYPE_DESCRIPTOR:
		return isSimpleType(token.Kind()) || token.Kind() == cst.ERROR_KEYWORD || token.Kind() == cst.STREAM_KEYWORD || token.Kind() == cst.TYPEDESC_KEYWORD, true
	case common.PARSER_RULE_CONTEXT_OPEN_BRACE:
		return token.Kind() == cst.OPEN_BRACE_TOKEN, true
	case common.PARSER_RULE_CONTEXT_CLOSE_BRACE:
		return token.Kind() == cst.CLOSE_BRACE_TOKEN, true
	case common.PARSER_RULE_CONTEXT_ASSIGN_OP:
		return token.Kind() == cst.EQUAL_TOKEN, true
	case common.PARSER_RULE_CONTEXT_SEMICOLON:
		return token.Kind() == cst.SEMICOLON_TOKEN, true
	case common.PARSER_RULE_CONTEXT_BINARY_OPERATOR:
		return b.isBinaryOperator(token), true
	case common.PARSER_RULE_CONTEXT_COMMA,
		common.PARSER_RULE_CONTEXT_ERROR_MESSAGE_BINDING_PATTERN_END_COMMA,
		common.PARSER_RULE_CONTEXT_ERROR_MESSAGE_MATCH_PATTERN_END_COMMA:
		return token.Kind() == cst.COMMA_TOKEN, true
	case common.PARSER_RULE_CONTEXT_CLOSED_RECORD_BODY_END:
		return token.Kind() == cst.CLOSE_BRACE_PIPE_TOKEN, true
	case common.PARSER_RULE_CONTEXT_CLOSED_RECORD_BODY_START:
		return token.Kind() == cst.OPEN_BRACE_PIPE_TOKEN, true
	case common.PARSER_RULE_CONTEXT_ELLIPSIS:
		return token.Kind() == cst.ELLIPSIS_TOKEN, true
	case common.PARSER_RULE_CONTEXT_QUESTION_MARK:
		return token.Kind() == cst.QUESTION_MARK_TOKEN, true
	case common.PARSER_RULE_CONTEXT_FIRST_OBJECT_CONS_QUALIFIER,
		common.PARSER_RULE_CONTEXT_SECOND_OBJECT_CONS_QUALIFIER,
		common.PARSER_RULE_CONTEXT_FIRST_OBJECT_TYPE_QUALIFIER,
		common.PARSER_RULE_CONTEXT_SECOND_OBJECT_TYPE_QUALIFIER:
		return token.Kind() == cst.CLIENT_KEYWORD || token.Kind() == cst.ISOLATED_KEYWORD || token.Kind() == cst.SERVICE_KEYWORD, true
	case common.PARSER_RULE_CONTEXT_FIRST_CLASS_TYPE_QUALIFIER,
		common.PARSER_RULE_CONTEXT_SECOND_CLASS_TYPE_QUALIFIER,
		common.PARSER_RULE_CONTEXT_THIRD_CLASS_TYPE_QUALIFIER,
		common.PARSER_RULE_CONTEXT_FOURTH_CLASS_TYPE_QUALIFIER:
		return token.Kind() == cst.DISTINCT_KEYWORD || token.Kind() == cst.CLIENT_KEYWORD || token.Kind() == cst.READONLY_KEYWORD || token.Kind() == cst.ISOLATED_KEYWORD || token.Kind() == cst.SERVICE_KEYWORD, true
	case common.PARSER_RULE_CONTEXT_OPEN_BRACKET,
		common.PARSER_RULE_CONTEXT_TUPLE_TYPE_DESC_START:
		return token.Kind() == cst.OPEN_BRACKET_TOKEN, true
	case common.PARSER_RULE_CONTEXT_CLOSE_BRACKET:
		return token.Kind() == cst.CLOSE_BRACKET_TOKEN, true
	case common.PARSER_RULE_CONTEXT_DOT, common.PARSER_RULE_CONTEXT_METHOD_CALL_DOT:
		return token.Kind() == cst.DOT_TOKEN, true
	case common.PARSER_RULE_CONTEXT_BOOLEAN_LITERAL:
		return token.Kind() == cst.TRUE_KEYWORD || token.Kind() == cst.FALSE_KEYWORD, true
	case common.PARSER_RULE_CONTEXT_DECIMAL_INTEGER_LITERAL_TOKEN:
		return token.Kind() == cst.DECIMAL_INTEGER_LITERAL_TOKEN, true
	case common.PARSER_RULE_CONTEXT_SLASH,
		common.PARSER_RULE_CONTEXT_ABSOLUTE_PATH_SINGLE_SLASH,
		common.PARSER_RULE_CONTEXT_RESOURCE_METHOD_CALL_SLASH_TOKEN:
		return token.Kind() == cst.SLASH_TOKEN, true
	case common.PARSER_RULE_CONTEXT_BASIC_LITERAL:
		return b.isBasicLiteral(token.Kind()), true
	case common.PARSER_RULE_CONTEXT_COLON,
		common.PARSER_RULE_CONTEXT_VAR_REF_COLON,
		common.PARSER_RULE_CONTEXT_TYPE_REF_COLON:
		return token.Kind() == cst.COLON_TOKEN, true
	case common.PARSER_RULE_CONTEXT_STRING_LITERAL_TOKEN:
		return token.Kind() == cst.STRING_LITERAL_TOKEN, true
	case common.PARSER_RULE_CONTEXT_UNARY_OPERATOR:
		return b.isUnaryOperator(token), true
	case common.PARSER_RULE_CONTEXT_HEX_INTEGER_LITERAL_TOKEN:
		return token.Kind() == cst.HEX_INTEGER_LITERAL_TOKEN, true
	case common.PARSER_RULE_CONTEXT_AT:
		return token.Kind() == cst.AT_TOKEN, true
	case common.PARSER_RULE_CONTEXT_RIGHT_ARROW:
		return token.Kind() == cst.RIGHT_ARROW_TOKEN, true
	case common.PARSER_RULE_CONTEXT_PARAMETERIZED_TYPE:
		return isParameterizedTypeToken(token.Kind()), true
	case common.PARSER_RULE_CONTEXT_LT,
		common.PARSER_RULE_CONTEXT_STREAM_TYPE_PARAM_START_TOKEN,
		common.PARSER_RULE_CONTEXT_INFERRED_TYPEDESC_DEFAULT_START_LT:
		return token.Kind() == cst.LT_TOKEN, true
	case common.PARSER_RULE_CONTEXT_GT,
		common.PARSER_RULE_CONTEXT_INFERRED_TYPEDESC_DEFAULT_END_GT:
		return token.Kind() == cst.GT_TOKEN, true
	case common.PARSER_RULE_CONTEXT_FIELD_IDENT:
		return token.Kind() == cst.FIELD_KEYWORD, true
	case common.PARSER_RULE_CONTEXT_FUNCTION_IDENT:
		return token.Kind() == cst.FUNCTION_KEYWORD, true
	case common.PARSER_RULE_CONTEXT_IDENT_AFTER_OBJECT_IDENT:
		return token.Kind() == cst.FUNCTION_KEYWORD || token.Kind() == cst.FIELD_KEYWORD, true
	case common.PARSER_RULE_CONTEXT_SINGLE_KEYWORD_ATTACH_POINT_IDENT:
		return b.isSingleKeywordAttachPointIdent(token.Kind()), true
	case common.PARSER_RULE_CONTEXT_OBJECT_IDENT:
		return token.Kind() == cst.OBJECT_KEYWORD, true
	case common.PARSER_RULE_CONTEXT_RECORD_IDENT:
		return token.Kind() == cst.RECORD_KEYWORD, true
	case common.PARSER_RULE_CONTEXT_SERVICE_IDENT:
		return token.Kind() == cst.SERVICE_KEYWORD, true
	case common.PARSER_RULE_CONTEXT_REMOTE_IDENT:
		return token.Kind() == cst.REMOTE_KEYWORD, true
	case common.PARSER_RULE_CONTEXT_DECIMAL_FLOATING_POINT_LITERAL_TOKEN:
		return token.Kind() == cst.DECIMAL_FLOATING_POINT_LITERAL_TOKEN, true
	case common.PARSER_RULE_CONTEXT_HEX_FLOATING_POINT_LITERAL_TOKEN:
		return token.Kind() == cst.HEX_FLOATING_POINT_LITERAL_TOKEN, true
	case common.PARSER_RULE_CONTEXT_PIPE:
		return token.Kind() == cst.PIPE_TOKEN, true
	case common.PARSER_RULE_CONTEXT_TEMPLATE_START, common.PARSER_RULE_CONTEXT_TEMPLATE_END:
		return token.Kind() == cst.BACKTICK_TOKEN, true
	case common.PARSER_RULE_CONTEXT_ASTERISK:
		return token.Kind() == cst.ASTERISK_TOKEN, true
	case common.PARSER_RULE_CONTEXT_BITWISE_AND_OPERATOR:
		return token.Kind() == cst.BITWISE_AND_TOKEN, true
	case common.PARSER_RULE_CONTEXT_EXPR_FUNC_BODY_START,
		common.PARSER_RULE_CONTEXT_RIGHT_DOUBLE_ARROW:
		return token.Kind() == cst.RIGHT_DOUBLE_ARROW_TOKEN, true
	case common.PARSER_RULE_CONTEXT_PLUS_TOKEN:
		return token.Kind() == cst.PLUS_TOKEN, true
	case common.PARSER_RULE_CONTEXT_MINUS_TOKEN:
		return token.Kind() == cst.MINUS_TOKEN, true
	case common.PARSER_RULE_CONTEXT_SIGNED_INT_OR_FLOAT_RHS:
		return isIntOrFloat(token), true
	case common.PARSER_RULE_CONTEXT_SYNC_SEND_TOKEN:
		return token.Kind() == cst.SYNC_SEND_TOKEN, true
	case common.PARSER_RULE_CONTEXT_PEER_WORKER_NAME:
		return token.Kind() == cst.FUNCTION_KEYWORD || token.Kind() == cst.IDENTIFIER_TOKEN, true
	case common.PARSER_RULE_CONTEXT_LEFT_ARROW_TOKEN:
		return token.Kind() == cst.LEFT_ARROW_TOKEN, true
	case common.PARSER_RULE_CONTEXT_ANNOT_CHAINING_TOKEN:
		return token.Kind() == cst.ANNOT_CHAINING_TOKEN, true
	case common.PARSER_RULE_CONTEXT_OPTIONAL_CHAINING_TOKEN:
		return token.Kind() == cst.OPTIONAL_CHAINING_TOKEN, true
	case common.PARSER_RULE_CONTEXT_TRANSACTIONAL_KEYWORD:
		return token.Kind() == cst.TRANSACTIONAL_KEYWORD, true
	case common.PARSER_RULE_CONTEXT_SERVICE_DECL_QUALIFIER:
		return token.Kind() == cst.ISOLATED_KEYWORD, true
	case common.PARSER_RULE_CONTEXT_UNION_OR_INTERSECTION_TOKEN:
		return token.Kind() == cst.PIPE_TOKEN || token.Kind() == cst.BITWISE_AND_TOKEN, true
	case common.PARSER_RULE_CONTEXT_DOT_LT_TOKEN:
		return token.Kind() == cst.DOT_LT_TOKEN, true
	case common.PARSER_RULE_CONTEXT_SLASH_LT_TOKEN:
		return token.Kind() == cst.SLASH_LT_TOKEN, true
	case common.PARSER_RULE_CONTEXT_DOUBLE_SLASH_DOUBLE_ASTERISK_LT_TOKEN:
		return token.Kind() == cst.DOUBLE_SLASH_DOUBLE_ASTERISK_LT_TOKEN, true
	case common.PARSER_RULE_CONTEXT_SLASH_ASTERISK_TOKEN:
		return token.Kind() == cst.SLASH_ASTERISK_TOKEN, true
	case common.PARSER_RULE_CONTEXT_KEY_KEYWORD:
		return token.Kind() == cst.KEY_KEYWORD || isKeyKeyword(b.tokenReader.builder, token), true
	case common.PARSER_RULE_CONTEXT_NATURAL_KEYWORD:
		return token.Kind() == cst.NATURAL_KEYWORD || isNaturalKeyword(b.tokenReader.builder, token), true
	case common.PARSER_RULE_CONTEXT_VAR_KEYWORD:
		return token.Kind() == cst.VAR_KEYWORD, true
	case common.PARSER_RULE_CONTEXT_ORDER_DIRECTION:
		return token.Kind() == cst.ASCENDING_KEYWORD || token.Kind() == cst.DESCENDING_KEYWORD, true
	case common.PARSER_RULE_CONTEXT_OBJECT_MEMBER_VISIBILITY_QUAL:
		return token.Kind() == cst.PRIVATE_KEYWORD || token.Kind() == cst.PUBLIC_KEYWORD, true
	case common.PARSER_RULE_CONTEXT_OBJECT_METHOD_FIRST_QUALIFIER,
		common.PARSER_RULE_CONTEXT_OBJECT_METHOD_SECOND_QUALIFIER,
		common.PARSER_RULE_CONTEXT_OBJECT_METHOD_THIRD_QUALIFIER,
		common.PARSER_RULE_CONTEXT_OBJECT_METHOD_FOURTH_QUALIFIER:
		return token.Kind() == cst.ISOLATED_KEYWORD || token.Kind() == cst.TRANSACTIONAL_KEYWORD || token.Kind() == cst.REMOTE_KEYWORD || token.Kind() == cst.RESOURCE_KEYWORD, true
	case common.PARSER_RULE_CONTEXT_FUNC_DEF_FIRST_QUALIFIER,
		common.PARSER_RULE_CONTEXT_FUNC_DEF_SECOND_QUALIFIER,
		common.PARSER_RULE_CONTEXT_FUNC_TYPE_FIRST_QUALIFIER,
		common.PARSER_RULE_CONTEXT_FUNC_TYPE_SECOND_QUALIFIER:
		return token.Kind() == cst.ISOLATED_KEYWORD || token.Kind() == cst.TRANSACTIONAL_KEYWORD, true
	case common.PARSER_RULE_CONTEXT_MODULE_VAR_FIRST_QUAL,
		common.PARSER_RULE_CONTEXT_MODULE_VAR_SECOND_QUAL,
		common.PARSER_RULE_CONTEXT_MODULE_VAR_THIRD_QUAL:
		return token.Kind() == cst.FINAL_KEYWORD || token.Kind() == cst.ISOLATED_KEYWORD || token.Kind() == cst.CONFIGURABLE_KEYWORD, true
	case common.PARSER_RULE_CONTEXT_COMPOUND_BINARY_OPERATOR:
		return isCompoundBinaryOperator(token.Kind()), true
	case common.PARSER_RULE_CONTEXT_IS_KEYWORD:
		return token.Kind() == cst.IS_KEYWORD || token.Kind() == cst.NOT_IS_KEYWORD, true
	default:
		if !b.isKeyword(ctx) {
			return false, false
		}
		keyword := b.getExpectedKeywordKind(ctx)
		return token.Kind() == keyword || isKeywordMatch(b.tokenReader.builder, keyword, token), true
	}
}

func (b *ballerinaParserErrorHandler) getNextLookahead(lookahead int) int {
	for b.tokenReader.PeekN(lookahead).Kind() == cst.DOCUMENTATION_STRING {
		lookahead++
	}
	return lookahead
}

func (b *ballerinaParserErrorHandler) isKeyword(currentCtx common.ParserRuleContext) bool {
	switch currentCtx {
	case common.PARSER_RULE_CONTEXT_EOF,
		common.PARSER_RULE_CONTEXT_PUBLIC_KEYWORD,
		common.PARSER_RULE_CONTEXT_PRIVATE_KEYWORD,
		common.PARSER_RULE_CONTEXT_FUNCTION_KEYWORD,
		common.PARSER_RULE_CONTEXT_NEW_KEYWORD,
		common.PARSER_RULE_CONTEXT_SELECT_KEYWORD,
		common.PARSER_RULE_CONTEXT_WHERE_KEYWORD,
		common.PARSER_RULE_CONTEXT_FROM_KEYWORD,
		common.PARSER_RULE_CONTEXT_ORDER_KEYWORD,
		common.PARSER_RULE_CONTEXT_GROUP_KEYWORD,
		common.PARSER_RULE_CONTEXT_BY_KEYWORD,
		common.PARSER_RULE_CONTEXT_START_KEYWORD,
		common.PARSER_RULE_CONTEXT_FLUSH_KEYWORD,
		common.PARSER_RULE_CONTEXT_DEFAULT_WORKER_NAME_IN_ASYNC_SEND,
		common.PARSER_RULE_CONTEXT_WAIT_KEYWORD,
		common.PARSER_RULE_CONTEXT_CHECKING_KEYWORD,
		common.PARSER_RULE_CONTEXT_FAIL_KEYWORD,
		common.PARSER_RULE_CONTEXT_DO_KEYWORD,
		common.PARSER_RULE_CONTEXT_TRANSACTION_KEYWORD,
		common.PARSER_RULE_CONTEXT_TRANSACTIONAL_KEYWORD,
		common.PARSER_RULE_CONTEXT_COMMIT_KEYWORD,
		common.PARSER_RULE_CONTEXT_RETRY_KEYWORD,
		common.PARSER_RULE_CONTEXT_ROLLBACK_KEYWORD,
		common.PARSER_RULE_CONTEXT_ENUM_KEYWORD,
		common.PARSER_RULE_CONTEXT_MATCH_KEYWORD,
		common.PARSER_RULE_CONTEXT_RETURNS_KEYWORD,
		common.PARSER_RULE_CONTEXT_EXTERNAL_KEYWORD,
		common.PARSER_RULE_CONTEXT_RECORD_KEYWORD,
		common.PARSER_RULE_CONTEXT_TYPE_KEYWORD,
		common.PARSER_RULE_CONTEXT_OBJECT_KEYWORD,
		common.PARSER_RULE_CONTEXT_ABSTRACT_KEYWORD,
		common.PARSER_RULE_CONTEXT_CLIENT_KEYWORD,
		common.PARSER_RULE_CONTEXT_IF_KEYWORD,
		common.PARSER_RULE_CONTEXT_ELSE_KEYWORD,
		common.PARSER_RULE_CONTEXT_WHILE_KEYWORD,
		common.PARSER_RULE_CONTEXT_PANIC_KEYWORD,
		common.PARSER_RULE_CONTEXT_AS_KEYWORD,
		common.PARSER_RULE_CONTEXT_LOCK_KEYWORD,
		common.PARSER_RULE_CONTEXT_IMPORT_KEYWORD,
		common.PARSER_RULE_CONTEXT_CONTINUE_KEYWORD,
		common.PARSER_RULE_CONTEXT_BREAK_KEYWORD,
		common.PARSER_RULE_CONTEXT_RETURN_KEYWORD,
		common.PARSER_RULE_CONTEXT_SERVICE_KEYWORD,
		common.PARSER_RULE_CONTEXT_ON_KEYWORD,
		common.PARSER_RULE_CONTEXT_LISTENER_KEYWORD,
		common.PARSER_RULE_CONTEXT_CONST_KEYWORD,
		common.PARSER_RULE_CONTEXT_FINAL_KEYWORD,
		common.PARSER_RULE_CONTEXT_TYPEOF_KEYWORD,
		common.PARSER_RULE_CONTEXT_IS_KEYWORD,
		common.PARSER_RULE_CONTEXT_NOT_IS_KEYWORD,
		common.PARSER_RULE_CONTEXT_NULL_KEYWORD,
		common.PARSER_RULE_CONTEXT_ANNOTATION_KEYWORD,
		common.PARSER_RULE_CONTEXT_SOURCE_KEYWORD,
		common.PARSER_RULE_CONTEXT_XMLNS_KEYWORD,
		common.PARSER_RULE_CONTEXT_WORKER_KEYWORD,
		common.PARSER_RULE_CONTEXT_FORK_KEYWORD,
		common.PARSER_RULE_CONTEXT_TRAP_KEYWORD,
		common.PARSER_RULE_CONTEXT_FOREACH_KEYWORD,
		common.PARSER_RULE_CONTEXT_IN_KEYWORD,
		common.PARSER_RULE_CONTEXT_TABLE_KEYWORD,
		common.PARSER_RULE_CONTEXT_KEY_KEYWORD,
		common.PARSER_RULE_CONTEXT_ERROR_KEYWORD,
		common.PARSER_RULE_CONTEXT_LET_KEYWORD,
		common.PARSER_RULE_CONTEXT_STREAM_KEYWORD,
		common.PARSER_RULE_CONTEXT_XML_KEYWORD,
		common.PARSER_RULE_CONTEXT_RE_KEYWORD,
		common.PARSER_RULE_CONTEXT_STRING_KEYWORD,
		common.PARSER_RULE_CONTEXT_BASE16_KEYWORD,
		common.PARSER_RULE_CONTEXT_BASE64_KEYWORD,
		common.PARSER_RULE_CONTEXT_DISTINCT_KEYWORD,
		common.PARSER_RULE_CONTEXT_CONFLICT_KEYWORD,
		common.PARSER_RULE_CONTEXT_LIMIT_KEYWORD,
		common.PARSER_RULE_CONTEXT_EQUALS_KEYWORD,
		common.PARSER_RULE_CONTEXT_JOIN_KEYWORD,
		common.PARSER_RULE_CONTEXT_OUTER_KEYWORD,
		common.PARSER_RULE_CONTEXT_CLASS_KEYWORD,
		common.PARSER_RULE_CONTEXT_MAP_KEYWORD,
		common.PARSER_RULE_CONTEXT_COLLECT_KEYWORD,
		common.PARSER_RULE_CONTEXT_NATURAL_KEYWORD:
		return true
	default:
		return false
	}
}

func (b *ballerinaParserErrorHandler) HasAlternativePaths(currentCtx common.ParserRuleContext) bool {
	return grammarCompletion(currentCtx) != common.PARSER_RULE_CONTEXT_NONE || b.hasHandWrittenAlternatives(currentCtx)
}

func (b *ballerinaParserErrorHandler) hasHandWrittenAlternatives(currentCtx common.ParserRuleContext) bool {
	switch currentCtx {
	case common.PARSER_RULE_CONTEXT_TOP_LEVEL_NODE,
		common.PARSER_RULE_CONTEXT_TOP_LEVEL_NODE_WITHOUT_MODIFIER,
		common.PARSER_RULE_CONTEXT_TOP_LEVEL_NODE_WITHOUT_METADATA,
		common.PARSER_RULE_CONTEXT_FUNC_OPTIONAL_RETURNS,
		common.PARSER_RULE_CONTEXT_FUNC_BODY_OR_TYPE_DESC_RHS,
		common.PARSER_RULE_CONTEXT_ANON_FUNC_BODY,
		common.PARSER_RULE_CONTEXT_FUNC_BODY,
		common.PARSER_RULE_CONTEXT_EXPRESSION,
		common.PARSER_RULE_CONTEXT_TERMINAL_EXPRESSION,
		common.PARSER_RULE_CONTEXT_VAR_DECL_STMT_RHS,
		common.PARSER_RULE_CONTEXT_EXPRESSION_RHS,
		common.PARSER_RULE_CONTEXT_VARIABLE_REF_RHS,
		common.PARSER_RULE_CONTEXT_STATEMENT,
		common.PARSER_RULE_CONTEXT_STATEMENT_WITHOUT_ANNOTS,
		common.PARSER_RULE_CONTEXT_PARAM_LIST,
		common.PARSER_RULE_CONTEXT_REQUIRED_PARAM_NAME_RHS,
		common.PARSER_RULE_CONTEXT_TYPE_NAME_OR_VAR_NAME,
		common.PARSER_RULE_CONTEXT_FIELD_DESCRIPTOR_RHS,
		common.PARSER_RULE_CONTEXT_FIELD_OR_REST_DESCIPTOR_RHS,
		common.PARSER_RULE_CONTEXT_RECORD_BODY_END,
		common.PARSER_RULE_CONTEXT_RECORD_BODY_START,
		common.PARSER_RULE_CONTEXT_TYPE_DESCRIPTOR,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_WITHOUT_ISOLATED,
		common.PARSER_RULE_CONTEXT_RECORD_FIELD_OR_RECORD_END,
		common.PARSER_RULE_CONTEXT_RECORD_FIELD_START,
		common.PARSER_RULE_CONTEXT_RECORD_FIELD_WITHOUT_METADATA,
		common.PARSER_RULE_CONTEXT_ARG_START,
		common.PARSER_RULE_CONTEXT_ARG_START_OR_ARG_LIST_END,
		common.PARSER_RULE_CONTEXT_NAMED_OR_POSITIONAL_ARG_RHS,
		common.PARSER_RULE_CONTEXT_ARG_END,
		common.PARSER_RULE_CONTEXT_CLASS_MEMBER_OR_OBJECT_MEMBER_START,
		common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_MEMBER_START,
		common.PARSER_RULE_CONTEXT_CLASS_MEMBER_OR_OBJECT_MEMBER_WITHOUT_META,
		common.PARSER_RULE_CONTEXT_OBJECT_CONS_MEMBER_WITHOUT_META,
		common.PARSER_RULE_CONTEXT_OPTIONAL_FIELD_INITIALIZER,
		common.PARSER_RULE_CONTEXT_OBJECT_METHOD_START,
		common.PARSER_RULE_CONTEXT_OBJECT_FUNC_OR_FIELD,
		common.PARSER_RULE_CONTEXT_OBJECT_FUNC_OR_FIELD_WITHOUT_VISIBILITY,
		common.PARSER_RULE_CONTEXT_OBJECT_TYPE_START,
		common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_START,
		common.PARSER_RULE_CONTEXT_ELSE_BLOCK,
		common.PARSER_RULE_CONTEXT_ELSE_BODY,
		common.PARSER_RULE_CONTEXT_CALL_STMT_START,
		common.PARSER_RULE_CONTEXT_IMPORT_PREFIX_DECL,
		common.PARSER_RULE_CONTEXT_IMPORT_DECL_ORG_OR_MODULE_NAME_RHS,
		common.PARSER_RULE_CONTEXT_AFTER_IMPORT_MODULE_NAME,
		common.PARSER_RULE_CONTEXT_RETURN_STMT_RHS,
		common.PARSER_RULE_CONTEXT_ACCESS_EXPRESSION,
		common.PARSER_RULE_CONTEXT_FIRST_MAPPING_FIELD,
		common.PARSER_RULE_CONTEXT_MAPPING_FIELD,
		common.PARSER_RULE_CONTEXT_SPECIFIC_FIELD,
		common.PARSER_RULE_CONTEXT_SPECIFIC_FIELD_RHS,
		common.PARSER_RULE_CONTEXT_MAPPING_FIELD_END,
		common.PARSER_RULE_CONTEXT_OPTIONAL_ABSOLUTE_PATH,
		common.PARSER_RULE_CONTEXT_CONST_DECL_TYPE,
		common.PARSER_RULE_CONTEXT_CONST_DECL_RHS,
		common.PARSER_RULE_CONTEXT_ARRAY_LENGTH,
		common.PARSER_RULE_CONTEXT_PARAMETER_START,
		common.PARSER_RULE_CONTEXT_PARAMETER_START_WITHOUT_ANNOTATION,
		common.PARSER_RULE_CONTEXT_STMT_START_WITH_EXPR_RHS,
		common.PARSER_RULE_CONTEXT_EXPR_STMT_RHS,
		common.PARSER_RULE_CONTEXT_EXPRESSION_STATEMENT_START,
		common.PARSER_RULE_CONTEXT_ANNOT_DECL_OPTIONAL_TYPE,
		common.PARSER_RULE_CONTEXT_ANNOT_DECL_RHS,
		common.PARSER_RULE_CONTEXT_ANNOT_OPTIONAL_ATTACH_POINTS,
		common.PARSER_RULE_CONTEXT_ATTACH_POINT,
		common.PARSER_RULE_CONTEXT_ATTACH_POINT_IDENT,
		common.PARSER_RULE_CONTEXT_ATTACH_POINT_END,
		common.PARSER_RULE_CONTEXT_XML_NAMESPACE_PREFIX_DECL,
		common.PARSER_RULE_CONTEXT_CONSTANT_EXPRESSION_START,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS,
		common.PARSER_RULE_CONTEXT_LIST_CONSTRUCTOR_FIRST_MEMBER,
		common.PARSER_RULE_CONTEXT_LIST_CONSTRUCTOR_MEMBER,
		common.PARSER_RULE_CONTEXT_TYPE_CAST_PARAM,
		common.PARSER_RULE_CONTEXT_TYPE_CAST_PARAM_RHS,
		common.PARSER_RULE_CONTEXT_TABLE_KEYWORD_RHS,
		common.PARSER_RULE_CONTEXT_ROW_LIST_RHS,
		common.PARSER_RULE_CONTEXT_TABLE_ROW_END,
		common.PARSER_RULE_CONTEXT_KEY_SPECIFIER_RHS,
		common.PARSER_RULE_CONTEXT_TABLE_KEY_RHS,
		common.PARSER_RULE_CONTEXT_LET_VAR_DECL_START,
		common.PARSER_RULE_CONTEXT_ORDER_KEY_LIST_END,
		common.PARSER_RULE_CONTEXT_STREAM_TYPE_FIRST_PARAM_RHS,
		common.PARSER_RULE_CONTEXT_TEMPLATE_MEMBER,
		common.PARSER_RULE_CONTEXT_TEMPLATE_STRING_RHS,
		common.PARSER_RULE_CONTEXT_FUNCTION_KEYWORD_RHS,
		common.PARSER_RULE_CONTEXT_FUNC_TYPE_FUNC_KEYWORD_RHS_START,
		common.PARSER_RULE_CONTEXT_WORKER_NAME_RHS,
		common.PARSER_RULE_CONTEXT_BINDING_PATTERN,
		common.PARSER_RULE_CONTEXT_LIST_BINDING_PATTERNS_START,
		common.PARSER_RULE_CONTEXT_LIST_BINDING_PATTERN_MEMBER_END,
		common.PARSER_RULE_CONTEXT_FIELD_BINDING_PATTERN_END,
		common.PARSER_RULE_CONTEXT_LIST_BINDING_PATTERN_MEMBER,
		common.PARSER_RULE_CONTEXT_MAPPING_BINDING_PATTERN_END,
		common.PARSER_RULE_CONTEXT_MAPPING_BINDING_PATTERN_MEMBER,
		common.PARSER_RULE_CONTEXT_KEY_CONSTRAINTS_RHS,
		common.PARSER_RULE_CONTEXT_TABLE_TYPE_DESC_RHS,
		common.PARSER_RULE_CONTEXT_NEW_KEYWORD_RHS,
		common.PARSER_RULE_CONTEXT_TABLE_CONSTRUCTOR_OR_QUERY_START,
		common.PARSER_RULE_CONTEXT_TABLE_CONSTRUCTOR_OR_QUERY_RHS,
		common.PARSER_RULE_CONTEXT_QUERY_PIPELINE_RHS,
		common.PARSER_RULE_CONTEXT_BRACED_EXPR_OR_ANON_FUNC_PARAM_RHS,
		common.PARSER_RULE_CONTEXT_ANON_FUNC_PARAM_RHS,
		common.PARSER_RULE_CONTEXT_PARAM_END,
		common.PARSER_RULE_CONTEXT_ANNOTATION_REF_RHS,
		common.PARSER_RULE_CONTEXT_INFER_PARAM_END_OR_PARENTHESIS_END,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TUPLE_RHS,
		common.PARSER_RULE_CONTEXT_TUPLE_TYPE_MEMBER_RHS,
		common.PARSER_RULE_CONTEXT_LIST_CONSTRUCTOR_MEMBER_END,
		common.PARSER_RULE_CONTEXT_NIL_OR_PARENTHESISED_TYPE_DESC_RHS,
		common.PARSER_RULE_CONTEXT_REMOTE_OR_RESOURCE_CALL_OR_ASYNC_SEND_RHS,
		common.PARSER_RULE_CONTEXT_REMOTE_CALL_OR_ASYNC_SEND_END,
		common.PARSER_RULE_CONTEXT_RECEIVE_WORKERS,
		common.PARSER_RULE_CONTEXT_RECEIVE_FIELD,
		common.PARSER_RULE_CONTEXT_RECEIVE_FIELD_END,
		common.PARSER_RULE_CONTEXT_WAIT_KEYWORD_RHS,
		common.PARSER_RULE_CONTEXT_WAIT_FIELD_NAME_RHS,
		common.PARSER_RULE_CONTEXT_WAIT_FIELD_END,
		common.PARSER_RULE_CONTEXT_WAIT_FUTURE_EXPR_END,
		common.PARSER_RULE_CONTEXT_OPTIONAL_PEER_WORKER,
		common.PARSER_RULE_CONTEXT_ENUM_MEMBER_START,
		common.PARSER_RULE_CONTEXT_ENUM_MEMBER_RHS,
		common.PARSER_RULE_CONTEXT_ENUM_MEMBER_END,
		common.PARSER_RULE_CONTEXT_MEMBER_ACCESS_KEY_EXPR_END,
		common.PARSER_RULE_CONTEXT_ROLLBACK_RHS,
		common.PARSER_RULE_CONTEXT_RETRY_KEYWORD_RHS,
		common.PARSER_RULE_CONTEXT_RETRY_TYPE_PARAM_RHS,
		common.PARSER_RULE_CONTEXT_RETRY_BODY,
		common.PARSER_RULE_CONTEXT_STMT_START_BRACKETED_LIST_MEMBER,
		common.PARSER_RULE_CONTEXT_STMT_START_BRACKETED_LIST_RHS,
		common.PARSER_RULE_CONTEXT_BINDING_PATTERN_OR_EXPR_RHS,
		common.PARSER_RULE_CONTEXT_BINDING_PATTERN_OR_VAR_REF_RHS,
		common.PARSER_RULE_CONTEXT_BRACKETED_LIST_RHS,
		common.PARSER_RULE_CONTEXT_BRACKETED_LIST_MEMBER,
		common.PARSER_RULE_CONTEXT_BRACKETED_LIST_MEMBER_END,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS_OR_BP_RHS,
		common.PARSER_RULE_CONTEXT_LIST_BINDING_MEMBER_OR_ARRAY_LENGTH,
		common.PARSER_RULE_CONTEXT_XML_NAVIGATE_EXPR,
		common.PARSER_RULE_CONTEXT_XML_NAME_PATTERN_RHS,
		common.PARSER_RULE_CONTEXT_XML_ATOMIC_NAME_PATTERN_START,
		common.PARSER_RULE_CONTEXT_XML_ATOMIC_NAME_IDENTIFIER_RHS,
		common.PARSER_RULE_CONTEXT_XML_STEP_START,
		common.PARSER_RULE_CONTEXT_XML_STEP_EXTEND,
		common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC_RHS_OR_ANON_FUNC_BODY,
		common.PARSER_RULE_CONTEXT_OPTIONAL_MATCH_GUARD,
		common.PARSER_RULE_CONTEXT_MATCH_PATTERN_LIST_MEMBER_RHS,
		common.PARSER_RULE_CONTEXT_MATCH_PATTERN_START,
		common.PARSER_RULE_CONTEXT_LIST_MATCH_PATTERNS_START,
		common.PARSER_RULE_CONTEXT_LIST_MATCH_PATTERN_MEMBER,
		common.PARSER_RULE_CONTEXT_LIST_MATCH_PATTERN_MEMBER_RHS,
		common.PARSER_RULE_CONTEXT_ERROR_BINDING_PATTERN_ERROR_KEYWORD_RHS,
		common.PARSER_RULE_CONTEXT_ERROR_ARG_LIST_BINDING_PATTERN_START,
		common.PARSER_RULE_CONTEXT_ERROR_MESSAGE_BINDING_PATTERN_END,
		common.PARSER_RULE_CONTEXT_ERROR_MESSAGE_BINDING_PATTERN_RHS,
		common.PARSER_RULE_CONTEXT_ERROR_FIELD_BINDING_PATTERN,
		common.PARSER_RULE_CONTEXT_ERROR_FIELD_BINDING_PATTERN_END,
		common.PARSER_RULE_CONTEXT_FIELD_MATCH_PATTERNS_START,
		common.PARSER_RULE_CONTEXT_FIELD_MATCH_PATTERN_MEMBER,
		common.PARSER_RULE_CONTEXT_FIELD_MATCH_PATTERN_MEMBER_RHS,
		common.PARSER_RULE_CONTEXT_ERROR_MATCH_PATTERN_OR_CONST_PATTERN,
		common.PARSER_RULE_CONTEXT_ERROR_MATCH_PATTERN_ERROR_KEYWORD_RHS,
		common.PARSER_RULE_CONTEXT_ERROR_ARG_LIST_MATCH_PATTERN_START,
		common.PARSER_RULE_CONTEXT_ERROR_MESSAGE_MATCH_PATTERN_END,
		common.PARSER_RULE_CONTEXT_ERROR_MESSAGE_MATCH_PATTERN_RHS,
		common.PARSER_RULE_CONTEXT_ERROR_FIELD_MATCH_PATTERN,
		common.PARSER_RULE_CONTEXT_ERROR_FIELD_MATCH_PATTERN_RHS,
		common.PARSER_RULE_CONTEXT_NAMED_ARG_MATCH_PATTERN_RHS,
		common.PARSER_RULE_CONTEXT_EXTERNAL_FUNC_BODY_OPTIONAL_ANNOTS,
		common.PARSER_RULE_CONTEXT_LIST_BP_OR_LIST_CONSTRUCTOR_MEMBER,
		common.PARSER_RULE_CONTEXT_TUPLE_TYPE_DESC_OR_LIST_CONST_MEMBER,
		common.PARSER_RULE_CONTEXT_OBJECT_METHOD_WITHOUT_FIRST_QUALIFIER,
		common.PARSER_RULE_CONTEXT_OBJECT_METHOD_WITHOUT_SECOND_QUALIFIER,
		common.PARSER_RULE_CONTEXT_OBJECT_METHOD_WITHOUT_THIRD_QUALIFIER,
		common.PARSER_RULE_CONTEXT_JOIN_CLAUSE_START,
		common.PARSER_RULE_CONTEXT_INTERMEDIATE_CLAUSE_START,
		common.PARSER_RULE_CONTEXT_MAPPING_BP_OR_MAPPING_CONSTRUCTOR_MEMBER,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_OR_EXPR_RHS,
		common.PARSER_RULE_CONTEXT_LISTENERS_LIST_END,
		common.PARSER_RULE_CONTEXT_REGULAR_COMPOUND_STMT_RHS,
		common.PARSER_RULE_CONTEXT_NAMED_WORKER_DECL_START,
		common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC_START,
		common.PARSER_RULE_CONTEXT_ANON_FUNC_EXPRESSION_START,
		common.PARSER_RULE_CONTEXT_MODULE_CLASS_DEFINITION_START,
		common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_TYPE_REF,
		common.PARSER_RULE_CONTEXT_OBJECT_FIELD_QUALIFIER,
		common.PARSER_RULE_CONTEXT_OPTIONAL_SERVICE_DECL_TYPE,
		common.PARSER_RULE_CONTEXT_SERVICE_IDENT_RHS,
		common.PARSER_RULE_CONTEXT_ABSOLUTE_RESOURCE_PATH_START,
		common.PARSER_RULE_CONTEXT_ABSOLUTE_RESOURCE_PATH_END,
		common.PARSER_RULE_CONTEXT_SERVICE_DECL_OR_VAR_DECL,
		common.PARSER_RULE_CONTEXT_OPTIONAL_RELATIVE_PATH,
		common.PARSER_RULE_CONTEXT_RELATIVE_RESOURCE_PATH_START,
		common.PARSER_RULE_CONTEXT_RELATIVE_RESOURCE_PATH_END,
		common.PARSER_RULE_CONTEXT_RESOURCE_PATH_SEGMENT,
		common.PARSER_RULE_CONTEXT_PATH_PARAM_OPTIONAL_ANNOTS,
		common.PARSER_RULE_CONTEXT_PATH_PARAM_ELLIPSIS,
		common.PARSER_RULE_CONTEXT_OPTIONAL_PATH_PARAM_NAME,
		common.PARSER_RULE_CONTEXT_OBJECT_CONS_WITHOUT_FIRST_QUALIFIER,
		common.PARSER_RULE_CONTEXT_OBJECT_TYPE_WITHOUT_FIRST_QUALIFIER,
		common.PARSER_RULE_CONTEXT_CONFIG_VAR_DECL_RHS,
		common.PARSER_RULE_CONTEXT_SERVICE_DECL_START,
		common.PARSER_RULE_CONTEXT_ERROR_CONSTRUCTOR_RHS,
		common.PARSER_RULE_CONTEXT_OPTIONAL_TYPE_PARAMETER,
		common.PARSER_RULE_CONTEXT_MAP_TYPE_OR_TYPE_REF,
		common.PARSER_RULE_CONTEXT_OBJECT_TYPE_OR_TYPE_REF,
		common.PARSER_RULE_CONTEXT_STREAM_TYPE_OR_TYPE_REF,
		common.PARSER_RULE_CONTEXT_TABLE_TYPE_OR_TYPE_REF,
		common.PARSER_RULE_CONTEXT_PARAMETERIZED_TYPE_OR_TYPE_REF,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS_OR_TYPE_REF,
		common.PARSER_RULE_CONTEXT_TRANSACTION_STMT_RHS_OR_TYPE_REF,
		common.PARSER_RULE_CONTEXT_TABLE_CONS_OR_QUERY_EXPR_OR_VAR_REF,
		common.PARSER_RULE_CONTEXT_QUERY_EXPR_OR_VAR_REF,
		common.PARSER_RULE_CONTEXT_ERROR_CONS_EXPR_OR_VAR_REF,
		common.PARSER_RULE_CONTEXT_QUALIFIED_IDENTIFIER,
		common.PARSER_RULE_CONTEXT_CLASS_DEF_WITHOUT_FIRST_QUALIFIER,
		common.PARSER_RULE_CONTEXT_CLASS_DEF_WITHOUT_SECOND_QUALIFIER,
		common.PARSER_RULE_CONTEXT_CLASS_DEF_WITHOUT_THIRD_QUALIFIER,
		common.PARSER_RULE_CONTEXT_FUNC_DEF_START,
		common.PARSER_RULE_CONTEXT_FUNC_DEF_WITHOUT_FIRST_QUALIFIER,
		common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC_START_WITHOUT_FIRST_QUAL,
		common.PARSER_RULE_CONTEXT_MODULE_VAR_DECL_START,
		common.PARSER_RULE_CONTEXT_MODULE_VAR_WITHOUT_FIRST_QUAL,
		common.PARSER_RULE_CONTEXT_MODULE_VAR_WITHOUT_SECOND_QUAL,
		common.PARSER_RULE_CONTEXT_FUNC_DEF_OR_TYPE_DESC_RHS,
		common.PARSER_RULE_CONTEXT_CLASS_DESCRIPTOR,
		common.PARSER_RULE_CONTEXT_EXPR_START_OR_INFERRED_TYPEDESC_DEFAULT_START,
		common.PARSER_RULE_CONTEXT_TYPE_CAST_PARAM_START_OR_INFERRED_TYPEDESC_DEFAULT_END,
		common.PARSER_RULE_CONTEXT_END_OF_PARAMS_OR_NEXT_PARAM_START,
		common.PARSER_RULE_CONTEXT_ASSIGNMENT_STMT_RHS,
		common.PARSER_RULE_CONTEXT_PARAM_START,
		common.PARSER_RULE_CONTEXT_PARAM_RHS,
		common.PARSER_RULE_CONTEXT_FUNC_TYPE_PARAM_RHS,
		common.PARSER_RULE_CONTEXT_ANNOTATION_DECL_START,
		common.PARSER_RULE_CONTEXT_ON_FAIL_OPTIONAL_BINDING_PATTERN,
		common.PARSER_RULE_CONTEXT_OPTIONAL_RESOURCE_ACCESS_PATH,
		common.PARSER_RULE_CONTEXT_RESOURCE_ACCESS_PATH_SEGMENT,
		common.PARSER_RULE_CONTEXT_COMPUTED_SEGMENT_OR_REST_SEGMENT,
		common.PARSER_RULE_CONTEXT_RESOURCE_ACCESS_SEGMENT_RHS,
		common.PARSER_RULE_CONTEXT_OPTIONAL_RESOURCE_ACCESS_METHOD,
		common.PARSER_RULE_CONTEXT_OPTIONAL_RESOURCE_ACCESS_ACTION_ARG_LIST,
		common.PARSER_RULE_CONTEXT_OPTIONAL_TOP_LEVEL_SEMICOLON,
		common.PARSER_RULE_CONTEXT_TUPLE_MEMBER,
		common.PARSER_RULE_CONTEXT_GROUPING_KEY_LIST_ELEMENT,
		common.PARSER_RULE_CONTEXT_GROUPING_KEY_LIST_ELEMENT_END,
		common.PARSER_RULE_CONTEXT_RESULT_CLAUSE,
		common.PARSER_RULE_CONTEXT_SINGLE_OR_ALTERNATE_WORKER_SEPARATOR,
		common.PARSER_RULE_CONTEXT_XML_STEP_START_END,
		common.PARSER_RULE_CONTEXT_NATURAL_EXPRESSION_START,
		common.PARSER_RULE_CONTEXT_OPTIONAL_PARENTHESIZED_ARG_LIST:
		return true
	default:
		return false
	}
}

func (b *ballerinaParserErrorHandler) getShortestAlternative(currentCtx common.ParserRuleContext) common.ParserRuleContext {
	if completion := grammarCompletion(currentCtx); completion != common.PARSER_RULE_CONTEXT_NONE {
		return completion
	}
	return b.handWrittenShortestAlternative(currentCtx)
}

func (b *ballerinaParserErrorHandler) handWrittenShortestAlternative(currentCtx common.ParserRuleContext) common.ParserRuleContext {
	switch currentCtx {
	case common.PARSER_RULE_CONTEXT_TOP_LEVEL_NODE,
		common.PARSER_RULE_CONTEXT_TOP_LEVEL_NODE_WITHOUT_MODIFIER,
		common.PARSER_RULE_CONTEXT_TOP_LEVEL_NODE_WITHOUT_METADATA:
		return common.PARSER_RULE_CONTEXT_EOF
	case common.PARSER_RULE_CONTEXT_FUNC_OPTIONAL_RETURNS:
		return common.PARSER_RULE_CONTEXT_RETURNS_KEYWORD
	case common.PARSER_RULE_CONTEXT_FUNC_BODY_OR_TYPE_DESC_RHS:
		return common.PARSER_RULE_CONTEXT_FUNC_BODY
	case common.PARSER_RULE_CONTEXT_ANON_FUNC_BODY:
		return common.PARSER_RULE_CONTEXT_EXPLICIT_ANON_FUNC_EXPR_BODY_START
	case common.PARSER_RULE_CONTEXT_FUNC_BODY:
		return common.PARSER_RULE_CONTEXT_FUNC_BODY_BLOCK
	case common.PARSER_RULE_CONTEXT_EXPRESSION, common.PARSER_RULE_CONTEXT_TERMINAL_EXPRESSION:
		return common.PARSER_RULE_CONTEXT_VARIABLE_REF
	case common.PARSER_RULE_CONTEXT_VAR_DECL_STMT_RHS:
		return common.PARSER_RULE_CONTEXT_SEMICOLON
	case common.PARSER_RULE_CONTEXT_EXPRESSION_RHS, common.PARSER_RULE_CONTEXT_VARIABLE_REF_RHS:
		return common.PARSER_RULE_CONTEXT_BINARY_OPERATOR
	case common.PARSER_RULE_CONTEXT_STATEMENT, common.PARSER_RULE_CONTEXT_STATEMENT_WITHOUT_ANNOTS:
		return common.PARSER_RULE_CONTEXT_VAR_DECL_STMT
	case common.PARSER_RULE_CONTEXT_PARAM_LIST:
		return common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS
	case common.PARSER_RULE_CONTEXT_REQUIRED_PARAM_NAME_RHS:
		return common.PARSER_RULE_CONTEXT_PARAM_END
	case common.PARSER_RULE_CONTEXT_TYPE_NAME_OR_VAR_NAME:
		return common.PARSER_RULE_CONTEXT_VARIABLE_NAME
	case common.PARSER_RULE_CONTEXT_FIELD_DESCRIPTOR_RHS:
		return common.PARSER_RULE_CONTEXT_SEMICOLON
	case common.PARSER_RULE_CONTEXT_FIELD_OR_REST_DESCIPTOR_RHS:
		return common.PARSER_RULE_CONTEXT_VARIABLE_NAME
	case common.PARSER_RULE_CONTEXT_RECORD_BODY_END:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACE
	case common.PARSER_RULE_CONTEXT_RECORD_BODY_START, common.PARSER_RULE_CONTEXT_OPTIONAL_PARENTHESIZED_ARG_LIST:
		return common.PARSER_RULE_CONTEXT_OPEN_BRACE
	case common.PARSER_RULE_CONTEXT_TYPE_DESCRIPTOR:
		return common.PARSER_RULE_CONTEXT_SIMPLE_TYPE_DESC_IDENTIFIER
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_WITHOUT_ISOLATED:
		return common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC
	case common.PARSER_RULE_CONTEXT_RECORD_FIELD_OR_RECORD_END:
		return common.PARSER_RULE_CONTEXT_RECORD_BODY_END
	case common.PARSER_RULE_CONTEXT_RECORD_FIELD_START,
		common.PARSER_RULE_CONTEXT_RECORD_FIELD_WITHOUT_METADATA:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_RECORD_FIELD
	case common.PARSER_RULE_CONTEXT_ARG_START:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_ARG_START_OR_ARG_LIST_END:
		return common.PARSER_RULE_CONTEXT_ARG_LIST_END
	case common.PARSER_RULE_CONTEXT_NAMED_OR_POSITIONAL_ARG_RHS:
		return common.PARSER_RULE_CONTEXT_ARG_END
	case common.PARSER_RULE_CONTEXT_ARG_END:
		return common.PARSER_RULE_CONTEXT_ARG_LIST_END
	case common.PARSER_RULE_CONTEXT_CLASS_MEMBER_OR_OBJECT_MEMBER_START,
		common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_MEMBER_START,
		common.PARSER_RULE_CONTEXT_CLASS_MEMBER_OR_OBJECT_MEMBER_WITHOUT_META,
		common.PARSER_RULE_CONTEXT_OBJECT_CONS_MEMBER_WITHOUT_META:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACE
	case common.PARSER_RULE_CONTEXT_OPTIONAL_FIELD_INITIALIZER:
		return common.PARSER_RULE_CONTEXT_SEMICOLON
	case common.PARSER_RULE_CONTEXT_ON_FAIL_OPTIONAL_BINDING_PATTERN:
		return common.PARSER_RULE_CONTEXT_BLOCK_STMT
	case common.PARSER_RULE_CONTEXT_OBJECT_METHOD_START:
		return common.PARSER_RULE_CONTEXT_FUNC_DEF_OR_FUNC_TYPE
	case common.PARSER_RULE_CONTEXT_OBJECT_FUNC_OR_FIELD:
		return common.PARSER_RULE_CONTEXT_OBJECT_FUNC_OR_FIELD_WITHOUT_VISIBILITY
	case common.PARSER_RULE_CONTEXT_OBJECT_FUNC_OR_FIELD_WITHOUT_VISIBILITY:
		return common.PARSER_RULE_CONTEXT_OBJECT_FIELD_START
	case common.PARSER_RULE_CONTEXT_OBJECT_TYPE_START,
		common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_START:
		return common.PARSER_RULE_CONTEXT_OBJECT_KEYWORD
	case common.PARSER_RULE_CONTEXT_ELSE_BLOCK:
		return common.PARSER_RULE_CONTEXT_STATEMENT
	case common.PARSER_RULE_CONTEXT_ELSE_BODY:
		return common.PARSER_RULE_CONTEXT_OPEN_BRACE
	case common.PARSER_RULE_CONTEXT_CALL_STMT_START:
		return common.PARSER_RULE_CONTEXT_VARIABLE_REF
	case common.PARSER_RULE_CONTEXT_IMPORT_PREFIX_DECL:
		return common.PARSER_RULE_CONTEXT_SEMICOLON
	case common.PARSER_RULE_CONTEXT_IMPORT_DECL_ORG_OR_MODULE_NAME_RHS:
		return common.PARSER_RULE_CONTEXT_AFTER_IMPORT_MODULE_NAME
	case common.PARSER_RULE_CONTEXT_AFTER_IMPORT_MODULE_NAME,
		common.PARSER_RULE_CONTEXT_RETURN_STMT_RHS:
		return common.PARSER_RULE_CONTEXT_SEMICOLON
	case common.PARSER_RULE_CONTEXT_ACCESS_EXPRESSION:
		return common.PARSER_RULE_CONTEXT_VARIABLE_REF
	case common.PARSER_RULE_CONTEXT_FIRST_MAPPING_FIELD:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACE
	case common.PARSER_RULE_CONTEXT_MAPPING_FIELD:
		return common.PARSER_RULE_CONTEXT_SPECIFIC_FIELD
	case common.PARSER_RULE_CONTEXT_SPECIFIC_FIELD:
		return common.PARSER_RULE_CONTEXT_MAPPING_FIELD_NAME
	case common.PARSER_RULE_CONTEXT_SPECIFIC_FIELD_RHS:
		return common.PARSER_RULE_CONTEXT_MAPPING_FIELD_END
	case common.PARSER_RULE_CONTEXT_MAPPING_FIELD_END:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACE
	case common.PARSER_RULE_CONTEXT_OPTIONAL_ABSOLUTE_PATH:
		return common.PARSER_RULE_CONTEXT_ON_KEYWORD
	case common.PARSER_RULE_CONTEXT_CONST_DECL_TYPE:
		return common.PARSER_RULE_CONTEXT_VARIABLE_NAME
	case common.PARSER_RULE_CONTEXT_CONST_DECL_RHS:
		return common.PARSER_RULE_CONTEXT_ASSIGN_OP
	case common.PARSER_RULE_CONTEXT_ARRAY_LENGTH:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACKET
	case common.PARSER_RULE_CONTEXT_PARAMETER_START:
		return common.PARSER_RULE_CONTEXT_PARAMETER_START_WITHOUT_ANNOTATION
	case common.PARSER_RULE_CONTEXT_PARAMETER_START_WITHOUT_ANNOTATION:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_PARAM
	case common.PARSER_RULE_CONTEXT_STMT_START_WITH_EXPR_RHS,
		common.PARSER_RULE_CONTEXT_EXPR_STMT_RHS:
		return common.PARSER_RULE_CONTEXT_SEMICOLON
	case common.PARSER_RULE_CONTEXT_EXPRESSION_STATEMENT_START:
		return common.PARSER_RULE_CONTEXT_VARIABLE_REF
	case common.PARSER_RULE_CONTEXT_ANNOT_DECL_OPTIONAL_TYPE:
		return common.PARSER_RULE_CONTEXT_ANNOTATION_TAG
	case common.PARSER_RULE_CONTEXT_ANNOT_DECL_RHS,
		common.PARSER_RULE_CONTEXT_ANNOT_OPTIONAL_ATTACH_POINTS:
		return common.PARSER_RULE_CONTEXT_SEMICOLON
	case common.PARSER_RULE_CONTEXT_ATTACH_POINT:
		return common.PARSER_RULE_CONTEXT_ATTACH_POINT_IDENT
	case common.PARSER_RULE_CONTEXT_ATTACH_POINT_IDENT:
		return common.PARSER_RULE_CONTEXT_SINGLE_KEYWORD_ATTACH_POINT_IDENT
	case common.PARSER_RULE_CONTEXT_ATTACH_POINT_END,
		common.PARSER_RULE_CONTEXT_BINDING_PATTERN_OR_VAR_REF_RHS:
		return common.PARSER_RULE_CONTEXT_SEMICOLON
	case common.PARSER_RULE_CONTEXT_XML_NAMESPACE_PREFIX_DECL:
		return common.PARSER_RULE_CONTEXT_SEMICOLON
	case common.PARSER_RULE_CONTEXT_CONSTANT_EXPRESSION_START:
		return common.PARSER_RULE_CONTEXT_VARIABLE_REF
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS:
		return common.PARSER_RULE_CONTEXT_END_OF_TYPE_DESC
	case common.PARSER_RULE_CONTEXT_LIST_CONSTRUCTOR_FIRST_MEMBER:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACKET
	case common.PARSER_RULE_CONTEXT_LIST_CONSTRUCTOR_MEMBER:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_TYPE_CAST_PARAM, common.PARSER_RULE_CONTEXT_TYPE_CAST_PARAM_RHS:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_ANGLE_BRACKETS
	case common.PARSER_RULE_CONTEXT_TABLE_KEYWORD_RHS:
		return common.PARSER_RULE_CONTEXT_TABLE_CONSTRUCTOR
	case common.PARSER_RULE_CONTEXT_ROW_LIST_RHS, common.PARSER_RULE_CONTEXT_TABLE_ROW_END:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACKET
	case common.PARSER_RULE_CONTEXT_KEY_SPECIFIER_RHS, common.PARSER_RULE_CONTEXT_TABLE_KEY_RHS:
		return common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS
	case common.PARSER_RULE_CONTEXT_LET_VAR_DECL_START:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TYPE_BINDING_PATTERN
	case common.PARSER_RULE_CONTEXT_ORDER_KEY_LIST_END:
		return common.PARSER_RULE_CONTEXT_ORDER_CLAUSE_END
	case common.PARSER_RULE_CONTEXT_GROUPING_KEY_LIST_ELEMENT_END:
		return common.PARSER_RULE_CONTEXT_GROUP_BY_CLAUSE_END
	case common.PARSER_RULE_CONTEXT_GROUPING_KEY_LIST_ELEMENT:
		return common.PARSER_RULE_CONTEXT_VARIABLE_NAME
	case common.PARSER_RULE_CONTEXT_STREAM_TYPE_FIRST_PARAM_RHS:
		return common.PARSER_RULE_CONTEXT_GT
	case common.PARSER_RULE_CONTEXT_TEMPLATE_MEMBER, common.PARSER_RULE_CONTEXT_TEMPLATE_STRING_RHS:
		return common.PARSER_RULE_CONTEXT_TEMPLATE_END
	case common.PARSER_RULE_CONTEXT_FUNCTION_KEYWORD_RHS:
		return common.PARSER_RULE_CONTEXT_FUNC_TYPE_FUNC_KEYWORD_RHS
	case common.PARSER_RULE_CONTEXT_FUNC_TYPE_FUNC_KEYWORD_RHS_START:
		return common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC_END
	case common.PARSER_RULE_CONTEXT_WORKER_NAME_RHS:
		return common.PARSER_RULE_CONTEXT_BLOCK_STMT
	case common.PARSER_RULE_CONTEXT_BINDING_PATTERN:
		return common.PARSER_RULE_CONTEXT_BINDING_PATTERN_STARTING_IDENTIFIER
	case common.PARSER_RULE_CONTEXT_LIST_BINDING_PATTERNS_START,
		common.PARSER_RULE_CONTEXT_LIST_BINDING_PATTERN_MEMBER_END:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACKET
	case common.PARSER_RULE_CONTEXT_FIELD_BINDING_PATTERN_END:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACE
	case common.PARSER_RULE_CONTEXT_LIST_BINDING_PATTERN_MEMBER:
		return common.PARSER_RULE_CONTEXT_BINDING_PATTERN
	case common.PARSER_RULE_CONTEXT_MAPPING_BINDING_PATTERN_END:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACE
	case common.PARSER_RULE_CONTEXT_MAPPING_BINDING_PATTERN_MEMBER:
		return common.PARSER_RULE_CONTEXT_FIELD_BINDING_PATTERN
	case common.PARSER_RULE_CONTEXT_KEY_CONSTRAINTS_RHS:
		return common.PARSER_RULE_CONTEXT_OPEN_PARENTHESIS
	case common.PARSER_RULE_CONTEXT_TABLE_TYPE_DESC_RHS:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
	case common.PARSER_RULE_CONTEXT_NEW_KEYWORD_RHS:
		return common.PARSER_RULE_CONTEXT_EXPRESSION_RHS
	case common.PARSER_RULE_CONTEXT_TABLE_CONSTRUCTOR_OR_QUERY_START:
		return common.PARSER_RULE_CONTEXT_TABLE_KEYWORD
	case common.PARSER_RULE_CONTEXT_TABLE_CONSTRUCTOR_OR_QUERY_RHS:
		return common.PARSER_RULE_CONTEXT_TABLE_CONSTRUCTOR
	case common.PARSER_RULE_CONTEXT_QUERY_PIPELINE_RHS:
		return common.PARSER_RULE_CONTEXT_QUERY_EXPRESSION_RHS
	case common.PARSER_RULE_CONTEXT_BRACED_EXPR_OR_ANON_FUNC_PARAM_RHS,
		common.PARSER_RULE_CONTEXT_ANON_FUNC_PARAM_RHS:
		return common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS
	case common.PARSER_RULE_CONTEXT_PARAM_END:
		return common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS
	case common.PARSER_RULE_CONTEXT_ANNOTATION_REF_RHS:
		return common.PARSER_RULE_CONTEXT_ANNOTATION_END
	case common.PARSER_RULE_CONTEXT_INFER_PARAM_END_OR_PARENTHESIS_END:
		return common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TUPLE_RHS:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACKET
	case common.PARSER_RULE_CONTEXT_TUPLE_TYPE_MEMBER_RHS:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACKET
	case common.PARSER_RULE_CONTEXT_LIST_CONSTRUCTOR_MEMBER_END:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACKET
	case common.PARSER_RULE_CONTEXT_NIL_OR_PARENTHESISED_TYPE_DESC_RHS:
		return common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS
	case common.PARSER_RULE_CONTEXT_REMOTE_OR_RESOURCE_CALL_OR_ASYNC_SEND_RHS:
		return common.PARSER_RULE_CONTEXT_PEER_WORKER_NAME
	case common.PARSER_RULE_CONTEXT_REMOTE_CALL_OR_ASYNC_SEND_END:
		return common.PARSER_RULE_CONTEXT_SEMICOLON
	case common.PARSER_RULE_CONTEXT_RECEIVE_WORKERS, common.PARSER_RULE_CONTEXT_RECEIVE_FIELD:
		return common.PARSER_RULE_CONTEXT_PEER_WORKER_NAME
	case common.PARSER_RULE_CONTEXT_RECEIVE_FIELD_END:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACE
	case common.PARSER_RULE_CONTEXT_WAIT_KEYWORD_RHS:
		return common.PARSER_RULE_CONTEXT_MULTI_WAIT_FIELDS
	case common.PARSER_RULE_CONTEXT_WAIT_FIELD_NAME_RHS:
		return common.PARSER_RULE_CONTEXT_WAIT_FIELD_END
	case common.PARSER_RULE_CONTEXT_WAIT_FIELD_END:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACE
	case common.PARSER_RULE_CONTEXT_WAIT_FUTURE_EXPR_END:
		return common.PARSER_RULE_CONTEXT_ALTERNATE_WAIT_EXPR_LIST_END
	case common.PARSER_RULE_CONTEXT_OPTIONAL_PEER_WORKER:
		return common.PARSER_RULE_CONTEXT_EXPRESSION_RHS
	case common.PARSER_RULE_CONTEXT_ENUM_MEMBER_START:
		return common.PARSER_RULE_CONTEXT_ENUM_MEMBER_NAME
	case common.PARSER_RULE_CONTEXT_ENUM_MEMBER_RHS:
		return common.PARSER_RULE_CONTEXT_ENUM_MEMBER_END
	case common.PARSER_RULE_CONTEXT_ENUM_MEMBER_END:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACE
	case common.PARSER_RULE_CONTEXT_MEMBER_ACCESS_KEY_EXPR_END:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACKET
	case common.PARSER_RULE_CONTEXT_ROLLBACK_RHS:
		return common.PARSER_RULE_CONTEXT_SEMICOLON
	case common.PARSER_RULE_CONTEXT_RETRY_KEYWORD_RHS:
		return common.PARSER_RULE_CONTEXT_RETRY_TYPE_PARAM_RHS
	case common.PARSER_RULE_CONTEXT_RETRY_TYPE_PARAM_RHS:
		return common.PARSER_RULE_CONTEXT_RETRY_BODY
	case common.PARSER_RULE_CONTEXT_RETRY_BODY:
		return common.PARSER_RULE_CONTEXT_BLOCK_STMT
	case common.PARSER_RULE_CONTEXT_STMT_START_BRACKETED_LIST_MEMBER:
		return common.PARSER_RULE_CONTEXT_TYPE_DESCRIPTOR
	case common.PARSER_RULE_CONTEXT_STMT_START_BRACKETED_LIST_RHS:
		return common.PARSER_RULE_CONTEXT_VARIABLE_NAME
	case common.PARSER_RULE_CONTEXT_BINDING_PATTERN_OR_EXPR_RHS,
		common.PARSER_RULE_CONTEXT_BRACKETED_LIST_RHS:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS_OR_BP_RHS
	case common.PARSER_RULE_CONTEXT_BRACKETED_LIST_MEMBER:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_BRACKETED_LIST_MEMBER_END:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACKET
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS_OR_BP_RHS:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS_IN_TYPED_BP
	case common.PARSER_RULE_CONTEXT_LIST_BINDING_MEMBER_OR_ARRAY_LENGTH:
		return common.PARSER_RULE_CONTEXT_BINDING_PATTERN
	case common.PARSER_RULE_CONTEXT_XML_NAVIGATE_EXPR:
		return common.PARSER_RULE_CONTEXT_XML_FILTER_EXPR
	case common.PARSER_RULE_CONTEXT_XML_NAME_PATTERN_RHS:
		return common.PARSER_RULE_CONTEXT_GT
	case common.PARSER_RULE_CONTEXT_XML_ATOMIC_NAME_PATTERN_START:
		return common.PARSER_RULE_CONTEXT_XML_ATOMIC_NAME_IDENTIFIER
	case common.PARSER_RULE_CONTEXT_XML_ATOMIC_NAME_IDENTIFIER_RHS:
		return common.PARSER_RULE_CONTEXT_IDENTIFIER
	case common.PARSER_RULE_CONTEXT_XML_STEP_START:
		return common.PARSER_RULE_CONTEXT_SLASH_ASTERISK_TOKEN
	case common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC_RHS_OR_ANON_FUNC_BODY:
		return common.PARSER_RULE_CONTEXT_ANON_FUNC_BODY
	case common.PARSER_RULE_CONTEXT_OPTIONAL_MATCH_GUARD:
		return common.PARSER_RULE_CONTEXT_RIGHT_DOUBLE_ARROW
	case common.PARSER_RULE_CONTEXT_MATCH_PATTERN_LIST_MEMBER_RHS:
		return common.PARSER_RULE_CONTEXT_MATCH_PATTERN_END
	case common.PARSER_RULE_CONTEXT_MATCH_PATTERN_START:
		return common.PARSER_RULE_CONTEXT_CONSTANT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_LIST_MATCH_PATTERNS_START:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACKET
	case common.PARSER_RULE_CONTEXT_LIST_MATCH_PATTERN_MEMBER:
		return common.PARSER_RULE_CONTEXT_MATCH_PATTERN_START
	case common.PARSER_RULE_CONTEXT_LIST_MATCH_PATTERN_MEMBER_RHS:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACKET
	case common.PARSER_RULE_CONTEXT_ERROR_BINDING_PATTERN_ERROR_KEYWORD_RHS:
		return common.PARSER_RULE_CONTEXT_OPEN_PARENTHESIS
	case common.PARSER_RULE_CONTEXT_ERROR_ARG_LIST_BINDING_PATTERN_START,
		common.PARSER_RULE_CONTEXT_ERROR_MESSAGE_BINDING_PATTERN_END:
		return common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS
	case common.PARSER_RULE_CONTEXT_ERROR_MESSAGE_BINDING_PATTERN_RHS:
		return common.PARSER_RULE_CONTEXT_ERROR_CAUSE_SIMPLE_BINDING_PATTERN
	case common.PARSER_RULE_CONTEXT_ERROR_FIELD_BINDING_PATTERN:
		return common.PARSER_RULE_CONTEXT_NAMED_ARG_BINDING_PATTERN
	case common.PARSER_RULE_CONTEXT_ERROR_FIELD_BINDING_PATTERN_END:
		return common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS
	case common.PARSER_RULE_CONTEXT_FIELD_MATCH_PATTERNS_START:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACE
	case common.PARSER_RULE_CONTEXT_FIELD_MATCH_PATTERN_MEMBER:
		return common.PARSER_RULE_CONTEXT_VARIABLE_NAME
	case common.PARSER_RULE_CONTEXT_FIELD_MATCH_PATTERN_MEMBER_RHS:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACE
	case common.PARSER_RULE_CONTEXT_ERROR_MATCH_PATTERN_OR_CONST_PATTERN:
		return common.PARSER_RULE_CONTEXT_MATCH_PATTERN_RHS
	case common.PARSER_RULE_CONTEXT_ERROR_MATCH_PATTERN_ERROR_KEYWORD_RHS:
		return common.PARSER_RULE_CONTEXT_OPEN_PARENTHESIS
	case common.PARSER_RULE_CONTEXT_ERROR_ARG_LIST_MATCH_PATTERN_START,
		common.PARSER_RULE_CONTEXT_ERROR_MESSAGE_MATCH_PATTERN_END:
		return common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS
	case common.PARSER_RULE_CONTEXT_ERROR_MESSAGE_MATCH_PATTERN_RHS:
		return common.PARSER_RULE_CONTEXT_ERROR_CAUSE_MATCH_PATTERN
	case common.PARSER_RULE_CONTEXT_ERROR_FIELD_MATCH_PATTERN:
		return common.PARSER_RULE_CONTEXT_NAMED_ARG_MATCH_PATTERN
	case common.PARSER_RULE_CONTEXT_ERROR_FIELD_MATCH_PATTERN_RHS:
		return common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS
	case common.PARSER_RULE_CONTEXT_NAMED_ARG_MATCH_PATTERN_RHS:
		return common.PARSER_RULE_CONTEXT_NAMED_ARG_MATCH_PATTERN
	case common.PARSER_RULE_CONTEXT_EXTERNAL_FUNC_BODY_OPTIONAL_ANNOTS:
		return common.PARSER_RULE_CONTEXT_EXTERNAL_KEYWORD
	case common.PARSER_RULE_CONTEXT_LIST_BP_OR_LIST_CONSTRUCTOR_MEMBER:
		return common.PARSER_RULE_CONTEXT_LIST_BINDING_PATTERN_MEMBER
	case common.PARSER_RULE_CONTEXT_TUPLE_TYPE_DESC_OR_LIST_CONST_MEMBER:
		return common.PARSER_RULE_CONTEXT_TYPE_DESCRIPTOR
	case common.PARSER_RULE_CONTEXT_OBJECT_METHOD_WITHOUT_FIRST_QUALIFIER,
		common.PARSER_RULE_CONTEXT_OBJECT_METHOD_WITHOUT_SECOND_QUALIFIER,
		common.PARSER_RULE_CONTEXT_OBJECT_METHOD_WITHOUT_THIRD_QUALIFIER,
		common.PARSER_RULE_CONTEXT_FUNC_DEF:
		return common.PARSER_RULE_CONTEXT_FUNC_DEF_OR_FUNC_TYPE
	case common.PARSER_RULE_CONTEXT_JOIN_CLAUSE_START:
		return common.PARSER_RULE_CONTEXT_JOIN_KEYWORD
	case common.PARSER_RULE_CONTEXT_INTERMEDIATE_CLAUSE_START:
		return common.PARSER_RULE_CONTEXT_WHERE_CLAUSE
	case common.PARSER_RULE_CONTEXT_MAPPING_BP_OR_MAPPING_CONSTRUCTOR_MEMBER:
		return common.PARSER_RULE_CONTEXT_MAPPING_BINDING_PATTERN_MEMBER
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_OR_EXPR_RHS:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS_OR_BP_RHS
	case common.PARSER_RULE_CONTEXT_LISTENERS_LIST_END:
		return common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_BLOCK
	case common.PARSER_RULE_CONTEXT_REGULAR_COMPOUND_STMT_RHS:
		return common.PARSER_RULE_CONTEXT_STATEMENT
	case common.PARSER_RULE_CONTEXT_NAMED_WORKER_DECL_START:
		return common.PARSER_RULE_CONTEXT_WORKER_KEYWORD
	case common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC_START,
		common.PARSER_RULE_CONTEXT_FUNC_DEF_START,
		common.PARSER_RULE_CONTEXT_ANON_FUNC_EXPRESSION_START:
		return common.PARSER_RULE_CONTEXT_FUNCTION_KEYWORD
	case common.PARSER_RULE_CONTEXT_MODULE_CLASS_DEFINITION_START:
		return common.PARSER_RULE_CONTEXT_CLASS_KEYWORD
	case common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_TYPE_REF:
		return common.PARSER_RULE_CONTEXT_OPEN_BRACE
	case common.PARSER_RULE_CONTEXT_OBJECT_FIELD_QUALIFIER:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_BEFORE_IDENTIFIER
	case common.PARSER_RULE_CONTEXT_OPTIONAL_SERVICE_DECL_TYPE:
		return common.PARSER_RULE_CONTEXT_OPTIONAL_ABSOLUTE_PATH
	case common.PARSER_RULE_CONTEXT_SERVICE_IDENT_RHS:
		return common.PARSER_RULE_CONTEXT_ATTACH_POINT_END
	case common.PARSER_RULE_CONTEXT_ABSOLUTE_RESOURCE_PATH_START:
		return common.PARSER_RULE_CONTEXT_ABSOLUTE_PATH_SINGLE_SLASH
	case common.PARSER_RULE_CONTEXT_ABSOLUTE_RESOURCE_PATH_END:
		return common.PARSER_RULE_CONTEXT_SERVICE_DECL_RHS
	case common.PARSER_RULE_CONTEXT_SERVICE_DECL_OR_VAR_DECL:
		return common.PARSER_RULE_CONTEXT_SERVICE_VAR_DECL_RHS
	case common.PARSER_RULE_CONTEXT_OPTIONAL_RELATIVE_PATH:
		return common.PARSER_RULE_CONTEXT_OPEN_PARENTHESIS
	case common.PARSER_RULE_CONTEXT_RELATIVE_RESOURCE_PATH_START:
		return common.PARSER_RULE_CONTEXT_DOT
	case common.PARSER_RULE_CONTEXT_RELATIVE_RESOURCE_PATH_END:
		return common.PARSER_RULE_CONTEXT_RESOURCE_ACCESSOR_DEF_OR_DECL_RHS
	case common.PARSER_RULE_CONTEXT_RESOURCE_PATH_SEGMENT:
		return common.PARSER_RULE_CONTEXT_PATH_SEGMENT_IDENT
	case common.PARSER_RULE_CONTEXT_PATH_PARAM_OPTIONAL_ANNOTS:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_PATH_PARAM
	case common.PARSER_RULE_CONTEXT_PATH_PARAM_ELLIPSIS,
		common.PARSER_RULE_CONTEXT_OPTIONAL_PATH_PARAM_NAME:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACKET
	case common.PARSER_RULE_CONTEXT_OBJECT_CONS_WITHOUT_FIRST_QUALIFIER,
		common.PARSER_RULE_CONTEXT_OBJECT_TYPE_WITHOUT_FIRST_QUALIFIER:
		return common.PARSER_RULE_CONTEXT_OBJECT_KEYWORD
	case common.PARSER_RULE_CONTEXT_CONFIG_VAR_DECL_RHS:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_SERVICE_DECL_START:
		return common.PARSER_RULE_CONTEXT_SERVICE_KEYWORD
	case common.PARSER_RULE_CONTEXT_ERROR_CONSTRUCTOR_RHS:
		return common.PARSER_RULE_CONTEXT_ARG_LIST_OPEN_PAREN
	case common.PARSER_RULE_CONTEXT_OPTIONAL_TYPE_PARAMETER:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
	case common.PARSER_RULE_CONTEXT_MAP_TYPE_OR_TYPE_REF:
		return common.PARSER_RULE_CONTEXT_LT
	case common.PARSER_RULE_CONTEXT_OBJECT_TYPE_OR_TYPE_REF:
		return common.PARSER_RULE_CONTEXT_OBJECT_TYPE_OBJECT_KEYWORD_RHS
	case common.PARSER_RULE_CONTEXT_STREAM_TYPE_OR_TYPE_REF:
		return common.PARSER_RULE_CONTEXT_LT
	case common.PARSER_RULE_CONTEXT_TABLE_TYPE_OR_TYPE_REF:
		return common.PARSER_RULE_CONTEXT_ROW_TYPE_PARAM
	case common.PARSER_RULE_CONTEXT_PARAMETERIZED_TYPE_OR_TYPE_REF:
		return common.PARSER_RULE_CONTEXT_OPTIONAL_TYPE_PARAMETER
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS_OR_TYPE_REF:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
	case common.PARSER_RULE_CONTEXT_TRANSACTION_STMT_RHS_OR_TYPE_REF:
		return common.PARSER_RULE_CONTEXT_TRANSACTION_STMT_TRANSACTION_KEYWORD_RHS
	case common.PARSER_RULE_CONTEXT_TABLE_CONS_OR_QUERY_EXPR_OR_VAR_REF:
		return common.PARSER_RULE_CONTEXT_EXPRESSION_START_TABLE_KEYWORD_RHS
	case common.PARSER_RULE_CONTEXT_QUERY_EXPR_OR_VAR_REF:
		return common.PARSER_RULE_CONTEXT_QUERY_CONSTRUCT_TYPE_RHS
	case common.PARSER_RULE_CONTEXT_ERROR_CONS_EXPR_OR_VAR_REF:
		return common.PARSER_RULE_CONTEXT_ERROR_CONS_ERROR_KEYWORD_RHS
	case common.PARSER_RULE_CONTEXT_QUALIFIED_IDENTIFIER:
		return common.PARSER_RULE_CONTEXT_QUALIFIED_IDENTIFIER_START_IDENTIFIER
	case common.PARSER_RULE_CONTEXT_CLASS_DEF_WITHOUT_FIRST_QUALIFIER,
		common.PARSER_RULE_CONTEXT_CLASS_DEF_WITHOUT_SECOND_QUALIFIER,
		common.PARSER_RULE_CONTEXT_CLASS_DEF_WITHOUT_THIRD_QUALIFIER:
		return common.PARSER_RULE_CONTEXT_CLASS_KEYWORD
	case common.PARSER_RULE_CONTEXT_FUNC_DEF_WITHOUT_FIRST_QUALIFIER:
		return common.PARSER_RULE_CONTEXT_FUNC_DEF_OR_FUNC_TYPE
	case common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC_START_WITHOUT_FIRST_QUAL:
		return common.PARSER_RULE_CONTEXT_FUNCTION_KEYWORD
	case common.PARSER_RULE_CONTEXT_MODULE_VAR_DECL_START,
		common.PARSER_RULE_CONTEXT_MODULE_VAR_WITHOUT_FIRST_QUAL,
		common.PARSER_RULE_CONTEXT_MODULE_VAR_WITHOUT_SECOND_QUAL:
		return common.PARSER_RULE_CONTEXT_VAR_DECL_STMT
	case common.PARSER_RULE_CONTEXT_FUNC_DEF_OR_TYPE_DESC_RHS:
		return common.PARSER_RULE_CONTEXT_SEMICOLON
	case common.PARSER_RULE_CONTEXT_CLASS_DESCRIPTOR:
		return common.PARSER_RULE_CONTEXT_TYPE_REFERENCE
	case common.PARSER_RULE_CONTEXT_EXPR_START_OR_INFERRED_TYPEDESC_DEFAULT_START:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_TYPE_CAST_PARAM_START_OR_INFERRED_TYPEDESC_DEFAULT_END:
		return common.PARSER_RULE_CONTEXT_INFERRED_TYPEDESC_DEFAULT_END_GT
	case common.PARSER_RULE_CONTEXT_END_OF_PARAMS_OR_NEXT_PARAM_START:
		return common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS
	case common.PARSER_RULE_CONTEXT_ASSIGNMENT_STMT_RHS:
		return common.PARSER_RULE_CONTEXT_ASSIGN_OP
	case common.PARSER_RULE_CONTEXT_PARAM_START:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_PARAM
	case common.PARSER_RULE_CONTEXT_PARAM_RHS:
		return common.PARSER_RULE_CONTEXT_VARIABLE_NAME
	case common.PARSER_RULE_CONTEXT_FUNC_TYPE_PARAM_RHS:
		return common.PARSER_RULE_CONTEXT_PARAM_END
	case common.PARSER_RULE_CONTEXT_ANNOTATION_DECL_START:
		return common.PARSER_RULE_CONTEXT_ANNOTATION_KEYWORD
	case common.PARSER_RULE_CONTEXT_OPTIONAL_RESOURCE_ACCESS_PATH,
		common.PARSER_RULE_CONTEXT_RESOURCE_ACCESS_SEGMENT_RHS:
		return common.PARSER_RULE_CONTEXT_OPTIONAL_RESOURCE_ACCESS_METHOD
	case common.PARSER_RULE_CONTEXT_RESOURCE_ACCESS_PATH_SEGMENT:
		return common.PARSER_RULE_CONTEXT_IDENTIFIER
	case common.PARSER_RULE_CONTEXT_COMPUTED_SEGMENT_OR_REST_SEGMENT:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_OPTIONAL_RESOURCE_ACCESS_METHOD:
		return common.PARSER_RULE_CONTEXT_OPTIONAL_RESOURCE_ACCESS_ACTION_ARG_LIST
	case common.PARSER_RULE_CONTEXT_OPTIONAL_RESOURCE_ACCESS_ACTION_ARG_LIST:
		return common.PARSER_RULE_CONTEXT_ACTION_END
	case common.PARSER_RULE_CONTEXT_OPTIONAL_TOP_LEVEL_SEMICOLON:
		return common.PARSER_RULE_CONTEXT_TOP_LEVEL_NODE
	case common.PARSER_RULE_CONTEXT_TUPLE_MEMBER:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TUPLE
	case common.PARSER_RULE_CONTEXT_RESULT_CLAUSE:
		return common.PARSER_RULE_CONTEXT_SELECT_CLAUSE
	case common.PARSER_RULE_CONTEXT_SINGLE_OR_ALTERNATE_WORKER_SEPARATOR:
		return common.PARSER_RULE_CONTEXT_SINGLE_OR_ALTERNATE_WORKER_END
	case common.PARSER_RULE_CONTEXT_XML_STEP_EXTEND:
		return common.PARSER_RULE_CONTEXT_XML_STEP_EXTEND_END
	case common.PARSER_RULE_CONTEXT_XML_STEP_START_END:
		return common.PARSER_RULE_CONTEXT_EXPRESSION_RHS
	case common.PARSER_RULE_CONTEXT_NATURAL_EXPRESSION_START:
		return common.PARSER_RULE_CONTEXT_NATURAL_KEYWORD
	default:
		abandonPath("Alternative path entry not found")
		return common.PARSER_RULE_CONTEXT_EOF
	}
}

func (b *ballerinaParserErrorHandler) seekMatchInAlternativePaths(currentCtx common.ParserRuleContext, lookahead int, currentDepth int, matchingRulesCount int, isEntryPoint bool) (result *recoveryResult) {
	b.logStart("seekMatchInAlternativePaths", currentCtx, lookahead, currentDepth, matchingRulesCount, isEntryPoint)
	alternatives := b.grammarAlternatives(currentCtx)
	if alternatives == nil {
		result = b.seekInHandWrittenAlternatives(currentCtx, lookahead, currentDepth, matchingRulesCount, isEntryPoint)
		b.logEnd("seekMatchInAlternativePaths", result, currentCtx, lookahead, currentDepth, matchingRulesCount, isEntryPoint)
		return result
	}
	result = b.seekInAlternativesPaths(lookahead, currentDepth, matchingRulesCount, alternatives, isEntryPoint)
	b.logEnd("seekMatchInAlternativePaths", result, currentCtx, lookahead, currentDepth, matchingRulesCount, isEntryPoint)
	return result
}

func (b *ballerinaParserErrorHandler) seekInHandWrittenAlternatives(currentCtx common.ParserRuleContext, lookahead int, currentDepth int, matchingRulesCount int, isEntryPoint bool) (result *recoveryResult) {
	var alternativeRules []common.ParserRuleContext
	switch currentCtx {
	case common.PARSER_RULE_CONTEXT_TOP_LEVEL_NODE:
		alternativeRules = topLevelNode
	case common.PARSER_RULE_CONTEXT_TOP_LEVEL_NODE_WITHOUT_MODIFIER:
		alternativeRules = topLevelNodeWithoutModifier
	case common.PARSER_RULE_CONTEXT_TOP_LEVEL_NODE_WITHOUT_METADATA:
		alternativeRules = topLevelNodeWithoutMetadata
	case common.PARSER_RULE_CONTEXT_FUNC_DEF_START:
		alternativeRules = funcDefStart
	case common.PARSER_RULE_CONTEXT_FUNC_DEF_WITHOUT_FIRST_QUALIFIER:
		alternativeRules = funcDefWithoutFirstQualifier
	case common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC_START_WITHOUT_FIRST_QUAL:
		alternativeRules = funcTypeDescStartWithoutFirstQual
	case common.PARSER_RULE_CONTEXT_FUNC_OPTIONAL_RETURNS:
		parentCtx := b.GetParentContext()
		var alternatives []common.ParserRuleContext
		switch parentCtx {
		case common.PARSER_RULE_CONTEXT_FUNC_DEF:
			grandParentCtx := b.GetGrandParentContext()
			if grandParentCtx == common.PARSER_RULE_CONTEXT_OBJECT_TYPE_MEMBER {
				alternatives = methodDeclOptionalReturns
			} else {
				alternatives = funcDefOptionalReturns
			}
		case common.PARSER_RULE_CONTEXT_ANON_FUNC_EXPRESSION:
			alternatives = annonFuncOptionalReturns
		case common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC:
			alternatives = funcTypeOptionalReturns
		case common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC_OR_ANON_FUNC:
			alternatives = funcTypeOrAnonFuncOptionalReturns
		default:
			alternatives = funcTypeOrDefOptionalReturns
		}
		alternativeRules = alternatives
	case common.PARSER_RULE_CONTEXT_FUNC_BODY_OR_TYPE_DESC_RHS:
		alternativeRules = funcBodyOrTypeDescRhs
	case common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC_RHS_OR_ANON_FUNC_BODY:
		alternativeRules = funcTypeDescRhsOrAnonFuncBody
	case common.PARSER_RULE_CONTEXT_ANON_FUNC_BODY:
		alternativeRules = anonFuncBody
	case common.PARSER_RULE_CONTEXT_FUNC_BODY:
		alternativeRules = funcBody
	case common.PARSER_RULE_CONTEXT_PARAM_LIST:
		alternativeRules = paramList
	case common.PARSER_RULE_CONTEXT_REQUIRED_PARAM_NAME_RHS:
		alternativeRules = requiredParamNameRhs
	case common.PARSER_RULE_CONTEXT_FIELD_DESCRIPTOR_RHS:
		alternativeRules = fieldDescriptorRhs
	case common.PARSER_RULE_CONTEXT_FIELD_OR_REST_DESCIPTOR_RHS:
		alternativeRules = fieldOrRestDesciptorRhs
	case common.PARSER_RULE_CONTEXT_RECORD_BODY_END:
		alternativeRules = recordBodyEnd
	case common.PARSER_RULE_CONTEXT_RECORD_BODY_START:
		alternativeRules = recordBodyStart
	case common.PARSER_RULE_CONTEXT_TYPE_DESCRIPTOR:
		if !b.isInTypeDescContext() {
			abandonPath("assertion failed")
			return nil
		}
		alternativeRules = typeDescriptors
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_WITHOUT_ISOLATED:
		alternativeRules = typeDescriptorWithoutIsolated
	case common.PARSER_RULE_CONTEXT_CLASS_DESCRIPTOR:
		alternativeRules = classDescriptor
	case common.PARSER_RULE_CONTEXT_RECORD_FIELD_OR_RECORD_END:
		alternativeRules = recordFieldOrRecordEnd
	case common.PARSER_RULE_CONTEXT_RECORD_FIELD_START:
		alternativeRules = recordFieldStart
	case common.PARSER_RULE_CONTEXT_RECORD_FIELD_WITHOUT_METADATA:
		alternativeRules = recordFieldWithoutMetadata
	case common.PARSER_RULE_CONTEXT_CLASS_MEMBER_OR_OBJECT_MEMBER_START:
		alternativeRules = classMemberOrObjectMemberStart
	case common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_MEMBER_START:
		alternativeRules = objectConstructorMemberStart
	case common.PARSER_RULE_CONTEXT_CLASS_MEMBER_OR_OBJECT_MEMBER_WITHOUT_META:
		alternativeRules = classMemberOrObjectMemberWithoutMeta
	case common.PARSER_RULE_CONTEXT_OBJECT_CONS_MEMBER_WITHOUT_META:
		alternativeRules = objectConsMemberWithoutMeta
	case common.PARSER_RULE_CONTEXT_OPTIONAL_FIELD_INITIALIZER:
		alternativeRules = optionalFieldInitializer
	case common.PARSER_RULE_CONTEXT_ON_FAIL_OPTIONAL_BINDING_PATTERN:
		alternativeRules = onFailOptionalBindingPattern
	case common.PARSER_RULE_CONTEXT_OBJECT_METHOD_START:
		alternativeRules = objectMethodStart
	case common.PARSER_RULE_CONTEXT_OBJECT_METHOD_WITHOUT_FIRST_QUALIFIER:
		alternativeRules = objectMethodWithoutFirstQualifier
	case common.PARSER_RULE_CONTEXT_OBJECT_METHOD_WITHOUT_SECOND_QUALIFIER:
		alternativeRules = objectMethodWithoutSecondQualifier
	case common.PARSER_RULE_CONTEXT_OBJECT_METHOD_WITHOUT_THIRD_QUALIFIER:
		alternativeRules = objectMethodWithoutThirdQualifier
	case common.PARSER_RULE_CONTEXT_OBJECT_FUNC_OR_FIELD:
		alternativeRules = objectFuncOrField
	case common.PARSER_RULE_CONTEXT_OBJECT_FUNC_OR_FIELD_WITHOUT_VISIBILITY:
		alternativeRules = objectFuncOrFieldWithoutVisibility
	case common.PARSER_RULE_CONTEXT_OBJECT_TYPE_START:
		alternativeRules = objectTypeStart
	case common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_START:
		alternativeRules = objectConstructorStart
	case common.PARSER_RULE_CONTEXT_IMPORT_PREFIX_DECL:
		alternativeRules = importPrefixDecl
	case common.PARSER_RULE_CONTEXT_IMPORT_DECL_ORG_OR_MODULE_NAME_RHS:
		alternativeRules = importDeclOrgOrModuleNameRhs
	case common.PARSER_RULE_CONTEXT_AFTER_IMPORT_MODULE_NAME:
		alternativeRules = afterImportModuleName
	case common.PARSER_RULE_CONTEXT_OPTIONAL_ABSOLUTE_PATH:
		alternativeRules = optionalAbsolutePath
	case common.PARSER_RULE_CONTEXT_CONST_DECL_TYPE:
		alternativeRules = constDeclType
	case common.PARSER_RULE_CONTEXT_CONST_DECL_RHS:
		alternativeRules = constDeclRhs
	case common.PARSER_RULE_CONTEXT_PARAMETER_START:
		alternativeRules = parameterStart
	case common.PARSER_RULE_CONTEXT_PARAMETER_START_WITHOUT_ANNOTATION:
		alternativeRules = parameterStartWithoutAnnotation
	case common.PARSER_RULE_CONTEXT_ANNOT_DECL_OPTIONAL_TYPE:
		alternativeRules = annotDeclOptionalType
	case common.PARSER_RULE_CONTEXT_ANNOT_DECL_RHS:
		alternativeRules = annotDeclRhs
	case common.PARSER_RULE_CONTEXT_ANNOT_OPTIONAL_ATTACH_POINTS:
		alternativeRules = annotOptionalAttachPoints
	case common.PARSER_RULE_CONTEXT_ATTACH_POINT:
		alternativeRules = attachPoint
	case common.PARSER_RULE_CONTEXT_ATTACH_POINT_IDENT:
		alternativeRules = attachPointIdent
	case common.PARSER_RULE_CONTEXT_ATTACH_POINT_END:
		alternativeRules = attachPointEnd
	case common.PARSER_RULE_CONTEXT_XML_NAMESPACE_PREFIX_DECL:
		alternativeRules = xmlNamespacePrefixDecl
	case common.PARSER_RULE_CONTEXT_ENUM_MEMBER_START:
		alternativeRules = enumMemberStart
	case common.PARSER_RULE_CONTEXT_ENUM_MEMBER_RHS:
		alternativeRules = enumMemberRhs
	case common.PARSER_RULE_CONTEXT_ENUM_MEMBER_END:
		alternativeRules = enumMemberEnd
	case common.PARSER_RULE_CONTEXT_EXTERNAL_FUNC_BODY_OPTIONAL_ANNOTS:
		alternativeRules = externalFuncBodyOptionalAnnots
	case common.PARSER_RULE_CONTEXT_LIST_BP_OR_LIST_CONSTRUCTOR_MEMBER:
		alternativeRules = listBpOrListConstructorMember
	case common.PARSER_RULE_CONTEXT_TUPLE_TYPE_DESC_OR_LIST_CONST_MEMBER:
		alternativeRules = tupleTypeDescOrListConstMember
	case common.PARSER_RULE_CONTEXT_MAPPING_BP_OR_MAPPING_CONSTRUCTOR_MEMBER:
		alternativeRules = mappingBpOrMappingConstructorMember
	case common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC_START,
		common.PARSER_RULE_CONTEXT_ANON_FUNC_EXPRESSION_START:
		alternativeRules = funcTypeDescStart
	case common.PARSER_RULE_CONTEXT_MODULE_CLASS_DEFINITION_START:
		alternativeRules = moduleClassDefinitionStart
	case common.PARSER_RULE_CONTEXT_CLASS_DEF_WITHOUT_FIRST_QUALIFIER:
		alternativeRules = classDefWithoutFirstQualifier
	case common.PARSER_RULE_CONTEXT_CLASS_DEF_WITHOUT_SECOND_QUALIFIER:
		alternativeRules = classDefWithoutSecondQualifier
	case common.PARSER_RULE_CONTEXT_CLASS_DEF_WITHOUT_THIRD_QUALIFIER:
		alternativeRules = classDefWithoutThirdQualifier
	case common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_TYPE_REF:
		alternativeRules = objectConstructorRhs
	case common.PARSER_RULE_CONTEXT_OBJECT_FIELD_QUALIFIER:
		alternativeRules = objectFieldQualifier
	case common.PARSER_RULE_CONTEXT_CONFIG_VAR_DECL_RHS:
		alternativeRules = configVarDeclRhs
	case common.PARSER_RULE_CONTEXT_OPTIONAL_SERVICE_DECL_TYPE:
		alternativeRules = optionalServiceDeclType
	case common.PARSER_RULE_CONTEXT_SERVICE_IDENT_RHS:
		alternativeRules = serviceIdentRhs
	case common.PARSER_RULE_CONTEXT_ABSOLUTE_RESOURCE_PATH_START:
		alternativeRules = absoluteResourcePathStart
	case common.PARSER_RULE_CONTEXT_ABSOLUTE_RESOURCE_PATH_END:
		alternativeRules = absoluteResourcePathEnd
	case common.PARSER_RULE_CONTEXT_SERVICE_DECL_OR_VAR_DECL:
		alternativeRules = serviceDeclOrVarDecl
	case common.PARSER_RULE_CONTEXT_OPTIONAL_RELATIVE_PATH:
		alternativeRules = optionalRelativePath
	case common.PARSER_RULE_CONTEXT_RELATIVE_RESOURCE_PATH_START:
		alternativeRules = relativeResourcePathStart
	case common.PARSER_RULE_CONTEXT_RESOURCE_PATH_SEGMENT:
		alternativeRules = resourcePathSegment
	case common.PARSER_RULE_CONTEXT_PATH_PARAM_OPTIONAL_ANNOTS:
		alternativeRules = pathParamOptionalAnnots
	case common.PARSER_RULE_CONTEXT_PATH_PARAM_ELLIPSIS:
		alternativeRules = pathParamEllipsis
	case common.PARSER_RULE_CONTEXT_OPTIONAL_PATH_PARAM_NAME:
		alternativeRules = optionalPathParamName
	case common.PARSER_RULE_CONTEXT_RELATIVE_RESOURCE_PATH_END:
		alternativeRules = relativeResourcePathEnd
	case common.PARSER_RULE_CONTEXT_SERVICE_DECL_START:
		alternativeRules = serviceDeclStart
	case common.PARSER_RULE_CONTEXT_OPTIONAL_TYPE_PARAMETER:
		alternativeRules = optionalTypeParameter
	case common.PARSER_RULE_CONTEXT_MAP_TYPE_OR_TYPE_REF:
		alternativeRules = mapTypeOrTypeRef
	case common.PARSER_RULE_CONTEXT_OBJECT_TYPE_OR_TYPE_REF:
		alternativeRules = objectTypeOrTypeRef
	case common.PARSER_RULE_CONTEXT_STREAM_TYPE_OR_TYPE_REF:
		alternativeRules = streamTypeOrTypeRef
	case common.PARSER_RULE_CONTEXT_TABLE_TYPE_OR_TYPE_REF:
		alternativeRules = tableTypeOrTypeRef
	case common.PARSER_RULE_CONTEXT_PARAMETERIZED_TYPE_OR_TYPE_REF:
		alternativeRules = parameterizedTypeOrTypeRef
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS_OR_TYPE_REF:
		alternativeRules = typeDescRhsOrTypeRef
	case common.PARSER_RULE_CONTEXT_TRANSACTION_STMT_RHS_OR_TYPE_REF:
		alternativeRules = transactionStmtRhsOrTypeRef
	case common.PARSER_RULE_CONTEXT_TABLE_CONS_OR_QUERY_EXPR_OR_VAR_REF:
		alternativeRules = tableConsOrQueryExprOrVarRef
	case common.PARSER_RULE_CONTEXT_QUERY_EXPR_OR_VAR_REF:
		alternativeRules = queryExprOrVarRef
	case common.PARSER_RULE_CONTEXT_ERROR_CONS_EXPR_OR_VAR_REF:
		alternativeRules = errorConsExprOrVarRef
	case common.PARSER_RULE_CONTEXT_QUALIFIED_IDENTIFIER:
		alternativeRules = qualifiedIdentifier
	case common.PARSER_RULE_CONTEXT_MODULE_VAR_DECL_START:
		alternativeRules = moduleVarDeclStart
	case common.PARSER_RULE_CONTEXT_MODULE_VAR_WITHOUT_FIRST_QUAL:
		alternativeRules = moduleVarWithoutFirstQual
	case common.PARSER_RULE_CONTEXT_MODULE_VAR_WITHOUT_SECOND_QUAL:
		alternativeRules = moduleVarWithoutSecondQual
	case common.PARSER_RULE_CONTEXT_OBJECT_TYPE_WITHOUT_FIRST_QUALIFIER:
		alternativeRules = objectTypeWithoutFirstQualifier
	case common.PARSER_RULE_CONTEXT_FUNC_DEF_OR_TYPE_DESC_RHS:
		alternativeRules = funcDefOrTypeDescRhs
	case common.PARSER_RULE_CONTEXT_EXPR_START_OR_INFERRED_TYPEDESC_DEFAULT_START:
		alternativeRules = exprStartOrInferredTypedescDefaultStart
	case common.PARSER_RULE_CONTEXT_TYPE_CAST_PARAM_START_OR_INFERRED_TYPEDESC_DEFAULT_END:
		alternativeRules = typeCastParamStartOrInferredTypedescDefaultEnd
	case common.PARSER_RULE_CONTEXT_END_OF_PARAMS_OR_NEXT_PARAM_START:
		alternativeRules = endOfParamsOrNextParamStart
	case common.PARSER_RULE_CONTEXT_PARAM_START:
		alternativeRules = paramStart
	case common.PARSER_RULE_CONTEXT_PARAM_RHS:
		alternativeRules = paramRhs
	case common.PARSER_RULE_CONTEXT_FUNC_TYPE_PARAM_RHS:
		alternativeRules = funcTypeParamRhs
	case common.PARSER_RULE_CONTEXT_ANNOTATION_DECL_START:
		alternativeRules = annotationDeclStart
	case common.PARSER_RULE_CONTEXT_OPTIONAL_TOP_LEVEL_SEMICOLON:
		alternativeRules = optionalTopLevelSemicolon
	case common.PARSER_RULE_CONTEXT_TUPLE_MEMBER:
		alternativeRules = tupleMember
	default:
		return b.seekMatchInStmtRelatedAlternativePaths(currentCtx, lookahead, currentDepth, matchingRulesCount,
			isEntryPoint)
	}
	return b.seekInAlternativesPaths(lookahead, currentDepth, matchingRulesCount, alternativeRules, isEntryPoint)
}

func (b *ballerinaParserErrorHandler) seekMatchInStmtRelatedAlternativePaths(currentCtx common.ParserRuleContext, lookahead int, currentDepth int, matchingRulesCount int, isEntryPoint bool) (result *recoveryResult) {
	b.logStart("seekMatchInStmtRelatedAlternativePaths", currentCtx, lookahead, currentDepth, matchingRulesCount, isEntryPoint)
	var alternativeRules []common.ParserRuleContext
	switch currentCtx {
	case common.PARSER_RULE_CONTEXT_VAR_DECL_STMT_RHS:
		alternativeRules = varDeclRhs
	case common.PARSER_RULE_CONTEXT_STATEMENT, common.PARSER_RULE_CONTEXT_STATEMENT_WITHOUT_ANNOTS:
		result = b.seekInStatements(currentCtx, lookahead, currentDepth, matchingRulesCount, isEntryPoint)
		b.logEnd("seekMatchInStmtRelatedAlternativePaths", result, currentCtx, lookahead, currentDepth, matchingRulesCount, isEntryPoint)
		return result
	case common.PARSER_RULE_CONTEXT_TYPE_NAME_OR_VAR_NAME:
		alternativeRules = typeOrVarName
	case common.PARSER_RULE_CONTEXT_ELSE_BLOCK:
		alternativeRules = elseBlock
	case common.PARSER_RULE_CONTEXT_ELSE_BODY:
		alternativeRules = elseBody
	case common.PARSER_RULE_CONTEXT_CALL_STMT_START:
		alternativeRules = callStatement
	case common.PARSER_RULE_CONTEXT_RETURN_STMT_RHS:
		alternativeRules = returnRhs
	case common.PARSER_RULE_CONTEXT_ARRAY_LENGTH:
		alternativeRules = arrayLength
	case common.PARSER_RULE_CONTEXT_STMT_START_WITH_EXPR_RHS:
		alternativeRules = stmtStartWithExprRhs
	case common.PARSER_RULE_CONTEXT_EXPR_STMT_RHS:
		alternativeRules = exprStmtRhs
	case common.PARSER_RULE_CONTEXT_EXPRESSION_STATEMENT_START:
		alternativeRules = expressionStatementStart
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS:
		if !b.isInTypeDescContext() {
			abandonPath("assertion failed")
			result = nil
			b.logEnd("seekMatchInStmtRelatedAlternativePaths", result, currentCtx, lookahead, currentDepth, matchingRulesCount, isEntryPoint)
			return result
		}
		alternativeRules = typeDescRhs
	case common.PARSER_RULE_CONTEXT_STREAM_TYPE_FIRST_PARAM_RHS:
		alternativeRules = streamTypeFirstParamRhs
	case common.PARSER_RULE_CONTEXT_FUNCTION_KEYWORD_RHS:
		alternativeRules = functionKeywordRhs
	case common.PARSER_RULE_CONTEXT_FUNC_TYPE_FUNC_KEYWORD_RHS_START:
		alternativeRules = funcTypeFuncKeywordRhsStart
	case common.PARSER_RULE_CONTEXT_WORKER_NAME_RHS:
		alternativeRules = workerNameRhs
	case common.PARSER_RULE_CONTEXT_BINDING_PATTERN:
		alternativeRules = bindingPattern
	case common.PARSER_RULE_CONTEXT_LIST_BINDING_PATTERNS_START:
		alternativeRules = listBindingPatternsStart
	case common.PARSER_RULE_CONTEXT_LIST_BINDING_PATTERN_MEMBER_END:
		alternativeRules = listBindingPatternMemberEnd
	case common.PARSER_RULE_CONTEXT_LIST_BINDING_PATTERN_MEMBER:
		alternativeRules = listBindingPatternContents
	case common.PARSER_RULE_CONTEXT_MAPPING_BINDING_PATTERN_END:
		alternativeRules = mappingBindingPatternEnd
	case common.PARSER_RULE_CONTEXT_FIELD_BINDING_PATTERN_END:
		alternativeRules = fieldBindingPatternEnd
	case common.PARSER_RULE_CONTEXT_MAPPING_BINDING_PATTERN_MEMBER:
		alternativeRules = mappingBindingPatternMember
	case common.PARSER_RULE_CONTEXT_ERROR_BINDING_PATTERN_ERROR_KEYWORD_RHS:
		alternativeRules = errorBindingPatternErrorKeywordRhs
	case common.PARSER_RULE_CONTEXT_ERROR_ARG_LIST_BINDING_PATTERN_START:
		alternativeRules = errorArgListBindingPatternStart
	case common.PARSER_RULE_CONTEXT_ERROR_MESSAGE_BINDING_PATTERN_END:
		alternativeRules = errorMessageBindingPatternEnd
	case common.PARSER_RULE_CONTEXT_ERROR_MESSAGE_BINDING_PATTERN_RHS:
		alternativeRules = errorMessageBindingPatternRhs
	case common.PARSER_RULE_CONTEXT_ERROR_FIELD_BINDING_PATTERN:
		alternativeRules = errorFieldBindingPattern
	case common.PARSER_RULE_CONTEXT_ERROR_FIELD_BINDING_PATTERN_END:
		alternativeRules = errorFieldBindingPatternEnd
	case common.PARSER_RULE_CONTEXT_KEY_CONSTRAINTS_RHS:
		alternativeRules = keyConstraintsRhs
	case common.PARSER_RULE_CONTEXT_TABLE_TYPE_DESC_RHS:
		alternativeRules = tableTypeDescRhs
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TUPLE_RHS:
		alternativeRules = typeDescInTupleRhs
	case common.PARSER_RULE_CONTEXT_TUPLE_TYPE_MEMBER_RHS:
		alternativeRules = tupleTypeMemberRhs
	case common.PARSER_RULE_CONTEXT_LIST_CONSTRUCTOR_MEMBER_END:
		alternativeRules = listConstructorMemberEnd
	case common.PARSER_RULE_CONTEXT_NIL_OR_PARENTHESISED_TYPE_DESC_RHS:
		alternativeRules = nilOrParenthesisedTypeDescRhs
	case common.PARSER_RULE_CONTEXT_REMOTE_OR_RESOURCE_CALL_OR_ASYNC_SEND_RHS:
		alternativeRules = remoteOrResourceCallOrAsyncSendRhs
	case common.PARSER_RULE_CONTEXT_REMOTE_CALL_OR_ASYNC_SEND_END:
		alternativeRules = remoteCallOrAsyncSendEnd
	case common.PARSER_RULE_CONTEXT_OPTIONAL_RESOURCE_ACCESS_PATH:
		alternativeRules = optionalResourceAccessPath
	case common.PARSER_RULE_CONTEXT_RESOURCE_ACCESS_PATH_SEGMENT:
		alternativeRules = resourceAccessPathSegment
	case common.PARSER_RULE_CONTEXT_COMPUTED_SEGMENT_OR_REST_SEGMENT:
		alternativeRules = computedSegmentOrRestSegment
	case common.PARSER_RULE_CONTEXT_RESOURCE_ACCESS_SEGMENT_RHS:
		alternativeRules = resourceAccessSegmentRhs
	case common.PARSER_RULE_CONTEXT_OPTIONAL_RESOURCE_ACCESS_METHOD:
		alternativeRules = optionalResourceAccessMethod
	case common.PARSER_RULE_CONTEXT_OPTIONAL_RESOURCE_ACCESS_ACTION_ARG_LIST:
		alternativeRules = optionalResourceAccessActionArgList
	case common.PARSER_RULE_CONTEXT_RECEIVE_WORKERS:
		alternativeRules = receiveWorkers
	case common.PARSER_RULE_CONTEXT_RECEIVE_FIELD:
		alternativeRules = receiveField
	case common.PARSER_RULE_CONTEXT_RECEIVE_FIELD_END:
		alternativeRules = receiveFieldEnd
	case common.PARSER_RULE_CONTEXT_WAIT_KEYWORD_RHS:
		alternativeRules = waitKeywordRhs
	case common.PARSER_RULE_CONTEXT_WAIT_FIELD_NAME_RHS:
		alternativeRules = waitFieldNameRhs
	case common.PARSER_RULE_CONTEXT_WAIT_FIELD_END:
		alternativeRules = waitFieldEnd
	case common.PARSER_RULE_CONTEXT_WAIT_FUTURE_EXPR_END:
		alternativeRules = waitFutureExprEnd
	case common.PARSER_RULE_CONTEXT_OPTIONAL_PEER_WORKER:
		alternativeRules = optionalPeerWorker
	case common.PARSER_RULE_CONTEXT_ROLLBACK_RHS:
		alternativeRules = rollbackRhs
	case common.PARSER_RULE_CONTEXT_RETRY_KEYWORD_RHS:
		alternativeRules = retryKeywordRhs
	case common.PARSER_RULE_CONTEXT_RETRY_TYPE_PARAM_RHS:
		alternativeRules = retryTypeParamRhs
	case common.PARSER_RULE_CONTEXT_RETRY_BODY:
		alternativeRules = retryBody
	case common.PARSER_RULE_CONTEXT_STMT_START_BRACKETED_LIST_MEMBER:
		alternativeRules = listBpOrTupleTypeMember
	case common.PARSER_RULE_CONTEXT_STMT_START_BRACKETED_LIST_RHS:
		alternativeRules = listBpOrTupleTypeDescRhs
	case common.PARSER_RULE_CONTEXT_BRACKETED_LIST_MEMBER_END:
		alternativeRules = bracketedListMemberEnd
	case common.PARSER_RULE_CONTEXT_BRACKETED_LIST_MEMBER:
		alternativeRules = bracketedListMember
	case common.PARSER_RULE_CONTEXT_BRACKETED_LIST_RHS,
		common.PARSER_RULE_CONTEXT_BINDING_PATTERN_OR_EXPR_RHS,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_OR_EXPR_RHS:
		alternativeRules = bracketedListRhs
	case common.PARSER_RULE_CONTEXT_BINDING_PATTERN_OR_VAR_REF_RHS:
		alternativeRules = bindingPatternOrVarRefRhs
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS_OR_BP_RHS:
		alternativeRules = typeDescRhsOrBpRhs
	case common.PARSER_RULE_CONTEXT_LIST_BINDING_MEMBER_OR_ARRAY_LENGTH:
		alternativeRules = listBindingMemberOrArrayLength
	case common.PARSER_RULE_CONTEXT_MATCH_PATTERN_LIST_MEMBER_RHS:
		alternativeRules = matchPatternListMemberRhs
	case common.PARSER_RULE_CONTEXT_MATCH_PATTERN_START:
		alternativeRules = matchPatternStart
	case common.PARSER_RULE_CONTEXT_LIST_MATCH_PATTERNS_START:
		alternativeRules = listMatchPatternsStart
	case common.PARSER_RULE_CONTEXT_LIST_MATCH_PATTERN_MEMBER:
		alternativeRules = listMatchPatternMember
	case common.PARSER_RULE_CONTEXT_LIST_MATCH_PATTERN_MEMBER_RHS:
		alternativeRules = listMatchPatternMemberRhs
	case common.PARSER_RULE_CONTEXT_FIELD_MATCH_PATTERNS_START:
		alternativeRules = fieldMatchPatternsStart
	case common.PARSER_RULE_CONTEXT_FIELD_MATCH_PATTERN_MEMBER:
		alternativeRules = fieldMatchPatternMember
	case common.PARSER_RULE_CONTEXT_FIELD_MATCH_PATTERN_MEMBER_RHS:
		alternativeRules = fieldMatchPatternMemberRhs
	case common.PARSER_RULE_CONTEXT_ERROR_MATCH_PATTERN_OR_CONST_PATTERN:
		alternativeRules = errorMatchPatternOrConstPattern
	case common.PARSER_RULE_CONTEXT_ERROR_MATCH_PATTERN_ERROR_KEYWORD_RHS:
		alternativeRules = errorMatchPatternErrorKeywordRhs
	case common.PARSER_RULE_CONTEXT_ERROR_ARG_LIST_MATCH_PATTERN_START:
		alternativeRules = errorArgListMatchPatternStart
	case common.PARSER_RULE_CONTEXT_ERROR_MESSAGE_MATCH_PATTERN_END:
		alternativeRules = errorMessageMatchPatternEnd
	case common.PARSER_RULE_CONTEXT_ERROR_MESSAGE_MATCH_PATTERN_RHS:
		alternativeRules = errorMessageMatchPatternRhs
	case common.PARSER_RULE_CONTEXT_ERROR_FIELD_MATCH_PATTERN:
		alternativeRules = errorFieldMatchPattern
	case common.PARSER_RULE_CONTEXT_ERROR_FIELD_MATCH_PATTERN_RHS:
		alternativeRules = errorFieldMatchPatternRhs
	case common.PARSER_RULE_CONTEXT_NAMED_ARG_MATCH_PATTERN_RHS:
		alternativeRules = namedArgMatchPatternRhs
	case common.PARSER_RULE_CONTEXT_JOIN_CLAUSE_START:
		alternativeRules = joinClauseStart
	case common.PARSER_RULE_CONTEXT_INTERMEDIATE_CLAUSE_START:
		alternativeRules = intermediateClauseStart
	case common.PARSER_RULE_CONTEXT_REGULAR_COMPOUND_STMT_RHS:
		alternativeRules = regularCompoundStmtRhs
	case common.PARSER_RULE_CONTEXT_NAMED_WORKER_DECL_START:
		alternativeRules = namedWorkerDeclStart
	case common.PARSER_RULE_CONTEXT_ASSIGNMENT_STMT_RHS:
		alternativeRules = assignmentStmtRhs
	default:
		result = b.seekMatchInExprRelatedAlternativePaths(currentCtx, lookahead, currentDepth, matchingRulesCount,
			isEntryPoint)
		b.logEnd("seekMatchInStmtRelatedAlternativePaths", result, currentCtx, lookahead, currentDepth, matchingRulesCount, isEntryPoint)
		return result
	}
	result = b.seekInAlternativesPaths(lookahead, currentDepth, matchingRulesCount, alternativeRules, isEntryPoint)
	b.logEnd("seekMatchInStmtRelatedAlternativePaths", result, currentCtx, lookahead, currentDepth, matchingRulesCount, isEntryPoint)
	return result
}

func (b *ballerinaParserErrorHandler) seekMatchInExprRelatedAlternativePaths(currentCtx common.ParserRuleContext, lookahead int, currentDepth int, matchingRulesCount int, isEntryPoint bool) (result *recoveryResult) {
	b.logStart("seekMatchInExprRelatedAlternativePaths", currentCtx, lookahead, currentDepth, matchingRulesCount, isEntryPoint)
	var alternativeRules []common.ParserRuleContext
	switch currentCtx {
	case common.PARSER_RULE_CONTEXT_EXPRESSION, common.PARSER_RULE_CONTEXT_TERMINAL_EXPRESSION:
		alternativeRules = expressionStart
	case common.PARSER_RULE_CONTEXT_ARG_START:
		alternativeRules = argStart
	case common.PARSER_RULE_CONTEXT_ARG_START_OR_ARG_LIST_END:
		alternativeRules = argStartOrArgListEnd
	case common.PARSER_RULE_CONTEXT_NAMED_OR_POSITIONAL_ARG_RHS:
		alternativeRules = namedOrPositionalArgRhs
	case common.PARSER_RULE_CONTEXT_ARG_END:
		alternativeRules = argEnd
	case common.PARSER_RULE_CONTEXT_ACCESS_EXPRESSION:
		result = b.seekInAccessExpression(currentCtx, lookahead, currentDepth, matchingRulesCount, isEntryPoint)
		b.logEnd("seekMatchInExprRelatedAlternativePaths", result, currentCtx, lookahead, currentDepth, matchingRulesCount, isEntryPoint)
		return result
	case common.PARSER_RULE_CONTEXT_FIRST_MAPPING_FIELD:
		alternativeRules = firstMappingFieldStart
	case common.PARSER_RULE_CONTEXT_MAPPING_FIELD:
		alternativeRules = mappingFieldStart
	case common.PARSER_RULE_CONTEXT_SPECIFIC_FIELD:
		alternativeRules = specificField
	case common.PARSER_RULE_CONTEXT_SPECIFIC_FIELD_RHS:
		alternativeRules = specificFieldRhs
	case common.PARSER_RULE_CONTEXT_MAPPING_FIELD_END:
		alternativeRules = mappingFieldEnd
	case common.PARSER_RULE_CONTEXT_LET_VAR_DECL_START:
		alternativeRules = letVarDeclStart
	case common.PARSER_RULE_CONTEXT_ORDER_KEY_LIST_END:
		alternativeRules = orderKeyListEnd
	case common.PARSER_RULE_CONTEXT_GROUPING_KEY_LIST_ELEMENT:
		alternativeRules = groupingKeyListElement
	case common.PARSER_RULE_CONTEXT_GROUPING_KEY_LIST_ELEMENT_END:
		alternativeRules = groupingKeyListElementEnd
	case common.PARSER_RULE_CONTEXT_TEMPLATE_MEMBER:
		alternativeRules = templateMember
	case common.PARSER_RULE_CONTEXT_TEMPLATE_STRING_RHS:
		alternativeRules = templateStringRhs
	case common.PARSER_RULE_CONTEXT_CONSTANT_EXPRESSION_START:
		alternativeRules = constantExpression
	case common.PARSER_RULE_CONTEXT_LIST_CONSTRUCTOR_FIRST_MEMBER:
		alternativeRules = listConstructorFirstMember
	case common.PARSER_RULE_CONTEXT_LIST_CONSTRUCTOR_MEMBER:
		alternativeRules = listConstructorMember
	case common.PARSER_RULE_CONTEXT_TYPE_CAST_PARAM:
		alternativeRules = typeCastParam
	case common.PARSER_RULE_CONTEXT_TYPE_CAST_PARAM_RHS:
		alternativeRules = typeCastParamRhs
	case common.PARSER_RULE_CONTEXT_TABLE_KEYWORD_RHS:
		alternativeRules = tableKeywordRhs
	case common.PARSER_RULE_CONTEXT_ROW_LIST_RHS:
		alternativeRules = rowListRhs
	case common.PARSER_RULE_CONTEXT_TABLE_ROW_END:
		alternativeRules = tableRowEnd
	case common.PARSER_RULE_CONTEXT_KEY_SPECIFIER_RHS:
		alternativeRules = keySpecifierRhs
	case common.PARSER_RULE_CONTEXT_TABLE_KEY_RHS:
		alternativeRules = tableKeyRhs
	case common.PARSER_RULE_CONTEXT_NEW_KEYWORD_RHS:
		alternativeRules = newKeywordRhs
	case common.PARSER_RULE_CONTEXT_TABLE_CONSTRUCTOR_OR_QUERY_START:
		alternativeRules = tableConstructorOrQueryStart
	case common.PARSER_RULE_CONTEXT_TABLE_CONSTRUCTOR_OR_QUERY_RHS:
		alternativeRules = tableConstructorOrQueryRhs
	case common.PARSER_RULE_CONTEXT_QUERY_PIPELINE_RHS:
		alternativeRules = queryPipelineRhs
	case common.PARSER_RULE_CONTEXT_BRACED_EXPR_OR_ANON_FUNC_PARAM_RHS,
		common.PARSER_RULE_CONTEXT_ANON_FUNC_PARAM_RHS:
		alternativeRules = bracedExprOrAnonFuncParamRhs
	case common.PARSER_RULE_CONTEXT_PARAM_END:
		alternativeRules = paramEnd
	case common.PARSER_RULE_CONTEXT_ANNOTATION_REF_RHS:
		alternativeRules = annotationRefRhs
	case common.PARSER_RULE_CONTEXT_INFER_PARAM_END_OR_PARENTHESIS_END:
		alternativeRules = inferParamEndOrParenthesisEnd
	case common.PARSER_RULE_CONTEXT_XML_NAVIGATE_EXPR:
		alternativeRules = xmlNavigateExpr
	case common.PARSER_RULE_CONTEXT_XML_NAME_PATTERN_RHS:
		alternativeRules = xmlNamePatternRhs
	case common.PARSER_RULE_CONTEXT_XML_ATOMIC_NAME_PATTERN_START:
		alternativeRules = xmlAtomicNamePatternStart
	case common.PARSER_RULE_CONTEXT_XML_ATOMIC_NAME_IDENTIFIER_RHS:
		alternativeRules = xmlAtomicNameIdentifierRhs
	case common.PARSER_RULE_CONTEXT_XML_STEP_START:
		alternativeRules = xmlStepStart
	case common.PARSER_RULE_CONTEXT_XML_STEP_EXTEND:
		alternativeRules = xmlStepExtend
	case common.PARSER_RULE_CONTEXT_XML_STEP_START_END:
		alternativeRules = xmlStepStartEnd
	case common.PARSER_RULE_CONTEXT_OPTIONAL_MATCH_GUARD:
		alternativeRules = optionalMatchGuard
	case common.PARSER_RULE_CONTEXT_MEMBER_ACCESS_KEY_EXPR_END:
		alternativeRules = memberAccessKeyExprEnd
	case common.PARSER_RULE_CONTEXT_LISTENERS_LIST_END:
		alternativeRules = listenersListEnd
	case common.PARSER_RULE_CONTEXT_OBJECT_CONS_WITHOUT_FIRST_QUALIFIER:
		alternativeRules = objectConsWithoutFirstQualifier
	case common.PARSER_RULE_CONTEXT_RESULT_CLAUSE:
		alternativeRules = resultClause
	case common.PARSER_RULE_CONTEXT_EXPRESSION_RHS:
		result = b.seekMatchInExpressionRhs(lookahead, currentDepth, matchingRulesCount, isEntryPoint, false)
		b.logEnd("seekMatchInExprRelatedAlternativePaths", result, currentCtx, lookahead, currentDepth, matchingRulesCount, isEntryPoint)
		return result
	case common.PARSER_RULE_CONTEXT_VARIABLE_REF_RHS:
		result = b.seekMatchInExpressionRhs(lookahead, currentDepth, matchingRulesCount, isEntryPoint, true)
		b.logEnd("seekMatchInExprRelatedAlternativePaths", result, currentCtx, lookahead, currentDepth, matchingRulesCount, isEntryPoint)
		return result
	case common.PARSER_RULE_CONTEXT_ERROR_CONSTRUCTOR_RHS:
		alternativeRules = errorConstructorRhs
	case common.PARSER_RULE_CONTEXT_SINGLE_OR_ALTERNATE_WORKER_SEPARATOR:
		alternativeRules = singleOrAlternateWorkerSeparator
	case common.PARSER_RULE_CONTEXT_NATURAL_EXPRESSION_START:
		alternativeRules = naturalExpressionStart
	case common.PARSER_RULE_CONTEXT_OPTIONAL_PARENTHESIZED_ARG_LIST:
		alternativeRules = optionalParenthesizedArgList
	default:
		abandonPath("seekMatchInExprRelatedAlternativePaths found: " + currentCtx.String())
		result = nil
		b.logEnd("seekMatchInExprRelatedAlternativePaths", result, currentCtx, lookahead, currentDepth, matchingRulesCount, isEntryPoint)
		return result
	}
	result = b.seekInAlternativesPaths(lookahead, currentDepth, matchingRulesCount, alternativeRules, isEntryPoint)
	b.logEnd("seekMatchInExprRelatedAlternativePaths", result, currentCtx, lookahead, currentDepth, matchingRulesCount, isEntryPoint)
	return result
}

func (b *ballerinaParserErrorHandler) seekInStatements(currentCtx common.ParserRuleContext, lookahead int, currentDepth int, currentMatches int, isEntryPoint bool) *recoveryResult {
	nextToken := b.tokenReader.PeekN(lookahead)
	if nextToken.Kind() == cst.SEMICOLON_TOKEN {
		b.needed -= currentMatches
		result := b.seekMatchInSubTree(common.PARSER_RULE_CONTEXT_STATEMENT, lookahead+1, currentDepth+1,
			isEntryPoint)
		b.needed += currentMatches
		result.pushFix(b.newSolution(actionRemove, currentCtx, nextToken.Kind(), b.tokenReader.builder.Text(nextToken), currentDepth))
		return b.getFinalResult(currentMatches, result)
	}
	return b.seekInAlternativesPaths(lookahead, currentDepth, currentMatches, statements, isEntryPoint)
}

func (b *ballerinaParserErrorHandler) seekInAccessExpression(currentCtx common.ParserRuleContext, lookahead int, currentDepth int, currentMatches int, isEntryPoint bool) *recoveryResult {
	nextToken := b.tokenReader.PeekN(lookahead)
	currentDepth++
	if nextToken.Kind() != cst.IDENTIFIER_TOKEN {
		return b.fixAndContinue(currentCtx, lookahead, currentDepth, currentMatches, isEntryPoint)
	}
	var nextContext common.ParserRuleContext
	nextNextToken := b.tokenReader.PeekN(lookahead + 1)
	switch nextNextToken.Kind() {
	case cst.OPEN_PAREN_TOKEN:
		nextContext = common.PARSER_RULE_CONTEXT_OPEN_PARENTHESIS
	case cst.DOT_TOKEN:
		nextContext = common.PARSER_RULE_CONTEXT_DOT
	case cst.OPEN_BRACKET_TOKEN:
		nextContext = common.PARSER_RULE_CONTEXT_MEMBER_ACCESS_KEY_EXPR
	default:
		nextContext = b.getNextRuleForExpr()
	}
	currentMatches++
	lookahead++
	b.needed -= currentMatches
	result := b.SeekMatch(nextContext, lookahead, currentDepth, isEntryPoint)
	b.needed += currentMatches
	return b.getFinalResult(currentMatches, result)
}

func (b *ballerinaParserErrorHandler) seekMatchInExpressionRhs(lookahead int, currentDepth int, currentMatches int, isEntryPoint bool, allowFuncCall bool) *recoveryResult {
	parentCtx := b.GetParentContext()
	var alternatives []common.ParserRuleContext
	switch parentCtx {
	case common.PARSER_RULE_CONTEXT_ARG_LIST:
		alternatives = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_COMMA, common.PARSER_RULE_CONTEXT_BINARY_OPERATOR, common.PARSER_RULE_CONTEXT_DOT, common.PARSER_RULE_CONTEXT_ANNOT_CHAINING_TOKEN, common.PARSER_RULE_CONTEXT_OPTIONAL_CHAINING_TOKEN, common.PARSER_RULE_CONTEXT_CONDITIONAL_EXPRESSION, common.PARSER_RULE_CONTEXT_XML_NAVIGATE_EXPR, common.PARSER_RULE_CONTEXT_MEMBER_ACCESS_KEY_EXPR, common.PARSER_RULE_CONTEXT_ARG_LIST_END}
	case common.PARSER_RULE_CONTEXT_MAPPING_CONSTRUCTOR,
		common.PARSER_RULE_CONTEXT_MULTI_WAIT_FIELDS,
		common.PARSER_RULE_CONTEXT_MAPPING_BP_OR_MAPPING_CONSTRUCTOR:
		alternatives = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLOSE_BRACE, common.PARSER_RULE_CONTEXT_COMMA, common.PARSER_RULE_CONTEXT_BINARY_OPERATOR, common.PARSER_RULE_CONTEXT_DOT, common.PARSER_RULE_CONTEXT_ANNOT_CHAINING_TOKEN, common.PARSER_RULE_CONTEXT_OPTIONAL_CHAINING_TOKEN, common.PARSER_RULE_CONTEXT_CONDITIONAL_EXPRESSION, common.PARSER_RULE_CONTEXT_XML_NAVIGATE_EXPR, common.PARSER_RULE_CONTEXT_MEMBER_ACCESS_KEY_EXPR}
	case common.PARSER_RULE_CONTEXT_COMPUTED_FIELD_NAME:
		alternatives = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLOSE_BRACKET, common.PARSER_RULE_CONTEXT_BINARY_OPERATOR, common.PARSER_RULE_CONTEXT_DOT, common.PARSER_RULE_CONTEXT_ANNOT_CHAINING_TOKEN, common.PARSER_RULE_CONTEXT_OPTIONAL_CHAINING_TOKEN, common.PARSER_RULE_CONTEXT_CONDITIONAL_EXPRESSION, common.PARSER_RULE_CONTEXT_XML_NAVIGATE_EXPR, common.PARSER_RULE_CONTEXT_MEMBER_ACCESS_KEY_EXPR, common.PARSER_RULE_CONTEXT_OPEN_BRACKET}
	case common.PARSER_RULE_CONTEXT_LISTENERS_LIST:
		alternatives = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_LISTENERS_LIST_END, common.PARSER_RULE_CONTEXT_BINARY_OPERATOR, common.PARSER_RULE_CONTEXT_DOT, common.PARSER_RULE_CONTEXT_ANNOT_CHAINING_TOKEN, common.PARSER_RULE_CONTEXT_OPTIONAL_CHAINING_TOKEN, common.PARSER_RULE_CONTEXT_CONDITIONAL_EXPRESSION, common.PARSER_RULE_CONTEXT_XML_NAVIGATE_EXPR, common.PARSER_RULE_CONTEXT_MEMBER_ACCESS_KEY_EXPR}
	case common.PARSER_RULE_CONTEXT_LIST_CONSTRUCTOR,
		common.PARSER_RULE_CONTEXT_MEMBER_ACCESS_KEY_EXPR,
		common.PARSER_RULE_CONTEXT_BRACKETED_LIST,
		common.PARSER_RULE_CONTEXT_STMT_START_BRACKETED_LIST:
		alternatives = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_COMMA, common.PARSER_RULE_CONTEXT_BINARY_OPERATOR, common.PARSER_RULE_CONTEXT_DOT, common.PARSER_RULE_CONTEXT_ANNOT_CHAINING_TOKEN, common.PARSER_RULE_CONTEXT_OPTIONAL_CHAINING_TOKEN, common.PARSER_RULE_CONTEXT_CONDITIONAL_EXPRESSION, common.PARSER_RULE_CONTEXT_XML_NAVIGATE_EXPR, common.PARSER_RULE_CONTEXT_MEMBER_ACCESS_KEY_EXPR, common.PARSER_RULE_CONTEXT_CLOSE_BRACKET}
	case common.PARSER_RULE_CONTEXT_LET_EXPR_LET_VAR_DECL:
		alternatives = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_IN_KEYWORD, common.PARSER_RULE_CONTEXT_COMMA, common.PARSER_RULE_CONTEXT_BINARY_OPERATOR, common.PARSER_RULE_CONTEXT_DOT, common.PARSER_RULE_CONTEXT_ANNOT_CHAINING_TOKEN, common.PARSER_RULE_CONTEXT_OPTIONAL_CHAINING_TOKEN, common.PARSER_RULE_CONTEXT_CONDITIONAL_EXPRESSION, common.PARSER_RULE_CONTEXT_XML_NAVIGATE_EXPR, common.PARSER_RULE_CONTEXT_MEMBER_ACCESS_KEY_EXPR}
	case common.PARSER_RULE_CONTEXT_LET_CLAUSE_LET_VAR_DECL:
		alternatives = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_COMMA, common.PARSER_RULE_CONTEXT_BINARY_OPERATOR, common.PARSER_RULE_CONTEXT_DOT, common.PARSER_RULE_CONTEXT_ANNOT_CHAINING_TOKEN, common.PARSER_RULE_CONTEXT_OPTIONAL_CHAINING_TOKEN, common.PARSER_RULE_CONTEXT_CONDITIONAL_EXPRESSION, common.PARSER_RULE_CONTEXT_XML_NAVIGATE_EXPR, common.PARSER_RULE_CONTEXT_MEMBER_ACCESS_KEY_EXPR, common.PARSER_RULE_CONTEXT_LET_CLAUSE_END}
	case common.PARSER_RULE_CONTEXT_ORDER_KEY_LIST:
		alternatives = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_ORDER_DIRECTION, common.PARSER_RULE_CONTEXT_ORDER_KEY_LIST_END, common.PARSER_RULE_CONTEXT_BINARY_OPERATOR, common.PARSER_RULE_CONTEXT_DOT, common.PARSER_RULE_CONTEXT_ANNOT_CHAINING_TOKEN, common.PARSER_RULE_CONTEXT_OPTIONAL_CHAINING_TOKEN, common.PARSER_RULE_CONTEXT_CONDITIONAL_EXPRESSION, common.PARSER_RULE_CONTEXT_XML_NAVIGATE_EXPR, common.PARSER_RULE_CONTEXT_MEMBER_ACCESS_KEY_EXPR}
	case common.PARSER_RULE_CONTEXT_GROUP_BY_CLAUSE:
		alternatives = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_GROUPING_KEY_LIST_ELEMENT_END, common.PARSER_RULE_CONTEXT_BINARY_OPERATOR, common.PARSER_RULE_CONTEXT_DOT, common.PARSER_RULE_CONTEXT_ANNOT_CHAINING_TOKEN, common.PARSER_RULE_CONTEXT_OPTIONAL_CHAINING_TOKEN, common.PARSER_RULE_CONTEXT_CONDITIONAL_EXPRESSION, common.PARSER_RULE_CONTEXT_XML_NAVIGATE_EXPR, common.PARSER_RULE_CONTEXT_MEMBER_ACCESS_KEY_EXPR}
	case common.PARSER_RULE_CONTEXT_QUERY_EXPRESSION:
		alternatives = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_QUERY_PIPELINE_RHS, common.PARSER_RULE_CONTEXT_BINARY_OPERATOR, common.PARSER_RULE_CONTEXT_DOT, common.PARSER_RULE_CONTEXT_ANNOT_CHAINING_TOKEN, common.PARSER_RULE_CONTEXT_OPTIONAL_CHAINING_TOKEN, common.PARSER_RULE_CONTEXT_CONDITIONAL_EXPRESSION, common.PARSER_RULE_CONTEXT_XML_NAVIGATE_EXPR, common.PARSER_RULE_CONTEXT_MEMBER_ACCESS_KEY_EXPR}
	default:
		if b.isParameter(parentCtx) {
			alternatives = []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS, common.PARSER_RULE_CONTEXT_BINARY_OPERATOR, common.PARSER_RULE_CONTEXT_DOT, common.PARSER_RULE_CONTEXT_ANNOT_CHAINING_TOKEN, common.PARSER_RULE_CONTEXT_OPTIONAL_CHAINING_TOKEN, common.PARSER_RULE_CONTEXT_CONDITIONAL_EXPRESSION, common.PARSER_RULE_CONTEXT_XML_NAVIGATE_EXPR, common.PARSER_RULE_CONTEXT_MEMBER_ACCESS_KEY_EXPR, common.PARSER_RULE_CONTEXT_COMMA}
		}
	}
	if alternatives != nil {
		if allowFuncCall {
			alternatives = b.modifyAlternativesWithArgListStart(alternatives)
		}
		return b.seekInAlternativesPaths(lookahead, currentDepth, currentMatches, alternatives, isEntryPoint)
	}
	var nextContext common.ParserRuleContext
	if ((parentCtx == common.PARSER_RULE_CONTEXT_IF_BLOCK) || (parentCtx == common.PARSER_RULE_CONTEXT_WHILE_BLOCK)) || (parentCtx == common.PARSER_RULE_CONTEXT_FOREACH_STMT) {
		nextContext = common.PARSER_RULE_CONTEXT_BLOCK_STMT
	} else if parentCtx == common.PARSER_RULE_CONTEXT_MATCH_STMT {
		nextContext = common.PARSER_RULE_CONTEXT_MATCH_BODY
	} else if parentCtx == common.PARSER_RULE_CONTEXT_CALL_STMT {
		nextContext = common.PARSER_RULE_CONTEXT_METHOD_CALL_DOT
	} else if (((((b.isStatement(parentCtx) || (parentCtx == common.PARSER_RULE_CONTEXT_RECORD_FIELD)) || (parentCtx == common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_MEMBER)) || (parentCtx == common.PARSER_RULE_CONTEXT_CLASS_MEMBER)) || (parentCtx == common.PARSER_RULE_CONTEXT_OBJECT_TYPE_MEMBER)) || (parentCtx == common.PARSER_RULE_CONTEXT_LISTENER_DECL)) || (parentCtx == common.PARSER_RULE_CONTEXT_CONSTANT_DECL) {
		nextContext = common.PARSER_RULE_CONTEXT_SEMICOLON
	} else if parentCtx == common.PARSER_RULE_CONTEXT_ANNOTATIONS {
		nextContext = common.PARSER_RULE_CONTEXT_ANNOTATION_END
	} else if parentCtx == common.PARSER_RULE_CONTEXT_INTERPOLATION {
		nextContext = common.PARSER_RULE_CONTEXT_CLOSE_BRACE
	} else if (parentCtx == common.PARSER_RULE_CONTEXT_BRACED_EXPRESSION) || (parentCtx == common.PARSER_RULE_CONTEXT_BRACED_EXPR_OR_ANON_FUNC_PARAMS) {
		nextContext = common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS
	} else if parentCtx == common.PARSER_RULE_CONTEXT_FUNC_DEF {
		nextContext = common.PARSER_RULE_CONTEXT_SEMICOLON
	} else if parentCtx == common.PARSER_RULE_CONTEXT_ALTERNATE_WAIT_EXPRS {
		nextContext = common.PARSER_RULE_CONTEXT_ALTERNATE_WAIT_EXPR_LIST_END
	} else if parentCtx == common.PARSER_RULE_CONTEXT_CONDITIONAL_EXPRESSION {
		nextContext = common.PARSER_RULE_CONTEXT_COLON
	} else if parentCtx == common.PARSER_RULE_CONTEXT_ENUM_MEMBER_LIST {
		nextContext = common.PARSER_RULE_CONTEXT_ENUM_MEMBER_END
	} else if parentCtx == common.PARSER_RULE_CONTEXT_MATCH_BODY {
		nextContext = common.PARSER_RULE_CONTEXT_RIGHT_DOUBLE_ARROW
	} else if (parentCtx == common.PARSER_RULE_CONTEXT_SELECT_CLAUSE) || (parentCtx == common.PARSER_RULE_CONTEXT_COLLECT_CLAUSE) {
		nextToken := b.tokenReader.PeekN(lookahead)
		switch nextToken.Kind() {
		case cst.ON_KEYWORD, cst.CONFLICT_KEYWORD:
			nextContext = common.PARSER_RULE_CONTEXT_ON_CONFLICT_CLAUSE
		default:
			nextContext = common.PARSER_RULE_CONTEXT_QUERY_EXPRESSION_END
		}
	} else if parentCtx == common.PARSER_RULE_CONTEXT_JOIN_CLAUSE {
		nextContext = common.PARSER_RULE_CONTEXT_ON_CLAUSE
	} else if parentCtx == common.PARSER_RULE_CONTEXT_ON_CLAUSE {
		nextContext = common.PARSER_RULE_CONTEXT_EQUALS_KEYWORD
	} else if parentCtx == common.PARSER_RULE_CONTEXT_CLIENT_RESOURCE_ACCESS_ACTION {
		nextContext = common.PARSER_RULE_CONTEXT_CLOSE_BRACKET
	} else {
		abandonPath("seekMatchInExpressionRhs found: " + parentCtx.String())
		return nil
	}
	alternatives = b.getExpressionRhsAlternatives(nextContext)
	if allowFuncCall {
		alternatives = b.modifyAlternativesWithArgListStart(alternatives)
	}
	return b.seekInAlternativesPaths(lookahead, currentDepth, currentMatches, alternatives, isEntryPoint)
}

func (b *ballerinaParserErrorHandler) getExpressionRhsAlternatives(nextContext common.ParserRuleContext) []common.ParserRuleContext {
	if ((nextContext == common.PARSER_RULE_CONTEXT_SEMICOLON) || (nextContext == common.PARSER_RULE_CONTEXT_QUERY_EXPRESSION_END)) || (nextContext == common.PARSER_RULE_CONTEXT_MATCH_BODY) {
		return []common.ParserRuleContext{nextContext, common.PARSER_RULE_CONTEXT_BINARY_OPERATOR, common.PARSER_RULE_CONTEXT_IS_KEYWORD, common.PARSER_RULE_CONTEXT_DOT, common.PARSER_RULE_CONTEXT_ANNOT_CHAINING_TOKEN, common.PARSER_RULE_CONTEXT_OPTIONAL_CHAINING_TOKEN, common.PARSER_RULE_CONTEXT_CONDITIONAL_EXPRESSION, common.PARSER_RULE_CONTEXT_XML_NAVIGATE_EXPR, common.PARSER_RULE_CONTEXT_MEMBER_ACCESS_KEY_EXPR, common.PARSER_RULE_CONTEXT_RIGHT_ARROW, common.PARSER_RULE_CONTEXT_SYNC_SEND_TOKEN}
	}
	return []common.ParserRuleContext{common.PARSER_RULE_CONTEXT_BINARY_OPERATOR, common.PARSER_RULE_CONTEXT_IS_KEYWORD, common.PARSER_RULE_CONTEXT_DOT, common.PARSER_RULE_CONTEXT_ANNOT_CHAINING_TOKEN, common.PARSER_RULE_CONTEXT_OPTIONAL_CHAINING_TOKEN, common.PARSER_RULE_CONTEXT_CONDITIONAL_EXPRESSION, common.PARSER_RULE_CONTEXT_XML_NAVIGATE_EXPR, common.PARSER_RULE_CONTEXT_MEMBER_ACCESS_KEY_EXPR, common.PARSER_RULE_CONTEXT_RIGHT_ARROW, common.PARSER_RULE_CONTEXT_SYNC_SEND_TOKEN, nextContext}
}

func (b *ballerinaParserErrorHandler) modifyAlternativesWithArgListStart(alternatives []common.ParserRuleContext) []common.ParserRuleContext {
	// Create new slice with capacity for one additional element
	newAlternatives := make([]common.ParserRuleContext, len(alternatives)+1)
	// Copy all existing elements
	copy(newAlternatives, alternatives)
	// Add the new element at the end
	newAlternatives[len(alternatives)] = common.PARSER_RULE_CONTEXT_ARG_LIST_OPEN_PAREN
	return newAlternatives
}

func (b *ballerinaParserErrorHandler) GetNextRule(currentCtx common.ParserRuleContext, nextLookahead int) common.ParserRuleContext {
	if next, found := b.grammarNextRule(currentCtx, nextLookahead); found {
		return next
	}
	return b.handWrittenNextRule(currentCtx, nextLookahead)
}

func (b *ballerinaParserErrorHandler) handWrittenNextRule(currentCtx common.ParserRuleContext, nextLookahead int) common.ParserRuleContext {
	b.startContextIfRequired(currentCtx)
	var parentCtx common.ParserRuleContext
	var nextToken build.TransientNode
	switch currentCtx {
	case common.PARSER_RULE_CONTEXT_EOF:
		return common.PARSER_RULE_CONTEXT_EOF
	case common.PARSER_RULE_CONTEXT_COMP_UNIT:
		return common.PARSER_RULE_CONTEXT_TOP_LEVEL_NODE
	case common.PARSER_RULE_CONTEXT_FUNC_DEF:
		return common.PARSER_RULE_CONTEXT_FUNC_DEF_START
	case common.PARSER_RULE_CONTEXT_FUNC_DEF_FIRST_QUALIFIER:
		return common.PARSER_RULE_CONTEXT_FUNC_DEF_WITHOUT_FIRST_QUALIFIER
	case common.PARSER_RULE_CONTEXT_FUNC_TYPE_FIRST_QUALIFIER:
		return common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC_START_WITHOUT_FIRST_QUAL
	case common.PARSER_RULE_CONTEXT_FUNC_TYPE_SECOND_QUALIFIER,
		common.PARSER_RULE_CONTEXT_FUNC_DEF_SECOND_QUALIFIER,
		common.PARSER_RULE_CONTEXT_FUNC_DEF_OR_FUNC_TYPE:
		return common.PARSER_RULE_CONTEXT_FUNCTION_KEYWORD
	case common.PARSER_RULE_CONTEXT_ANON_FUNC_EXPRESSION:
		return common.PARSER_RULE_CONTEXT_ANON_FUNC_EXPRESSION_START
	case common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC:
		return common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC_START
	case common.PARSER_RULE_CONTEXT_EXTERNAL_FUNC_BODY:
		return common.PARSER_RULE_CONTEXT_ASSIGN_OP
	case common.PARSER_RULE_CONTEXT_FUNC_BODY_BLOCK:
		return common.PARSER_RULE_CONTEXT_OPEN_BRACE
	case common.PARSER_RULE_CONTEXT_STATEMENT, common.PARSER_RULE_CONTEXT_STATEMENT_WITHOUT_ANNOTS:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACE
	case common.PARSER_RULE_CONTEXT_ASSIGN_OP:
		return b.getNextRuleForEqualOp()
	case common.PARSER_RULE_CONTEXT_COMPOUND_BINARY_OPERATOR:
		return common.PARSER_RULE_CONTEXT_ASSIGN_OP
	case common.PARSER_RULE_CONTEXT_CLOSE_BRACE:
		return b.getNextRuleForCloseBrace(nextLookahead)
	case common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS:
		return b.getNextRuleForCloseParenthesis()
	case common.PARSER_RULE_CONTEXT_EXPRESSION, common.PARSER_RULE_CONTEXT_BASIC_LITERAL:
		return b.getNextRuleForExpr()
	case common.PARSER_RULE_CONTEXT_FUNC_NAME:
		grandParentCtx := b.GetGrandParentContext()
		if (grandParentCtx == common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_MEMBER) || (grandParentCtx == common.PARSER_RULE_CONTEXT_CLASS_MEMBER) {
			return common.PARSER_RULE_CONTEXT_OPTIONAL_RELATIVE_PATH
		}
		return common.PARSER_RULE_CONTEXT_OPEN_PARENTHESIS
	case common.PARSER_RULE_CONTEXT_OPEN_BRACE:
		return b.getNextRuleForOpenBrace()
	case common.PARSER_RULE_CONTEXT_OPEN_PARENTHESIS:
		return b.getNextRuleForOpenParenthesis()
	case common.PARSER_RULE_CONTEXT_SEMICOLON:
		return b.getNextRuleForSemicolon(nextLookahead)
	case common.PARSER_RULE_CONTEXT_SIMPLE_TYPE_DESCRIPTOR:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
	case common.PARSER_RULE_CONTEXT_VARIABLE_NAME, common.PARSER_RULE_CONTEXT_PARAMETER_NAME_RHS:
		return b.getNextRuleForVarName()
	case common.PARSER_RULE_CONTEXT_REQUIRED_PARAM,
		common.PARSER_RULE_CONTEXT_DEFAULTABLE_PARAM,
		common.PARSER_RULE_CONTEXT_REST_PARAM:
		return common.PARSER_RULE_CONTEXT_PARAM_START
	case common.PARSER_RULE_CONTEXT_REST_PARAM_RHS:
		b.SwitchContext(common.PARSER_RULE_CONTEXT_REST_PARAM)
		return common.PARSER_RULE_CONTEXT_ELLIPSIS
	case common.PARSER_RULE_CONTEXT_ASSIGNMENT_STMT:
		return common.PARSER_RULE_CONTEXT_VARIABLE_NAME
	case common.PARSER_RULE_CONTEXT_VAR_DECL_STMT:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TYPE_BINDING_PATTERN
	case common.PARSER_RULE_CONTEXT_EXPRESSION_RHS:
		return common.PARSER_RULE_CONTEXT_BINARY_OPERATOR
	case common.PARSER_RULE_CONTEXT_BINARY_OPERATOR:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_COMMA:
		return b.getNextRuleForComma()
	case common.PARSER_RULE_CONTEXT_AFTER_PARAMETER_TYPE:
		return b.getNextRuleForParamType()
	case common.PARSER_RULE_CONTEXT_MODULE_TYPE_DEFINITION:
		return common.PARSER_RULE_CONTEXT_TYPE_KEYWORD
	case common.PARSER_RULE_CONTEXT_CLOSED_RECORD_BODY_END:
		b.EndContext()
		nextToken = b.tokenReader.PeekN(nextLookahead)
		if nextToken.Kind() == cst.EOF_TOKEN {
			return common.PARSER_RULE_CONTEXT_EOF
		}
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
	case common.PARSER_RULE_CONTEXT_CLOSED_RECORD_BODY_START:
		return common.PARSER_RULE_CONTEXT_RECORD_FIELD_OR_RECORD_END
	case common.PARSER_RULE_CONTEXT_ELLIPSIS:
		parentCtx = b.GetParentContext()
		switch parentCtx {
		case common.PARSER_RULE_CONTEXT_MAPPING_CONSTRUCTOR,
			common.PARSER_RULE_CONTEXT_LIST_CONSTRUCTOR,
			common.PARSER_RULE_CONTEXT_ARG_LIST:
			return common.PARSER_RULE_CONTEXT_EXPRESSION
		case common.PARSER_RULE_CONTEXT_STMT_START_BRACKETED_LIST,
			common.PARSER_RULE_CONTEXT_BRACKETED_LIST,
			common.PARSER_RULE_CONTEXT_TUPLE_MEMBERS:
			return common.PARSER_RULE_CONTEXT_CLOSE_BRACKET
		case common.PARSER_RULE_CONTEXT_REST_MATCH_PATTERN:
			return common.PARSER_RULE_CONTEXT_VAR_KEYWORD
		case common.PARSER_RULE_CONTEXT_RELATIVE_RESOURCE_PATH:
			return common.PARSER_RULE_CONTEXT_OPTIONAL_PATH_PARAM_NAME
		case common.PARSER_RULE_CONTEXT_CLIENT_RESOURCE_ACCESS_ACTION:
			return common.PARSER_RULE_CONTEXT_EXPRESSION
		default:
			return common.PARSER_RULE_CONTEXT_VARIABLE_NAME
		}
	case common.PARSER_RULE_CONTEXT_QUESTION_MARK:
		return b.getNextRuleForQuestionMark()
	case common.PARSER_RULE_CONTEXT_RECORD_TYPE_DESCRIPTOR:
		return common.PARSER_RULE_CONTEXT_RECORD_KEYWORD
	case common.PARSER_RULE_CONTEXT_ASTERISK:
		parentCtx = b.GetParentContext()
		switch parentCtx {
		case common.PARSER_RULE_CONTEXT_ARRAY_TYPE_DESCRIPTOR:
			return common.PARSER_RULE_CONTEXT_CLOSE_BRACKET
		case common.PARSER_RULE_CONTEXT_XML_ATOMIC_NAME_PATTERN:
			b.EndContext()
			return common.PARSER_RULE_CONTEXT_XML_NAME_PATTERN_RHS
		case common.PARSER_RULE_CONTEXT_REQUIRED_PARAM,
			common.PARSER_RULE_CONTEXT_DEFAULTABLE_PARAM:
			return common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_PARAM
		default:
			return common.PARSER_RULE_CONTEXT_TYPE_REFERENCE_IN_TYPE_INCLUSION
		}
	case common.PARSER_RULE_CONTEXT_TYPE_NAME:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TYPE_DEF
	case common.PARSER_RULE_CONTEXT_OBJECT_TYPE_DESCRIPTOR:
		return common.PARSER_RULE_CONTEXT_OBJECT_TYPE_START
	case common.PARSER_RULE_CONTEXT_SECOND_OBJECT_CONS_QUALIFIER,
		common.PARSER_RULE_CONTEXT_SECOND_OBJECT_TYPE_QUALIFIER:
		return common.PARSER_RULE_CONTEXT_OBJECT_KEYWORD
	case common.PARSER_RULE_CONTEXT_FIRST_OBJECT_CONS_QUALIFIER:
		return common.PARSER_RULE_CONTEXT_OBJECT_CONS_WITHOUT_FIRST_QUALIFIER
	case common.PARSER_RULE_CONTEXT_FIRST_OBJECT_TYPE_QUALIFIER:
		return common.PARSER_RULE_CONTEXT_OBJECT_TYPE_WITHOUT_FIRST_QUALIFIER
	case common.PARSER_RULE_CONTEXT_OPEN_BRACKET:
		return b.getNextRuleForOpenBracket()
	case common.PARSER_RULE_CONTEXT_CLOSE_BRACKET:
		return b.getNextRuleForCloseBracket()
	case common.PARSER_RULE_CONTEXT_DOT:
		return b.getNextRuleForDot()
	case common.PARSER_RULE_CONTEXT_METHOD_CALL_DOT:
		return common.PARSER_RULE_CONTEXT_VARIABLE_NAME
	case common.PARSER_RULE_CONTEXT_BLOCK_STMT:
		return common.PARSER_RULE_CONTEXT_OPEN_BRACE
	case common.PARSER_RULE_CONTEXT_IF_BLOCK:
		return common.PARSER_RULE_CONTEXT_IF_KEYWORD
	case common.PARSER_RULE_CONTEXT_WHILE_BLOCK:
		return common.PARSER_RULE_CONTEXT_WHILE_KEYWORD
	case common.PARSER_RULE_CONTEXT_DO_BLOCK:
		return common.PARSER_RULE_CONTEXT_DO_KEYWORD
	case common.PARSER_RULE_CONTEXT_CALL_STMT:
		return common.PARSER_RULE_CONTEXT_CALL_STMT_START
	case common.PARSER_RULE_CONTEXT_PANIC_STMT:
		return common.PARSER_RULE_CONTEXT_PANIC_KEYWORD
	case common.PARSER_RULE_CONTEXT_FUNC_CALL:
		return common.PARSER_RULE_CONTEXT_IMPORT_PREFIX
	case common.PARSER_RULE_CONTEXT_IMPORT_PREFIX, common.PARSER_RULE_CONTEXT_NAMESPACE_PREFIX:
		return common.PARSER_RULE_CONTEXT_SEMICOLON
	case common.PARSER_RULE_CONTEXT_SLASH:
		parentCtx = b.GetParentContext()
		switch parentCtx {
		case common.PARSER_RULE_CONTEXT_ABSOLUTE_RESOURCE_PATH:
			return common.PARSER_RULE_CONTEXT_IDENTIFIER
		case common.PARSER_RULE_CONTEXT_RELATIVE_RESOURCE_PATH:
			return common.PARSER_RULE_CONTEXT_RESOURCE_PATH_SEGMENT
		case common.PARSER_RULE_CONTEXT_CLIENT_RESOURCE_ACCESS_ACTION:
			return common.PARSER_RULE_CONTEXT_RESOURCE_ACCESS_PATH_SEGMENT
		default:
			return common.PARSER_RULE_CONTEXT_IMPORT_MODULE_NAME
		}
	case common.PARSER_RULE_CONTEXT_IMPORT_ORG_OR_MODULE_NAME:
		return common.PARSER_RULE_CONTEXT_IMPORT_DECL_ORG_OR_MODULE_NAME_RHS
	case common.PARSER_RULE_CONTEXT_IMPORT_MODULE_NAME:
		return common.PARSER_RULE_CONTEXT_AFTER_IMPORT_MODULE_NAME
	case common.PARSER_RULE_CONTEXT_IMPORT_DECL:
		return common.PARSER_RULE_CONTEXT_IMPORT_KEYWORD
	case common.PARSER_RULE_CONTEXT_CONTINUE_STATEMENT:
		return common.PARSER_RULE_CONTEXT_CONTINUE_KEYWORD
	case common.PARSER_RULE_CONTEXT_BREAK_STATEMENT:
		return common.PARSER_RULE_CONTEXT_BREAK_KEYWORD
	case common.PARSER_RULE_CONTEXT_RETURN_STMT:
		return common.PARSER_RULE_CONTEXT_RETURN_KEYWORD
	case common.PARSER_RULE_CONTEXT_FAIL_STATEMENT:
		return common.PARSER_RULE_CONTEXT_FAIL_KEYWORD
	case common.PARSER_RULE_CONTEXT_ACCESS_EXPRESSION:
		return common.PARSER_RULE_CONTEXT_VARIABLE_REF
	case common.PARSER_RULE_CONTEXT_MAPPING_FIELD_NAME:
		return common.PARSER_RULE_CONTEXT_SPECIFIC_FIELD_RHS
	case common.PARSER_RULE_CONTEXT_COLON:
		return b.getNextRuleForColon()
	case common.PARSER_RULE_CONTEXT_VAR_REF_COLON:
		b.StartContext(common.PARSER_RULE_CONTEXT_VARIABLE_REF)
		return common.PARSER_RULE_CONTEXT_IDENTIFIER
	case common.PARSER_RULE_CONTEXT_TYPE_REF_COLON:
		b.StartContext(common.PARSER_RULE_CONTEXT_VAR_DECL_STMT)
		b.StartContext(common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TYPE_BINDING_PATTERN)
		return common.PARSER_RULE_CONTEXT_IDENTIFIER
	case common.PARSER_RULE_CONTEXT_STRING_LITERAL_TOKEN:
		parentCtx = b.GetParentContext()
		if parentCtx == common.PARSER_RULE_CONTEXT_SERVICE_DECL {
			return common.PARSER_RULE_CONTEXT_ON_KEYWORD
		}
		return common.PARSER_RULE_CONTEXT_COLON
	case common.PARSER_RULE_CONTEXT_COMPUTED_FIELD_NAME:
		return common.PARSER_RULE_CONTEXT_OPEN_BRACKET
	case common.PARSER_RULE_CONTEXT_LISTENERS_LIST:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_SERVICE_DECL:
		return common.PARSER_RULE_CONTEXT_SERVICE_DECL_START
	case common.PARSER_RULE_CONTEXT_SERVICE_DECL_QUALIFIER:
		return common.PARSER_RULE_CONTEXT_SERVICE_KEYWORD
	case common.PARSER_RULE_CONTEXT_LISTENER_DECL:
		return common.PARSER_RULE_CONTEXT_LISTENER_KEYWORD
	case common.PARSER_RULE_CONTEXT_CONSTANT_DECL:
		return common.PARSER_RULE_CONTEXT_CONST_KEYWORD
	case common.PARSER_RULE_CONTEXT_TYPEOF_EXPRESSION:
		return common.PARSER_RULE_CONTEXT_TYPEOF_KEYWORD
	case common.PARSER_RULE_CONTEXT_OPTIONAL_TYPE_DESCRIPTOR:
		return common.PARSER_RULE_CONTEXT_QUESTION_MARK
	case common.PARSER_RULE_CONTEXT_UNARY_EXPRESSION:
		return common.PARSER_RULE_CONTEXT_UNARY_OPERATOR
	case common.PARSER_RULE_CONTEXT_UNARY_OPERATOR:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_ARRAY_TYPE_DESCRIPTOR:
		return common.PARSER_RULE_CONTEXT_OPEN_BRACKET
	case common.PARSER_RULE_CONTEXT_AT:
		return common.PARSER_RULE_CONTEXT_ANNOT_REFERENCE
	case common.PARSER_RULE_CONTEXT_DOC_STRING:
		return common.PARSER_RULE_CONTEXT_ANNOTATIONS
	case common.PARSER_RULE_CONTEXT_ANNOTATIONS:
		return common.PARSER_RULE_CONTEXT_AT
	case common.PARSER_RULE_CONTEXT_MAPPING_CONSTRUCTOR:
		return common.PARSER_RULE_CONTEXT_OPEN_BRACE
	case common.PARSER_RULE_CONTEXT_VARIABLE_REF,
		common.PARSER_RULE_CONTEXT_TYPE_REFERENCE,
		common.PARSER_RULE_CONTEXT_TYPE_REFERENCE_IN_TYPE_INCLUSION,
		common.PARSER_RULE_CONTEXT_ANNOT_REFERENCE,
		common.PARSER_RULE_CONTEXT_FIELD_ACCESS_IDENTIFIER:
		return common.PARSER_RULE_CONTEXT_QUALIFIED_IDENTIFIER_START_IDENTIFIER
	case common.PARSER_RULE_CONTEXT_QUALIFIED_IDENTIFIER_START_IDENTIFIER,
		common.PARSER_RULE_CONTEXT_XML_ATOMIC_NAME_IDENTIFIER:
		nextToken = b.tokenReader.PeekN(nextLookahead)
		if nextToken.Kind() == cst.COLON_TOKEN {
			return common.PARSER_RULE_CONTEXT_COLON
		}
		fallthrough
	case common.PARSER_RULE_CONTEXT_IDENTIFIER,
		common.PARSER_RULE_CONTEXT_SIMPLE_TYPE_DESC_IDENTIFIER:
		return b.getNextRuleForIdentifier()
	case common.PARSER_RULE_CONTEXT_QUALIFIED_IDENTIFIER_PREDECLARED_PREFIX:
		return common.PARSER_RULE_CONTEXT_COLON
	case common.PARSER_RULE_CONTEXT_PATH_SEGMENT_IDENT:
		return common.PARSER_RULE_CONTEXT_RELATIVE_RESOURCE_PATH_END
	case common.PARSER_RULE_CONTEXT_NIL_LITERAL:
		return common.PARSER_RULE_CONTEXT_OPEN_PARENTHESIS
	case common.PARSER_RULE_CONTEXT_LOCAL_TYPE_DEFINITION_STMT:
		return common.PARSER_RULE_CONTEXT_TYPE_KEYWORD
	case common.PARSER_RULE_CONTEXT_RIGHT_ARROW:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_DECIMAL_INTEGER_LITERAL_TOKEN,
		common.PARSER_RULE_CONTEXT_HEX_INTEGER_LITERAL_TOKEN:
		return b.getNextRuleForDecimalIntegerLiteral()
	case common.PARSER_RULE_CONTEXT_EXPRESSION_STATEMENT:
		return common.PARSER_RULE_CONTEXT_EXPRESSION_STATEMENT_START
	case common.PARSER_RULE_CONTEXT_LOCK_STMT:
		return common.PARSER_RULE_CONTEXT_LOCK_KEYWORD
	case common.PARSER_RULE_CONTEXT_LOCK_KEYWORD:
		return common.PARSER_RULE_CONTEXT_BLOCK_STMT
	case common.PARSER_RULE_CONTEXT_RECORD_FIELD:
		return common.PARSER_RULE_CONTEXT_RECORD_FIELD_START
	case common.PARSER_RULE_CONTEXT_ANNOTATION_TAG:
		return common.PARSER_RULE_CONTEXT_ANNOT_OPTIONAL_ATTACH_POINTS
	case common.PARSER_RULE_CONTEXT_ANNOT_ATTACH_POINTS_LIST:
		return common.PARSER_RULE_CONTEXT_ATTACH_POINT
	case common.PARSER_RULE_CONTEXT_FIELD_IDENT,
		common.PARSER_RULE_CONTEXT_FUNCTION_IDENT,
		common.PARSER_RULE_CONTEXT_IDENT_AFTER_OBJECT_IDENT,
		common.PARSER_RULE_CONTEXT_SINGLE_KEYWORD_ATTACH_POINT_IDENT:
		return common.PARSER_RULE_CONTEXT_ATTACH_POINT_END
	case common.PARSER_RULE_CONTEXT_OBJECT_IDENT:
		return common.PARSER_RULE_CONTEXT_IDENT_AFTER_OBJECT_IDENT
	case common.PARSER_RULE_CONTEXT_RECORD_IDENT:
		return common.PARSER_RULE_CONTEXT_FIELD_IDENT
	case common.PARSER_RULE_CONTEXT_SERVICE_IDENT:
		return common.PARSER_RULE_CONTEXT_SERVICE_IDENT_RHS
	case common.PARSER_RULE_CONTEXT_REMOTE_IDENT:
		return common.PARSER_RULE_CONTEXT_FUNCTION_IDENT
	case common.PARSER_RULE_CONTEXT_ANNOTATION_DECL:
		return common.PARSER_RULE_CONTEXT_ANNOTATION_DECL_START
	case common.PARSER_RULE_CONTEXT_XML_NAMESPACE_DECLARATION:
		return common.PARSER_RULE_CONTEXT_XMLNS_KEYWORD
	case common.PARSER_RULE_CONTEXT_CONSTANT_EXPRESSION:
		return common.PARSER_RULE_CONTEXT_CONSTANT_EXPRESSION_START
	case common.PARSER_RULE_CONTEXT_NAMED_WORKER_DECL:
		return common.PARSER_RULE_CONTEXT_NAMED_WORKER_DECL_START
	case common.PARSER_RULE_CONTEXT_WORKER_NAME:
		return common.PARSER_RULE_CONTEXT_WORKER_NAME_RHS
	case common.PARSER_RULE_CONTEXT_FORK_STMT:
		return common.PARSER_RULE_CONTEXT_FORK_KEYWORD
	case common.PARSER_RULE_CONTEXT_XML_FILTER_EXPR:
		return common.PARSER_RULE_CONTEXT_DOT_LT_TOKEN
	case common.PARSER_RULE_CONTEXT_DOT_LT_TOKEN:
		return common.PARSER_RULE_CONTEXT_XML_NAME_PATTERN
	case common.PARSER_RULE_CONTEXT_XML_NAME_PATTERN:
		return common.PARSER_RULE_CONTEXT_XML_ATOMIC_NAME_PATTERN
	case common.PARSER_RULE_CONTEXT_XML_ATOMIC_NAME_PATTERN:
		return common.PARSER_RULE_CONTEXT_XML_ATOMIC_NAME_PATTERN_START
	case common.PARSER_RULE_CONTEXT_XML_STEP_EXPR:
		return common.PARSER_RULE_CONTEXT_XML_STEP_START
	case common.PARSER_RULE_CONTEXT_SLASH_ASTERISK_TOKEN:
		return common.PARSER_RULE_CONTEXT_EXPRESSION_RHS
	case common.PARSER_RULE_CONTEXT_DOUBLE_SLASH_DOUBLE_ASTERISK_LT_TOKEN,
		common.PARSER_RULE_CONTEXT_SLASH_LT_TOKEN:
		return common.PARSER_RULE_CONTEXT_XML_NAME_PATTERN
	case common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR:
		return common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_START
	case common.PARSER_RULE_CONTEXT_ABSOLUTE_RESOURCE_PATH:
		return common.PARSER_RULE_CONTEXT_ABSOLUTE_RESOURCE_PATH_START
	case common.PARSER_RULE_CONTEXT_ABSOLUTE_PATH_SINGLE_SLASH:
		return common.PARSER_RULE_CONTEXT_SERVICE_DECL_RHS
	case common.PARSER_RULE_CONTEXT_SERVICE_DECL_RHS:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_ON_KEYWORD
	case common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_BLOCK:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_OPEN_BRACE
	case common.PARSER_RULE_CONTEXT_SERVICE_VAR_DECL_RHS:
		b.SwitchContext(common.PARSER_RULE_CONTEXT_VAR_DECL_STMT)
		return common.PARSER_RULE_CONTEXT_TYPED_BINDING_PATTERN_TYPE_RHS
	case common.PARSER_RULE_CONTEXT_RELATIVE_RESOURCE_PATH:
		return common.PARSER_RULE_CONTEXT_RELATIVE_RESOURCE_PATH_START
	case common.PARSER_RULE_CONTEXT_RESOURCE_PATH_PARAM:
		return common.PARSER_RULE_CONTEXT_OPEN_BRACKET
	case common.PARSER_RULE_CONTEXT_RESOURCE_ACCESSOR_DEF_OR_DECL_RHS:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_OPEN_PARENTHESIS
	case common.PARSER_RULE_CONTEXT_ERROR_CONSTRUCTOR:
		return common.PARSER_RULE_CONTEXT_ERROR_KEYWORD
	case common.PARSER_RULE_CONTEXT_ERROR_CONS_ERROR_KEYWORD_RHS:
		b.StartContext(common.PARSER_RULE_CONTEXT_ERROR_CONSTRUCTOR)
		return common.PARSER_RULE_CONTEXT_ERROR_CONSTRUCTOR_RHS
	case common.PARSER_RULE_CONTEXT_LIST_BINDING_PATTERN_RHS:
		return b.getNextRuleForBindingPatternDefault()
	case common.PARSER_RULE_CONTEXT_TUPLE_MEMBERS:
		return common.PARSER_RULE_CONTEXT_TUPLE_MEMBER
	case common.PARSER_RULE_CONTEXT_SINGLE_OR_ALTERNATE_WORKER:
		return common.PARSER_RULE_CONTEXT_PEER_WORKER_NAME
	case common.PARSER_RULE_CONTEXT_XML_STEP_EXTENDS:
		return common.PARSER_RULE_CONTEXT_XML_STEP_EXTEND
	case common.PARSER_RULE_CONTEXT_XML_STEP_EXTEND_END,
		common.PARSER_RULE_CONTEXT_SINGLE_OR_ALTERNATE_WORKER_END:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_EXPRESSION_RHS
	default:
		return b.getNextRuleInternal(currentCtx, nextLookahead)
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleInternal(currentCtx common.ParserRuleContext, nextLookahead int) common.ParserRuleContext {
	var parentCtx common.ParserRuleContext
	var grandParentCtx common.ParserRuleContext
	switch currentCtx {
	case common.PARSER_RULE_CONTEXT_LIST_CONSTRUCTOR:
		return common.PARSER_RULE_CONTEXT_OPEN_BRACKET
	case common.PARSER_RULE_CONTEXT_FOREACH_STMT:
		return common.PARSER_RULE_CONTEXT_FOREACH_KEYWORD
	case common.PARSER_RULE_CONTEXT_TYPE_CAST:
		return common.PARSER_RULE_CONTEXT_LT
	case common.PARSER_RULE_CONTEXT_PIPE:
		parentCtx = b.GetParentContext()
		switch parentCtx {
		case common.PARSER_RULE_CONTEXT_ALTERNATE_WAIT_EXPRS:
			return common.PARSER_RULE_CONTEXT_EXPRESSION
		case common.PARSER_RULE_CONTEXT_XML_NAME_PATTERN:
			return common.PARSER_RULE_CONTEXT_XML_ATOMIC_NAME_PATTERN
		case common.PARSER_RULE_CONTEXT_MATCH_PATTERN:
			return common.PARSER_RULE_CONTEXT_MATCH_PATTERN_START
		case common.PARSER_RULE_CONTEXT_SINGLE_OR_ALTERNATE_WORKER:
			return common.PARSER_RULE_CONTEXT_PEER_WORKER_NAME
		default:
			return common.PARSER_RULE_CONTEXT_TYPE_DESCRIPTOR
		}
	case common.PARSER_RULE_CONTEXT_TABLE_CONSTRUCTOR:
		return common.PARSER_RULE_CONTEXT_OPEN_BRACKET
	case common.PARSER_RULE_CONTEXT_KEY_SPECIFIER:
		return common.PARSER_RULE_CONTEXT_KEY_KEYWORD
	case common.PARSER_RULE_CONTEXT_LET_EXPRESSION:
		return common.PARSER_RULE_CONTEXT_LET_KEYWORD
	case common.PARSER_RULE_CONTEXT_LET_EXPR_LET_VAR_DECL,
		common.PARSER_RULE_CONTEXT_LET_CLAUSE_LET_VAR_DECL:
		return common.PARSER_RULE_CONTEXT_LET_VAR_DECL_START
	case common.PARSER_RULE_CONTEXT_ORDER_KEY_LIST:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_END_OF_TYPE_DESC:
		return b.getNextRuleForTypeDescriptor()
	case common.PARSER_RULE_CONTEXT_TYPED_BINDING_PATTERN:
		return common.PARSER_RULE_CONTEXT_TYPE_DESCRIPTOR
	case common.PARSER_RULE_CONTEXT_BINDING_PATTERN_STARTING_IDENTIFIER:
		return common.PARSER_RULE_CONTEXT_VARIABLE_NAME
	case common.PARSER_RULE_CONTEXT_REST_BINDING_PATTERN:
		return common.PARSER_RULE_CONTEXT_ELLIPSIS
	case common.PARSER_RULE_CONTEXT_LIST_BINDING_PATTERN:
		return common.PARSER_RULE_CONTEXT_OPEN_BRACKET
	case common.PARSER_RULE_CONTEXT_MAPPING_BINDING_PATTERN:
		return common.PARSER_RULE_CONTEXT_OPEN_BRACE
	case common.PARSER_RULE_CONTEXT_FIELD_BINDING_PATTERN:
		return common.PARSER_RULE_CONTEXT_FIELD_BINDING_PATTERN_NAME
	case common.PARSER_RULE_CONTEXT_FIELD_BINDING_PATTERN_NAME:
		return common.PARSER_RULE_CONTEXT_FIELD_BINDING_PATTERN_END
	case common.PARSER_RULE_CONTEXT_LT:
		return b.getNextRuleForLt()
	case common.PARSER_RULE_CONTEXT_INFERRED_TYPEDESC_DEFAULT_START_LT:
		return common.PARSER_RULE_CONTEXT_INFERRED_TYPEDESC_DEFAULT_END_GT
	case common.PARSER_RULE_CONTEXT_GT:
		return b.getNextRuleForGt()
	case common.PARSER_RULE_CONTEXT_STREAM_TYPE_PARAM_START_TOKEN:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_STREAM_TYPE_DESC
	case common.PARSER_RULE_CONTEXT_INFERRED_TYPEDESC_DEFAULT_END_GT:
		return common.PARSER_RULE_CONTEXT_END_OF_PARAMS_OR_NEXT_PARAM_START
	case common.PARSER_RULE_CONTEXT_TYPE_CAST_PARAM_START:
		b.StartContext(common.PARSER_RULE_CONTEXT_TYPE_CAST)
		return common.PARSER_RULE_CONTEXT_TYPE_CAST_PARAM
	case common.PARSER_RULE_CONTEXT_TEMPLATE_END:
		return common.PARSER_RULE_CONTEXT_EXPRESSION_RHS
	case common.PARSER_RULE_CONTEXT_TEMPLATE_START:
		return common.PARSER_RULE_CONTEXT_TEMPLATE_BODY
	case common.PARSER_RULE_CONTEXT_TEMPLATE_BODY:
		return common.PARSER_RULE_CONTEXT_TEMPLATE_MEMBER
	case common.PARSER_RULE_CONTEXT_TEMPLATE_STRING:
		return common.PARSER_RULE_CONTEXT_TEMPLATE_STRING_RHS
	case common.PARSER_RULE_CONTEXT_INTERPOLATION_START_TOKEN:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_ARG_LIST_OPEN_PAREN:
		return common.PARSER_RULE_CONTEXT_ARG_LIST
	case common.PARSER_RULE_CONTEXT_ARG_LIST_END:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_ARG_LIST_CLOSE_PAREN
	case common.PARSER_RULE_CONTEXT_ARG_LIST_CLOSE_PAREN:
		parentCtx = b.GetParentContext()
		switch parentCtx {
		case common.PARSER_RULE_CONTEXT_ERROR_CONSTRUCTOR:
			b.EndContext()
		case common.PARSER_RULE_CONTEXT_XML_STEP_EXTENDS:
			return common.PARSER_RULE_CONTEXT_XML_STEP_EXTEND
		case common.PARSER_RULE_CONTEXT_CLIENT_RESOURCE_ACCESS_ACTION:
			return common.PARSER_RULE_CONTEXT_ACTION_END
		case common.PARSER_RULE_CONTEXT_NATURAL_EXPRESSION:
			return common.PARSER_RULE_CONTEXT_OPEN_BRACE
		default:
			// The argument list ends an expression.
		}
		return common.PARSER_RULE_CONTEXT_EXPRESSION_RHS
	case common.PARSER_RULE_CONTEXT_ARG_LIST:
		return common.PARSER_RULE_CONTEXT_ARG_START_OR_ARG_LIST_END
	case common.PARSER_RULE_CONTEXT_QUERY_EXPRESSION_END:
		b.EndContext()
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_EXPRESSION_RHS
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_ANNOTATION_DECL,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_BEFORE_IDENTIFIER,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_RECORD_FIELD,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_PARAM,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TYPE_BINDING_PATTERN,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TYPE_DEF,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_ANGLE_BRACKETS,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_RETURN_TYPE_DESC,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_EXPRESSION,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_STREAM_TYPE_DESC,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_PARENTHESIS,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TUPLE,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_SERVICE,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_PATH_PARAM,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_BEFORE_IDENTIFIER_IN_GROUPING_KEY:
		return common.PARSER_RULE_CONTEXT_TYPE_DESCRIPTOR
	case common.PARSER_RULE_CONTEXT_CLASS_DESCRIPTOR_IN_NEW_EXPR:
		return common.PARSER_RULE_CONTEXT_CLASS_DESCRIPTOR
	case common.PARSER_RULE_CONTEXT_VAR_DECL_STARTED_WITH_DENTIFIER,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS_IN_TYPED_BP:
		b.StartContext(common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TYPE_BINDING_PATTERN)
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
	case common.PARSER_RULE_CONTEXT_ROW_TYPE_PARAM:
		return common.PARSER_RULE_CONTEXT_LT
	case common.PARSER_RULE_CONTEXT_PARENTHESISED_TYPE_DESC_START:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_PARENTHESIS
	case common.PARSER_RULE_CONTEXT_SELECT_CLAUSE:
		return common.PARSER_RULE_CONTEXT_SELECT_KEYWORD
	case common.PARSER_RULE_CONTEXT_COLLECT_CLAUSE:
		return common.PARSER_RULE_CONTEXT_COLLECT_KEYWORD
	case common.PARSER_RULE_CONTEXT_WHERE_CLAUSE:
		return common.PARSER_RULE_CONTEXT_WHERE_KEYWORD
	case common.PARSER_RULE_CONTEXT_FROM_CLAUSE:
		return common.PARSER_RULE_CONTEXT_FROM_KEYWORD
	case common.PARSER_RULE_CONTEXT_LET_CLAUSE:
		return common.PARSER_RULE_CONTEXT_LET_KEYWORD
	case common.PARSER_RULE_CONTEXT_ORDER_BY_CLAUSE:
		return common.PARSER_RULE_CONTEXT_ORDER_KEYWORD
	case common.PARSER_RULE_CONTEXT_GROUP_BY_CLAUSE:
		return common.PARSER_RULE_CONTEXT_GROUP_KEYWORD
	case common.PARSER_RULE_CONTEXT_ON_CONFLICT_CLAUSE:
		return common.PARSER_RULE_CONTEXT_ON_KEYWORD
	case common.PARSER_RULE_CONTEXT_LIMIT_CLAUSE:
		return common.PARSER_RULE_CONTEXT_LIMIT_KEYWORD
	case common.PARSER_RULE_CONTEXT_JOIN_CLAUSE:
		return common.PARSER_RULE_CONTEXT_JOIN_CLAUSE_START
	case common.PARSER_RULE_CONTEXT_ON_CLAUSE:
		return common.PARSER_RULE_CONTEXT_ON_KEYWORD
	case common.PARSER_RULE_CONTEXT_QUERY_EXPRESSION:
		return common.PARSER_RULE_CONTEXT_FROM_CLAUSE
	case common.PARSER_RULE_CONTEXT_QUERY_CONSTRUCT_TYPE_RHS:
		b.StartContext(common.PARSER_RULE_CONTEXT_QUERY_EXPRESSION)
		return common.PARSER_RULE_CONTEXT_FROM_CLAUSE
	case common.PARSER_RULE_CONTEXT_EXPRESSION_START_TABLE_KEYWORD_RHS:
		b.StartContext(common.PARSER_RULE_CONTEXT_TABLE_CONSTRUCTOR_OR_QUERY_EXPRESSION)
		return common.PARSER_RULE_CONTEXT_TABLE_KEYWORD_RHS
	case common.PARSER_RULE_CONTEXT_QUERY_EXPRESSION_RHS:
		parentCtx = b.GetParentContext()
		if parentCtx == common.PARSER_RULE_CONTEXT_LET_CLAUSE_LET_VAR_DECL {
			b.EndContext()
		}
		return common.PARSER_RULE_CONTEXT_RESULT_CLAUSE
	case common.PARSER_RULE_CONTEXT_INTERMEDIATE_CLAUSE:
		parentCtx = b.GetParentContext()
		if parentCtx == common.PARSER_RULE_CONTEXT_LET_CLAUSE_LET_VAR_DECL {
			b.EndContext()
		}
		return common.PARSER_RULE_CONTEXT_INTERMEDIATE_CLAUSE_START
	case common.PARSER_RULE_CONTEXT_QUERY_ACTION_RHS:
		return common.PARSER_RULE_CONTEXT_DO_CLAUSE
	case common.PARSER_RULE_CONTEXT_TABLE_CONSTRUCTOR_OR_QUERY_EXPRESSION:
		return common.PARSER_RULE_CONTEXT_TABLE_CONSTRUCTOR_OR_QUERY_START
	case common.PARSER_RULE_CONTEXT_BITWISE_AND_OPERATOR:
		return common.PARSER_RULE_CONTEXT_TYPE_DESCRIPTOR
	case common.PARSER_RULE_CONTEXT_EXPR_FUNC_BODY_START:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_MODULE_LEVEL_AMBIGUOUS_FUNC_TYPE_DESC_RHS:
		b.EndContext()
		b.StartContext(common.PARSER_RULE_CONTEXT_VAR_DECL_STMT)
		b.StartContext(common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TYPE_BINDING_PATTERN)
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
	case common.PARSER_RULE_CONTEXT_STMT_LEVEL_AMBIGUOUS_FUNC_TYPE_DESC_RHS:
		b.EndContext()
		if !b.isInTypeDescContext() {
			b.SwitchContext(common.PARSER_RULE_CONTEXT_VAR_DECL_STMT)
			b.StartContext(common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TYPE_BINDING_PATTERN)
		}
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
	case common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC_END:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
	case common.PARSER_RULE_CONTEXT_BRACED_EXPR_OR_ANON_FUNC_PARAMS:
		return common.PARSER_RULE_CONTEXT_IMPLICIT_ANON_FUNC_PARAM
	case common.PARSER_RULE_CONTEXT_IMPLICIT_ANON_FUNC_PARAM:
		return common.PARSER_RULE_CONTEXT_BRACED_EXPR_OR_ANON_FUNC_PARAM_RHS
	case common.PARSER_RULE_CONTEXT_EXPLICIT_ANON_FUNC_EXPR_BODY_START:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_EXPR_FUNC_BODY_START
	case common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_MEMBER:
		return common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_MEMBER_START
	case common.PARSER_RULE_CONTEXT_CLASS_MEMBER, common.PARSER_RULE_CONTEXT_OBJECT_TYPE_MEMBER:
		return common.PARSER_RULE_CONTEXT_CLASS_MEMBER_OR_OBJECT_MEMBER_START
	case common.PARSER_RULE_CONTEXT_ANNOTATION_END:
		return b.getNextRuleForAnnotationEnd(nextLookahead)
	case common.PARSER_RULE_CONTEXT_PLUS_TOKEN, common.PARSER_RULE_CONTEXT_MINUS_TOKEN:
		return common.PARSER_RULE_CONTEXT_SIGNED_INT_OR_FLOAT_RHS
	case common.PARSER_RULE_CONTEXT_SIGNED_INT_OR_FLOAT_RHS:
		return b.getNextRuleForExpr()
	case common.PARSER_RULE_CONTEXT_TUPLE_TYPE_DESC_START:
		return common.PARSER_RULE_CONTEXT_TUPLE_MEMBERS
	case common.PARSER_RULE_CONTEXT_METHOD_NAME:
		parentCtx = b.GetParentContext()
		if parentCtx == common.PARSER_RULE_CONTEXT_XML_STEP_EXTENDS {
			return common.PARSER_RULE_CONTEXT_ARG_LIST_OPEN_PAREN
		}
		return common.PARSER_RULE_CONTEXT_OPTIONAL_RESOURCE_ACCESS_ACTION_ARG_LIST
	case common.PARSER_RULE_CONTEXT_DEFAULT_WORKER_NAME_IN_ASYNC_SEND:
		return common.PARSER_RULE_CONTEXT_SEMICOLON
	case common.PARSER_RULE_CONTEXT_SYNC_SEND_TOKEN:
		return common.PARSER_RULE_CONTEXT_PEER_WORKER_NAME
	case common.PARSER_RULE_CONTEXT_LEFT_ARROW_TOKEN:
		return common.PARSER_RULE_CONTEXT_RECEIVE_WORKERS
	case common.PARSER_RULE_CONTEXT_MULTI_RECEIVE_WORKERS:
		return common.PARSER_RULE_CONTEXT_OPEN_BRACE
	case common.PARSER_RULE_CONTEXT_RECEIVE_FIELD_NAME:
		return common.PARSER_RULE_CONTEXT_COLON
	case common.PARSER_RULE_CONTEXT_WAIT_FIELD_NAME:
		return common.PARSER_RULE_CONTEXT_WAIT_FIELD_NAME_RHS
	case common.PARSER_RULE_CONTEXT_ALTERNATE_WAIT_EXPR_LIST_END:
		return b.getNextRuleForWaitExprListEnd()
	case common.PARSER_RULE_CONTEXT_MULTI_WAIT_FIELDS:
		return common.PARSER_RULE_CONTEXT_OPEN_BRACE
	case common.PARSER_RULE_CONTEXT_ALTERNATE_WAIT_EXPRS:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_ANNOT_CHAINING_TOKEN:
		return common.PARSER_RULE_CONTEXT_FIELD_ACCESS_IDENTIFIER
	case common.PARSER_RULE_CONTEXT_DO_CLAUSE:
		return common.PARSER_RULE_CONTEXT_DO_KEYWORD
	case common.PARSER_RULE_CONTEXT_LET_CLAUSE_END:
		parentCtx = b.GetParentContext()
		if parentCtx == common.PARSER_RULE_CONTEXT_LET_CLAUSE_LET_VAR_DECL {
			b.EndContext()
			return common.PARSER_RULE_CONTEXT_QUERY_PIPELINE_RHS
		}
		return common.PARSER_RULE_CONTEXT_QUERY_PIPELINE_RHS
	case common.PARSER_RULE_CONTEXT_GROUP_BY_CLAUSE_END,
		common.PARSER_RULE_CONTEXT_ORDER_CLAUSE_END,
		common.PARSER_RULE_CONTEXT_JOIN_CLAUSE_END:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_QUERY_PIPELINE_RHS
	case common.PARSER_RULE_CONTEXT_MEMBER_ACCESS_KEY_EXPR:
		return common.PARSER_RULE_CONTEXT_OPEN_BRACKET
	case common.PARSER_RULE_CONTEXT_OPTIONAL_CHAINING_TOKEN:
		return common.PARSER_RULE_CONTEXT_FIELD_ACCESS_IDENTIFIER
	case common.PARSER_RULE_CONTEXT_CONDITIONAL_EXPRESSION:
		return common.PARSER_RULE_CONTEXT_QUESTION_MARK
	case common.PARSER_RULE_CONTEXT_TRANSACTION_STMT:
		return common.PARSER_RULE_CONTEXT_TRANSACTION_KEYWORD
	case common.PARSER_RULE_CONTEXT_RETRY_STMT:
		return common.PARSER_RULE_CONTEXT_RETRY_KEYWORD
	case common.PARSER_RULE_CONTEXT_ROLLBACK_STMT:
		return common.PARSER_RULE_CONTEXT_ROLLBACK_KEYWORD
	case common.PARSER_RULE_CONTEXT_MODULE_ENUM_DECLARATION:
		return common.PARSER_RULE_CONTEXT_ENUM_KEYWORD
	case common.PARSER_RULE_CONTEXT_MODULE_ENUM_NAME:
		return common.PARSER_RULE_CONTEXT_OPEN_BRACE
	case common.PARSER_RULE_CONTEXT_ENUM_MEMBER_LIST:
		return common.PARSER_RULE_CONTEXT_ENUM_MEMBER_START
	case common.PARSER_RULE_CONTEXT_ENUM_MEMBER_NAME:
		return common.PARSER_RULE_CONTEXT_ENUM_MEMBER_RHS
	case common.PARSER_RULE_CONTEXT_TYPED_BINDING_PATTERN_TYPE_RHS:
		return common.PARSER_RULE_CONTEXT_BINDING_PATTERN
	case common.PARSER_RULE_CONTEXT_UNION_OR_INTERSECTION_TOKEN:
		return common.PARSER_RULE_CONTEXT_TYPE_DESCRIPTOR
	case common.PARSER_RULE_CONTEXT_MATCH_STMT:
		return common.PARSER_RULE_CONTEXT_MATCH_KEYWORD
	case common.PARSER_RULE_CONTEXT_MATCH_BODY:
		return common.PARSER_RULE_CONTEXT_OPEN_BRACE
	case common.PARSER_RULE_CONTEXT_MATCH_PATTERN:
		return common.PARSER_RULE_CONTEXT_MATCH_PATTERN_START
	case common.PARSER_RULE_CONTEXT_MATCH_PATTERN_END:
		b.EndContext()
		return b.getNextRuleForMatchPattern()
	case common.PARSER_RULE_CONTEXT_MATCH_PATTERN_RHS:
		return b.getNextRuleForMatchPattern()
	case common.PARSER_RULE_CONTEXT_RIGHT_DOUBLE_ARROW:
		return common.PARSER_RULE_CONTEXT_BLOCK_STMT
	case common.PARSER_RULE_CONTEXT_LIST_MATCH_PATTERN:
		return common.PARSER_RULE_CONTEXT_OPEN_BRACKET
	case common.PARSER_RULE_CONTEXT_REST_MATCH_PATTERN:
		return common.PARSER_RULE_CONTEXT_ELLIPSIS
	case common.PARSER_RULE_CONTEXT_ERROR_BINDING_PATTERN:
		return common.PARSER_RULE_CONTEXT_ERROR_KEYWORD
	case common.PARSER_RULE_CONTEXT_SIMPLE_BINDING_PATTERN:
		return common.PARSER_RULE_CONTEXT_ERROR_MESSAGE_BINDING_PATTERN_END
	case common.PARSER_RULE_CONTEXT_ERROR_MESSAGE_BINDING_PATTERN_END_COMMA:
		return common.PARSER_RULE_CONTEXT_ERROR_MESSAGE_BINDING_PATTERN_RHS
	case common.PARSER_RULE_CONTEXT_ERROR_CAUSE_SIMPLE_BINDING_PATTERN:
		return common.PARSER_RULE_CONTEXT_ERROR_FIELD_BINDING_PATTERN_END
	case common.PARSER_RULE_CONTEXT_NAMED_ARG_BINDING_PATTERN:
		return common.PARSER_RULE_CONTEXT_ASSIGN_OP
	case common.PARSER_RULE_CONTEXT_MAPPING_MATCH_PATTERN:
		return common.PARSER_RULE_CONTEXT_OPEN_BRACE
	case common.PARSER_RULE_CONTEXT_ERROR_MATCH_PATTERN:
		return common.PARSER_RULE_CONTEXT_ERROR_KEYWORD
	case common.PARSER_RULE_CONTEXT_ERROR_ARG_LIST_MATCH_PATTERN_FIRST_ARG:
		return common.PARSER_RULE_CONTEXT_ERROR_ARG_LIST_MATCH_PATTERN_START
	case common.PARSER_RULE_CONTEXT_ERROR_MESSAGE_MATCH_PATTERN_END_COMMA:
		return common.PARSER_RULE_CONTEXT_ERROR_MESSAGE_MATCH_PATTERN_RHS
	case common.PARSER_RULE_CONTEXT_ERROR_CAUSE_MATCH_PATTERN:
		return common.PARSER_RULE_CONTEXT_ERROR_FIELD_MATCH_PATTERN_RHS
	case common.PARSER_RULE_CONTEXT_NAMED_ARG_MATCH_PATTERN:
		return common.PARSER_RULE_CONTEXT_IDENTIFIER
	case common.PARSER_RULE_CONTEXT_MODULE_CLASS_DEFINITION:
		return common.PARSER_RULE_CONTEXT_MODULE_CLASS_DEFINITION_START
	case common.PARSER_RULE_CONTEXT_FIRST_CLASS_TYPE_QUALIFIER:
		return common.PARSER_RULE_CONTEXT_CLASS_DEF_WITHOUT_FIRST_QUALIFIER
	case common.PARSER_RULE_CONTEXT_SECOND_CLASS_TYPE_QUALIFIER:
		return common.PARSER_RULE_CONTEXT_CLASS_DEF_WITHOUT_SECOND_QUALIFIER
	case common.PARSER_RULE_CONTEXT_THIRD_CLASS_TYPE_QUALIFIER:
		return common.PARSER_RULE_CONTEXT_CLASS_DEF_WITHOUT_THIRD_QUALIFIER
	case common.PARSER_RULE_CONTEXT_FOURTH_CLASS_TYPE_QUALIFIER:
		return common.PARSER_RULE_CONTEXT_CLASS_KEYWORD
	case common.PARSER_RULE_CONTEXT_CLASS_KEYWORD:
		return common.PARSER_RULE_CONTEXT_CLASS_NAME
	case common.PARSER_RULE_CONTEXT_CLASS_NAME:
		return common.PARSER_RULE_CONTEXT_OPEN_BRACE
	case common.PARSER_RULE_CONTEXT_OBJECT_MEMBER_VISIBILITY_QUAL:
		return common.PARSER_RULE_CONTEXT_OBJECT_FUNC_OR_FIELD_WITHOUT_VISIBILITY
	case common.PARSER_RULE_CONTEXT_OBJECT_FIELD_START:
		parentCtx = b.GetParentContext()
		if parentCtx == common.PARSER_RULE_CONTEXT_OBJECT_TYPE_MEMBER {
			return common.PARSER_RULE_CONTEXT_TYPE_DESC_BEFORE_IDENTIFIER
		}
		return common.PARSER_RULE_CONTEXT_OBJECT_FIELD_QUALIFIER
	case common.PARSER_RULE_CONTEXT_ON_FAIL_CLAUSE:
		return common.PARSER_RULE_CONTEXT_ON_KEYWORD
	case common.PARSER_RULE_CONTEXT_OBJECT_FIELD_RHS:
		grandParentCtx = b.GetGrandParentContext()
		if grandParentCtx == common.PARSER_RULE_CONTEXT_OBJECT_TYPE_DESCRIPTOR {
			return common.PARSER_RULE_CONTEXT_SEMICOLON
		} else {
			return common.PARSER_RULE_CONTEXT_OPTIONAL_FIELD_INITIALIZER
		}
	case common.PARSER_RULE_CONTEXT_OBJECT_METHOD_FIRST_QUALIFIER:
		return common.PARSER_RULE_CONTEXT_OBJECT_METHOD_WITHOUT_FIRST_QUALIFIER
	case common.PARSER_RULE_CONTEXT_OBJECT_METHOD_SECOND_QUALIFIER:
		return common.PARSER_RULE_CONTEXT_OBJECT_METHOD_WITHOUT_SECOND_QUALIFIER
	case common.PARSER_RULE_CONTEXT_OBJECT_METHOD_THIRD_QUALIFIER:
		return common.PARSER_RULE_CONTEXT_OBJECT_METHOD_WITHOUT_THIRD_QUALIFIER
	case common.PARSER_RULE_CONTEXT_OBJECT_METHOD_FOURTH_QUALIFIER:
		return common.PARSER_RULE_CONTEXT_FUNC_DEF
	case common.PARSER_RULE_CONTEXT_MODULE_VAR_DECL:
		return common.PARSER_RULE_CONTEXT_MODULE_VAR_DECL_START
	case common.PARSER_RULE_CONTEXT_MODULE_VAR_FIRST_QUAL:
		return common.PARSER_RULE_CONTEXT_MODULE_VAR_WITHOUT_FIRST_QUAL
	case common.PARSER_RULE_CONTEXT_MODULE_VAR_SECOND_QUAL:
		return common.PARSER_RULE_CONTEXT_MODULE_VAR_WITHOUT_SECOND_QUAL
	case common.PARSER_RULE_CONTEXT_MODULE_VAR_THIRD_QUAL:
		return common.PARSER_RULE_CONTEXT_VAR_DECL_STMT
	case common.PARSER_RULE_CONTEXT_PARAMETERIZED_TYPE:
		return common.PARSER_RULE_CONTEXT_OPTIONAL_TYPE_PARAMETER
	case common.PARSER_RULE_CONTEXT_MAP_TYPE_DESCRIPTOR:
		return common.PARSER_RULE_CONTEXT_MAP_KEYWORD
	case common.PARSER_RULE_CONTEXT_FUNC_TYPE_FUNC_KEYWORD_RHS:
		return b.getNextRuleForFuncTypeFuncKeywordRhs()
	case common.PARSER_RULE_CONTEXT_TRANSACTION_STMT_TRANSACTION_KEYWORD_RHS:
		b.StartContext(common.PARSER_RULE_CONTEXT_TRANSACTION_STMT)
		return common.PARSER_RULE_CONTEXT_BLOCK_STMT
	case common.PARSER_RULE_CONTEXT_BRACED_EXPRESSION:
		return common.PARSER_RULE_CONTEXT_OPEN_PARENTHESIS
	case common.PARSER_RULE_CONTEXT_ARRAY_LENGTH_START:
		b.SwitchContext(common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TYPE_BINDING_PATTERN)
		b.StartContext(common.PARSER_RULE_CONTEXT_ARRAY_TYPE_DESCRIPTOR)
		return common.PARSER_RULE_CONTEXT_ARRAY_LENGTH
	case common.PARSER_RULE_CONTEXT_RESOURCE_METHOD_CALL_SLASH_TOKEN:
		return common.PARSER_RULE_CONTEXT_CLIENT_RESOURCE_ACCESS_ACTION
	case common.PARSER_RULE_CONTEXT_CLIENT_RESOURCE_ACCESS_ACTION:
		return common.PARSER_RULE_CONTEXT_OPTIONAL_RESOURCE_ACCESS_PATH
	case common.PARSER_RULE_CONTEXT_ACTION_END:
		parentCtx = b.GetParentContext()
		if parentCtx == common.PARSER_RULE_CONTEXT_CLIENT_RESOURCE_ACCESS_ACTION {
			b.EndContext()
		}
		return b.getNextRuleForAction()
	case common.PARSER_RULE_CONTEXT_NATURAL_EXPRESSION:
		return common.PARSER_RULE_CONTEXT_NATURAL_EXPRESSION_START
	default:
		return b.getNextRuleForKeywords(currentCtx, nextLookahead)
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleForKeywords(currentCtx common.ParserRuleContext, nextLookahead int) common.ParserRuleContext {
	var parentCtx common.ParserRuleContext
	switch currentCtx {
	case common.PARSER_RULE_CONTEXT_PUBLIC_KEYWORD:
		parentCtx = b.GetParentContext()
		if (((parentCtx == common.PARSER_RULE_CONTEXT_OBJECT_TYPE_DESCRIPTOR) || (parentCtx == common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_MEMBER)) || (parentCtx == common.PARSER_RULE_CONTEXT_CLASS_MEMBER)) || (parentCtx == common.PARSER_RULE_CONTEXT_OBJECT_TYPE_MEMBER) {
			return common.PARSER_RULE_CONTEXT_OBJECT_FUNC_OR_FIELD_WITHOUT_VISIBILITY
		} else if b.isParameter(parentCtx) {
			return common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_PARAM
		}
		return common.PARSER_RULE_CONTEXT_TOP_LEVEL_NODE_WITHOUT_MODIFIER
	case common.PARSER_RULE_CONTEXT_PRIVATE_KEYWORD:
		return common.PARSER_RULE_CONTEXT_OBJECT_FUNC_OR_FIELD_WITHOUT_VISIBILITY
	case common.PARSER_RULE_CONTEXT_ON_KEYWORD:
		parentCtx = b.GetParentContext()
		switch parentCtx {
		case common.PARSER_RULE_CONTEXT_ANNOTATION_DECL:
			return common.PARSER_RULE_CONTEXT_ANNOT_ATTACH_POINTS_LIST
		case common.PARSER_RULE_CONTEXT_ON_CONFLICT_CLAUSE:
			return common.PARSER_RULE_CONTEXT_CONFLICT_KEYWORD
		case common.PARSER_RULE_CONTEXT_ON_CLAUSE:
			return common.PARSER_RULE_CONTEXT_EXPRESSION
		case common.PARSER_RULE_CONTEXT_ON_FAIL_CLAUSE:
			return common.PARSER_RULE_CONTEXT_FAIL_KEYWORD
		default:
			return common.PARSER_RULE_CONTEXT_LISTENERS_LIST
		}
	case common.PARSER_RULE_CONTEXT_SERVICE_KEYWORD:
		return common.PARSER_RULE_CONTEXT_OPTIONAL_SERVICE_DECL_TYPE
	case common.PARSER_RULE_CONTEXT_LISTENER_KEYWORD:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_BEFORE_IDENTIFIER
	case common.PARSER_RULE_CONTEXT_FINAL_KEYWORD:
		parentCtx = b.GetParentContext()
		if (parentCtx == common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_MEMBER) || (parentCtx == common.PARSER_RULE_CONTEXT_CLASS_MEMBER) {
			return common.PARSER_RULE_CONTEXT_TYPE_DESC_BEFORE_IDENTIFIER
		}
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TYPE_BINDING_PATTERN
	case common.PARSER_RULE_CONTEXT_CONST_KEYWORD:
		parentCtx = b.GetParentContext()
		if parentCtx == common.PARSER_RULE_CONTEXT_ANNOTATION_DECL {
			return common.PARSER_RULE_CONTEXT_ANNOTATION_KEYWORD
		}
		if parentCtx == common.PARSER_RULE_CONTEXT_NATURAL_EXPRESSION {
			return common.PARSER_RULE_CONTEXT_NATURAL_KEYWORD
		}
		return common.PARSER_RULE_CONTEXT_CONST_DECL_TYPE
	case common.PARSER_RULE_CONTEXT_NATURAL_KEYWORD:
		return common.PARSER_RULE_CONTEXT_OPTIONAL_PARENTHESIZED_ARG_LIST
	case common.PARSER_RULE_CONTEXT_TYPEOF_KEYWORD:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_IS_KEYWORD:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_EXPRESSION
	case common.PARSER_RULE_CONTEXT_NULL_KEYWORD:
		return common.PARSER_RULE_CONTEXT_EXPRESSION_RHS
	case common.PARSER_RULE_CONTEXT_ANNOTATION_KEYWORD:
		return common.PARSER_RULE_CONTEXT_ANNOT_DECL_OPTIONAL_TYPE
	case common.PARSER_RULE_CONTEXT_SOURCE_KEYWORD:
		return common.PARSER_RULE_CONTEXT_ATTACH_POINT_IDENT
	case common.PARSER_RULE_CONTEXT_XMLNS_KEYWORD:
		return common.PARSER_RULE_CONTEXT_CONSTANT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_WORKER_KEYWORD:
		return common.PARSER_RULE_CONTEXT_WORKER_NAME
	case common.PARSER_RULE_CONTEXT_IF_KEYWORD:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_ELSE_KEYWORD:
		return common.PARSER_RULE_CONTEXT_ELSE_BODY
	case common.PARSER_RULE_CONTEXT_WHILE_KEYWORD:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_CHECKING_KEYWORD:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_FAIL_KEYWORD:
		if b.GetParentContext() == common.PARSER_RULE_CONTEXT_ON_FAIL_CLAUSE {
			return common.PARSER_RULE_CONTEXT_ON_FAIL_OPTIONAL_BINDING_PATTERN
		}
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_PANIC_KEYWORD:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_IMPORT_KEYWORD:
		return common.PARSER_RULE_CONTEXT_IMPORT_ORG_OR_MODULE_NAME
	case common.PARSER_RULE_CONTEXT_AS_KEYWORD:
		parentCtx = b.GetParentContext()
		switch parentCtx {
		case common.PARSER_RULE_CONTEXT_IMPORT_DECL:
			return common.PARSER_RULE_CONTEXT_IMPORT_PREFIX
		case common.PARSER_RULE_CONTEXT_XML_NAMESPACE_DECLARATION:
			return common.PARSER_RULE_CONTEXT_NAMESPACE_PREFIX
		default:
			abandonPath("next rule of as keyword found: " + parentCtx.String())
			return common.PARSER_RULE_CONTEXT_NONE
		}
	case common.PARSER_RULE_CONTEXT_CONTINUE_KEYWORD, common.PARSER_RULE_CONTEXT_BREAK_KEYWORD:
		return common.PARSER_RULE_CONTEXT_SEMICOLON
	case common.PARSER_RULE_CONTEXT_RETURN_KEYWORD:
		return common.PARSER_RULE_CONTEXT_RETURN_STMT_RHS
	case common.PARSER_RULE_CONTEXT_EXTERNAL_KEYWORD:
		return common.PARSER_RULE_CONTEXT_SEMICOLON
	case common.PARSER_RULE_CONTEXT_FUNCTION_KEYWORD:
		parentCtx = b.GetParentContext()
		switch parentCtx {
		case common.PARSER_RULE_CONTEXT_ANON_FUNC_EXPRESSION:
			return common.PARSER_RULE_CONTEXT_OPEN_PARENTHESIS
		case common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC:
			return common.PARSER_RULE_CONTEXT_FUNC_TYPE_FUNC_KEYWORD_RHS_START
		case common.PARSER_RULE_CONTEXT_FUNC_DEF:
			return common.PARSER_RULE_CONTEXT_FUNC_NAME
		default:
			return common.PARSER_RULE_CONTEXT_FUNCTION_KEYWORD_RHS
		}
	case common.PARSER_RULE_CONTEXT_RETURNS_KEYWORD:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_RETURN_TYPE_DESC
	case common.PARSER_RULE_CONTEXT_RECORD_KEYWORD:
		return common.PARSER_RULE_CONTEXT_RECORD_BODY_START
	case common.PARSER_RULE_CONTEXT_TYPE_KEYWORD:
		return common.PARSER_RULE_CONTEXT_TYPE_NAME
	case common.PARSER_RULE_CONTEXT_OBJECT_KEYWORD:
		parentCtx = b.GetParentContext()
		if parentCtx == common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR {
			return common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_TYPE_REF
		}
		return common.PARSER_RULE_CONTEXT_OPEN_BRACE
	case common.PARSER_RULE_CONTEXT_OBJECT_TYPE_OBJECT_KEYWORD_RHS:
		b.StartContext(common.PARSER_RULE_CONTEXT_OBJECT_TYPE_DESCRIPTOR)
		return common.PARSER_RULE_CONTEXT_OPEN_BRACE
	case common.PARSER_RULE_CONTEXT_ABSTRACT_KEYWORD, common.PARSER_RULE_CONTEXT_CLIENT_KEYWORD:
		return common.PARSER_RULE_CONTEXT_OBJECT_KEYWORD
	case common.PARSER_RULE_CONTEXT_FORK_KEYWORD:
		return common.PARSER_RULE_CONTEXT_OPEN_BRACE
	case common.PARSER_RULE_CONTEXT_TRAP_KEYWORD:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_FOREACH_KEYWORD:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TYPE_BINDING_PATTERN
	case common.PARSER_RULE_CONTEXT_IN_KEYWORD:
		parentCtx = b.GetParentContext()
		if parentCtx == common.PARSER_RULE_CONTEXT_LET_EXPR_LET_VAR_DECL {
			b.EndContext()
		}
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_KEY_KEYWORD:
		if b.isInTypeDescContext() {
			return common.PARSER_RULE_CONTEXT_KEY_CONSTRAINTS_RHS
		}
		return common.PARSER_RULE_CONTEXT_OPEN_PARENTHESIS
	case common.PARSER_RULE_CONTEXT_ERROR_KEYWORD:
		return b.getNextRuleForErrorKeyword()
	case common.PARSER_RULE_CONTEXT_LET_KEYWORD:
		parentCtx = b.GetParentContext()
		switch parentCtx {
		case common.PARSER_RULE_CONTEXT_QUERY_EXPRESSION:
			nextToken := b.tokenReader.PeekN(nextLookahead)
			nextNextToken := b.tokenReader.PeekN(nextLookahead + 1)
			if isEndOfLetVarDeclarations(b.tokenReader.builder, nextToken, nextNextToken) {
				return common.PARSER_RULE_CONTEXT_LET_CLAUSE_END
			}
			return common.PARSER_RULE_CONTEXT_LET_CLAUSE_LET_VAR_DECL
		case common.PARSER_RULE_CONTEXT_LET_CLAUSE_LET_VAR_DECL:
			b.EndContext()
			return common.PARSER_RULE_CONTEXT_LET_CLAUSE_LET_VAR_DECL
		default:
			return common.PARSER_RULE_CONTEXT_LET_EXPR_LET_VAR_DECL
		}
	case common.PARSER_RULE_CONTEXT_TABLE_KEYWORD:
		if b.isInTypeDescContext() {
			return common.PARSER_RULE_CONTEXT_ROW_TYPE_PARAM
		}
		return common.PARSER_RULE_CONTEXT_TABLE_KEYWORD_RHS
	case common.PARSER_RULE_CONTEXT_STREAM_KEYWORD:
		parentCtx = b.GetParentContext()
		if parentCtx == common.PARSER_RULE_CONTEXT_TABLE_CONSTRUCTOR_OR_QUERY_EXPRESSION {
			return common.PARSER_RULE_CONTEXT_QUERY_EXPRESSION
		}
		return common.PARSER_RULE_CONTEXT_STREAM_TYPE_PARAM_START_TOKEN
	case common.PARSER_RULE_CONTEXT_NEW_KEYWORD:
		return common.PARSER_RULE_CONTEXT_NEW_KEYWORD_RHS
	case common.PARSER_RULE_CONTEXT_XML_KEYWORD,
		common.PARSER_RULE_CONTEXT_RE_KEYWORD,
		common.PARSER_RULE_CONTEXT_STRING_KEYWORD,
		common.PARSER_RULE_CONTEXT_BASE16_KEYWORD,
		common.PARSER_RULE_CONTEXT_BASE64_KEYWORD:
		return common.PARSER_RULE_CONTEXT_TEMPLATE_START
	case common.PARSER_RULE_CONTEXT_SELECT_KEYWORD, common.PARSER_RULE_CONTEXT_COLLECT_KEYWORD:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_WHERE_KEYWORD:
		parentCtx = b.GetParentContext()
		if parentCtx == common.PARSER_RULE_CONTEXT_LET_CLAUSE_LET_VAR_DECL {
			b.EndContext()
		}
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_ORDER_KEYWORD, common.PARSER_RULE_CONTEXT_GROUP_KEYWORD:
		return common.PARSER_RULE_CONTEXT_BY_KEYWORD
	case common.PARSER_RULE_CONTEXT_BY_KEYWORD:
		parentCtx = b.GetParentContext()
		if parentCtx == common.PARSER_RULE_CONTEXT_GROUP_BY_CLAUSE {
			return common.PARSER_RULE_CONTEXT_GROUPING_KEY_LIST_ELEMENT
		}
		return common.PARSER_RULE_CONTEXT_ORDER_KEY_LIST
	case common.PARSER_RULE_CONTEXT_ORDER_DIRECTION:
		return common.PARSER_RULE_CONTEXT_ORDER_KEY_LIST_END
	case common.PARSER_RULE_CONTEXT_FROM_KEYWORD:
		parentCtx = b.GetParentContext()
		if parentCtx == common.PARSER_RULE_CONTEXT_LET_CLAUSE_LET_VAR_DECL {
			b.EndContext()
		}
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TYPE_BINDING_PATTERN
	case common.PARSER_RULE_CONTEXT_JOIN_KEYWORD:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TYPE_BINDING_PATTERN
	case common.PARSER_RULE_CONTEXT_START_KEYWORD:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_FLUSH_KEYWORD:
		return common.PARSER_RULE_CONTEXT_OPTIONAL_PEER_WORKER
	case common.PARSER_RULE_CONTEXT_PEER_WORKER_NAME:
		parentCtx = b.GetParentContext()
		switch parentCtx {
		case common.PARSER_RULE_CONTEXT_MULTI_RECEIVE_WORKERS:
			return common.PARSER_RULE_CONTEXT_RECEIVE_FIELD_END
		case common.PARSER_RULE_CONTEXT_SINGLE_OR_ALTERNATE_WORKER:
			return common.PARSER_RULE_CONTEXT_SINGLE_OR_ALTERNATE_WORKER_SEPARATOR
		default:
			return common.PARSER_RULE_CONTEXT_EXPRESSION_RHS
		}
	case common.PARSER_RULE_CONTEXT_WAIT_KEYWORD:
		return common.PARSER_RULE_CONTEXT_WAIT_KEYWORD_RHS
	case common.PARSER_RULE_CONTEXT_DO_KEYWORD, common.PARSER_RULE_CONTEXT_TRANSACTION_KEYWORD:
		return common.PARSER_RULE_CONTEXT_BLOCK_STMT
	case common.PARSER_RULE_CONTEXT_COMMIT_KEYWORD:
		return common.PARSER_RULE_CONTEXT_EXPRESSION_RHS
	case common.PARSER_RULE_CONTEXT_ROLLBACK_KEYWORD:
		return common.PARSER_RULE_CONTEXT_ROLLBACK_RHS
	case common.PARSER_RULE_CONTEXT_RETRY_KEYWORD:
		return common.PARSER_RULE_CONTEXT_RETRY_KEYWORD_RHS
	case common.PARSER_RULE_CONTEXT_TRANSACTIONAL_KEYWORD:
		parentCtx = b.GetParentContext()
		if parentCtx == common.PARSER_RULE_CONTEXT_NAMED_WORKER_DECL {
			return common.PARSER_RULE_CONTEXT_WORKER_KEYWORD
		}
		return common.PARSER_RULE_CONTEXT_EXPRESSION_RHS
	case common.PARSER_RULE_CONTEXT_ENUM_KEYWORD:
		return common.PARSER_RULE_CONTEXT_MODULE_ENUM_NAME
	case common.PARSER_RULE_CONTEXT_MATCH_KEYWORD:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_READONLY_KEYWORD:
		parentCtx = b.GetParentContext()
		if ((parentCtx == common.PARSER_RULE_CONTEXT_MAPPING_CONSTRUCTOR) || (parentCtx == common.PARSER_RULE_CONTEXT_MAPPING_BP_OR_MAPPING_CONSTRUCTOR)) || (parentCtx == common.PARSER_RULE_CONTEXT_MAPPING_FIELD) {
			return common.PARSER_RULE_CONTEXT_SPECIFIC_FIELD
		}
		abandonPath("next rule of readonly keyword found: " + currentCtx.String())
		return common.PARSER_RULE_CONTEXT_NONE
	case common.PARSER_RULE_CONTEXT_DISTINCT_KEYWORD:
		return common.PARSER_RULE_CONTEXT_TYPE_DESCRIPTOR
	case common.PARSER_RULE_CONTEXT_VAR_KEYWORD:
		parentCtx = b.GetParentContext()
		if ((parentCtx == common.PARSER_RULE_CONTEXT_REST_MATCH_PATTERN) || (parentCtx == common.PARSER_RULE_CONTEXT_ERROR_MATCH_PATTERN)) || (parentCtx == common.PARSER_RULE_CONTEXT_ERROR_ARG_LIST_MATCH_PATTERN_FIRST_ARG) {
			return common.PARSER_RULE_CONTEXT_VARIABLE_NAME
		}
		return common.PARSER_RULE_CONTEXT_BINDING_PATTERN
	case common.PARSER_RULE_CONTEXT_EQUALS_KEYWORD:
		if b.GetParentContext() != common.PARSER_RULE_CONTEXT_ON_CLAUSE {
			abandonPath("assertion failed")
			return common.PARSER_RULE_CONTEXT_NONE
		}
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_CONFLICT_KEYWORD:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_LIMIT_KEYWORD:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_OUTER_KEYWORD:
		return common.PARSER_RULE_CONTEXT_JOIN_KEYWORD
	case common.PARSER_RULE_CONTEXT_MAP_KEYWORD:
		parentCtx = b.GetParentContext()
		if parentCtx == common.PARSER_RULE_CONTEXT_TABLE_CONSTRUCTOR_OR_QUERY_EXPRESSION {
			return common.PARSER_RULE_CONTEXT_QUERY_EXPRESSION
		}
		return common.PARSER_RULE_CONTEXT_LT
	default:
		abandonPath("getNextRuleForKeywords found: " + currentCtx.String())
		return common.PARSER_RULE_CONTEXT_NONE
	}
}

func (b *ballerinaParserErrorHandler) startContextIfRequired(currentCtx common.ParserRuleContext) {
	switch currentCtx {
	case common.PARSER_RULE_CONTEXT_COMP_UNIT,
		common.PARSER_RULE_CONTEXT_FUNC_DEF_OR_FUNC_TYPE,
		common.PARSER_RULE_CONTEXT_ANON_FUNC_EXPRESSION,
		common.PARSER_RULE_CONTEXT_FUNC_DEF,
		common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC,
		common.PARSER_RULE_CONTEXT_EXTERNAL_FUNC_BODY,
		common.PARSER_RULE_CONTEXT_FUNC_BODY_BLOCK,
		common.PARSER_RULE_CONTEXT_STATEMENT,
		common.PARSER_RULE_CONTEXT_STATEMENT_WITHOUT_ANNOTS,
		common.PARSER_RULE_CONTEXT_VAR_DECL_STMT,
		common.PARSER_RULE_CONTEXT_ASSIGNMENT_STMT,
		common.PARSER_RULE_CONTEXT_REQUIRED_PARAM,
		common.PARSER_RULE_CONTEXT_DEFAULTABLE_PARAM,
		common.PARSER_RULE_CONTEXT_REST_PARAM,
		common.PARSER_RULE_CONTEXT_MODULE_TYPE_DEFINITION,
		common.PARSER_RULE_CONTEXT_RECORD_FIELD,
		common.PARSER_RULE_CONTEXT_RECORD_TYPE_DESCRIPTOR,
		common.PARSER_RULE_CONTEXT_OBJECT_TYPE_DESCRIPTOR,
		common.PARSER_RULE_CONTEXT_ARG_LIST,
		common.PARSER_RULE_CONTEXT_OBJECT_FUNC_OR_FIELD,
		common.PARSER_RULE_CONTEXT_IF_BLOCK,
		common.PARSER_RULE_CONTEXT_BLOCK_STMT,
		common.PARSER_RULE_CONTEXT_WHILE_BLOCK,
		common.PARSER_RULE_CONTEXT_PANIC_STMT,
		common.PARSER_RULE_CONTEXT_CALL_STMT,
		common.PARSER_RULE_CONTEXT_IMPORT_DECL,
		common.PARSER_RULE_CONTEXT_CONTINUE_STATEMENT,
		common.PARSER_RULE_CONTEXT_BREAK_STATEMENT,
		common.PARSER_RULE_CONTEXT_RETURN_STMT,
		common.PARSER_RULE_CONTEXT_FAIL_STATEMENT,
		common.PARSER_RULE_CONTEXT_COMPUTED_FIELD_NAME,
		common.PARSER_RULE_CONTEXT_LISTENERS_LIST,
		common.PARSER_RULE_CONTEXT_SERVICE_DECL,
		common.PARSER_RULE_CONTEXT_LISTENER_DECL,
		common.PARSER_RULE_CONTEXT_CONSTANT_DECL,
		common.PARSER_RULE_CONTEXT_OPTIONAL_TYPE_DESCRIPTOR,
		common.PARSER_RULE_CONTEXT_ARRAY_TYPE_DESCRIPTOR,
		common.PARSER_RULE_CONTEXT_ANNOTATIONS,
		common.PARSER_RULE_CONTEXT_VARIABLE_REF,
		common.PARSER_RULE_CONTEXT_TYPE_REFERENCE_IN_TYPE_INCLUSION,
		common.PARSER_RULE_CONTEXT_TYPE_REFERENCE,
		common.PARSER_RULE_CONTEXT_ANNOT_REFERENCE,
		common.PARSER_RULE_CONTEXT_FIELD_ACCESS_IDENTIFIER,
		common.PARSER_RULE_CONTEXT_MAPPING_CONSTRUCTOR,
		common.PARSER_RULE_CONTEXT_LOCAL_TYPE_DEFINITION_STMT,
		common.PARSER_RULE_CONTEXT_EXPRESSION_STATEMENT,
		common.PARSER_RULE_CONTEXT_NIL_LITERAL,
		common.PARSER_RULE_CONTEXT_LOCK_STMT,
		common.PARSER_RULE_CONTEXT_ANNOTATION_DECL,
		common.PARSER_RULE_CONTEXT_ANNOT_ATTACH_POINTS_LIST,
		common.PARSER_RULE_CONTEXT_XML_NAMESPACE_DECLARATION,
		common.PARSER_RULE_CONTEXT_CONSTANT_EXPRESSION,
		common.PARSER_RULE_CONTEXT_NAMED_WORKER_DECL,
		common.PARSER_RULE_CONTEXT_FORK_STMT,
		common.PARSER_RULE_CONTEXT_FOREACH_STMT,
		common.PARSER_RULE_CONTEXT_LIST_CONSTRUCTOR,
		common.PARSER_RULE_CONTEXT_TYPE_CAST,
		common.PARSER_RULE_CONTEXT_KEY_SPECIFIER,
		common.PARSER_RULE_CONTEXT_LET_EXPR_LET_VAR_DECL,
		common.PARSER_RULE_CONTEXT_LET_CLAUSE_LET_VAR_DECL,
		common.PARSER_RULE_CONTEXT_ORDER_KEY_LIST,
		common.PARSER_RULE_CONTEXT_ROW_TYPE_PARAM,
		common.PARSER_RULE_CONTEXT_TABLE_CONSTRUCTOR_OR_QUERY_EXPRESSION,
		common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_MEMBER,
		common.PARSER_RULE_CONTEXT_CLASS_MEMBER,
		common.PARSER_RULE_CONTEXT_OBJECT_TYPE_MEMBER,
		common.PARSER_RULE_CONTEXT_LIST_BINDING_PATTERN,
		common.PARSER_RULE_CONTEXT_MAPPING_BINDING_PATTERN,
		common.PARSER_RULE_CONTEXT_REST_BINDING_PATTERN,
		common.PARSER_RULE_CONTEXT_TYPED_BINDING_PATTERN,
		common.PARSER_RULE_CONTEXT_BINDING_PATTERN_STARTING_IDENTIFIER,
		common.PARSER_RULE_CONTEXT_MULTI_RECEIVE_WORKERS,
		common.PARSER_RULE_CONTEXT_MULTI_WAIT_FIELDS,
		common.PARSER_RULE_CONTEXT_ALTERNATE_WAIT_EXPRS,
		common.PARSER_RULE_CONTEXT_DO_CLAUSE,
		common.PARSER_RULE_CONTEXT_MEMBER_ACCESS_KEY_EXPR,
		common.PARSER_RULE_CONTEXT_CONDITIONAL_EXPRESSION,
		common.PARSER_RULE_CONTEXT_DO_BLOCK,
		common.PARSER_RULE_CONTEXT_TRANSACTION_STMT,
		common.PARSER_RULE_CONTEXT_RETRY_STMT,
		common.PARSER_RULE_CONTEXT_ROLLBACK_STMT,
		common.PARSER_RULE_CONTEXT_MODULE_ENUM_DECLARATION,
		common.PARSER_RULE_CONTEXT_ENUM_MEMBER_LIST,
		common.PARSER_RULE_CONTEXT_XML_NAME_PATTERN,
		common.PARSER_RULE_CONTEXT_XML_ATOMIC_NAME_PATTERN,
		common.PARSER_RULE_CONTEXT_MATCH_STMT,
		common.PARSER_RULE_CONTEXT_MATCH_BODY,
		common.PARSER_RULE_CONTEXT_MATCH_PATTERN,
		common.PARSER_RULE_CONTEXT_LIST_MATCH_PATTERN,
		common.PARSER_RULE_CONTEXT_REST_MATCH_PATTERN,
		common.PARSER_RULE_CONTEXT_ERROR_BINDING_PATTERN,
		common.PARSER_RULE_CONTEXT_MAPPING_MATCH_PATTERN,
		common.PARSER_RULE_CONTEXT_ERROR_MATCH_PATTERN,
		common.PARSER_RULE_CONTEXT_ERROR_ARG_LIST_MATCH_PATTERN_FIRST_ARG,
		common.PARSER_RULE_CONTEXT_NAMED_ARG_MATCH_PATTERN,
		common.PARSER_RULE_CONTEXT_SELECT_CLAUSE,
		common.PARSER_RULE_CONTEXT_COLLECT_CLAUSE,
		common.PARSER_RULE_CONTEXT_JOIN_CLAUSE,
		common.PARSER_RULE_CONTEXT_GROUP_BY_CLAUSE,
		common.PARSER_RULE_CONTEXT_ON_FAIL_CLAUSE,
		common.PARSER_RULE_CONTEXT_BRACED_EXPR_OR_ANON_FUNC_PARAMS,
		common.PARSER_RULE_CONTEXT_MODULE_CLASS_DEFINITION,
		common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR,
		common.PARSER_RULE_CONTEXT_ABSOLUTE_RESOURCE_PATH,
		common.PARSER_RULE_CONTEXT_RELATIVE_RESOURCE_PATH,
		common.PARSER_RULE_CONTEXT_ERROR_CONSTRUCTOR,
		common.PARSER_RULE_CONTEXT_CLASS_DESCRIPTOR_IN_NEW_EXPR,
		common.PARSER_RULE_CONTEXT_BRACED_EXPRESSION,
		common.PARSER_RULE_CONTEXT_CLIENT_RESOURCE_ACCESS_ACTION,
		common.PARSER_RULE_CONTEXT_TUPLE_MEMBERS,
		common.PARSER_RULE_CONTEXT_SINGLE_OR_ALTERNATE_WORKER,
		common.PARSER_RULE_CONTEXT_XML_STEP_EXTENDS,
		common.PARSER_RULE_CONTEXT_NATURAL_EXPRESSION,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_ANNOTATION_DECL,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_BEFORE_IDENTIFIER,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_RECORD_FIELD,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_PARAM,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TYPE_BINDING_PATTERN,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TYPE_DEF,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_ANGLE_BRACKETS,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_RETURN_TYPE_DESC,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_EXPRESSION,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_STREAM_TYPE_DESC,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_PARENTHESIS,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TUPLE,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_SERVICE,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_PATH_PARAM,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_BEFORE_IDENTIFIER_IN_GROUPING_KEY:
		b.StartContext(currentCtx)
	default:
		break
	}
	switch currentCtx {
	case common.PARSER_RULE_CONTEXT_TABLE_CONSTRUCTOR,
		common.PARSER_RULE_CONTEXT_QUERY_EXPRESSION,
		common.PARSER_RULE_CONTEXT_ON_CONFLICT_CLAUSE,
		common.PARSER_RULE_CONTEXT_ON_CLAUSE:
		b.SwitchContext(currentCtx)
	default:
		break
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleForCloseParenthesis() common.ParserRuleContext {
	var parentCtx = b.GetParentContext()
	if parentCtx == common.PARSER_RULE_CONTEXT_PARAM_LIST {
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_FUNC_OPTIONAL_RETURNS
	} else if b.isParameter(parentCtx) {
		b.EndContext()
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_FUNC_OPTIONAL_RETURNS
	} else if parentCtx == common.PARSER_RULE_CONTEXT_NIL_LITERAL {
		b.EndContext()
		return b.getNextRuleForExpr()
	} else if parentCtx == common.PARSER_RULE_CONTEXT_KEY_SPECIFIER {
		b.EndContext()
		if b.isInTypeDescContext() {
			return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
		}
		return common.PARSER_RULE_CONTEXT_TABLE_CONSTRUCTOR_OR_QUERY_RHS
	} else if parentCtx == common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_PARENTHESIS {
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
	} else if b.isInTypeDescContext() {
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
	} else if parentCtx == common.PARSER_RULE_CONTEXT_BRACED_EXPR_OR_ANON_FUNC_PARAMS {
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_INFER_PARAM_END_OR_PARENTHESIS_END
	} else if parentCtx == common.PARSER_RULE_CONTEXT_BRACED_EXPRESSION {
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_EXPRESSION_RHS
	} else if parentCtx == common.PARSER_RULE_CONTEXT_ERROR_MATCH_PATTERN {
		b.EndContext()
		return b.getNextRuleForMatchPattern()
	} else if parentCtx == common.PARSER_RULE_CONTEXT_NAMED_ARG_MATCH_PATTERN {
		b.EndContext()
		b.EndContext()
		return b.getNextRuleForMatchPattern()
	} else if parentCtx == common.PARSER_RULE_CONTEXT_ERROR_BINDING_PATTERN {
		b.EndContext()
		return b.getNextRuleForBindingPatternDefault()
	} else if parentCtx == common.PARSER_RULE_CONTEXT_ERROR_ARG_LIST_MATCH_PATTERN_FIRST_ARG {
		b.EndContext()
		b.EndContext()
		return b.getNextRuleForBindingPatternDefault()
	}
	return common.PARSER_RULE_CONTEXT_EXPRESSION_RHS
}

func (b *ballerinaParserErrorHandler) getNextRuleForOpenParenthesis() common.ParserRuleContext {
	parentCtx := b.GetParentContext()
	if parentCtx == common.PARSER_RULE_CONTEXT_EXPRESSION_STATEMENT {
		return common.PARSER_RULE_CONTEXT_EXPRESSION_STATEMENT_START
	} else if ((b.isStatement(parentCtx) || b.isExpressionContext(parentCtx)) || (parentCtx == common.PARSER_RULE_CONTEXT_ARRAY_TYPE_DESCRIPTOR)) || (parentCtx == common.PARSER_RULE_CONTEXT_BRACED_EXPRESSION) {
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	} else if ((((parentCtx == common.PARSER_RULE_CONTEXT_FUNC_DEF_OR_FUNC_TYPE) || (parentCtx == common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC)) || (parentCtx == common.PARSER_RULE_CONTEXT_FUNC_DEF)) || (parentCtx == common.PARSER_RULE_CONTEXT_ANON_FUNC_EXPRESSION)) || (parentCtx == common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC_OR_ANON_FUNC) {
		b.StartContext(common.PARSER_RULE_CONTEXT_PARAM_LIST)
		return common.PARSER_RULE_CONTEXT_PARAM_LIST
	} else if parentCtx == common.PARSER_RULE_CONTEXT_NIL_LITERAL {
		return common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS
	} else if parentCtx == common.PARSER_RULE_CONTEXT_KEY_SPECIFIER {
		return common.PARSER_RULE_CONTEXT_KEY_SPECIFIER_RHS
	} else if b.isInTypeDescContext() {
		b.StartContext(common.PARSER_RULE_CONTEXT_KEY_SPECIFIER)
		return common.PARSER_RULE_CONTEXT_KEY_SPECIFIER_RHS
	} else if b.isParameter(parentCtx) {
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	} else if parentCtx == common.PARSER_RULE_CONTEXT_ERROR_MATCH_PATTERN {
		return common.PARSER_RULE_CONTEXT_ERROR_ARG_LIST_MATCH_PATTERN_FIRST_ARG
	} else if b.isInMatchPatternCtx(parentCtx) {
		b.StartContext(common.PARSER_RULE_CONTEXT_ERROR_MATCH_PATTERN)
		return common.PARSER_RULE_CONTEXT_ERROR_ARG_LIST_MATCH_PATTERN_FIRST_ARG
	} else if parentCtx == common.PARSER_RULE_CONTEXT_ERROR_BINDING_PATTERN {
		return common.PARSER_RULE_CONTEXT_ERROR_ARG_LIST_BINDING_PATTERN_START
	}
	return common.PARSER_RULE_CONTEXT_EXPRESSION
}

func (b *ballerinaParserErrorHandler) isInMatchPatternCtx(context common.ParserRuleContext) bool {
	switch context {
	case common.PARSER_RULE_CONTEXT_MATCH_PATTERN,
		common.PARSER_RULE_CONTEXT_LIST_MATCH_PATTERN,
		common.PARSER_RULE_CONTEXT_MAPPING_MATCH_PATTERN,
		common.PARSER_RULE_CONTEXT_ERROR_MATCH_PATTERN,
		common.PARSER_RULE_CONTEXT_NAMED_ARG_MATCH_PATTERN:
		return true
	default:
		return false
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleForOpenBrace() common.ParserRuleContext {
	parentCtx := b.GetParentContext()
	switch parentCtx {
	case common.PARSER_RULE_CONTEXT_OBJECT_TYPE_DESCRIPTOR:
		return common.PARSER_RULE_CONTEXT_OBJECT_TYPE_MEMBER
	case common.PARSER_RULE_CONTEXT_MODULE_CLASS_DEFINITION:
		return common.PARSER_RULE_CONTEXT_CLASS_MEMBER
	case common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR, common.PARSER_RULE_CONTEXT_SERVICE_DECL:
		return common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_MEMBER
	case common.PARSER_RULE_CONTEXT_RECORD_TYPE_DESCRIPTOR:
		return common.PARSER_RULE_CONTEXT_RECORD_FIELD
	case common.PARSER_RULE_CONTEXT_MAPPING_CONSTRUCTOR:
		return common.PARSER_RULE_CONTEXT_FIRST_MAPPING_FIELD
	case common.PARSER_RULE_CONTEXT_FORK_STMT:
		return common.PARSER_RULE_CONTEXT_NAMED_WORKER_DECL
	case common.PARSER_RULE_CONTEXT_MULTI_RECEIVE_WORKERS:
		return common.PARSER_RULE_CONTEXT_RECEIVE_FIELD
	case common.PARSER_RULE_CONTEXT_MULTI_WAIT_FIELDS:
		return common.PARSER_RULE_CONTEXT_WAIT_FIELD_NAME
	case common.PARSER_RULE_CONTEXT_MODULE_ENUM_DECLARATION:
		return common.PARSER_RULE_CONTEXT_ENUM_MEMBER_LIST
	case common.PARSER_RULE_CONTEXT_MAPPING_BINDING_PATTERN:
		return common.PARSER_RULE_CONTEXT_MAPPING_BINDING_PATTERN_MEMBER
	case common.PARSER_RULE_CONTEXT_MAPPING_MATCH_PATTERN:
		return common.PARSER_RULE_CONTEXT_FIELD_MATCH_PATTERNS_START
	case common.PARSER_RULE_CONTEXT_MATCH_BODY:
		return common.PARSER_RULE_CONTEXT_MATCH_PATTERN
	case common.PARSER_RULE_CONTEXT_NATURAL_EXPRESSION:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACE
	default:
		return common.PARSER_RULE_CONTEXT_STATEMENT
	}
}

func (b *ballerinaParserErrorHandler) isExpressionContext(ctx common.ParserRuleContext) bool {
	switch ctx {
	case common.PARSER_RULE_CONTEXT_LISTENERS_LIST,
		common.PARSER_RULE_CONTEXT_MAPPING_CONSTRUCTOR,
		common.PARSER_RULE_CONTEXT_COMPUTED_FIELD_NAME,
		common.PARSER_RULE_CONTEXT_LIST_CONSTRUCTOR,
		common.PARSER_RULE_CONTEXT_INTERPOLATION,
		common.PARSER_RULE_CONTEXT_ARG_LIST,
		common.PARSER_RULE_CONTEXT_LET_EXPR_LET_VAR_DECL,
		common.PARSER_RULE_CONTEXT_LET_CLAUSE_LET_VAR_DECL,
		common.PARSER_RULE_CONTEXT_TABLE_CONSTRUCTOR,
		common.PARSER_RULE_CONTEXT_QUERY_EXPRESSION,
		common.PARSER_RULE_CONTEXT_TABLE_CONSTRUCTOR_OR_QUERY_EXPRESSION,
		common.PARSER_RULE_CONTEXT_ORDER_KEY_LIST,
		common.PARSER_RULE_CONTEXT_GROUP_BY_CLAUSE,
		common.PARSER_RULE_CONTEXT_SELECT_CLAUSE,
		common.PARSER_RULE_CONTEXT_COLLECT_CLAUSE,
		common.PARSER_RULE_CONTEXT_JOIN_CLAUSE,
		common.PARSER_RULE_CONTEXT_ON_CONFLICT_CLAUSE:
		return true
	default:
		return false
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleForParamType() common.ParserRuleContext {
	var parentCtx = b.GetParentContext()
	switch parentCtx {
	case common.PARSER_RULE_CONTEXT_REQUIRED_PARAM, common.PARSER_RULE_CONTEXT_DEFAULTABLE_PARAM:
		if b.HasAncestorContext(common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC) {
			return common.PARSER_RULE_CONTEXT_FUNC_TYPE_PARAM_RHS
		}
		return common.PARSER_RULE_CONTEXT_PARAM_RHS
	case common.PARSER_RULE_CONTEXT_REST_PARAM:
		return common.PARSER_RULE_CONTEXT_ELLIPSIS
	default:
		abandonPath("getNextRuleForParamType found: " + parentCtx.String())
		return common.PARSER_RULE_CONTEXT_NONE
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleForComma() common.ParserRuleContext {
	parentCtx := b.GetParentContext()
	switch parentCtx {
	case common.PARSER_RULE_CONTEXT_PARAM_LIST,
		common.PARSER_RULE_CONTEXT_REQUIRED_PARAM,
		common.PARSER_RULE_CONTEXT_DEFAULTABLE_PARAM,
		common.PARSER_RULE_CONTEXT_REST_PARAM:
		b.EndContext()
		return parentCtx
	case common.PARSER_RULE_CONTEXT_ARG_LIST:
		return common.PARSER_RULE_CONTEXT_ARG_START
	case common.PARSER_RULE_CONTEXT_MAPPING_CONSTRUCTOR:
		return common.PARSER_RULE_CONTEXT_MAPPING_FIELD
	case common.PARSER_RULE_CONTEXT_LIST_CONSTRUCTOR:
		return common.PARSER_RULE_CONTEXT_LIST_CONSTRUCTOR_MEMBER
	case common.PARSER_RULE_CONTEXT_LISTENERS_LIST, common.PARSER_RULE_CONTEXT_ORDER_KEY_LIST:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_GROUP_BY_CLAUSE:
		return common.PARSER_RULE_CONTEXT_GROUPING_KEY_LIST_ELEMENT
	case common.PARSER_RULE_CONTEXT_ANNOT_ATTACH_POINTS_LIST:
		return common.PARSER_RULE_CONTEXT_ATTACH_POINT
	case common.PARSER_RULE_CONTEXT_TABLE_CONSTRUCTOR:
		return common.PARSER_RULE_CONTEXT_MAPPING_CONSTRUCTOR
	case common.PARSER_RULE_CONTEXT_KEY_SPECIFIER:
		return common.PARSER_RULE_CONTEXT_VARIABLE_NAME
	case common.PARSER_RULE_CONTEXT_LET_EXPR_LET_VAR_DECL,
		common.PARSER_RULE_CONTEXT_LET_CLAUSE_LET_VAR_DECL:
		return common.PARSER_RULE_CONTEXT_LET_VAR_DECL_START
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_STREAM_TYPE_DESC:
		return common.PARSER_RULE_CONTEXT_TYPE_DESCRIPTOR
	case common.PARSER_RULE_CONTEXT_BRACED_EXPR_OR_ANON_FUNC_PARAMS:
		return common.PARSER_RULE_CONTEXT_IMPLICIT_ANON_FUNC_PARAM
	case common.PARSER_RULE_CONTEXT_TUPLE_MEMBERS:
		return common.PARSER_RULE_CONTEXT_TUPLE_MEMBER
	case common.PARSER_RULE_CONTEXT_LIST_BINDING_PATTERN:
		return common.PARSER_RULE_CONTEXT_LIST_BINDING_PATTERN_MEMBER
	case common.PARSER_RULE_CONTEXT_MAPPING_BINDING_PATTERN,
		common.PARSER_RULE_CONTEXT_MAPPING_BP_OR_MAPPING_CONSTRUCTOR:
		return common.PARSER_RULE_CONTEXT_MAPPING_BINDING_PATTERN_MEMBER
	case common.PARSER_RULE_CONTEXT_MULTI_RECEIVE_WORKERS:
		return common.PARSER_RULE_CONTEXT_RECEIVE_FIELD
	case common.PARSER_RULE_CONTEXT_MULTI_WAIT_FIELDS:
		return common.PARSER_RULE_CONTEXT_WAIT_FIELD_NAME
	case common.PARSER_RULE_CONTEXT_ENUM_MEMBER_LIST:
		return common.PARSER_RULE_CONTEXT_ENUM_MEMBER_START
	case common.PARSER_RULE_CONTEXT_MEMBER_ACCESS_KEY_EXPR:
		return common.PARSER_RULE_CONTEXT_MEMBER_ACCESS_KEY_EXPR_END
	case common.PARSER_RULE_CONTEXT_STMT_START_BRACKETED_LIST:
		return common.PARSER_RULE_CONTEXT_STMT_START_BRACKETED_LIST_MEMBER
	case common.PARSER_RULE_CONTEXT_BRACKETED_LIST:
		return common.PARSER_RULE_CONTEXT_BRACKETED_LIST_MEMBER
	case common.PARSER_RULE_CONTEXT_LIST_MATCH_PATTERN:
		return common.PARSER_RULE_CONTEXT_LIST_MATCH_PATTERN_MEMBER
	case common.PARSER_RULE_CONTEXT_ERROR_BINDING_PATTERN:
		return common.PARSER_RULE_CONTEXT_ERROR_FIELD_BINDING_PATTERN
	case common.PARSER_RULE_CONTEXT_MAPPING_MATCH_PATTERN:
		return common.PARSER_RULE_CONTEXT_FIELD_MATCH_PATTERN_MEMBER
	case common.PARSER_RULE_CONTEXT_ERROR_MATCH_PATTERN:
		return common.PARSER_RULE_CONTEXT_ERROR_FIELD_MATCH_PATTERN
	case common.PARSER_RULE_CONTEXT_NAMED_ARG_MATCH_PATTERN:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_NAMED_ARG_MATCH_PATTERN_RHS
	default:
		abandonPath("getNextRuleForComma found: " + parentCtx.String())
		return common.PARSER_RULE_CONTEXT_NONE
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleForTypeDescriptor() common.ParserRuleContext {
	parentCtx := b.GetParentContext()
	switch parentCtx {
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_ANNOTATION_DECL:
		b.EndContext()
		if b.isInTypeDescContext() {
			return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
		}
		return common.PARSER_RULE_CONTEXT_ANNOTATION_TAG
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_BEFORE_IDENTIFIER,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_RECORD_FIELD:
		b.EndContext()
		if b.isInTypeDescContext() {
			return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
		}
		return common.PARSER_RULE_CONTEXT_VARIABLE_NAME
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TYPE_BINDING_PATTERN:
		b.EndContext()
		if b.isInTypeDescContext() {
			return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
		}
		return common.PARSER_RULE_CONTEXT_BINDING_PATTERN
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_PARAM:
		b.EndContext()
		if b.isInTypeDescContext() {
			return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
		}
		return common.PARSER_RULE_CONTEXT_AFTER_PARAMETER_TYPE
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TYPE_DEF:
		b.EndContext()
		if b.isInTypeDescContext() {
			return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
		}
		return common.PARSER_RULE_CONTEXT_SEMICOLON
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_ANGLE_BRACKETS:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_GT
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_RETURN_TYPE_DESC:
		b.EndContext()
		if b.isInTypeDescContext() {
			return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
		}
		parentCtx = b.GetParentContext()
		switch parentCtx {
		case common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC:
			b.EndContext()
			return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
		case common.PARSER_RULE_CONTEXT_FUNC_DEF_OR_FUNC_TYPE:
			return common.PARSER_RULE_CONTEXT_FUNC_BODY_OR_TYPE_DESC_RHS
		case common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC_OR_ANON_FUNC:
			return common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC_RHS_OR_ANON_FUNC_BODY
		case common.PARSER_RULE_CONTEXT_FUNC_DEF:
			grandParentCtx := b.GetGrandParentContext()
			if grandParentCtx == common.PARSER_RULE_CONTEXT_OBJECT_TYPE_MEMBER {
				return common.PARSER_RULE_CONTEXT_SEMICOLON
			} else {
				return common.PARSER_RULE_CONTEXT_FUNC_BODY
			}
		case common.PARSER_RULE_CONTEXT_ANON_FUNC_EXPRESSION:
			return common.PARSER_RULE_CONTEXT_ANON_FUNC_BODY
		case common.PARSER_RULE_CONTEXT_NAMED_WORKER_DECL:
			return common.PARSER_RULE_CONTEXT_BLOCK_STMT
		default:
			abandonPath("next rule of type-desc-in-return-type found: " + parentCtx.String())
			return common.PARSER_RULE_CONTEXT_NONE
		}
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_EXPRESSION:
		b.EndContext()
		if b.isInTypeDescContext() {
			return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
		}
		return common.PARSER_RULE_CONTEXT_EXPRESSION_RHS
	case common.PARSER_RULE_CONTEXT_COMP_UNIT:
		b.StartContext(common.PARSER_RULE_CONTEXT_VAR_DECL_STMT)
		return common.PARSER_RULE_CONTEXT_VARIABLE_NAME
	case common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_MEMBER,
		common.PARSER_RULE_CONTEXT_CLASS_MEMBER,
		common.PARSER_RULE_CONTEXT_OBJECT_TYPE_MEMBER:
		return common.PARSER_RULE_CONTEXT_VARIABLE_NAME
	case common.PARSER_RULE_CONTEXT_ANNOTATION_DECL:
		return common.PARSER_RULE_CONTEXT_IDENTIFIER
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_STREAM_TYPE_DESC:
		return common.PARSER_RULE_CONTEXT_STREAM_TYPE_FIRST_PARAM_RHS
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_PARENTHESIS:
		return common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TUPLE:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TUPLE_RHS
	case common.PARSER_RULE_CONTEXT_STMT_START_BRACKETED_LIST:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TUPLE_RHS
	case common.PARSER_RULE_CONTEXT_TYPE_REFERENCE_IN_TYPE_INCLUSION:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_SEMICOLON
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_SERVICE:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_OPTIONAL_ABSOLUTE_PATH
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_PATH_PARAM:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_PATH_PARAM_ELLIPSIS
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_BEFORE_IDENTIFIER_IN_GROUPING_KEY:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_BINDING_PATTERN_STARTING_IDENTIFIER
	default:
		return common.PARSER_RULE_CONTEXT_EXPRESSION_RHS
	}
}

func (b *ballerinaParserErrorHandler) isInTypeDescContext() bool {
	switch b.GetParentContext() {
	case common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_ANNOTATION_DECL,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_BEFORE_IDENTIFIER,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_BEFORE_IDENTIFIER_IN_GROUPING_KEY,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_RECORD_FIELD,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_PARAM,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TYPE_BINDING_PATTERN,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TYPE_DEF,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_ANGLE_BRACKETS,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_RETURN_TYPE_DESC,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_EXPRESSION,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_STREAM_TYPE_DESC,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_PARENTHESIS,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TUPLE,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_SERVICE,
		common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_PATH_PARAM,
		common.PARSER_RULE_CONTEXT_STMT_START_BRACKETED_LIST,
		common.PARSER_RULE_CONTEXT_BRACKETED_LIST,
		common.PARSER_RULE_CONTEXT_TYPE_REFERENCE_IN_TYPE_INCLUSION:
		return true
	default:
		return false
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleForEqualOp() common.ParserRuleContext {
	parentCtx := b.GetParentContext()
	switch parentCtx {
	case common.PARSER_RULE_CONTEXT_EXTERNAL_FUNC_BODY:
		return common.PARSER_RULE_CONTEXT_EXTERNAL_FUNC_BODY_OPTIONAL_ANNOTS
	case common.PARSER_RULE_CONTEXT_REQUIRED_PARAM, common.PARSER_RULE_CONTEXT_DEFAULTABLE_PARAM:
		return common.PARSER_RULE_CONTEXT_EXPR_START_OR_INFERRED_TYPEDESC_DEFAULT_START
	case common.PARSER_RULE_CONTEXT_RECORD_FIELD,
		common.PARSER_RULE_CONTEXT_ARG_LIST,
		common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_MEMBER,
		common.PARSER_RULE_CONTEXT_CLASS_MEMBER,
		common.PARSER_RULE_CONTEXT_OBJECT_TYPE_MEMBER,
		common.PARSER_RULE_CONTEXT_LISTENER_DECL,
		common.PARSER_RULE_CONTEXT_CONSTANT_DECL,
		common.PARSER_RULE_CONTEXT_LET_EXPR_LET_VAR_DECL,
		common.PARSER_RULE_CONTEXT_LET_CLAUSE_LET_VAR_DECL,
		common.PARSER_RULE_CONTEXT_ENUM_MEMBER_LIST,
		common.PARSER_RULE_CONTEXT_GROUP_BY_CLAUSE:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_FUNC_DEF_OR_FUNC_TYPE:
		b.SwitchContext(common.PARSER_RULE_CONTEXT_VAR_DECL_STMT)
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_NAMED_ARG_MATCH_PATTERN:
		return common.PARSER_RULE_CONTEXT_MATCH_PATTERN
	case common.PARSER_RULE_CONTEXT_ERROR_BINDING_PATTERN:
		return common.PARSER_RULE_CONTEXT_BINDING_PATTERN
	default:
		if b.isStatement(parentCtx) {
			return common.PARSER_RULE_CONTEXT_EXPRESSION
		}
		abandonPath("getNextRuleForEqualOp found: " + parentCtx.String())
		return common.PARSER_RULE_CONTEXT_NONE
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleForCloseBrace(nextLookahead int) common.ParserRuleContext {
	parentCtx := b.GetParentContext()
	var nextToken build.TransientNode
	switch parentCtx {
	case common.PARSER_RULE_CONTEXT_FUNC_BODY_BLOCK:
		b.EndContext()
		return b.getNextRuleForCloseBraceInFuncBody()
	case common.PARSER_RULE_CONTEXT_CLASS_MEMBER:
		b.EndContext()
		fallthrough
	case common.PARSER_RULE_CONTEXT_SERVICE_DECL, common.PARSER_RULE_CONTEXT_MODULE_CLASS_DEFINITION:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_OPTIONAL_TOP_LEVEL_SEMICOLON
	case common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_MEMBER:
		b.EndContext()
		parentCtx = b.GetParentContext()
		if parentCtx == common.PARSER_RULE_CONTEXT_SERVICE_DECL {
			b.EndContext()
			return common.PARSER_RULE_CONTEXT_TOP_LEVEL_NODE
		}
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_EXPRESSION_RHS
	case common.PARSER_RULE_CONTEXT_OBJECT_TYPE_MEMBER:
		b.EndContext()
		fallthrough
	case common.PARSER_RULE_CONTEXT_RECORD_TYPE_DESCRIPTOR,
		common.PARSER_RULE_CONTEXT_OBJECT_TYPE_DESCRIPTOR:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
	case common.PARSER_RULE_CONTEXT_BLOCK_STMT, common.PARSER_RULE_CONTEXT_AMBIGUOUS_STMT:
		b.EndContext()
		parentCtx = b.GetParentContext()
		switch parentCtx {
		case common.PARSER_RULE_CONTEXT_LOCK_STMT,
			common.PARSER_RULE_CONTEXT_FOREACH_STMT,
			common.PARSER_RULE_CONTEXT_WHILE_BLOCK,
			common.PARSER_RULE_CONTEXT_DO_BLOCK,
			common.PARSER_RULE_CONTEXT_RETRY_STMT:
			b.EndContext()
			return common.PARSER_RULE_CONTEXT_REGULAR_COMPOUND_STMT_RHS
		case common.PARSER_RULE_CONTEXT_ON_FAIL_CLAUSE:
			b.EndContext()
			return common.PARSER_RULE_CONTEXT_STATEMENT
		case common.PARSER_RULE_CONTEXT_IF_BLOCK:
			b.EndContext()
			return common.PARSER_RULE_CONTEXT_ELSE_BLOCK
		case common.PARSER_RULE_CONTEXT_TRANSACTION_STMT:
			b.EndContext()
			parentCtx = b.GetParentContext()
			if parentCtx == common.PARSER_RULE_CONTEXT_RETRY_STMT {
				b.EndContext()
			}
			return common.PARSER_RULE_CONTEXT_REGULAR_COMPOUND_STMT_RHS
		case common.PARSER_RULE_CONTEXT_NAMED_WORKER_DECL:
			b.EndContext()
			parentCtx = b.GetParentContext()
			if parentCtx == common.PARSER_RULE_CONTEXT_FORK_STMT {
				nextToken = b.tokenReader.PeekN(nextLookahead)
				switch nextToken.Kind() {
				case cst.CLOSE_BRACE_TOKEN:
					return common.PARSER_RULE_CONTEXT_CLOSE_BRACE
				default:
					return common.PARSER_RULE_CONTEXT_REGULAR_COMPOUND_STMT_RHS
				}
			} else {
				return common.PARSER_RULE_CONTEXT_REGULAR_COMPOUND_STMT_RHS
			}
		case common.PARSER_RULE_CONTEXT_MATCH_BODY:
			return common.PARSER_RULE_CONTEXT_MATCH_PATTERN
		case common.PARSER_RULE_CONTEXT_DO_CLAUSE:
			return common.PARSER_RULE_CONTEXT_QUERY_EXPRESSION_END
		default:
			return common.PARSER_RULE_CONTEXT_STATEMENT
		}
	case common.PARSER_RULE_CONTEXT_MAPPING_CONSTRUCTOR:
		b.EndContext()
		parentCtx = b.GetParentContext()
		if parentCtx == common.PARSER_RULE_CONTEXT_TABLE_CONSTRUCTOR {
			return common.PARSER_RULE_CONTEXT_TABLE_ROW_END
		}
		if parentCtx == common.PARSER_RULE_CONTEXT_ANNOTATIONS {
			return common.PARSER_RULE_CONTEXT_ANNOTATION_END
		}
		return b.getNextRuleForExpr()
	case common.PARSER_RULE_CONTEXT_STMT_START_BRACKETED_LIST:
		return common.PARSER_RULE_CONTEXT_BRACKETED_LIST_MEMBER_END
	case common.PARSER_RULE_CONTEXT_MAPPING_BINDING_PATTERN,
		common.PARSER_RULE_CONTEXT_MAPPING_BP_OR_MAPPING_CONSTRUCTOR:
		b.EndContext()
		return b.getNextRuleForBindingPatternDefault()
	case common.PARSER_RULE_CONTEXT_FORK_STMT:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_STATEMENT
	case common.PARSER_RULE_CONTEXT_INTERPOLATION:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_TEMPLATE_MEMBER
	case common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR,
		common.PARSER_RULE_CONTEXT_MULTI_RECEIVE_WORKERS,
		common.PARSER_RULE_CONTEXT_MULTI_WAIT_FIELDS,
		common.PARSER_RULE_CONTEXT_NATURAL_EXPRESSION:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_EXPRESSION_RHS
	case common.PARSER_RULE_CONTEXT_ENUM_MEMBER_LIST:
		b.EndContext()
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_OPTIONAL_TOP_LEVEL_SEMICOLON
	case common.PARSER_RULE_CONTEXT_MATCH_BODY:
		b.EndContext()
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_REGULAR_COMPOUND_STMT_RHS
	case common.PARSER_RULE_CONTEXT_MAPPING_MATCH_PATTERN:
		b.EndContext()
		return b.getNextRuleForMatchPattern()
	case common.PARSER_RULE_CONTEXT_MATCH_STMT:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_REGULAR_COMPOUND_STMT_RHS
	default:
		abandonPath("getNextRuleForCloseBrace found: " + parentCtx.String())
		return common.PARSER_RULE_CONTEXT_NONE
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleForCloseBraceInFuncBody() common.ParserRuleContext {
	var parentCtx = b.GetParentContext()
	switch parentCtx {
	case common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_MEMBER:
		return common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_MEMBER_START
	case common.PARSER_RULE_CONTEXT_CLASS_MEMBER, common.PARSER_RULE_CONTEXT_OBJECT_TYPE_MEMBER:
		return common.PARSER_RULE_CONTEXT_CLASS_MEMBER_OR_OBJECT_MEMBER_START
	case common.PARSER_RULE_CONTEXT_COMP_UNIT:
		return common.PARSER_RULE_CONTEXT_OPTIONAL_TOP_LEVEL_SEMICOLON
	case common.PARSER_RULE_CONTEXT_FUNC_DEF, common.PARSER_RULE_CONTEXT_FUNC_DEF_OR_FUNC_TYPE:
		b.EndContext()
		return b.getNextRuleForCloseBraceInFuncBody()
	default:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_EXPRESSION_RHS
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleForAnnotationEnd(nextLookahead int) common.ParserRuleContext {
	var parentCtx common.ParserRuleContext
	var nextToken = b.tokenReader.PeekN(nextLookahead)
	if nextToken.Kind() == cst.AT_TOKEN {
		return common.PARSER_RULE_CONTEXT_AT
	}
	b.EndContext()
	parentCtx = b.GetParentContext()
	switch parentCtx {
	case common.PARSER_RULE_CONTEXT_COMP_UNIT:
		return common.PARSER_RULE_CONTEXT_TOP_LEVEL_NODE_WITHOUT_METADATA
	case common.PARSER_RULE_CONTEXT_FUNC_DEF,
		common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC,
		common.PARSER_RULE_CONTEXT_FUNC_DEF_OR_FUNC_TYPE,
		common.PARSER_RULE_CONTEXT_ANON_FUNC_EXPRESSION,
		common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC_OR_ANON_FUNC:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_RETURN_TYPE_DESC
	case common.PARSER_RULE_CONTEXT_LET_EXPR_LET_VAR_DECL,
		common.PARSER_RULE_CONTEXT_LET_CLAUSE_LET_VAR_DECL:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TYPE_BINDING_PATTERN
	case common.PARSER_RULE_CONTEXT_RECORD_FIELD:
		return common.PARSER_RULE_CONTEXT_RECORD_FIELD_WITHOUT_METADATA
	case common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_MEMBER:
		return common.PARSER_RULE_CONTEXT_OBJECT_CONS_MEMBER_WITHOUT_META
	case common.PARSER_RULE_CONTEXT_CLASS_MEMBER, common.PARSER_RULE_CONTEXT_OBJECT_TYPE_MEMBER:
		return common.PARSER_RULE_CONTEXT_CLASS_MEMBER_OR_OBJECT_MEMBER_WITHOUT_META
	case common.PARSER_RULE_CONTEXT_FUNC_BODY_BLOCK:
		return common.PARSER_RULE_CONTEXT_STATEMENT_WITHOUT_ANNOTS
	case common.PARSER_RULE_CONTEXT_EXTERNAL_FUNC_BODY:
		return common.PARSER_RULE_CONTEXT_EXTERNAL_KEYWORD
	case common.PARSER_RULE_CONTEXT_TYPE_CAST:
		return common.PARSER_RULE_CONTEXT_TYPE_CAST_PARAM_RHS
	case common.PARSER_RULE_CONTEXT_ENUM_MEMBER_LIST:
		return common.PARSER_RULE_CONTEXT_ENUM_MEMBER_NAME
	case common.PARSER_RULE_CONTEXT_RELATIVE_RESOURCE_PATH:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_PATH_PARAM
	case common.PARSER_RULE_CONTEXT_TUPLE_MEMBERS:
		return common.PARSER_RULE_CONTEXT_TUPLE_MEMBER
	default:
		if b.isParameter(parentCtx) {
			return common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_PARAM
		}
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleForVarName() common.ParserRuleContext {
	parentCtx := b.GetParentContext()
	switch parentCtx {
	case common.PARSER_RULE_CONTEXT_ASSIGNMENT_STMT:
		return common.PARSER_RULE_CONTEXT_ASSIGNMENT_STMT_RHS
	case common.PARSER_RULE_CONTEXT_CALL_STMT:
		return common.PARSER_RULE_CONTEXT_ARG_LIST
	case common.PARSER_RULE_CONTEXT_REQUIRED_PARAM, common.PARSER_RULE_CONTEXT_PARAM_LIST:
		return common.PARSER_RULE_CONTEXT_REQUIRED_PARAM_NAME_RHS
	case common.PARSER_RULE_CONTEXT_DEFAULTABLE_PARAM:
		return common.PARSER_RULE_CONTEXT_ASSIGN_OP
	case common.PARSER_RULE_CONTEXT_REST_PARAM:
		return common.PARSER_RULE_CONTEXT_PARAM_END
	case common.PARSER_RULE_CONTEXT_FOREACH_STMT:
		return common.PARSER_RULE_CONTEXT_IN_KEYWORD
	case common.PARSER_RULE_CONTEXT_BINDING_PATTERN_STARTING_IDENTIFIER:
		return b.getNextRuleForBindingPatternWithCapture(true)
	case common.PARSER_RULE_CONTEXT_TYPED_BINDING_PATTERN,
		common.PARSER_RULE_CONTEXT_LIST_BINDING_PATTERN,
		common.PARSER_RULE_CONTEXT_STMT_START_BRACKETED_LIST_MEMBER,
		common.PARSER_RULE_CONTEXT_REST_BINDING_PATTERN,
		common.PARSER_RULE_CONTEXT_FIELD_BINDING_PATTERN,
		common.PARSER_RULE_CONTEXT_MAPPING_BINDING_PATTERN,
		common.PARSER_RULE_CONTEXT_MAPPING_BP_OR_MAPPING_CONSTRUCTOR,
		common.PARSER_RULE_CONTEXT_ERROR_BINDING_PATTERN:
		return b.getNextRuleForBindingPatternDefault()
	case common.PARSER_RULE_CONTEXT_LISTENER_DECL, common.PARSER_RULE_CONTEXT_CONSTANT_DECL:
		return common.PARSER_RULE_CONTEXT_VAR_DECL_STMT_RHS
	case common.PARSER_RULE_CONTEXT_RECORD_FIELD:
		return common.PARSER_RULE_CONTEXT_FIELD_DESCRIPTOR_RHS
	case common.PARSER_RULE_CONTEXT_ARG_LIST:
		return common.PARSER_RULE_CONTEXT_NAMED_OR_POSITIONAL_ARG_RHS
	case common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_MEMBER,
		common.PARSER_RULE_CONTEXT_CLASS_MEMBER,
		common.PARSER_RULE_CONTEXT_OBJECT_TYPE_MEMBER:
		return common.PARSER_RULE_CONTEXT_OBJECT_FIELD_RHS
	case common.PARSER_RULE_CONTEXT_ARRAY_TYPE_DESCRIPTOR:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACKET
	case common.PARSER_RULE_CONTEXT_KEY_SPECIFIER:
		return common.PARSER_RULE_CONTEXT_TABLE_KEY_RHS
	case common.PARSER_RULE_CONTEXT_LET_EXPR_LET_VAR_DECL,
		common.PARSER_RULE_CONTEXT_LET_CLAUSE_LET_VAR_DECL:
		return common.PARSER_RULE_CONTEXT_ASSIGN_OP
	case common.PARSER_RULE_CONTEXT_ANNOTATION_DECL:
		return common.PARSER_RULE_CONTEXT_ANNOT_OPTIONAL_ATTACH_POINTS
	case common.PARSER_RULE_CONTEXT_QUERY_EXPRESSION, common.PARSER_RULE_CONTEXT_JOIN_CLAUSE:
		return common.PARSER_RULE_CONTEXT_IN_KEYWORD
	case common.PARSER_RULE_CONTEXT_REST_MATCH_PATTERN:
		b.EndContext()
		parentCtx = b.GetParentContext()
		if parentCtx == common.PARSER_RULE_CONTEXT_MAPPING_MATCH_PATTERN {
			return common.PARSER_RULE_CONTEXT_CLOSE_BRACE
		}
		if (parentCtx == common.PARSER_RULE_CONTEXT_ERROR_MATCH_PATTERN) || (parentCtx == common.PARSER_RULE_CONTEXT_ERROR_ARG_LIST_MATCH_PATTERN_FIRST_ARG) {
			return common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS
		}
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACKET
	case common.PARSER_RULE_CONTEXT_MAPPING_MATCH_PATTERN:
		return common.PARSER_RULE_CONTEXT_COLON
	case common.PARSER_RULE_CONTEXT_ON_FAIL_CLAUSE:
		return common.PARSER_RULE_CONTEXT_BLOCK_STMT
	case common.PARSER_RULE_CONTEXT_ERROR_ARG_LIST_MATCH_PATTERN_FIRST_ARG:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_ERROR_MESSAGE_MATCH_PATTERN_END
	case common.PARSER_RULE_CONTEXT_ERROR_MATCH_PATTERN:
		return common.PARSER_RULE_CONTEXT_ERROR_FIELD_MATCH_PATTERN_RHS
	case common.PARSER_RULE_CONTEXT_RELATIVE_RESOURCE_PATH:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACKET
	case common.PARSER_RULE_CONTEXT_GROUP_BY_CLAUSE:
		return common.PARSER_RULE_CONTEXT_GROUPING_KEY_LIST_ELEMENT_END
	default:
		if b.isStatement(parentCtx) {
			return common.PARSER_RULE_CONTEXT_VAR_DECL_STMT_RHS
		}
		abandonPath("getNextRuleForVarName found: " + parentCtx.String())
		return common.PARSER_RULE_CONTEXT_NONE
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleForSemicolon(nextLookahead int) common.ParserRuleContext {
	var nextToken build.TransientNode
	parentCtx := b.GetParentContext()
	if parentCtx == common.PARSER_RULE_CONTEXT_EXTERNAL_FUNC_BODY {
		b.EndContext()
		return b.getNextRuleForSemicolon(nextLookahead)
	} else if parentCtx == common.PARSER_RULE_CONTEXT_QUERY_EXPRESSION {
		b.EndContext()
		return b.getNextRuleForSemicolon(nextLookahead)
	} else if b.isExpressionContext(parentCtx) {
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_STATEMENT
	} else if parentCtx == common.PARSER_RULE_CONTEXT_VAR_DECL_STMT {
		b.EndContext()
		parentCtx = b.GetParentContext()
		if parentCtx == common.PARSER_RULE_CONTEXT_COMP_UNIT {
			return common.PARSER_RULE_CONTEXT_TOP_LEVEL_NODE
		}
		return common.PARSER_RULE_CONTEXT_STATEMENT
	} else if b.isStatement(parentCtx) {
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_STATEMENT
	} else if parentCtx == common.PARSER_RULE_CONTEXT_RECORD_FIELD {
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_RECORD_FIELD_OR_RECORD_END
	} else if parentCtx == common.PARSER_RULE_CONTEXT_XML_NAMESPACE_DECLARATION {
		b.EndContext()
		parentCtx = b.GetParentContext()
		if parentCtx == common.PARSER_RULE_CONTEXT_COMP_UNIT {
			return common.PARSER_RULE_CONTEXT_TOP_LEVEL_NODE
		}
		return common.PARSER_RULE_CONTEXT_STATEMENT
	} else if ((parentCtx == common.PARSER_RULE_CONTEXT_MODULE_TYPE_DEFINITION) || (parentCtx == common.PARSER_RULE_CONTEXT_LISTENER_DECL)) || (parentCtx == common.PARSER_RULE_CONTEXT_ANNOTATION_DECL) {
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_TOP_LEVEL_NODE
	} else if parentCtx == common.PARSER_RULE_CONTEXT_CONSTANT_DECL {
		b.EndContext()
		parentCtx = b.GetParentContext()
		if parentCtx == common.PARSER_RULE_CONTEXT_FUNC_BODY_BLOCK {
			return common.PARSER_RULE_CONTEXT_STATEMENT
		}
		return common.PARSER_RULE_CONTEXT_TOP_LEVEL_NODE
	} else if ((parentCtx == common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_MEMBER) || (parentCtx == common.PARSER_RULE_CONTEXT_CLASS_MEMBER)) || (parentCtx == common.PARSER_RULE_CONTEXT_OBJECT_TYPE_MEMBER) {
		if b.isEndOfObjectTypeNode(nextLookahead) {
			b.EndContext()
			return common.PARSER_RULE_CONTEXT_CLOSE_BRACE
		}
		if parentCtx == common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_MEMBER {
			return common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_MEMBER_START
		} else {
			return common.PARSER_RULE_CONTEXT_CLASS_MEMBER_OR_OBJECT_MEMBER_START
		}
	} else if parentCtx == common.PARSER_RULE_CONTEXT_IMPORT_DECL {
		b.EndContext()
		nextToken = b.tokenReader.PeekN(nextLookahead)
		if nextToken.Kind() == cst.EOF_TOKEN {
			return common.PARSER_RULE_CONTEXT_EOF
		}
		return common.PARSER_RULE_CONTEXT_TOP_LEVEL_NODE
	} else if parentCtx == common.PARSER_RULE_CONTEXT_ANNOT_ATTACH_POINTS_LIST {
		b.EndContext()
		b.EndContext()
		nextToken = b.tokenReader.PeekN(nextLookahead)
		if nextToken.Kind() == cst.EOF_TOKEN {
			return common.PARSER_RULE_CONTEXT_EOF
		}
		return common.PARSER_RULE_CONTEXT_TOP_LEVEL_NODE
	} else if (parentCtx == common.PARSER_RULE_CONTEXT_FUNC_DEF) || (parentCtx == common.PARSER_RULE_CONTEXT_FUNC_DEF_OR_FUNC_TYPE) {
		b.EndContext()
		nextToken = b.tokenReader.PeekN(nextLookahead)
		if nextToken.Kind() == cst.EOF_TOKEN {
			return common.PARSER_RULE_CONTEXT_EOF
		}
		return b.getNextRuleForSemicolon(nextLookahead)
	} else if parentCtx == common.PARSER_RULE_CONTEXT_MODULE_CLASS_DEFINITION {
		return common.PARSER_RULE_CONTEXT_CLASS_MEMBER
	} else if parentCtx == common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR {
		return common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_MEMBER
	} else if parentCtx == common.PARSER_RULE_CONTEXT_COMP_UNIT {
		return common.PARSER_RULE_CONTEXT_TOP_LEVEL_NODE
	} else {
		abandonPath("getNextRuleForSemicolon found: " + parentCtx.String())
		return common.PARSER_RULE_CONTEXT_NONE
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleForDot() common.ParserRuleContext {
	parentCtx := b.GetParentContext()
	switch parentCtx {
	case common.PARSER_RULE_CONTEXT_IMPORT_DECL:
		return common.PARSER_RULE_CONTEXT_IMPORT_MODULE_NAME
	case common.PARSER_RULE_CONTEXT_RELATIVE_RESOURCE_PATH:
		return common.PARSER_RULE_CONTEXT_RESOURCE_ACCESSOR_DEF_OR_DECL_RHS
	case common.PARSER_RULE_CONTEXT_CLIENT_RESOURCE_ACCESS_ACTION:
		return common.PARSER_RULE_CONTEXT_METHOD_NAME
	case common.PARSER_RULE_CONTEXT_XML_STEP_EXTENDS:
		return common.PARSER_RULE_CONTEXT_METHOD_NAME
	default:
		return common.PARSER_RULE_CONTEXT_FIELD_ACCESS_IDENTIFIER
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleForQuestionMark() common.ParserRuleContext {
	parentCtx := b.GetParentContext()
	switch parentCtx {
	case common.PARSER_RULE_CONTEXT_OPTIONAL_TYPE_DESCRIPTOR:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
	case common.PARSER_RULE_CONTEXT_CONDITIONAL_EXPRESSION:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	default:
		return common.PARSER_RULE_CONTEXT_SEMICOLON
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleForOpenBracket() common.ParserRuleContext {
	parentCtx := b.GetParentContext()
	switch parentCtx {
	case common.PARSER_RULE_CONTEXT_ARRAY_TYPE_DESCRIPTOR:
		return common.PARSER_RULE_CONTEXT_ARRAY_LENGTH
	case common.PARSER_RULE_CONTEXT_LIST_CONSTRUCTOR:
		return common.PARSER_RULE_CONTEXT_LIST_CONSTRUCTOR_FIRST_MEMBER
	case common.PARSER_RULE_CONTEXT_TABLE_CONSTRUCTOR:
		return common.PARSER_RULE_CONTEXT_ROW_LIST_RHS
	case common.PARSER_RULE_CONTEXT_LIST_BINDING_PATTERN:
		return common.PARSER_RULE_CONTEXT_LIST_BINDING_PATTERNS_START
	case common.PARSER_RULE_CONTEXT_LIST_MATCH_PATTERN:
		return common.PARSER_RULE_CONTEXT_LIST_MATCH_PATTERNS_START
	case common.PARSER_RULE_CONTEXT_RELATIVE_RESOURCE_PATH:
		return common.PARSER_RULE_CONTEXT_PATH_PARAM_OPTIONAL_ANNOTS
	case common.PARSER_RULE_CONTEXT_CLIENT_RESOURCE_ACCESS_ACTION:
		return common.PARSER_RULE_CONTEXT_COMPUTED_SEGMENT_OR_REST_SEGMENT
	default:
		if b.isInTypeDescContext() {
			return common.PARSER_RULE_CONTEXT_TUPLE_MEMBERS
		}
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleForCloseBracket() common.ParserRuleContext {
	parentCtx := b.GetParentContext()
	switch parentCtx {
	case common.PARSER_RULE_CONTEXT_ARRAY_TYPE_DESCRIPTOR, common.PARSER_RULE_CONTEXT_TUPLE_MEMBERS:
		b.EndContext()
		parentCtx = b.GetParentContext()
		if parentCtx == common.PARSER_RULE_CONTEXT_STMT_START_BRACKETED_LIST {
			return b.getNextRuleForCloseBracket()
		}
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
	case common.PARSER_RULE_CONTEXT_COMPUTED_FIELD_NAME:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_COLON
	case common.PARSER_RULE_CONTEXT_LIST_BINDING_PATTERN:
		b.EndContext()
		return b.getNextRuleForBindingPatternDefault()
	case common.PARSER_RULE_CONTEXT_LIST_CONSTRUCTOR,
		common.PARSER_RULE_CONTEXT_TABLE_CONSTRUCTOR,
		common.PARSER_RULE_CONTEXT_MEMBER_ACCESS_KEY_EXPR:
		b.EndContext()
		parentCtx = b.GetParentContext()
		if parentCtx == common.PARSER_RULE_CONTEXT_XML_STEP_EXTENDS {
			return common.PARSER_RULE_CONTEXT_XML_STEP_EXTEND
		}
		return b.getNextRuleForExpr()
	case common.PARSER_RULE_CONTEXT_STMT_START_BRACKETED_LIST:
		b.EndContext()
		parentCtx = b.GetParentContext()
		if parentCtx == common.PARSER_RULE_CONTEXT_STMT_START_BRACKETED_LIST {
			return common.PARSER_RULE_CONTEXT_BRACKETED_LIST_MEMBER_END
		}
		return common.PARSER_RULE_CONTEXT_STMT_START_BRACKETED_LIST_RHS
	case common.PARSER_RULE_CONTEXT_BRACKETED_LIST:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_BRACKETED_LIST_RHS
	case common.PARSER_RULE_CONTEXT_LIST_MATCH_PATTERN:
		b.EndContext()
		return b.getNextRuleForMatchPattern()
	case common.PARSER_RULE_CONTEXT_RELATIVE_RESOURCE_PATH:
		return common.PARSER_RULE_CONTEXT_RELATIVE_RESOURCE_PATH_END
	case common.PARSER_RULE_CONTEXT_CLIENT_RESOURCE_ACCESS_ACTION:
		return common.PARSER_RULE_CONTEXT_RESOURCE_ACCESS_SEGMENT_RHS
	default:
		return b.getNextRuleForExpr()
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleForDecimalIntegerLiteral() common.ParserRuleContext {
	parentCtx := b.GetParentContext()
	switch parentCtx {
	case common.PARSER_RULE_CONTEXT_CONSTANT_EXPRESSION:
		b.EndContext()
		return b.getNextRuleForConstExpr()
	default:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACKET
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleForExpr() common.ParserRuleContext {
	var parentCtx = b.GetParentContext()
	if parentCtx == common.PARSER_RULE_CONTEXT_CONSTANT_EXPRESSION {
		b.EndContext()
		return b.getNextRuleForConstExpr()
	}
	return common.PARSER_RULE_CONTEXT_EXPRESSION_RHS
}

func (b *ballerinaParserErrorHandler) getNextRuleForExprStartsWithVarRef() common.ParserRuleContext {
	var parentCtx = b.GetParentContext()
	switch parentCtx {
	case common.PARSER_RULE_CONTEXT_CONSTANT_EXPRESSION:
		b.EndContext()
		return b.getNextRuleForConstExpr()
	case common.PARSER_RULE_CONTEXT_ARRAY_TYPE_DESCRIPTOR:
		return common.PARSER_RULE_CONTEXT_CLOSE_BRACKET
	case common.PARSER_RULE_CONTEXT_CALL_STMT:
		return common.PARSER_RULE_CONTEXT_ARG_LIST_OPEN_PAREN
	default:
		return common.PARSER_RULE_CONTEXT_VARIABLE_REF_RHS
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleForConstExpr() common.ParserRuleContext {
	parentCtx := b.GetParentContext()
	switch parentCtx {
	case common.PARSER_RULE_CONTEXT_XML_NAMESPACE_DECLARATION:
		return common.PARSER_RULE_CONTEXT_XML_NAMESPACE_PREFIX_DECL
	default:
		if b.isInTypeDescContext() {
			return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
		}
		return b.getNextRuleForMatchPattern()
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleForLt() common.ParserRuleContext {
	parentCtx := b.GetParentContext()
	switch parentCtx {
	case common.PARSER_RULE_CONTEXT_TYPE_CAST:
		return common.PARSER_RULE_CONTEXT_TYPE_CAST_PARAM
	default:
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_ANGLE_BRACKETS
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleForGt() common.ParserRuleContext {
	parentCtx := b.GetParentContext()
	if parentCtx == common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_STREAM_TYPE_DESC {
		b.EndContext()
		parentCtx = b.GetParentContext()
		if parentCtx == common.PARSER_RULE_CONTEXT_CLASS_DESCRIPTOR_IN_NEW_EXPR {
			b.EndContext()
			return common.PARSER_RULE_CONTEXT_ARG_LIST_OPEN_PAREN
		}
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
	}
	if b.isInTypeDescContext() {
		return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
	}
	switch parentCtx {
	case common.PARSER_RULE_CONTEXT_ROW_TYPE_PARAM:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_TABLE_TYPE_DESC_RHS
	case common.PARSER_RULE_CONTEXT_RETRY_STMT:
		return common.PARSER_RULE_CONTEXT_RETRY_TYPE_PARAM_RHS
	default:
		// The other parents are below.
	}
	if parentCtx == common.PARSER_RULE_CONTEXT_XML_NAME_PATTERN {
		b.EndContext()
		parentCtx = b.GetParentContext()
		if parentCtx == common.PARSER_RULE_CONTEXT_XML_STEP_EXTENDS {
			return common.PARSER_RULE_CONTEXT_XML_STEP_EXTEND
		}
		return common.PARSER_RULE_CONTEXT_XML_STEP_START_END
	}
	b.EndContext()
	return common.PARSER_RULE_CONTEXT_EXPRESSION
}

func (b *ballerinaParserErrorHandler) getNextRuleForBindingPatternDefault() common.ParserRuleContext {
	return b.getNextRuleForBindingPatternWithCapture(false)
}

func (b *ballerinaParserErrorHandler) getNextRuleForBindingPatternWithCapture(isCaptureBP bool) common.ParserRuleContext {
	parentCtx := b.GetParentContext()
	switch parentCtx {
	case common.PARSER_RULE_CONTEXT_BINDING_PATTERN_STARTING_IDENTIFIER,
		common.PARSER_RULE_CONTEXT_TYPED_BINDING_PATTERN:
		b.EndContext()
		return b.getNextRuleForBindingPatternWithCapture(isCaptureBP)
	case common.PARSER_RULE_CONTEXT_FOREACH_STMT,
		common.PARSER_RULE_CONTEXT_QUERY_EXPRESSION,
		common.PARSER_RULE_CONTEXT_JOIN_CLAUSE:
		return common.PARSER_RULE_CONTEXT_IN_KEYWORD
	case common.PARSER_RULE_CONTEXT_LIST_BINDING_PATTERN,
		common.PARSER_RULE_CONTEXT_STMT_START_BRACKETED_LIST,
		common.PARSER_RULE_CONTEXT_BRACKETED_LIST:
		return common.PARSER_RULE_CONTEXT_LIST_BINDING_PATTERN_MEMBER_END
	case common.PARSER_RULE_CONTEXT_MAPPING_BINDING_PATTERN,
		common.PARSER_RULE_CONTEXT_MAPPING_BP_OR_MAPPING_CONSTRUCTOR:
		return common.PARSER_RULE_CONTEXT_MAPPING_BINDING_PATTERN_END
	case common.PARSER_RULE_CONTEXT_REST_BINDING_PATTERN:
		b.EndContext()
		parentCtx = b.GetParentContext()
		switch parentCtx {
		case common.PARSER_RULE_CONTEXT_LIST_BINDING_PATTERN:
			return common.PARSER_RULE_CONTEXT_CLOSE_BRACKET
		case common.PARSER_RULE_CONTEXT_ERROR_BINDING_PATTERN:
			return common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS
		default:
			return common.PARSER_RULE_CONTEXT_CLOSE_BRACE
		}
	case common.PARSER_RULE_CONTEXT_AMBIGUOUS_STMT:
		b.SwitchContext(common.PARSER_RULE_CONTEXT_VAR_DECL_STMT)
		if isCaptureBP {
			return common.PARSER_RULE_CONTEXT_VAR_DECL_STMT_RHS
		} else {
			return common.PARSER_RULE_CONTEXT_ASSIGN_OP
		}
	case common.PARSER_RULE_CONTEXT_ASSIGNMENT_OR_VAR_DECL_STMT,
		common.PARSER_RULE_CONTEXT_VAR_DECL_STMT:
		if isCaptureBP {
			return common.PARSER_RULE_CONTEXT_VAR_DECL_STMT_RHS
		} else {
			return common.PARSER_RULE_CONTEXT_ASSIGN_OP
		}
	case common.PARSER_RULE_CONTEXT_LET_CLAUSE_LET_VAR_DECL,
		common.PARSER_RULE_CONTEXT_LET_EXPR_LET_VAR_DECL,
		common.PARSER_RULE_CONTEXT_ASSIGNMENT_STMT,
		common.PARSER_RULE_CONTEXT_GROUP_BY_CLAUSE:
		return common.PARSER_RULE_CONTEXT_ASSIGN_OP
	case common.PARSER_RULE_CONTEXT_MATCH_PATTERN:
		return common.PARSER_RULE_CONTEXT_MATCH_PATTERN_LIST_MEMBER_RHS
	case common.PARSER_RULE_CONTEXT_LIST_MATCH_PATTERN:
		return common.PARSER_RULE_CONTEXT_LIST_MATCH_PATTERN_MEMBER_RHS
	case common.PARSER_RULE_CONTEXT_ERROR_BINDING_PATTERN:
		return common.PARSER_RULE_CONTEXT_ERROR_FIELD_BINDING_PATTERN_END
	case common.PARSER_RULE_CONTEXT_ERROR_ARG_LIST_MATCH_PATTERN_FIRST_ARG:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_ERROR_FIELD_MATCH_PATTERN_RHS
	case common.PARSER_RULE_CONTEXT_ON_FAIL_CLAUSE:
		return common.PARSER_RULE_CONTEXT_BLOCK_STMT
	default:
		return b.getNextRuleForMatchPattern()
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleForWaitExprListEnd() common.ParserRuleContext {
	b.EndContext()
	return common.PARSER_RULE_CONTEXT_EXPRESSION_RHS
}

func (b *ballerinaParserErrorHandler) getNextRuleForIdentifier() common.ParserRuleContext {
	var parentCtx = b.GetParentContext()
	switch parentCtx {
	case common.PARSER_RULE_CONTEXT_VARIABLE_REF:
		b.EndContext()
		return b.getNextRuleForExprStartsWithVarRef()
	case common.PARSER_RULE_CONTEXT_TYPE_REFERENCE:
		b.EndContext()
		return b.getNextRuleForTypeReference()
	case common.PARSER_RULE_CONTEXT_TYPE_REFERENCE_IN_TYPE_INCLUSION:
		b.EndContext()
		if b.isInTypeDescContext() {
			return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
		}
		return common.PARSER_RULE_CONTEXT_SEMICOLON
	case common.PARSER_RULE_CONTEXT_ANNOT_REFERENCE:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_ANNOTATION_REF_RHS
	case common.PARSER_RULE_CONTEXT_ANNOTATION_DECL:
		return common.PARSER_RULE_CONTEXT_ANNOT_OPTIONAL_ATTACH_POINTS
	case common.PARSER_RULE_CONTEXT_FIELD_ACCESS_IDENTIFIER:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_VARIABLE_REF_RHS
	case common.PARSER_RULE_CONTEXT_XML_ATOMIC_NAME_PATTERN:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_XML_NAME_PATTERN_RHS
	case common.PARSER_RULE_CONTEXT_NAMED_ARG_MATCH_PATTERN:
		return common.PARSER_RULE_CONTEXT_ASSIGN_OP
	case common.PARSER_RULE_CONTEXT_MODULE_CLASS_DEFINITION:
		return common.PARSER_RULE_CONTEXT_OPEN_BRACE
	case common.PARSER_RULE_CONTEXT_COMP_UNIT:
		return common.PARSER_RULE_CONTEXT_TOP_LEVEL_NODE
	case common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_MEMBER,
		common.PARSER_RULE_CONTEXT_CLASS_MEMBER,
		common.PARSER_RULE_CONTEXT_OBJECT_TYPE_MEMBER:
		return common.PARSER_RULE_CONTEXT_SEMICOLON
	case common.PARSER_RULE_CONTEXT_ABSOLUTE_RESOURCE_PATH:
		return common.PARSER_RULE_CONTEXT_ABSOLUTE_RESOURCE_PATH_END
	case common.PARSER_RULE_CONTEXT_CLIENT_RESOURCE_ACCESS_ACTION:
		return common.PARSER_RULE_CONTEXT_RESOURCE_ACCESS_SEGMENT_RHS
	case common.PARSER_RULE_CONTEXT_XML_STEP_EXTENDS:
		return common.PARSER_RULE_CONTEXT_ARG_LIST_OPEN_PAREN
	default:
		if b.isInTypeDescContext() {
			return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
		}
		abandonPath("getNextRuleForIdentifier found: " + parentCtx.String())
		return common.PARSER_RULE_CONTEXT_NONE
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleForColon() common.ParserRuleContext {
	var parentCtx = b.GetParentContext()
	switch parentCtx {
	case common.PARSER_RULE_CONTEXT_MAPPING_CONSTRUCTOR:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_MULTI_RECEIVE_WORKERS:
		return common.PARSER_RULE_CONTEXT_PEER_WORKER_NAME
	case common.PARSER_RULE_CONTEXT_MULTI_WAIT_FIELDS:
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_CONDITIONAL_EXPRESSION:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_EXPRESSION
	case common.PARSER_RULE_CONTEXT_MAPPING_BINDING_PATTERN,
		common.PARSER_RULE_CONTEXT_MAPPING_BP_OR_MAPPING_CONSTRUCTOR:
		return common.PARSER_RULE_CONTEXT_VARIABLE_NAME
	case common.PARSER_RULE_CONTEXT_FIELD_BINDING_PATTERN:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_VARIABLE_NAME
	case common.PARSER_RULE_CONTEXT_XML_ATOMIC_NAME_PATTERN:
		return common.PARSER_RULE_CONTEXT_XML_ATOMIC_NAME_IDENTIFIER_RHS
	case common.PARSER_RULE_CONTEXT_MAPPING_MATCH_PATTERN:
		return common.PARSER_RULE_CONTEXT_MATCH_PATTERN
	default:
		return common.PARSER_RULE_CONTEXT_IDENTIFIER
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleForMatchPattern() common.ParserRuleContext {
	parentCtx := b.GetParentContext()
	switch parentCtx {
	case common.PARSER_RULE_CONTEXT_LIST_MATCH_PATTERN:
		return common.PARSER_RULE_CONTEXT_LIST_MATCH_PATTERN_MEMBER_RHS
	case common.PARSER_RULE_CONTEXT_MAPPING_MATCH_PATTERN:
		return common.PARSER_RULE_CONTEXT_FIELD_MATCH_PATTERN_MEMBER_RHS
	case common.PARSER_RULE_CONTEXT_MATCH_PATTERN:
		return common.PARSER_RULE_CONTEXT_MATCH_PATTERN_LIST_MEMBER_RHS
	case common.PARSER_RULE_CONTEXT_ERROR_MATCH_PATTERN,
		common.PARSER_RULE_CONTEXT_NAMED_ARG_MATCH_PATTERN:
		return common.PARSER_RULE_CONTEXT_ERROR_FIELD_MATCH_PATTERN_RHS
	case common.PARSER_RULE_CONTEXT_ERROR_ARG_LIST_MATCH_PATTERN_FIRST_ARG:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_ERROR_MESSAGE_MATCH_PATTERN_END
	default:
		return common.PARSER_RULE_CONTEXT_OPTIONAL_MATCH_GUARD
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleForTypeReference() common.ParserRuleContext {
	parentCtx := b.GetParentContext()
	switch parentCtx {
	case common.PARSER_RULE_CONTEXT_ERROR_CONSTRUCTOR:
		return common.PARSER_RULE_CONTEXT_ARG_LIST_OPEN_PAREN
	case common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR:
		return common.PARSER_RULE_CONTEXT_OPEN_BRACE
	case common.PARSER_RULE_CONTEXT_ERROR_MATCH_PATTERN,
		common.PARSER_RULE_CONTEXT_ERROR_BINDING_PATTERN:
		return common.PARSER_RULE_CONTEXT_OPEN_PARENTHESIS
	case common.PARSER_RULE_CONTEXT_CLASS_DESCRIPTOR_IN_NEW_EXPR:
		b.EndContext()
		return common.PARSER_RULE_CONTEXT_ARG_LIST_OPEN_PAREN
	default:
		if b.isInTypeDescContext() {
			return common.PARSER_RULE_CONTEXT_TYPE_DESC_RHS
		}
		abandonPath("getNextRuleForTypeReference found: " + parentCtx.String())
		return common.PARSER_RULE_CONTEXT_NONE
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleForErrorKeyword() common.ParserRuleContext {
	if b.isInTypeDescContext() {
		return common.PARSER_RULE_CONTEXT_LT
	}
	parentCtx := b.GetParentContext()
	switch parentCtx {
	case common.PARSER_RULE_CONTEXT_ERROR_MATCH_PATTERN:
		return common.PARSER_RULE_CONTEXT_ERROR_MATCH_PATTERN_ERROR_KEYWORD_RHS
	case common.PARSER_RULE_CONTEXT_ERROR_BINDING_PATTERN:
		return common.PARSER_RULE_CONTEXT_ERROR_BINDING_PATTERN_ERROR_KEYWORD_RHS
	case common.PARSER_RULE_CONTEXT_ERROR_CONSTRUCTOR:
		return common.PARSER_RULE_CONTEXT_ERROR_CONSTRUCTOR_RHS
	default:
		return common.PARSER_RULE_CONTEXT_ARG_LIST_OPEN_PAREN
	}
}

func (b *ballerinaParserErrorHandler) getNextRuleForFuncTypeFuncKeywordRhs() common.ParserRuleContext {
	parentCtx := b.GetParentContext()
	if parentCtx == common.PARSER_RULE_CONTEXT_FUNC_DEF_OR_FUNC_TYPE {
		b.EndContext()
		parentCtx = b.GetParentContext()
		switch parentCtx {
		case common.PARSER_RULE_CONTEXT_OBJECT_TYPE_MEMBER,
			common.PARSER_RULE_CONTEXT_CLASS_MEMBER,
			common.PARSER_RULE_CONTEXT_OBJECT_CONSTRUCTOR_MEMBER:
			b.StartContext(common.PARSER_RULE_CONTEXT_TYPE_DESC_BEFORE_IDENTIFIER)
		case common.PARSER_RULE_CONTEXT_COMP_UNIT:
			fallthrough
		default:
			b.StartContext(common.PARSER_RULE_CONTEXT_VAR_DECL_STMT)
			b.StartContext(common.PARSER_RULE_CONTEXT_TYPE_DESC_IN_TYPE_BINDING_PATTERN)
		}
	} else if b.GetGrandParentContext() == common.PARSER_RULE_CONTEXT_OBJECT_TYPE_MEMBER {
		b.SwitchContext(common.PARSER_RULE_CONTEXT_TYPE_DESC_BEFORE_IDENTIFIER)
	}
	if !b.isInTypeDescContext() {
		abandonPath("assertion failed")
		return common.PARSER_RULE_CONTEXT_NONE
	}
	b.StartContext(common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC)
	return common.PARSER_RULE_CONTEXT_FUNC_TYPE_FUNC_KEYWORD_RHS_START
}

func (b *ballerinaParserErrorHandler) getNextRuleForAction() common.ParserRuleContext {
	parentCtx := b.GetParentContext()
	switch parentCtx {
	case common.PARSER_RULE_CONTEXT_MATCH_STMT:
		return common.PARSER_RULE_CONTEXT_MATCH_BODY
	case common.PARSER_RULE_CONTEXT_FOREACH_STMT:
		return common.PARSER_RULE_CONTEXT_BLOCK_STMT
	default:
		return common.PARSER_RULE_CONTEXT_SEMICOLON
	}
}

func (b *ballerinaParserErrorHandler) isStatement(parentCtx common.ParserRuleContext) bool {
	switch parentCtx {
	case common.PARSER_RULE_CONTEXT_STATEMENT,
		common.PARSER_RULE_CONTEXT_STATEMENT_WITHOUT_ANNOTS,
		common.PARSER_RULE_CONTEXT_VAR_DECL_STMT,
		common.PARSER_RULE_CONTEXT_ASSIGNMENT_STMT,
		common.PARSER_RULE_CONTEXT_ASSIGNMENT_OR_VAR_DECL_STMT,
		common.PARSER_RULE_CONTEXT_IF_BLOCK,
		common.PARSER_RULE_CONTEXT_BLOCK_STMT,
		common.PARSER_RULE_CONTEXT_WHILE_BLOCK,
		common.PARSER_RULE_CONTEXT_DO_BLOCK,
		common.PARSER_RULE_CONTEXT_CALL_STMT,
		common.PARSER_RULE_CONTEXT_PANIC_STMT,
		common.PARSER_RULE_CONTEXT_CONTINUE_STATEMENT,
		common.PARSER_RULE_CONTEXT_BREAK_STATEMENT,
		common.PARSER_RULE_CONTEXT_RETURN_STMT,
		common.PARSER_RULE_CONTEXT_FAIL_STATEMENT,
		common.PARSER_RULE_CONTEXT_LOCAL_TYPE_DEFINITION_STMT,
		common.PARSER_RULE_CONTEXT_EXPRESSION_STATEMENT,
		common.PARSER_RULE_CONTEXT_LOCK_STMT,
		common.PARSER_RULE_CONTEXT_FORK_STMT,
		common.PARSER_RULE_CONTEXT_FOREACH_STMT,
		common.PARSER_RULE_CONTEXT_TRANSACTION_STMT,
		common.PARSER_RULE_CONTEXT_RETRY_STMT,
		common.PARSER_RULE_CONTEXT_ROLLBACK_STMT,
		common.PARSER_RULE_CONTEXT_AMBIGUOUS_STMT,
		common.PARSER_RULE_CONTEXT_MATCH_STMT:
		return true
	default:
		return false
	}
}

func (b *ballerinaParserErrorHandler) isBinaryOperator(token build.TransientNode) bool {
	switch token.Kind() {
	case cst.PLUS_TOKEN,
		cst.MINUS_TOKEN,
		cst.SLASH_TOKEN,
		cst.ASTERISK_TOKEN,
		cst.GT_TOKEN,
		cst.LT_TOKEN,
		cst.DOUBLE_EQUAL_TOKEN,
		cst.TRIPPLE_EQUAL_TOKEN,
		cst.LT_EQUAL_TOKEN,
		cst.GT_EQUAL_TOKEN,
		cst.NOT_EQUAL_TOKEN,
		cst.NOT_DOUBLE_EQUAL_TOKEN,
		cst.BITWISE_AND_TOKEN,
		cst.BITWISE_XOR_TOKEN,
		cst.PIPE_TOKEN,
		cst.LOGICAL_AND_TOKEN,
		cst.LOGICAL_OR_TOKEN,
		cst.DOUBLE_LT_TOKEN,
		cst.DOUBLE_GT_TOKEN,
		cst.TRIPPLE_GT_TOKEN,
		cst.ELLIPSIS_TOKEN,
		cst.DOUBLE_DOT_LT_TOKEN,
		cst.ELVIS_TOKEN:
		return true
	case cst.RIGHT_ARROW_TOKEN,
		cst.RIGHT_DOUBLE_ARROW_TOKEN:
		return true
	default:
		return false
	}
}

func (b *ballerinaParserErrorHandler) isParameter(ctx common.ParserRuleContext) bool {
	switch ctx {
	case common.PARSER_RULE_CONTEXT_REQUIRED_PARAM, common.PARSER_RULE_CONTEXT_DEFAULTABLE_PARAM, common.PARSER_RULE_CONTEXT_REST_PARAM, common.PARSER_RULE_CONTEXT_PARAM_LIST:
		return true
	default:
		return false
	}
}

func (b *ballerinaParserErrorHandler) GetInsertSolution(ctx common.ParserRuleContext) *solution {
	for {
		b.countSearchStep()
		kind := b.GetExpectedTokenKind(ctx)
		if kind != cst.NONE {
			return b.newSolution(actionInsert, ctx, kind, ctx.String(), -1)
		}
		if b.HasAlternativePaths(ctx) {
			ctx = b.getShortestAlternative(ctx)
		} else {
			ctx = b.GetNextRule(ctx, 1)
		}
	}
}

func (b *ballerinaParserErrorHandler) GetExpectedTokenKind(ctx common.ParserRuleContext) cst.SyntaxKind {
	if kind := grammarInsertKind(ctx); kind != cst.NONE {
		return kind
	}
	return b.handWrittenExpectedTokenKind(ctx)
}

func (b *ballerinaParserErrorHandler) handWrittenExpectedTokenKind(ctx common.ParserRuleContext) cst.SyntaxKind {
	switch ctx {
	case common.PARSER_RULE_CONTEXT_EXTERNAL_FUNC_BODY:
		return cst.EQUAL_TOKEN
	case common.PARSER_RULE_CONTEXT_FUNC_BODY_BLOCK:
		return cst.OPEN_BRACE_TOKEN
	case common.PARSER_RULE_CONTEXT_FUNC_DEF,
		common.PARSER_RULE_CONTEXT_FUNC_DEF_OR_FUNC_TYPE,
		common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC,
		common.PARSER_RULE_CONTEXT_FUNC_TYPE_DESC_OR_ANON_FUNC:
		return cst.FUNCTION_KEYWORD
	case common.PARSER_RULE_CONTEXT_SIMPLE_TYPE_DESCRIPTOR:
		return cst.ANY_KEYWORD
	case common.PARSER_RULE_CONTEXT_REQUIRED_PARAM,
		common.PARSER_RULE_CONTEXT_VAR_DECL_STMT,
		common.PARSER_RULE_CONTEXT_ASSIGNMENT_OR_VAR_DECL_STMT,
		common.PARSER_RULE_CONTEXT_DEFAULTABLE_PARAM,
		common.PARSER_RULE_CONTEXT_REST_PARAM,
		common.PARSER_RULE_CONTEXT_TYPE_NAME,
		common.PARSER_RULE_CONTEXT_TYPE_REFERENCE_IN_TYPE_INCLUSION,
		common.PARSER_RULE_CONTEXT_TYPE_REFERENCE,
		common.PARSER_RULE_CONTEXT_SIMPLE_TYPE_DESC_IDENTIFIER,
		common.PARSER_RULE_CONTEXT_FIELD_ACCESS_IDENTIFIER,
		common.PARSER_RULE_CONTEXT_FUNC_NAME,
		common.PARSER_RULE_CONTEXT_CLASS_NAME,
		common.PARSER_RULE_CONTEXT_VARIABLE_NAME,
		common.PARSER_RULE_CONTEXT_IMPORT_MODULE_NAME,
		common.PARSER_RULE_CONTEXT_IMPORT_ORG_OR_MODULE_NAME,
		common.PARSER_RULE_CONTEXT_IMPORT_PREFIX,
		common.PARSER_RULE_CONTEXT_VARIABLE_REF,
		common.PARSER_RULE_CONTEXT_BASIC_LITERAL, // return var-ref for any kind of terminal expression
		common.PARSER_RULE_CONTEXT_IDENTIFIER,
		common.PARSER_RULE_CONTEXT_QUALIFIED_IDENTIFIER_START_IDENTIFIER,
		common.PARSER_RULE_CONTEXT_NAMESPACE_PREFIX,
		common.PARSER_RULE_CONTEXT_IMPLICIT_ANON_FUNC_PARAM,
		common.PARSER_RULE_CONTEXT_METHOD_NAME,
		common.PARSER_RULE_CONTEXT_PEER_WORKER_NAME,
		common.PARSER_RULE_CONTEXT_RECEIVE_FIELD_NAME,
		common.PARSER_RULE_CONTEXT_WAIT_FIELD_NAME,
		common.PARSER_RULE_CONTEXT_FIELD_BINDING_PATTERN_NAME,
		common.PARSER_RULE_CONTEXT_XML_ATOMIC_NAME_IDENTIFIER,
		common.PARSER_RULE_CONTEXT_MAPPING_FIELD_NAME,
		common.PARSER_RULE_CONTEXT_WORKER_NAME,
		common.PARSER_RULE_CONTEXT_NAMED_WORKERS,
		common.PARSER_RULE_CONTEXT_ANNOTATION_TAG,
		common.PARSER_RULE_CONTEXT_AFTER_PARAMETER_TYPE,
		common.PARSER_RULE_CONTEXT_MODULE_ENUM_NAME,
		common.PARSER_RULE_CONTEXT_ENUM_MEMBER_NAME,
		common.PARSER_RULE_CONTEXT_TYPED_BINDING_PATTERN_TYPE_RHS,
		common.PARSER_RULE_CONTEXT_ASSIGNMENT_STMT,
		common.PARSER_RULE_CONTEXT_EXPRESSION,
		common.PARSER_RULE_CONTEXT_TERMINAL_EXPRESSION,
		common.PARSER_RULE_CONTEXT_XML_NAME,
		common.PARSER_RULE_CONTEXT_ACCESS_EXPRESSION,
		common.PARSER_RULE_CONTEXT_BINDING_PATTERN_STARTING_IDENTIFIER,
		common.PARSER_RULE_CONTEXT_COMPUTED_FIELD_NAME,
		common.PARSER_RULE_CONTEXT_SIMPLE_BINDING_PATTERN,
		common.PARSER_RULE_CONTEXT_ERROR_FIELD_BINDING_PATTERN,
		common.PARSER_RULE_CONTEXT_ERROR_CAUSE_SIMPLE_BINDING_PATTERN,
		common.PARSER_RULE_CONTEXT_PATH_SEGMENT_IDENT,
		common.PARSER_RULE_CONTEXT_TYPE_DESCRIPTOR,
		common.PARSER_RULE_CONTEXT_NAMED_ARG_BINDING_PATTERN:
		return cst.IDENTIFIER_TOKEN
	case common.PARSER_RULE_CONTEXT_DECIMAL_INTEGER_LITERAL_TOKEN,
		common.PARSER_RULE_CONTEXT_SIGNED_INT_OR_FLOAT_RHS:
		return cst.DECIMAL_INTEGER_LITERAL_TOKEN
	case common.PARSER_RULE_CONTEXT_STRING_LITERAL_TOKEN:
		return cst.STRING_LITERAL_TOKEN
	case common.PARSER_RULE_CONTEXT_OPTIONAL_TYPE_DESCRIPTOR:
		return cst.OPTIONAL_TYPE_DESC
	case common.PARSER_RULE_CONTEXT_ARRAY_TYPE_DESCRIPTOR:
		return cst.ARRAY_TYPE_DESC
	case common.PARSER_RULE_CONTEXT_HEX_INTEGER_LITERAL_TOKEN:
		return cst.HEX_INTEGER_LITERAL_TOKEN
	case common.PARSER_RULE_CONTEXT_OBJECT_FIELD_RHS:
		return cst.SEMICOLON_TOKEN
	case common.PARSER_RULE_CONTEXT_DECIMAL_FLOATING_POINT_LITERAL_TOKEN:
		return cst.DECIMAL_FLOATING_POINT_LITERAL_TOKEN
	case common.PARSER_RULE_CONTEXT_HEX_FLOATING_POINT_LITERAL_TOKEN:
		return cst.HEX_FLOATING_POINT_LITERAL_TOKEN
	case common.PARSER_RULE_CONTEXT_STATEMENT, common.PARSER_RULE_CONTEXT_STATEMENT_WITHOUT_ANNOTS:
		return cst.CLOSE_BRACE_TOKEN
	case common.PARSER_RULE_CONTEXT_ERROR_MATCH_PATTERN, common.PARSER_RULE_CONTEXT_NIL_LITERAL:
		return cst.OPEN_PAREN_TOKEN
	default:
		return b.getExpectedSeperatorTokenKind(ctx)
	}
}

func (b *ballerinaParserErrorHandler) getExpectedSeperatorTokenKind(ctx common.ParserRuleContext) cst.SyntaxKind {
	switch ctx {
	case common.PARSER_RULE_CONTEXT_BITWISE_AND_OPERATOR:
		return cst.BITWISE_AND_TOKEN
	case common.PARSER_RULE_CONTEXT_EQUAL_OR_RIGHT_ARROW, common.PARSER_RULE_CONTEXT_ASSIGN_OP:
		return cst.EQUAL_TOKEN
	case common.PARSER_RULE_CONTEXT_EOF:
		return cst.EOF_TOKEN
	case common.PARSER_RULE_CONTEXT_BINARY_OPERATOR:
		return cst.PLUS_TOKEN
	case common.PARSER_RULE_CONTEXT_CLOSE_BRACE:
		return cst.CLOSE_BRACE_TOKEN
	case common.PARSER_RULE_CONTEXT_CLOSE_PARENTHESIS,
		common.PARSER_RULE_CONTEXT_ARG_LIST_CLOSE_PAREN:
		return cst.CLOSE_PAREN_TOKEN
	case common.PARSER_RULE_CONTEXT_COMMA,
		common.PARSER_RULE_CONTEXT_ERROR_MESSAGE_BINDING_PATTERN_END_COMMA,
		common.PARSER_RULE_CONTEXT_ERROR_MESSAGE_MATCH_PATTERN_END_COMMA:
		return cst.COMMA_TOKEN
	case common.PARSER_RULE_CONTEXT_OPEN_BRACE:
		return cst.OPEN_BRACE_TOKEN
	case common.PARSER_RULE_CONTEXT_OPEN_PARENTHESIS,
		common.PARSER_RULE_CONTEXT_ARG_LIST_OPEN_PAREN,
		common.PARSER_RULE_CONTEXT_PARENTHESISED_TYPE_DESC_START:
		return cst.OPEN_PAREN_TOKEN
	case common.PARSER_RULE_CONTEXT_SEMICOLON:
		return cst.SEMICOLON_TOKEN
	case common.PARSER_RULE_CONTEXT_ASTERISK:
		return cst.ASTERISK_TOKEN
	case common.PARSER_RULE_CONTEXT_CLOSED_RECORD_BODY_END:
		return cst.CLOSE_BRACE_PIPE_TOKEN
	case common.PARSER_RULE_CONTEXT_CLOSED_RECORD_BODY_START:
		return cst.OPEN_BRACE_PIPE_TOKEN
	case common.PARSER_RULE_CONTEXT_ELLIPSIS:
		return cst.ELLIPSIS_TOKEN
	case common.PARSER_RULE_CONTEXT_QUESTION_MARK:
		return cst.QUESTION_MARK_TOKEN
	case common.PARSER_RULE_CONTEXT_CLOSE_BRACKET:
		return cst.CLOSE_BRACKET_TOKEN
	case common.PARSER_RULE_CONTEXT_DOT, common.PARSER_RULE_CONTEXT_METHOD_CALL_DOT:
		return cst.DOT_TOKEN
	case common.PARSER_RULE_CONTEXT_OPEN_BRACKET, common.PARSER_RULE_CONTEXT_TUPLE_TYPE_DESC_START:
		return cst.OPEN_BRACKET_TOKEN
	case common.PARSER_RULE_CONTEXT_SLASH,
		common.PARSER_RULE_CONTEXT_ABSOLUTE_PATH_SINGLE_SLASH,
		common.PARSER_RULE_CONTEXT_RESOURCE_METHOD_CALL_SLASH_TOKEN:
		return cst.SLASH_TOKEN
	case common.PARSER_RULE_CONTEXT_COLON, common.PARSER_RULE_CONTEXT_TYPE_REF_COLON, common.PARSER_RULE_CONTEXT_VAR_REF_COLON:
		return cst.COLON_TOKEN
	case common.PARSER_RULE_CONTEXT_UNARY_OPERATOR,
		common.PARSER_RULE_CONTEXT_COMPOUND_BINARY_OPERATOR,
		common.PARSER_RULE_CONTEXT_UNARY_EXPRESSION,
		common.PARSER_RULE_CONTEXT_EXPRESSION_RHS:
		return cst.PLUS_TOKEN
	case common.PARSER_RULE_CONTEXT_AT:
		return cst.AT_TOKEN
	case common.PARSER_RULE_CONTEXT_RIGHT_ARROW:
		return cst.RIGHT_ARROW_TOKEN
	case common.PARSER_RULE_CONTEXT_GT, common.PARSER_RULE_CONTEXT_INFERRED_TYPEDESC_DEFAULT_END_GT:
		return cst.GT_TOKEN
	case common.PARSER_RULE_CONTEXT_LT,
		common.PARSER_RULE_CONTEXT_STREAM_TYPE_PARAM_START_TOKEN,
		common.PARSER_RULE_CONTEXT_INFERRED_TYPEDESC_DEFAULT_START_LT:
		return cst.LT_TOKEN
	case common.PARSER_RULE_CONTEXT_SYNC_SEND_TOKEN:
		return cst.SYNC_SEND_TOKEN
	case common.PARSER_RULE_CONTEXT_ANNOT_CHAINING_TOKEN:
		return cst.ANNOT_CHAINING_TOKEN
	case common.PARSER_RULE_CONTEXT_OPTIONAL_CHAINING_TOKEN:
		return cst.OPTIONAL_CHAINING_TOKEN
	case common.PARSER_RULE_CONTEXT_DOT_LT_TOKEN:
		return cst.DOT_LT_TOKEN
	case common.PARSER_RULE_CONTEXT_SLASH_LT_TOKEN:
		return cst.SLASH_LT_TOKEN
	case common.PARSER_RULE_CONTEXT_DOUBLE_SLASH_DOUBLE_ASTERISK_LT_TOKEN:
		return cst.DOUBLE_SLASH_DOUBLE_ASTERISK_LT_TOKEN
	case common.PARSER_RULE_CONTEXT_SLASH_ASTERISK_TOKEN:
		return cst.SLASH_ASTERISK_TOKEN
	case common.PARSER_RULE_CONTEXT_PLUS_TOKEN:
		return cst.PLUS_TOKEN
	case common.PARSER_RULE_CONTEXT_MINUS_TOKEN:
		return cst.MINUS_TOKEN
	case common.PARSER_RULE_CONTEXT_LEFT_ARROW_TOKEN:
		return cst.LEFT_ARROW_TOKEN
	case common.PARSER_RULE_CONTEXT_TEMPLATE_END, common.PARSER_RULE_CONTEXT_TEMPLATE_START:
		return cst.BACKTICK_TOKEN
	case common.PARSER_RULE_CONTEXT_LT_TOKEN:
		return cst.LT_TOKEN
	case common.PARSER_RULE_CONTEXT_GT_TOKEN:
		return cst.GT_TOKEN
	case common.PARSER_RULE_CONTEXT_INTERPOLATION_START_TOKEN:
		return cst.INTERPOLATION_START_TOKEN
	case common.PARSER_RULE_CONTEXT_EXPR_FUNC_BODY_START,
		common.PARSER_RULE_CONTEXT_RIGHT_DOUBLE_ARROW:
		return cst.RIGHT_DOUBLE_ARROW_TOKEN
	default:
		return b.getExpectedKeywordKind(ctx)
	}
}

func (b *ballerinaParserErrorHandler) getExpectedKeywordKind(ctx common.ParserRuleContext) cst.SyntaxKind {
	switch ctx {
	case common.PARSER_RULE_CONTEXT_EXTERNAL_KEYWORD:
		return cst.EXTERNAL_KEYWORD
	case common.PARSER_RULE_CONTEXT_FUNCTION_KEYWORD,
		common.PARSER_RULE_CONTEXT_IDENT_AFTER_OBJECT_IDENT,
		common.PARSER_RULE_CONTEXT_FUNCTION_IDENT,
		common.PARSER_RULE_CONTEXT_OPTIONAL_PEER_WORKER,
		common.PARSER_RULE_CONTEXT_DEFAULT_WORKER_NAME_IN_ASYNC_SEND:
		return cst.FUNCTION_KEYWORD
	case common.PARSER_RULE_CONTEXT_RETURNS_KEYWORD:
		return cst.RETURNS_KEYWORD
	case common.PARSER_RULE_CONTEXT_PUBLIC_KEYWORD:
		return cst.PUBLIC_KEYWORD
	case common.PARSER_RULE_CONTEXT_RECORD_FIELD,
		common.PARSER_RULE_CONTEXT_RECORD_KEYWORD,
		common.PARSER_RULE_CONTEXT_RECORD_IDENT:
		return cst.RECORD_KEYWORD
	case common.PARSER_RULE_CONTEXT_TYPE_KEYWORD,
		common.PARSER_RULE_CONTEXT_SINGLE_KEYWORD_ATTACH_POINT_IDENT:
		return cst.TYPE_KEYWORD
	case common.PARSER_RULE_CONTEXT_OBJECT_KEYWORD,
		common.PARSER_RULE_CONTEXT_OBJECT_IDENT,
		common.PARSER_RULE_CONTEXT_OBJECT_TYPE_DESCRIPTOR:
		return cst.OBJECT_KEYWORD
	case common.PARSER_RULE_CONTEXT_PRIVATE_KEYWORD:
		return cst.PRIVATE_KEYWORD
	case common.PARSER_RULE_CONTEXT_REMOTE_IDENT:
		return cst.REMOTE_KEYWORD
	case common.PARSER_RULE_CONTEXT_ABSTRACT_KEYWORD:
		return cst.ABSTRACT_KEYWORD
	case common.PARSER_RULE_CONTEXT_CLIENT_KEYWORD:
		return cst.CLIENT_KEYWORD
	case common.PARSER_RULE_CONTEXT_IF_KEYWORD:
		return cst.IF_KEYWORD
	case common.PARSER_RULE_CONTEXT_ELSE_KEYWORD:
		return cst.ELSE_KEYWORD
	case common.PARSER_RULE_CONTEXT_WHILE_KEYWORD:
		return cst.WHILE_KEYWORD
	case common.PARSER_RULE_CONTEXT_CHECKING_KEYWORD:
		return cst.CHECK_KEYWORD
	case common.PARSER_RULE_CONTEXT_FAIL_KEYWORD:
		return cst.FAIL_KEYWORD
	case common.PARSER_RULE_CONTEXT_AS_KEYWORD:
		return cst.AS_KEYWORD
	case common.PARSER_RULE_CONTEXT_BOOLEAN_LITERAL:
		return cst.TRUE_KEYWORD
	case common.PARSER_RULE_CONTEXT_IMPORT_KEYWORD:
		return cst.IMPORT_KEYWORD
	case common.PARSER_RULE_CONTEXT_ON_KEYWORD:
		return cst.ON_KEYWORD
	case common.PARSER_RULE_CONTEXT_PANIC_KEYWORD:
		return cst.PANIC_KEYWORD
	case common.PARSER_RULE_CONTEXT_RETURN_KEYWORD:
		return cst.RETURN_KEYWORD
	case common.PARSER_RULE_CONTEXT_SERVICE_KEYWORD, common.PARSER_RULE_CONTEXT_SERVICE_IDENT:
		return cst.SERVICE_KEYWORD
	case common.PARSER_RULE_CONTEXT_BREAK_KEYWORD:
		return cst.BREAK_KEYWORD
	case common.PARSER_RULE_CONTEXT_LISTENER_KEYWORD:
		return cst.LISTENER_KEYWORD
	case common.PARSER_RULE_CONTEXT_CONTINUE_KEYWORD:
		return cst.CONTINUE_KEYWORD
	case common.PARSER_RULE_CONTEXT_CONST_KEYWORD:
		return cst.CONST_KEYWORD
	case common.PARSER_RULE_CONTEXT_FINAL_KEYWORD:
		return cst.FINAL_KEYWORD
	case common.PARSER_RULE_CONTEXT_IS_KEYWORD:
		return cst.IS_KEYWORD
	case common.PARSER_RULE_CONTEXT_TYPEOF_KEYWORD:
		return cst.TYPEOF_KEYWORD
	case common.PARSER_RULE_CONTEXT_MAP_KEYWORD, common.PARSER_RULE_CONTEXT_MAP_TYPE_DESCRIPTOR:
		return cst.MAP_KEYWORD
	case common.PARSER_RULE_CONTEXT_PARAMETERIZED_TYPE,
		common.PARSER_RULE_CONTEXT_ERROR_KEYWORD,
		common.PARSER_RULE_CONTEXT_ERROR_BINDING_PATTERN:
		return cst.ERROR_KEYWORD
	case common.PARSER_RULE_CONTEXT_NULL_KEYWORD:
		return cst.NULL_KEYWORD
	case common.PARSER_RULE_CONTEXT_LOCK_KEYWORD:
		return cst.LOCK_KEYWORD
	case common.PARSER_RULE_CONTEXT_ANNOTATION_KEYWORD:
		return cst.ANNOTATION_KEYWORD
	case common.PARSER_RULE_CONTEXT_FIELD_IDENT:
		return cst.FIELD_KEYWORD
	case common.PARSER_RULE_CONTEXT_XMLNS_KEYWORD,
		common.PARSER_RULE_CONTEXT_XML_NAMESPACE_DECLARATION:
		return cst.XMLNS_KEYWORD
	case common.PARSER_RULE_CONTEXT_SOURCE_KEYWORD:
		return cst.SOURCE_KEYWORD
	case common.PARSER_RULE_CONTEXT_START_KEYWORD:
		return cst.START_KEYWORD
	case common.PARSER_RULE_CONTEXT_FLUSH_KEYWORD:
		return cst.FLUSH_KEYWORD
	case common.PARSER_RULE_CONTEXT_WAIT_KEYWORD:
		return cst.WAIT_KEYWORD
	case common.PARSER_RULE_CONTEXT_TRANSACTION_KEYWORD:
		return cst.TRANSACTION_KEYWORD
	case common.PARSER_RULE_CONTEXT_TRANSACTIONAL_KEYWORD:
		return cst.TRANSACTIONAL_KEYWORD
	case common.PARSER_RULE_CONTEXT_COMMIT_KEYWORD:
		return cst.COMMIT_KEYWORD
	case common.PARSER_RULE_CONTEXT_RETRY_KEYWORD:
		return cst.RETRY_KEYWORD
	case common.PARSER_RULE_CONTEXT_ROLLBACK_KEYWORD:
		return cst.ROLLBACK_KEYWORD
	case common.PARSER_RULE_CONTEXT_ENUM_KEYWORD:
		return cst.ENUM_KEYWORD
	case common.PARSER_RULE_CONTEXT_MATCH_KEYWORD:
		return cst.MATCH_KEYWORD
	case common.PARSER_RULE_CONTEXT_NEW_KEYWORD:
		return cst.NEW_KEYWORD
	case common.PARSER_RULE_CONTEXT_FORK_KEYWORD:
		return cst.FORK_KEYWORD
	case common.PARSER_RULE_CONTEXT_NAMED_WORKER_DECL, common.PARSER_RULE_CONTEXT_WORKER_KEYWORD:
		return cst.WORKER_KEYWORD
	case common.PARSER_RULE_CONTEXT_TRAP_KEYWORD:
		return cst.TRAP_KEYWORD
	case common.PARSER_RULE_CONTEXT_FOREACH_KEYWORD:
		return cst.FOREACH_KEYWORD
	case common.PARSER_RULE_CONTEXT_IN_KEYWORD:
		return cst.IN_KEYWORD
	case common.PARSER_RULE_CONTEXT_PIPE, common.PARSER_RULE_CONTEXT_UNION_OR_INTERSECTION_TOKEN:
		return cst.PIPE_TOKEN
	case common.PARSER_RULE_CONTEXT_TABLE_KEYWORD:
		return cst.TABLE_KEYWORD
	case common.PARSER_RULE_CONTEXT_KEY_KEYWORD:
		return cst.KEY_KEYWORD
	case common.PARSER_RULE_CONTEXT_STREAM_KEYWORD:
		return cst.STREAM_KEYWORD
	case common.PARSER_RULE_CONTEXT_LET_KEYWORD:
		return cst.LET_KEYWORD
	case common.PARSER_RULE_CONTEXT_XML_KEYWORD:
		return cst.XML_KEYWORD
	case common.PARSER_RULE_CONTEXT_RE_KEYWORD:
		return cst.RE_KEYWORD
	case common.PARSER_RULE_CONTEXT_STRING_KEYWORD:
		return cst.STRING_KEYWORD
	case common.PARSER_RULE_CONTEXT_BASE16_KEYWORD:
		return cst.BASE16_KEYWORD
	case common.PARSER_RULE_CONTEXT_BASE64_KEYWORD:
		return cst.BASE64_KEYWORD
	case common.PARSER_RULE_CONTEXT_SELECT_KEYWORD:
		return cst.SELECT_KEYWORD
	case common.PARSER_RULE_CONTEXT_WHERE_KEYWORD:
		return cst.WHERE_KEYWORD
	case common.PARSER_RULE_CONTEXT_FROM_KEYWORD:
		return cst.FROM_KEYWORD
	case common.PARSER_RULE_CONTEXT_ORDER_KEYWORD:
		return cst.ORDER_KEYWORD
	case common.PARSER_RULE_CONTEXT_GROUP_KEYWORD:
		return cst.GROUP_KEYWORD
	case common.PARSER_RULE_CONTEXT_BY_KEYWORD:
		return cst.BY_KEYWORD
	case common.PARSER_RULE_CONTEXT_ORDER_DIRECTION:
		return cst.ASCENDING_KEYWORD
	case common.PARSER_RULE_CONTEXT_DO_KEYWORD:
		return cst.DO_KEYWORD
	case common.PARSER_RULE_CONTEXT_DISTINCT_KEYWORD:
		return cst.DISTINCT_KEYWORD
	case common.PARSER_RULE_CONTEXT_VAR_KEYWORD:
		return cst.VAR_KEYWORD
	case common.PARSER_RULE_CONTEXT_CONFLICT_KEYWORD:
		return cst.CONFLICT_KEYWORD
	case common.PARSER_RULE_CONTEXT_LIMIT_KEYWORD:
		return cst.LIMIT_KEYWORD
	case common.PARSER_RULE_CONTEXT_EQUALS_KEYWORD:
		return cst.EQUALS_KEYWORD
	case common.PARSER_RULE_CONTEXT_JOIN_KEYWORD:
		return cst.JOIN_KEYWORD
	case common.PARSER_RULE_CONTEXT_OUTER_KEYWORD:
		return cst.OUTER_KEYWORD
	case common.PARSER_RULE_CONTEXT_CLASS_KEYWORD:
		return cst.CLASS_KEYWORD
	case common.PARSER_RULE_CONTEXT_COLLECT_KEYWORD:
		return cst.COLLECT_KEYWORD
	case common.PARSER_RULE_CONTEXT_NATURAL_KEYWORD:
		return cst.NATURAL_KEYWORD
	default:
		return b.getExpectedQualifierKind(ctx)
	}
}

func (b *ballerinaParserErrorHandler) getExpectedQualifierKind(ctx common.ParserRuleContext) cst.SyntaxKind {
	switch ctx {
	case common.PARSER_RULE_CONTEXT_FIRST_OBJECT_CONS_QUALIFIER,
		common.PARSER_RULE_CONTEXT_SECOND_OBJECT_CONS_QUALIFIER,
		common.PARSER_RULE_CONTEXT_FIRST_OBJECT_TYPE_QUALIFIER,
		common.PARSER_RULE_CONTEXT_SECOND_OBJECT_TYPE_QUALIFIER:
		return cst.OBJECT_KEYWORD
	case common.PARSER_RULE_CONTEXT_FIRST_CLASS_TYPE_QUALIFIER,
		common.PARSER_RULE_CONTEXT_SECOND_CLASS_TYPE_QUALIFIER,
		common.PARSER_RULE_CONTEXT_THIRD_CLASS_TYPE_QUALIFIER,
		common.PARSER_RULE_CONTEXT_FOURTH_CLASS_TYPE_QUALIFIER:
		return cst.CLASS_KEYWORD
	case common.PARSER_RULE_CONTEXT_FUNC_DEF_FIRST_QUALIFIER,
		common.PARSER_RULE_CONTEXT_FUNC_DEF_SECOND_QUALIFIER,
		common.PARSER_RULE_CONTEXT_FUNC_TYPE_FIRST_QUALIFIER,
		common.PARSER_RULE_CONTEXT_FUNC_TYPE_SECOND_QUALIFIER,
		common.PARSER_RULE_CONTEXT_OBJECT_METHOD_FIRST_QUALIFIER,
		common.PARSER_RULE_CONTEXT_OBJECT_METHOD_SECOND_QUALIFIER,
		common.PARSER_RULE_CONTEXT_OBJECT_METHOD_THIRD_QUALIFIER,
		common.PARSER_RULE_CONTEXT_OBJECT_METHOD_FOURTH_QUALIFIER:
		return cst.FUNCTION_KEYWORD
	case common.PARSER_RULE_CONTEXT_MODULE_VAR_FIRST_QUAL,
		common.PARSER_RULE_CONTEXT_MODULE_VAR_SECOND_QUAL,
		common.PARSER_RULE_CONTEXT_MODULE_VAR_THIRD_QUAL,
		common.PARSER_RULE_CONTEXT_OBJECT_MEMBER_VISIBILITY_QUAL:
		return cst.IDENTIFIER_TOKEN
	case common.PARSER_RULE_CONTEXT_SERVICE_DECL_QUALIFIER:
		return cst.SERVICE_KEYWORD
	default:
		return cst.NONE
	}
}

func (b *ballerinaParserErrorHandler) isBasicLiteral(kind cst.SyntaxKind) bool {
	switch kind {
	case cst.DECIMAL_INTEGER_LITERAL_TOKEN,
		cst.HEX_INTEGER_LITERAL_TOKEN,
		cst.STRING_LITERAL_TOKEN,
		cst.TRUE_KEYWORD,
		cst.FALSE_KEYWORD,
		cst.NULL_KEYWORD,
		cst.DECIMAL_FLOATING_POINT_LITERAL_TOKEN,
		cst.HEX_FLOATING_POINT_LITERAL_TOKEN:
		return true
	default:
		return false
	}
}

func (b *ballerinaParserErrorHandler) isUnaryOperator(token build.TransientNode) bool {
	switch token.Kind() {
	case cst.PLUS_TOKEN,
		cst.MINUS_TOKEN,
		cst.NEGATION_TOKEN,
		cst.EXCLAMATION_MARK_TOKEN:
		return true
	default:
		return false
	}
}

func (b *ballerinaParserErrorHandler) isSingleKeywordAttachPointIdent(tokenKind cst.SyntaxKind) bool {
	switch tokenKind {
	case cst.ANNOTATION_KEYWORD,
		cst.EXTERNAL_KEYWORD,
		cst.VAR_KEYWORD,
		cst.CONST_KEYWORD,
		cst.LISTENER_KEYWORD,
		cst.WORKER_KEYWORD,
		cst.TYPE_KEYWORD,
		cst.FUNCTION_KEYWORD,
		cst.PARAMETER_KEYWORD,
		cst.RETURN_KEYWORD,
		cst.FIELD_KEYWORD,
		cst.CLASS_KEYWORD:
		return true
	default:
		return false
	}
}
