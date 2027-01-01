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

package birgen

import (
	"slices"

	"github.com/ballerina-nutcracker/ballerina/ast"
	"github.com/ballerina-nutcracker/ballerina/bir"
	"github.com/ballerina-nutcracker/ballerina/desugar"
	"github.com/ballerina-nutcracker/ballerina/model"
)

// operandList holds the operands of one construct while the later ones are evaluated. A reference to a variable
// evaluates to the variable's own storage, so an operand evaluated later could still change it: a call can run a
// closure that assigns the variable. settle copies each such value at the point where it was evaluated.
type operandList struct {
	ctx  context
	held []heldOperand
}

type heldOperand struct {
	operand *bir.BIROperand
	// block and index are the point at which the operand was evaluated.
	block *bir.BIRBasicBlock
	index int
	pos   bir.Location
}

// eval evaluates expr as the next operand.
func (l *operandList) eval(curBB *bir.BIRBasicBlock, expr ast.BLangActionOrExpression) (expressionEffect, bool) {
	effect, ok := handleActionOrExpression(l.ctx, curBB, expr)
	if !ok {
		return effect, false
	}
	return l.hold(effect, expr), true
}

// evalSnapshot evaluates expr as the next operand, whose value is copied at once if its type is simple.
func (l *operandList) evalSnapshot(curBB *bir.BIRBasicBlock, expr ast.BLangActionOrExpression) (expressionEffect, bool) {
	effect, ok := handleActionOrExpression(l.ctx, curBB, expr)
	if !ok {
		return effect, false
	}
	snapshot := snapshotIfNeeded(l.ctx, effect, l.ctx.function().loc(expr.GetPosition()))
	if snapshot.result != effect.result {
		return snapshot, true
	}
	return l.hold(effect, expr), true
}

// hold adds effect, the value of expr, as the next operand. Only the returned effect carries the operand that settle
// redirects to the copy.
func (l *operandList) hold(effect expressionEffect, expr ast.BLangNode) expressionEffect {
	variable, ok := referredVariable(expr)
	if !ok {
		return effect
	}
	return l.holdVariable(effect, variable, l.ctx.function().loc(expr.GetPosition()))
}

// holdVariable is hold for an operand that is the value of variable.
func (l *operandList) holdVariable(effect expressionEffect, variable model.SymbolRef, pos bir.Location) expressionEffect {
	if !isReassignableVariable(l.ctx, variable) {
		return effect
	}
	operand := *effect.result
	l.held = append(l.held, heldOperand{
		operand: &operand,
		block:   effect.block,
		index:   len(effect.block.Instructions),
		pos:     pos,
	})
	return expressionEffect{result: &operand, block: effect.block}
}

// settle is called once every operand is evaluated, with the block the last one left behind, and before any operand
// is read.
func (l *operandList) settle(curBB *bir.BIRBasicBlock) {
	// Later operands go first, so that an insertion does not move the points of the earlier ones.
	for _, held := range slices.Backward(l.held) {
		if held.block == curBB && !slices.ContainsFunc(curBB.Instructions[held.index:], runsUserCode) {
			continue
		}
		source := *held.operand
		temp := l.ctx.addTempVar(source.VariableDcl.GetType())
		held.block.Instructions = slices.Insert(held.block.Instructions, held.index,
			bir.BIRNonTerminator(bir.NewMove(&source, temp, held.pos)))
		*held.operand = *temp
	}
}

// operandValues copies settled operands into the form a call takes.
func operandValues(operands []*bir.BIROperand) []bir.BIROperand {
	values := make([]bir.BIROperand, len(operands))
	for i, operand := range operands {
		values[i] = *operand
	}
	return values
}

// isReassignable reports whether expr refers to a variable that can be assigned after its declaration.
func isReassignable(ctx context, expr ast.BLangNode) bool {
	variable, ok := referredVariable(expr)
	return ok && isReassignableVariable(ctx, variable)
}

// referredVariable returns the symbol expr refers to if its value is read straight from a variable.
func referredVariable(expr ast.BLangNode) (model.SymbolRef, bool) {
	switch expr := expr.(type) {
	case *ast.BLangGroupExpr:
		return referredVariable(expr.Expression)
	case *desugar.BLangExpressionThunk:
		return referredVariable(expr.Expr)
	case *ast.BLangVarRef:
		return expr.Symbol(), true
	default:
		return model.SymbolRef{}, false
	}
}

func isReassignableVariable(ctx context, variable model.SymbolRef) bool {
	ref := ctx.unnarrowedSymbol(variable)
	metadata, ok := ctx.compilerContext().ValueSymbolMetadata(ref)
	if !ok || ctx.getSymbol(ref).Kind() != model.SymbolKindVariable {
		return false
	}
	return metadata.Assignable()
}

// runsUserCode reports whether an instruction that does not end its block can run a function of the program. Calls end
// their block.
func runsUserCode(instruction bir.BIRNonTerminator) bool {
	switch instruction := instruction.(type) {
	case *bir.StreamNext, *bir.StreamClose:
		return true
	case *bir.NewMap:
		return len(instruction.Defaults) > 0
	default:
		kind := instruction.GetKind()
		return kind == bir.InstructionKindArrayFillingLoad || kind == bir.InstructionKindMapFillingLoad
	}
}
