/-
Copyright (c) 2026, WSO2 LLC. (http://www.wso2.com).

WSO2 LLC. licenses this file to you under the Apache License,
Version 2.0 (the "License"); you may not use this file except
in compliance with the License.
You may obtain a copy of the License at

http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing,
software distributed under the License is distributed on an
"AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
KIND, either express or implied.  See the License for the
specific language governing permissions and limitations
under the License.
-/
import TypeNarrowing.Runtime

/-!
# F, the narrowing rules

`FE e Γ` gives the static type of the expression `e` and the narrowed types after it, when `Γ` is the narrowed types
before it. `FS`, `FArgs` and `FClauses` are the same for the other kinds of construct.

`CheckE`, `CheckS`, `CheckArgs` and `CheckClauses` are the compile-time errors that the rules need.
-/

namespace TN

open Classical

/-- What the rules give at a point of the program. -/
structure Env (V : Type) where
  /-- The point can be reached. -/
  reached : Prop
  /-- The narrowed type of each variable that is not `captured`. -/
  ty : V → Ty
  /-- The variables that a closure has captured before this point, and that the function assigns somewhere. They are not
  narrowed: a reference has the declared type. -/
  captured : V → Prop
  /-- The variables that can have been assigned or declared since the start of the innermost loop or `retry` body. -/
  assigned : V → Prop

/-- The rules for an expression. -/
structure EOut (V : Type) where
  /-- The static type. -/
  ty : Ty
  /-- The narrowed types implied by the truth of the expression. -/
  onTrue : Env V
  /-- The narrowed types implied by the falsity of the expression. For an expression that is not boolean, the narrowed
  types after it. -/
  onFalse : Env V
  /-- The narrowed types where a jump leaves the expression. -/
  jump : Jump → Env V

/-- The rules for the operands of an operation. -/
structure ArgsOut (V : Type) where
  /-- The static types of the operands. -/
  tys : List Ty
  /-- The narrowed types after the last operand. -/
  after : Env V
  jump : Jump → Env V

/-- The rules for a statement. -/
structure SOut (V : Type) where
  /-- The narrowed types implied by the normal completion of the statement. -/
  normal : Env V
  /-- The narrowed types where a jump leaves the statement. -/
  jump : Jump → Env V

variable {V : Type} [DecidableEq V]

mutual
/-- `x` occurs in `e`, as a reference or as the target of an assignment. -/
def Expr.mentions : Expr V → V → Prop
  | .const _ _, _ | .atom _, _ => False
  | .ref y _, x => x = y
  | .operation _ args, x => args.mentions x
  | .isType e _, x | .not e, x | .paren e, x | .check e, x | .trap e, x => e.mentions x
  | .equal a b, x | .and a b, x | .or a b, x | .elvis a b, x | .letIn _ a b, x => a.mentions x ∨ b.mentions x
  | .ternary c a b, x => c.mentions x ∨ a.mentions x ∨ b.mentions x
  | .closure _ _ s, x | .query _ s, x => s.mentions x
def Args.mentions : Args V → V → Prop
  | .nil, _ => False
  | .cons e rest, x => e.mentions x ∨ rest.mentions x
def Stmt.mentions : Stmt V → V → Prop
  | .empty, _ | .declNoInit _, _ | .break, _ | .continue, _ => False
  | .seq s t, x => s.mentions x ∨ t.mentions x
  | .assign y e, x => x = y ∨ e.mentions x
  | .decl _ e, x | .expr e, x | .return e, x | .panic e, x | .fail e, x => e.mentions x
  | .ifElse e s t, x => e.mentions x ∨ s.mentions x ∨ t.mentions x
  | .while e s, x | .foreach _ _ e s, x => e.mentions x ∨ s.mentions x
  | .match e cs, x => e.mentions x ∨ cs.mentions x
  | .onFail s _ h, x => s.mentions x ∨ h.mentions x
  | .retry args s, x => args.mentions x ∨ s.mentions x
  | .transaction s, x => s.mentions x
def Clauses.mentions : Clauses V → V → Prop
  | .nil, _ => False
  | .clause _ _ s rest, x => s.mentions x ∨ rest.mentions x
  | .guarded _ _ g s rest, x => g.mentions x ∨ s.mentions x ∨ rest.mentions x
end

mutual
/-- `x` occurs in the body of a closure in `e`. -/
def Expr.captures : Expr V → V → Prop
  | .const _ _, _ | .ref _ _, _ | .atom _, _ => False
  | .operation _ args, x => args.captures x
  | .isType e _, x | .not e, x | .paren e, x | .check e, x | .trap e, x => e.captures x
  | .equal a b, x | .and a b, x | .or a b, x | .elvis a b, x | .letIn _ a b, x => a.captures x ∨ b.captures x
  | .ternary c a b, x => c.captures x ∨ a.captures x ∨ b.captures x
  | .closure _ _ s, x => s.mentions x
  | .query _ s, x => s.captures x
def Args.captures : Args V → V → Prop
  | .nil, _ => False
  | .cons e rest, x => e.captures x ∨ rest.captures x
def Stmt.captures : Stmt V → V → Prop
  | .empty, _ | .declNoInit _, _ | .break, _ | .continue, _ => False
  | .seq s t, x => s.captures x ∨ t.captures x
  | .assign _ e, x | .decl _ e, x | .expr e, x | .return e, x | .panic e, x | .fail e, x => e.captures x
  | .ifElse e s t, x => e.captures x ∨ s.captures x ∨ t.captures x
  | .while e s, x | .foreach _ _ e s, x => e.captures x ∨ s.captures x
  | .match e cs, x => e.captures x ∨ cs.captures x
  | .onFail s _ h, x => s.captures x ∨ h.captures x
  | .retry args s, x => args.captures x ∨ s.captures x
  | .transaction s, x => s.captures x
def Clauses.captures : Clauses V → V → Prop
  | .nil, _ => False
  | .clause _ _ s rest, x => s.captures x ∨ rest.captures x
  | .guarded _ _ g s rest, x => g.captures x ∨ s.captures x ∨ rest.captures x
end

namespace Env

/-- A point that is not reached. -/
def unreached : Env V := ⟨False, fun _ => .never, fun _ => False, fun _ => False⟩

/-- `Γ`, at a point that is reached only if `p` holds. -/
def onlyIf (p : Prop) (Γ : Env V) : Env V := { Γ with reached := p ∧ Γ.reached }

/-- A point where two paths meet: each variable has the union of its types on the paths that are reached. -/
def join (Γ Δ : Env V) : Env V where
  reached := Γ.reached ∨ Δ.reached
  ty := fun x => ((Γ.ty x).onlyIf Γ.reached).union ((Δ.ty x).onlyIf Δ.reached)
  captured := fun x => (Γ.reached ∧ Γ.captured x) ∨ (Δ.reached ∧ Δ.captured x)
  assigned := fun x => (Γ.reached ∧ Γ.assigned x) ∨ (Δ.reached ∧ Δ.assigned x)

/-- After closures that capture the variables `W`. -/
def capture (Γ : Env V) (W : V → Prop) : Env V := { Γ with captured := fun x => Γ.captured x ∨ W x }

/-- `assigned` starts again from no variable. -/
def restart (Γ : Env V) : Env V := { Γ with assigned := fun _ => False }

/-- The variables `W` can have been assigned too. -/
def addAssigned (Γ : Env V) (W : V → Prop) : Env V := { Γ with assigned := fun x => Γ.assigned x ∨ W x }

/-- After `x = e`. `T` is the declared type of `x`. -/
def assign (Γ : Env V) (x : V) (T : Ty) : Env V :=
  { Γ with ty := fun y => if y = x then T else Γ.ty y, assigned := fun y => y = x ∨ Γ.assigned y }

/-- After a declaration of `x` with the declared type `T`. No closure has captured the new variable. -/
def declare (Γ : Env V) (x : V) (T : Ty) : Env V :=
  ⟨Γ.reached, fun y => if y = x then T else Γ.ty y, fun y => y ≠ x ∧ Γ.captured y, fun y => y = x ∨ Γ.assigned y⟩

/-- If `e` is a variable reference `x`, the type of `x` is changed by `f`. -/
def narrow (Γ : Env V) (e : Expr V) (f : Ty → Ty) : Env V :=
  match e with
  | .ref x _ => { Γ with ty := fun y => if y = x then f (Γ.ty x) else Γ.ty y }
  | _ => Γ

end Env

/-- `T` is a singleton type of a simple value or a string. -/
def Ty.IsSingleton (T : Ty) : Prop := ∃ u : Value, u.shape.basic.simple = true ∧ ∀ v, v ∈ T ↔ v = u

/-- The type of `x` after `x == e` is true, where `A` is the type of `x` and `B` is the static type of `e`. -/
noncomputable def Ty.whenEqual (B A : Ty) : Ty := if B.IsSingleton then A.inter B else A

/-- The type of `x` after `x == e` is false. -/
noncomputable def Ty.whenNotEqual (B A : Ty) : Ty := if B.IsSingleton then A.diff B else A

/-- The rules for an expression with the static type `T`. If `true` does not belong to `T`, the expression is never true.
If `T` holds only `true`, it is never false. If `T` is `never`, it does not complete normally. -/
def EOut.of (T : Ty) (onTrue onFalse : Env V) (jump : Jump → Env V) : EOut V :=
  ⟨T, onTrue.onlyIf (.ofBool true ∈ T), onFalse.onlyIf (∃ v, v ∈ T ∧ v ≠ .ofBool true), jump⟩

/-- The narrowed types after an expression, whatever its value. -/
def EOut.after (o : EOut V) : Env V := o.onTrue.join o.onFalse

/-- No jump. -/
def noJump : Jump → Env V := fun _ => .unreached

/-- The jumps of two parts. -/
def joinJumps (j k : Jump → Env V) : Jump → Env V := fun i => (j i).join (k i)

/-- `jump`, and a jump `i` from `Γ`. -/
def addJump (jump : Jump → Env V) (i : Jump) (Γ : Env V) : Jump → Env V :=
  fun j => if j = i then (jump j).join Γ else jump j

/-- `jump` without the jumps `i`, which are caught. -/
def dropJump (jump : Jump → Env V) (i : Jump) : Jump → Env V := fun j => if j = i then .unreached else jump j

section F
/- `D x` is the declared type of `x`, or for `var` the type inferred for it. `A x` says that the function assigns `x`
somewhere, after its declaration. -/
variable (D : V → Ty) (A : V → Prop)

/-- After declarations of the variables `xs`. -/
def Env.declareAll : List V → Env V → Env V
  | [], Γ => Γ
  | x :: xs, Γ => declareAll xs (Γ.declare x (D x))

/-- The narrowed types in a clause of `match e { ... }` that declares `xs`. `T` is the static type of `e`, and `L` is the
shapes that the target has if the clause is reached. -/
noncomputable def Env.clauseStart (Γ : Env V) (e : Expr V) (T : Ty) (L : Shape → Prop) (xs : List V) : Env V :=
  Env.declareAll D xs ((Γ.narrow e (·.interRo L)).onlyIf (∃ v, v ∈ T ∧ L v.shape))

/-- The static type of a reference to `x`. It is `never` where no run gets to. -/
noncomputable def Env.typeOf (Γ : Env V) (x : V) : Ty := (if Γ.captured x then D x else Γ.ty x).onlyIf Γ.reached

/-- The start of the body of a loop or `retry` that is entered with `Γ`, where `W` is the variables that closures in the
body capture: a closure made in one iteration exists in the next. -/
def Env.loopStart (Γ : Env V) (W : V → Prop) : Env V := (Γ.capture fun x => A x ∧ W x).restart

mutual
/-- The rules for expressions. -/
noncomputable def FE : Expr V → Env V → EOut V
  | .const u h, Γ => .of (.single u h) Γ Γ noJump
  | .ref x _, Γ => .of (Γ.typeOf D x) Γ Γ noJump
  | .atom T, Γ => .of T Γ Γ noJump
  | .operation o args, Γ =>
    let a := FArgs args Γ
    .of (o.ty a.tys) a.after a.after (addJump a.jump .panic a.after)
  | .isType e T, Γ =>
    let a := FE e Γ
    .of (.results (∃ v, v ∈ a.ty ∧ v ∈ T) (∃ v, v ∈ a.ty ∧ ¬ v ∈ T))
      (a.after.narrow e (·.inter T)) (a.after.narrow e (·.diff T)) a.jump
  | .equal a b, Γ =>
    let fa := FE a Γ
    let fb := FE b fa.after
    .of (.results (∃ v w, v ∈ fa.ty ∧ w ∈ fb.ty ∧ v.shape = w.shape) (∃ v w, v ∈ fa.ty ∧ w ∈ fb.ty ∧ v.shape ≠ w.shape))
      ((fb.after.narrow a fb.ty.whenEqual).narrow b fa.ty.whenEqual)
      ((fb.after.narrow a fb.ty.whenNotEqual).narrow b fa.ty.whenNotEqual)
      (joinJumps fa.jump fb.jump)
  | .not e, Γ =>
    let a := FE e Γ
    .of (.results (.ofBool false ∈ a.ty) (.ofBool true ∈ a.ty)) a.onFalse a.onTrue a.jump
  | .and a b, Γ =>
    let fa := FE a Γ
    let fb := FE b fa.onTrue
    .of ((Ty.results False (.ofBool false ∈ fa.ty)).union (fb.ty.onlyIf (.ofBool true ∈ fa.ty)))
      fb.onTrue (fa.onFalse.join fb.onFalse) (joinJumps fa.jump fb.jump)
  | .or a b, Γ =>
    let fa := FE a Γ
    let fb := FE b fa.onFalse
    .of ((Ty.results (.ofBool true ∈ fa.ty) False).union (fb.ty.onlyIf (.ofBool false ∈ fa.ty)))
      (fa.onTrue.join fb.onTrue) fb.onFalse (joinJumps fa.jump fb.jump)
  | .ternary c a b, Γ =>
    let fc := FE c Γ
    let fa := FE a fc.onTrue
    let fb := FE b fc.onFalse
    .of ((fa.ty.onlyIf (.ofBool true ∈ fc.ty)).union (fb.ty.onlyIf (.ofBool false ∈ fc.ty)))
      (fa.onTrue.join fb.onTrue) (fa.onFalse.join fb.onFalse) (joinJumps fc.jump (joinJumps fa.jump fb.jump))
  | .elvis a b, Γ =>
    let fa := FE a Γ
    let fb := FE b fa.onFalse
    .of ((fa.ty.diff .nil).union (fb.ty.onlyIf (.nil ∈ fa.ty)))
      (fa.onTrue.join fb.onTrue) (fa.onFalse.join fb.onFalse) (joinJumps fa.jump fb.jump)
  | .paren e, Γ => FE e Γ
  | .letIn x e body, Γ =>
    let a := FE e Γ
    let b := FE body (a.after.declare x (D x))
    ⟨b.ty, b.onTrue, b.onFalse, joinJumps a.jump b.jump⟩
  | .check e, Γ =>
    let a := FE e Γ
    .of (a.ty.diff .error) a.after a.after (addJump a.jump .fail (a.after.onlyIf (∃ v, v ∈ a.ty ∧ v ∈ Ty.error)))
  | .trap e, Γ =>
    let a := FE e Γ
    .of (a.ty.union .error) (a.after.join (a.jump .panic)) (a.after.join (a.jump .panic)) (dropJump a.jump .panic)
  | .closure T _ body, Γ =>
    let Δ := Γ.capture fun x => A x ∧ body.mentions x
    .of T Δ Δ noJump
  | .query T s, Γ =>
    let a := FS s Γ
    let Δ := a.normal.join (a.jump .early)
    .of T Δ Δ (dropJump a.jump .early)

/-- The rules for the operands of an operation. -/
noncomputable def FArgs : Args V → Env V → ArgsOut V
  | .nil, Γ => ⟨[], Γ, noJump⟩
  | .cons e rest, Γ =>
    let a := FE e Γ
    let b := FArgs rest a.after
    ⟨a.ty :: b.tys, b.after, joinJumps a.jump b.jump⟩

/-- The rules for statements. -/
noncomputable def FS : Stmt V → Env V → SOut V
  | .empty, Γ => ⟨Γ, noJump⟩
  | .seq s t, Γ =>
    let a := FS s Γ
    let b := FS t a.normal
    ⟨b.normal, joinJumps a.jump b.jump⟩
  | .decl x e, Γ =>
    let a := FE e Γ
    ⟨a.after.declare x (D x), a.jump⟩
  | .declNoInit x, Γ => ⟨Γ.declare x (D x), noJump⟩
  | .assign x e, Γ =>
    let a := FE e Γ
    ⟨a.after.assign x (D x), a.jump⟩
  | .expr e, Γ =>
    let a := FE e Γ
    ⟨a.after, a.jump⟩
  | .ifElse e s t, Γ =>
    let a := FE e Γ
    let b := FS s a.onTrue
    let c := FS t a.onFalse
    ⟨b.normal.join c.normal, joinJumps a.jump (joinJumps b.jump c.jump)⟩
  | .while e s, Γ =>
    let a := FE e (Γ.loopStart A fun x => e.captures x ∨ s.captures x)
    let b := FS s a.onTrue
    let W := fun x => Γ.assigned x ∨ b.normal.assigned x ∨ (b.jump .cont).assigned x
    ⟨(a.onFalse.join (b.jump .brk)).addAssigned W,
      fun j => (joinJumps a.jump (dropJump (dropJump b.jump .brk) .cont) j).addAssigned W⟩
  | .foreach clause x e s, Γ =>
    let a := FE e Γ
    let Δ := a.after.loopStart A s.captures
    let b := FS s (Δ.declare x (D x))
    let W := fun x => a.after.assigned x ∨ b.normal.assigned x ∨ (b.jump .cont).assigned x
    if clause then
      ⟨Δ.addAssigned W, joinJumps a.jump fun j => (addJump (addJump b.jump .panic Δ) .early Δ j).addAssigned W⟩
    else
      ⟨(Δ.join (b.jump .brk)).addAssigned W,
        joinJumps a.jump fun j => (addJump (dropJump (dropJump b.jump .brk) .cont) .panic Δ j).addAssigned W⟩
  | .match e cs, Γ =>
    let a := FE e Γ
    let b := FClauses e a.ty cs (fun _ => False) a.after
    ⟨b.normal, joinJumps a.jump b.jump⟩
  | .break, Γ => ⟨.unreached, addJump noJump .brk Γ⟩
  | .continue, Γ => ⟨.unreached, addJump noJump .cont Γ⟩
  | .return e, Γ =>
    let a := FE e Γ
    ⟨.unreached, addJump a.jump .ret a.after⟩
  | .panic e, Γ =>
    let a := FE e Γ
    ⟨.unreached, addJump a.jump .panic a.after⟩
  | .fail e, Γ =>
    let a := FE e Γ
    ⟨.unreached, addJump a.jump .fail a.after⟩
  | .onFail s x h, Γ =>
    let a := FS s Γ
    let b := FS h ((a.jump .fail).declare x (D x))
    ⟨a.normal.join b.normal, joinJumps (dropJump a.jump .fail) b.jump⟩
  | .retry args s, Γ =>
    let a := FArgs args Γ
    let Δ := a.after.loopStart A s.captures
    let b := FS s Δ
    let W := fun x => a.after.assigned x ∨ (b.jump .fail).assigned x
    ⟨b.normal.addAssigned W,
      joinJumps a.jump fun j => (addJump (addJump b.jump .panic Δ) .panic (b.jump .fail) j).addAssigned W⟩
  | .transaction s, Γ => FS s Γ

/-- The rules for the clauses of `match e { ... }`, where `T` is the static type of `e` and `N` is the shapes that the
patterns of the unguarded clauses before this one match. -/
noncomputable def FClauses (e : Expr V) (T : Ty) : Clauses V → (Shape → Prop) → Env V → SOut V
  | .nil, N, Γ => ⟨Γ.onlyIf (∃ v, v ∈ T ∧ ¬ N v.shape), noJump⟩
  | .clause P xs s rest, N, Γ =>
    let L := fun t => P t ∧ ¬ N t
    let a := FS s (Γ.clauseStart D e T L xs)
    let b := FClauses e T rest (fun t => N t ∨ P t) Γ
    ⟨a.normal.join b.normal, joinJumps a.jump b.jump⟩
  | .guarded P xs g s rest, N, Γ =>
    let L := fun t => P t ∧ ¬ N t
    let c := FE g (Γ.clauseStart D e T L xs)
    let a := FS s c.onTrue
    let b := FClauses e T rest (fun t => N t ∨ (P t ∧ ∀ v, v ∈ c.ty → v = .ofBool true))
      ((Γ.onlyIf (∃ v, v ∈ T ∧ ¬ P v.shape ∧ ¬ N v.shape)).join c.onFalse)
    ⟨a.normal.join b.normal, joinJumps c.jump (joinJumps a.jump b.jump)⟩
end

/-- The restriction on a loop, or a `retry`, whose body starts with `Γ` and goes round again from a point with `Δ`: a
variable that can have been assigned in the body must not be narrowed outside it (spec, "Conditional variable type narrowing"). -/
def GoesRound (Γ Δ : Env V) : Prop := ∀ x, Δ.reached → Δ.assigned x → D x ⊆ Γ.typeOf D x

/-- The start of the body of a closure made where the narrowed types are `Γ`. -/
noncomputable def Env.later (Γ : Env V) (params : List V) : Env V :=
  ⟨Γ.reached, fun x => if x ∈ params then D x else Γ.typeOf D x, fun x => A x ∧ ¬ x ∈ params, fun _ => False⟩

/-- The start of the body of a function. -/
def Env.start : Env V := ⟨True, D, fun _ => False, fun _ => False⟩

/-- `e` is a reference to `x`. -/
def Expr.isRef : Expr V → V → Prop
  | .ref y _, x => x = y
  | _, _ => False

mutual
/-- `e` has no compile-time error when `Γ` is the narrowed types before it. -/
def CheckE : Expr V → Env V → Prop
  | .const _ _, _ | .atom _, _ => True
  /- The compiler gives the reference a type that holds the type of the rules. -/
  | .ref x T, Γ => Γ.typeOf D x ⊆ T
  | .operation _ args, Γ => CheckArgs args Γ
  | .isType e _, Γ | .paren e, Γ | .check e, Γ | .trap e, Γ => CheckE e Γ
  /- An expression cannot assign a variable (spec, "Let expression"), so if `a` is `x`, `b` does not. -/
  | .equal a b, Γ =>
    let Δ := (FE D A a Γ).after
    CheckE a Γ ∧ CheckE b Δ ∧ ∀ x, a.isRef x → CheckE b Δ.restart ∧ ¬ (FE D A b Δ.restart).after.assigned x
  | .not e, Γ => CheckE e Γ ∧ (FE D A e Γ).ty ⊆ .boolean
  | .and a b, Γ => CheckE a Γ ∧ (FE D A a Γ).ty ⊆ .boolean ∧ CheckE b (FE D A a Γ).onTrue
  | .or a b, Γ => CheckE a Γ ∧ (FE D A a Γ).ty ⊆ .boolean ∧ CheckE b (FE D A a Γ).onFalse
  | .elvis a b, Γ => CheckE a Γ ∧ CheckE b (FE D A a Γ).onFalse
  | .ternary c a b, Γ =>
    CheckE c Γ ∧ (FE D A c Γ).ty ⊆ .boolean ∧ CheckE a (FE D A c Γ).onTrue ∧ CheckE b (FE D A c Γ).onFalse
  | .letIn x e body, Γ =>
    CheckE e Γ ∧ (FE D A e Γ).ty ⊆ D x ∧ CheckE body ((FE D A e Γ).after.declare x (D x))
  | .closure _ params body, Γ => CheckS body (Γ.later D A params)
  | .query _ s, Γ => CheckS s Γ
def CheckArgs : Args V → Env V → Prop
  | .nil, _ => True
  | .cons e rest, Γ => CheckE e Γ ∧ CheckArgs rest (FE D A e Γ).after
def CheckS : Stmt V → Env V → Prop
  | .empty, _ | .declNoInit _, _ | .break, _ | .continue, _ => True
  | .seq s t, Γ => CheckS s Γ ∧ CheckS t (FS D A s Γ).normal
  /- The value is of the declared type. -/
  | .decl x e, Γ | .assign x e, Γ => CheckE e Γ ∧ (FE D A e Γ).ty ⊆ D x
  | .expr e, Γ | .return e, Γ | .panic e, Γ | .fail e, Γ => CheckE e Γ
  | .ifElse e s t, Γ =>
    CheckE e Γ ∧ (FE D A e Γ).ty ⊆ .boolean ∧ CheckS s (FE D A e Γ).onTrue ∧ CheckS t (FE D A e Γ).onFalse
  | .while e s, Γ =>
    let Δ := Γ.loopStart A fun x => e.captures x ∨ s.captures x
    let b := FS D A s (FE D A e Δ).onTrue
    CheckE e Δ ∧ (FE D A e Δ).ty ⊆ .boolean ∧ CheckS s (FE D A e Δ).onTrue ∧ GoesRound D Δ b.normal ∧ GoesRound D Δ (b.jump .cont)
  | .foreach clause x e s, Γ =>
    let Δ := (FE D A e Γ).after.loopStart A s.captures
    let b := FS D A s (Δ.declare x (D x))
    CheckE e Γ ∧ CheckS s (Δ.declare x (D x)) ∧ GoesRound D Δ b.normal ∧
      (clause = false → GoesRound D Δ (b.jump .cont))
  | .match e cs, Γ =>
    CheckE e Γ ∧ CheckClauses e (FE D A e Γ).ty cs (fun _ => False) (FE D A e Γ).after
  | .onFail s x h, Γ => CheckS s Γ ∧ CheckS h (((FS D A s Γ).jump .fail).declare x (D x))
  | .retry args s, Γ =>
    let Δ := (FArgs D A args Γ).after.loopStart A s.captures
    CheckArgs args Γ ∧ CheckS s Δ ∧ GoesRound D Δ ((FS D A s Δ).jump .fail)
  | .transaction s, Γ => CheckS s Γ
def CheckClauses (e : Expr V) (T : Ty) : Clauses V → (Shape → Prop) → Env V → Prop
  | .nil, _, _ => True
  | .clause P xs s rest, N, Γ =>
    let L := fun t => P t ∧ ¬ N t
    CheckS s (Γ.clauseStart D e T L xs) ∧
    CheckClauses e T rest (fun t => N t ∨ P t) Γ
  | .guarded P xs g s rest, N, Γ =>
    let L := fun t => P t ∧ ¬ N t
    let Δ := Γ.clauseStart D e T L xs
    let c := FE D A g Δ
    CheckE g Δ ∧ c.ty ⊆ .boolean ∧ CheckS s c.onTrue ∧
    /- A guard is an expression, so if the target is `x`, the guard does not assign `x`. -/
    (∀ x, e.isRef x → CheckE g (Γ.restart.clauseStart D e T L xs) ∧
      ¬ (FE D A g (Γ.restart.clauseStart D e T L xs)).after.assigned x) ∧
    CheckClauses e T rest (fun t => N t ∨ (P t ∧ ∀ v, v ∈ c.ty → v = .ofBool true))
      ((Γ.onlyIf (∃ v, v ∈ T ∧ ¬ P v.shape ∧ ¬ N v.shape)).join c.onFalse)
end
end F

end TN
