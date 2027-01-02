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

package types

import (
	"github.com/ballerina-nutcracker/ballerina/ast"
	"github.com/ballerina-nutcracker/ballerina/model"
	"github.com/ballerina-nutcracker/ballerina/semtypes"
	"github.com/ballerina-nutcracker/ballerina/tools/diagnostics"
)

type bindingFlags uint8

const (
	bindingFlagFunctionBoundary bindingFlags = 1 << iota
	bindingFlagQueryAggregated
)

type binding struct {
	// ref is the base symbol this entry applies to. This is never a narrowed symbol
	ref            model.SymbolRef
	narrowedSymbol model.SymbolRef
	prev           *binding
	flags          bindingFlags
	// assignmentPositions are the assignments that created this unnarrowing entry, merged
	// from every side; loop arms report them for variables narrowed outside the loop.
	assignmentPositions []diagnostics.Location
	// unreachable is set on an entry that marks a point no execution reaches, such as the
	// false outcome of a condition of type true. It contributes nothing to a merge, see
	// https://github.com/ballerina-platform/ballerina-spec/issues/1029. Within the unreached
	// code a variable keeps its last type, so the code gets no misleading type errors.
	unreachable bool
	// captures is set on an entry that records an effective capture rather than a
	// variable binding. The bindings in the group cannot acquire a conditional
	// refinement while this entry applies.
	captures model.CaptureGroupRef
}

// isCaptureEntry reports whether this entry records a capture rather than a
// binding. Such an entry has no symbol, so binding walks skip it.
func (b *binding) isCaptureEntry() bool {
	return b.captures != 0
}

// addCaptureGroup extends chain with group's capture restrictions. An empty
// group has no effect. Neither input is mutated.
func addCaptureGroup(chain *binding, group model.CaptureGroupRef) *binding {
	if group == 0 {
		return chain
	}
	return &binding{prev: chain, captures: group}
}

// unreachableChain marks the point after chain as one that no execution reaches.
func unreachableChain(chain *binding) *binding {
	return &binding{unreachable: true, prev: chain}
}

// isUnreachable reports whether no execution reaches the point described by chain.
func isUnreachable(chain *binding) bool {
	for c := chain; c != nil; c = c.prev {
		if c.unreachable {
			return true
		}
	}
	return false
}

func (b *binding) hasFlag(flag bindingFlags) bool {
	return b.flags&flag != 0
}

func (b *binding) isUnnarrowing() bool {
	return b.ref == b.narrowedSymbol
}

type expressionEffect struct {
	ifTrue  *binding
	ifFalse *binding
}

type expressionResult struct {
	ty                semtypes.SemType
	effect            expressionEffect
	functionSignature model.FunctionSignatureRef
	symbol            model.SymbolRef // resolved callee of an invocation or action, narrowed symbol of a var/const ref; empty otherwise
	lax               bool            // field access resolved as lax access
}

type statementEffect struct {
	binding *binding
	// nonCompletion indicates the statement is return/panic etc which spec treats narrowed type as never
	nonCompletion bool
}

// canNarrow reports whether a conditional refinement of ref applies at this
// point. Only local variables and parameters can be narrowed, so module-level
// variables, constants and functions are never eligible. Final locals, parameters
// and locals that no statement assigns stay eligible. Any other local stops
// being eligible once a capture entry that contains it is on the chain. A
// narrowed copy inherits the flags of the symbol it copies, so eligibility is
// read from the original declaration.
func canNarrow(t typeResolver, chain *binding, ref model.SymbolRef) bool {
	ref = t.unnarrowedSymbol(ref)
	cx := t.compilerContext()
	metadata, isValue := cx.ValueSymbolMetadata(ref)
	if !isValue || metadata.TopLevel {
		return false
	}
	if isStableDeclaration(t, ref) {
		return true
	}
	for c := chain; c != nil; c = c.prev {
		if c.isCaptureEntry() && cx.CaptureGroupContains(c.captures, ref) {
			return false
		}
	}
	return true
}

// isStableDeclaration reports whether ref names a declaration that no assignment statement can change after its
// declaration, so no capture can invalidate a refinement of it.
func isStableDeclaration(t typeResolver, ref model.SymbolRef) bool {
	ref = t.unnarrowedSymbol(ref)
	cx := t.compilerContext()
	metadata, _ := cx.ValueSymbolMetadata(ref)
	return metadata.Final || metadata.Parameter || !cx.VariableIsAssigned(ref)
}

// lookupBinding returns the effective symbol for a base symbol at the current
// point, and whether that symbol is a substitution for the base one. A refinement
// the eligibility policy rejects is not reported: the base symbol is effective
// instead. Unconditional query aggregation is not a conditional refinement and is
// never suppressed this way.
func lookupBinding(t typeResolver, chain *binding, ref model.SymbolRef) (model.SymbolRef, bool) {
	if ref.IsEmpty() {
		return ref, false
	}
	effective, isNarrowed := lookupBindingInner(t, chain, ref, false)
	if !isNarrowed || lookupQueryAggregatedBinding(chain, ref) {
		return effective, isNarrowed
	}
	if !canNarrow(t, chain, ref) {
		return t.unnarrowedSymbol(ref), false
	}
	return effective, isNarrowed
}

// lookupQueryAggregatedBinding reports unconditional query aggregation, which is
// not a conditional refinement, so the eligibility policy never applies to it and
// it needs no resolver.
//
//shallow:allow shared aggregation query starts before crossing a binding boundary
func lookupQueryAggregatedBinding(chain *binding, ref model.SymbolRef) bool {
	return lookupQueryAggregatedBindingInner(chain, ref, false)
}

func lookupQueryAggregatedBindingInner(chain *binding, ref model.SymbolRef, crossedBoundary bool) bool {
	if chain == nil {
		return false
	}
	if chain.hasFlag(bindingFlagFunctionBoundary) {
		return lookupQueryAggregatedBindingInner(chain.prev, ref, true)
	}
	if chain.isCaptureEntry() {
		return lookupQueryAggregatedBindingInner(chain.prev, ref, crossedBoundary)
	}
	if chain.ref == ref || chain.narrowedSymbol == ref {
		return !crossedBoundary && !chain.isUnnarrowing() && chain.hasFlag(bindingFlagQueryAggregated)
	}
	return lookupQueryAggregatedBindingInner(chain.prev, ref, crossedBoundary)
}

func lookupBindingInner(t typeResolver, chain *binding, ref model.SymbolRef, crossedBoundary bool) (model.SymbolRef, bool) {
	if chain == nil {
		return ref, false
	}
	if chain.hasFlag(bindingFlagFunctionBoundary) {
		return lookupBindingInner(t, chain.prev, ref, true)
	}
	if chain.isCaptureEntry() {
		if !isStableDeclaration(t, ref) && t.compilerContext().CaptureGroupContains(chain.captures, t.unnarrowedSymbol(ref)) {
			// A capture between here and the refinement invalidates it.
			return t.unnarrowedSymbol(ref), false
		}
		return lookupBindingInner(t, chain.prev, ref, crossedBoundary)
	}
	if chain.ref == ref {
		isNarrowed := !chain.isUnnarrowing()
		if crossedBoundary && isNarrowed && chain.hasFlag(bindingFlagQueryAggregated) {
			// Aggregation keeps its function-boundary restriction; ordinary
			// refinements are governed by eligibility instead.
			return ref, false
		}
		return chain.narrowedSymbol, isNarrowed
	}
	return lookupBindingInner(t, chain.prev, ref, crossedBoundary)
}

func narrowSymbol(t typeResolver, underlying model.SymbolRef, ty semtypes.SemType) model.SymbolRef {
	narrowedSymbol := t.createNarrowedSymbol(underlying)
	t.setSymbolType(narrowedSymbol, semtypes.Simplify(t.typeContext(), ty))
	return narrowedSymbol
}

// narrowByType splits the current type of ref, which may be a narrowed symbol, by ty: the true outcome narrows the
// base symbol to the part inside ty and the false outcome to the rest.
func narrowByType(t typeResolver, chain *binding, ref model.SymbolRef, ty semtypes.SemType) expressionEffect {
	symbolTy := t.symbolType(ref)
	base := t.unnarrowedSymbol(ref)
	trueSym := narrowSymbol(t, base, semtypes.Intersect(symbolTy, ty))
	falseSym := narrowSymbol(t, base, semtypes.Diff(symbolTy, ty))
	return expressionEffect{
		ifTrue:  &binding{ref: base, narrowedSymbol: trueSym, prev: chain},
		ifFalse: &binding{ref: base, narrowedSymbol: falseSym, prev: chain},
	}
}

// narrowMatchTarget narrows the match target ref in a clause reached only by values that look like looksLike. A mutable
// value can look like a type without belonging to it, so looksLike does not remove the mutable values of a basic type it
// has: this is the read-only intersection of spec §7.21.2.
func narrowMatchTarget(t typeResolver, chain *binding, ref model.SymbolRef, looksLike semtypes.SemType) *binding {
	base := t.unnarrowedSymbol(ref)
	effective, _ := lookupBinding(t, chain, base)
	current := t.symbolType(effective)
	mutable := semtypes.Diff(semtypes.Intersect(current, semtypes.WidenToBasicTypes(looksLike)), semtypes.ValReadonly)
	ty := semtypes.Union(semtypes.Intersect(current, looksLike), mutable)
	return &binding{ref: base, narrowedSymbol: narrowSymbol(t, base, ty), prev: chain}
}

// unnarrowSymbolAt unnarrows symbol and records the position of the
// assignment that triggered the unnarrowing. Loop arms use this position to
// report assignments to variables narrowed outside the loop whose effect
// reaches the loop top.
func unnarrowSymbolAt(t typeResolver, chain *binding, symbol model.SymbolRef, pos diagnostics.Location) statementEffect {
	_, isNarrowed := lookupBinding(t, chain, symbol)
	if !isNarrowed {
		return statementEffect{chain, false}
	}
	var positions []diagnostics.Location
	if !diagnostics.IsLocationEmpty(pos) {
		positions = []diagnostics.Location{pos}
	}
	chain = &binding{
		ref:                 symbol,
		narrowedSymbol:      symbol,
		prev:                chain,
		assignmentPositions: positions,
	}
	return statementEffect{chain, false}
}

// reportOutsideLoopAssignments walks chains that flow back to the top of an
// enclosing loop (the body's natural completion and every continue path) and
// emits a semantic error for each assignment to a variable that is narrowed in
// the loop's entry chain. An assignment counts even if a later condition narrows
// the variable again. The walk stops at loopEntry: anything below it belongs to
// the surrounding scope.
func reportOutsideLoopAssignments(t typeResolver, chains []*binding, loopEntry *binding) {
	if isUnreachable(loopEntry) {
		return
	}
	reported := make(map[diagnostics.Location]struct{})
	for _, chain := range chains {
		if isUnreachable(chain) {
			continue
		}
		for c := chain; c != nil && c != loopEntry; c = c.prev {
			if len(c.assignmentPositions) == 0 {
				continue
			}
			if _, isNarrowed := lookupBinding(t, loopEntry, c.ref); !isNarrowed {
				continue
			}
			for _, pos := range c.assignmentPositions {
				if _, seen := reported[pos]; seen {
					continue
				}
				reported[pos] = struct{}{}
				t.semanticError("cannot assign to a variable narrowed outside the enclosing loop", pos)
			}
		}
	}
}

// chainDepth counts the entries above a chain's nil tail.
func chainDepth(c *binding) int {
	depth := 0
	for ; c != nil; c = c.prev {
		depth++
	}
	return depth
}

// commonAncestor returns the deepest chain the two arguments share by pointer
// identity. Every pair of chains merged by the resolver descends from the
// expression or statement's incoming chain, so this is that shared history.
// Chains with no shared entry meet at their nil tail, so the result is nil.
func commonAncestor(c1, c2 *binding) *binding {
	d1, d2 := chainDepth(c1), chainDepth(c2)
	for d1 > d2 {
		c1 = c1.prev
		d1--
	}
	for d2 > d1 {
		c2 = c2.prev
		d2--
	}
	for c1 != c2 {
		c1 = c1.prev
		c2 = c2.prev
	}
	return c1
}

// prefixBinding is what one side of a merge contributes for a single symbol.
type prefixBinding struct {
	ty    semtypes.SemType
	flags bindingFlags
	// assignmentPositions is the provenance of an assignment-introduced entry,
	// which the loop diagnostic reads and a merge must therefore not drop.
	assignmentPositions []diagnostics.Location
}

// accumPrefix collects the refinements and capture groups chain introduces above
// ancestor. The assignments of a variable accumulate, since a later refinement of
// it does not undo them.
//
// A merged prefix never contains a function boundary marker: a lambda body's
// chain stays inside resolveLambdaFunctionExpr, resolveInferredLambdaFunctionExpr
// and resolveDefaultExpression, each of which returns the chain the construction
// leaves behind rather than the body's own.
func accumPrefix(t typeResolver, chain, ancestor *binding, accum map[model.SymbolRef]prefixBinding, groups *[]model.CaptureGroupRef) {
	for c := chain; c != ancestor; c = c.prev {
		if c.isCaptureEntry() {
			*groups = append(*groups, c.captures)
			continue
		}
		if newest, seen := accum[c.ref]; seen {
			newest.assignmentPositions = mergedAssignmentPositions(newest.assignmentPositions, c.assignmentPositions)
			accum[c.ref] = newest
			continue
		}
		accum[c.ref] = prefixBinding{
			ty:                  t.symbolType(c.narrowedSymbol),
			flags:               c.flags,
			assignmentPositions: c.assignmentPositions,
		}
	}
}

// ancestorBinding is the contribution of a side that introduces no refinement of
// its own: the effective binding already present in the shared history.
func ancestorBinding(t typeResolver, ancestor *binding, ref model.SymbolRef) prefixBinding {
	effective, _ := lookupBinding(t, ancestor, ref)
	var flags bindingFlags
	if lookupQueryAggregatedBinding(ancestor, ref) {
		flags = bindingFlagQueryAggregated
	}
	return prefixBinding{ty: t.symbolType(effective), flags: flags}
}

// mergeChains is the chain after two paths meet: each variable has the union of its
// types on the paths that execution can take. The merged refinements are consed
// onto the chains' shared history, so function boundaries, query aggregation and
// assignment provenance below the divergence point survive the merge.
func mergeChains(t typeResolver, c1 *binding, c2 *binding) *binding {
	if c1 == c2 || isUnreachable(c2) {
		return c1
	}
	if isUnreachable(c1) {
		return c2
	}
	ancestor := commonAncestor(c1, c2)
	m1 := make(map[model.SymbolRef]prefixBinding)
	m2 := make(map[model.SymbolRef]prefixBinding)
	var groups []model.CaptureGroupRef
	accumPrefix(t, c1, ancestor, m1, &groups)
	accumPrefix(t, c2, ancestor, m2, &groups)
	type bindingPair struct{ b1, b2 prefixBinding }
	pairs := make(map[model.SymbolRef]bindingPair, len(m1)+len(m2))
	for ref, b1 := range m1 {
		b2, ok := m2[ref]
		if !ok {
			b2 = ancestorBinding(t, ancestor, ref)
		}
		pairs[ref] = bindingPair{b1, b2}
	}
	for ref, b2 := range m2 {
		if _, ok := m1[ref]; !ok {
			pairs[ref] = bindingPair{ancestorBinding(t, ancestor, ref), b2}
		}
	}
	result := ancestor
	for _, group := range groups {
		result = addCaptureGroup(result, group)
	}
	for ref, pair := range pairs {
		ty := semtypes.Union(pair.b1.ty, pair.b2.ty)
		// Only a refinement both sides agree is an unconditional aggregation stays
		// one. Boundary markers are never recreated by a merge.
		flags := pair.b1.flags & pair.b2.flags & bindingFlagQueryAggregated
		positions := mergedAssignmentPositions(pair.b1.assignmentPositions, pair.b2.assignmentPositions)
		inherited := ancestorBinding(t, ancestor, ref)
		if len(positions) == 0 && flags == inherited.flags && semtypes.IsSameType(t.typeContext(), ty, inherited.ty) {
			// The merge changed nothing for this symbol, so the shared history keeps
			// its entry along with its aggregation flag and assignment provenance.
			continue
		}
		result = &binding{
			ref:                 ref,
			narrowedSymbol:      narrowSymbol(t, ref, ty),
			prev:                result,
			flags:               flags,
			assignmentPositions: positions,
		}
	}
	return result
}

// mergedAssignmentPositions keeps the assignment positions of both p1 and p2, so the
// loop diagnostic reports every assignment that reaches the join.
func mergedAssignmentPositions(p1, p2 []diagnostics.Location) []diagnostics.Location {
	if len(p1) == 0 {
		return p2
	}
	if len(p2) == 0 {
		return p1
	}
	positions := make([]diagnostics.Location, 0, len(p1)+len(p2))
	positions = append(positions, p1...)
	return append(positions, p2...)
}

func mergeStatementEffects(t typeResolver, s1, s2 statementEffect) statementEffect {
	if s1.nonCompletion {
		return s2
	}
	if s2.nonCompletion {
		return s1
	}
	return statementEffect{mergeChains(t, s1.binding, s2.binding), false}
}

// sequentialChain is the chain that continues after an expression evaluated for
// its value rather than tested as a condition. Both outcomes of that expression
// are possible, so they join the same way a variable initializer joins them.
//
//shallow:allow shared effect-join operation consistently combines both outcomes after value evaluation
func sequentialChain(t typeResolver, effect expressionEffect) *binding {
	return mergeChains(t, effect.ifTrue, effect.ifFalse)
}

func defaultExpressionEffect(chain *binding) expressionEffect {
	return expressionEffect{ifTrue: chain, ifFalse: chain}
}

func defaultStmtEffect(chain *binding) statementEffect {
	return statementEffect{binding: chain, nonCompletion: false}
}

// varRefExp returns the symbol, as currently narrowed in chain, of the
// variable expr references, and reports whether expr is a reference to a
// variable whose type can be narrowed. A named worker reference is not such a
// reference: narrowing applies only to variables (spec §7.12, §7.21.2).
func varRefExp(t typeResolver, chain *binding, expr ast.BLangActionOrExpression) (model.SymbolRef, bool) {
	baseSymbol, isVarRef := varRefExpInner(expr)
	if !isVarRef || t.getSymbol(baseSymbol).Kind() == model.SymbolKindWorker {
		return model.SymbolRef{}, false
	}
	narrowedSym, isNarrowed := lookupBinding(t, chain, baseSymbol)
	if isNarrowed {
		return narrowedSym, true
	}
	return baseSymbol, true
}

func varRefExpInner(expr ast.BLangActionOrExpression) (model.SymbolRef, bool) {
	if expr == nil {
		return model.SymbolRef{}, false
	}
	switch expr := expr.(type) {
	case *ast.BLangVarRef:
		return expr.Symbol(), true
	case *ast.BLangConstRef:
		return expr.Symbol(), true
	case *ast.BLangAlternateWaitAction,
		*ast.BLangAnnotAccessExpr,
		*ast.BLangArrowFunction,
		*ast.BLangBadExprOrAction,
		*ast.BLangBinaryExpr,
		*ast.BLangCheckPanickedExpr,
		*ast.BLangCheckedExpr,
		*ast.BLangClientResourceAccessAction,
		*ast.BLangCommitExpr,
		*ast.BLangDefaultArg,
		*ast.BLangErrorConstructorExpr,
		*ast.BLangFieldBaseAccess,
		*ast.BLangGroupExpr,
		*ast.BLangIndexBasedAccess,
		*ast.BLangInferredTypedescDefault,
		*ast.BLangRequiredDefaultValueExpr,
		*ast.BLangConfigurableDefaultExpr,
		*ast.BLangInvocation,
		*ast.BLangLambdaFunction,
		*ast.BLangListConstructorExpr,
		*ast.BLangLiteral,
		*ast.BLangMappingConstructorExpr,
		*ast.BLangMultipleWaitAction,
		*ast.BLangNamedArgsExpression,
		*ast.BLangNewExpression,
		*ast.BLangNilConditionalExpr,
		*ast.BLangNumericLiteral,
		*ast.BLangQueryExpr,
		*ast.BLangRemoteMethodCallAction,
		*ast.BLangSingleWaitAction,
		*ast.BLangStartAction,
		*ast.BLangTemplateExpr,
		*ast.BLangTernaryExpr,
		*ast.BLangTrapExpr,
		*ast.BLangTypeConversionExpr,
		*ast.BLangTypeTestExpr,
		*ast.BLangTypedescExpr,
		*ast.BLangUnaryExpr,
		*ast.BLangWildCardBindingPattern,
		*ast.BLangWorkerAsyncSendAction,
		*ast.BLangWorkerFlushAction,
		*ast.BLangWorkerMultipleReceiveAction,
		*ast.BLangWorkerReceiveAction,
		*ast.BLangWorkerSyncSendAction,
		*ast.BLangXMLCommentLiteral,
		*ast.BLangXMLElementLiteral,
		*ast.BLangXMLFilterExpression,
		*ast.BLangXMLPILiteral,
		*ast.BLangXMLSequenceLiteral,
		*ast.BLangXMLStepExpression,
		*ast.BLangXMLTemplateExpr,
		*ast.BLangXMLTextLiteral,
		*ast.AbstractExpression:
		return model.SymbolRef{}, false
	}
	panic("unreachable: unhandled expression in varRefExpInner") //nolint:forbidigo // Every expression variant is handled above; nil is handled before the switch.
}

// withReachability marks the outcomes that the type of result rules out as unreachable: an expression of type true is
// never false, an expression of type false is never true, and an expression of type never does not complete normally.
func withReachability(result expressionResult) expressionResult {
	if semtypes.IsZero(result.ty) {
		return result
	}
	isNever := semtypes.IsNever(result.ty)
	if isNever || isSingletonBool(result.ty, false) {
		result.effect.ifTrue = unreachableChain(result.effect.ifTrue)
	}
	if isNever || isSingletonBool(result.ty, true) {
		result.effect.ifFalse = unreachableChain(result.effect.ifFalse)
	}
	return result
}

// withRawSymbol records the committed callee of an already resolved invocation in result.
func withRawSymbol(result expressionResult, symbol model.Symbol) expressionResult {
	if callee, ok := symbol.(*model.SymbolRef); ok {
		result.symbol = *callee
	}
	return result
}
