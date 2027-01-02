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
import TypeNarrowing.Values

/-!
# Ballerina constructs, and G, what they do at runtime

`Expr` is the expressions and actions, and `Stmt` the statements. `V` is the type of the local variables and
parameters. A variable is identified by its declaration, so two declarations of the name `x` are two variables. The
README maps each production of the grammar to a constructor here.

`GE e σ r σ'` says that there is a run of the expression `e` that starts in the state `σ` and ends in `σ'` with the
outcome `r`. `GS`, `GArgs` and `GClauses` are the same for the other kinds of construct. The types in
them are those of values that come from code that is not in the construct, such as the result of a call.
-/

namespace TN

/-- Each value belongs to the type at the same position. -/
def AllBelong : List Value → List Ty → Prop
  | [], [] => True
  | v :: vs, T :: Ts => v ∈ T ∧ AllBelong vs Ts
  | _, _ => False

/-- An operation on evaluated operands: a call, a constructor, a member access, arithmetic, and so on. The typing rule
of each operation is taken from the specification. It is not part of narrowing. -/
structure Op where
  /-- The values that the operation can give for these operands. The evaluation of a later operand can mutate the value of
  an earlier one before the operation is performed. -/
  run : List Value → Value → Prop
  /-- The static type of the operation for operands of these static types. -/
  ty : List Ty → Ty
  /-- The static type holds every value that the operation can give. -/
  sound : ∀ vs Ts w, AllBelong vs Ts → run vs w → w ∈ ty Ts

mutual
/-- Expressions and actions. -/
inductive Expr (V : Type) where
  /-- A `literal`, or a reference to a constant of a simple type or string: an expression with the value `u`. -/
  | const (u : Value) (h : u.shape.basic.simple = true)
  /-- `variable-reference-expr` `x` for a local variable or parameter `x`. `T` is the type that the compiler gives this
  reference. -/
  | ref (x : V) (T : Ty)
  /-- An expression with no operand, such as a reference to a module variable, to a function or to any other constant.
  Its value is of type `T`. -/
  | atom (T : Ty)
  /-- An expression that evaluates its operands in order and then performs an operation. -/
  | operation (o : Op) (args : Args V)
  /-- `is-expr` `e is T`. -/
  | isType (e : Expr V) (T : Ty)
  /-- `equality-expr` `a == b`. -/
  | equal (a b : Expr V)
  /-- `unary-logical-expr` `!e`. -/
  | not (e : Expr V)
  /-- `logical-expr` `a && b`. -/
  | and (a b : Expr V)
  /-- `logical-expr` `a || b`. -/
  | or (a b : Expr V)
  /-- `ternary-conditional-expr` `c ? a : b`. -/
  | ternary (c a b : Expr V)
  /-- `nil-conditional-expr` `a ?: b`. -/
  | elvis (a b : Expr V)
  /-- `( e )`. -/
  | paren (e : Expr V)
  /-- `let-expr` `let T x = e in body`. -/
  | letIn (x : V) (e body : Expr V)
  /-- `checking-expr` `check e`. -/
  | check (e : Expr V)
  /-- `trap-expr` `trap e`. -/
  | trap (e : Expr V)
  /-- A value of type `T` made from code that runs later, any number of times: an `anonymous-function-expr`, a method of
  an `object-constructor-expr`, a `named-worker-decl`, a default in a type descriptor. `params` are its parameters. -/
  | closure (T : Ty) (params : List V) (body : Stmt V)
  /-- `query-expr` or `query-action` with a value of type `T`, except one that constructs a stream. `s` is its clauses, as
  loops (see the README). `T` includes the errors with which a clause can complete early. -/
  | query (T : Ty) (s : Stmt V)
/-- The operands of an operation, in the order of evaluation. -/
inductive Args (V : Type) where
  | nil
  | cons (e : Expr V) (rest : Args V)
/-- Statements. -/
inductive Stmt (V : Type) where
  /-- An empty `statement-block`, or an absent `else`. -/
  | empty
  /-- `s` and then `t`. -/
  | seq (s t : Stmt V)
  /-- `local-init-var-decl-stmt` `T x = e;`. -/
  | decl (x : V) (e : Expr V)
  /-- `local-no-init-var-decl-stmt` `T x;`. -/
  | declNoInit (x : V)
  /-- `assignment-stmt` `x = e;`. -/
  | assign (x : V) (e : Expr V)
  /-- A statement that evaluates `e` and discards the value: `call-stmt`, `checking-stmt`, `action-stmt`, and an
  assignment to a field, a member or a module variable. -/
  | expr (e : Expr V)
  /-- `if-else-stmt`. -/
  | ifElse (e : Expr V) (s t : Stmt V)
  /-- `while-stmt`. -/
  | while (e : Expr V) (s : Stmt V)
  /-- `foreach-stmt` `foreach T x in e s`. If `clause` is `true`, it is the `from-clause` `from T x in e` of a query, and `s`
  is the clauses after it. -/
  | foreach (clause : Bool) (x : V) (e : Expr V) (s : Stmt V)
  /-- `match-stmt`. -/
  | match (e : Expr V) (cs : Clauses V)
  | break
  | continue
  /-- `return-stmt`. -/
  | return (e : Expr V)
  /-- `panic-stmt`. -/
  | panic (e : Expr V)
  /-- `fail-stmt`. -/
  | fail (e : Expr V)
  /-- `stmt-with-on-fail` `s on fail T x h`. -/
  | onFail (s : Stmt V) (x : V) (h : Stmt V)
  /-- `retry-stmt` `retry<M>(args) s`. -/
  | retry (args : Args V) (s : Stmt V)
  /-- `transaction-stmt` `transaction s`, or `lock-stmt` `lock s`. Other code can run before and after `s`: another strand
  while this one waits for the lock, and the commit and rollback handlers of a transaction. -/
  | transaction (s : Stmt V)
/-- The clauses of a `match-stmt`. `P` is the shapes that the `match-pattern-list` matches, and `xs`
the variables that it declares, such as `n` in `var n`. -/
inductive Clauses (V : Type) where
  | nil
  /-- `match-clause` `P => s`. -/
  | clause (P : Shape → Prop) (xs : List V) (s : Stmt V) (rest : Clauses V)
  /-- `match-clause` `P if g => s`. -/
  | guarded (P : Shape → Prop) (xs : List V) (g : Expr V) (s : Stmt V) (rest : Clauses V)
end

variable {V : Type} [DecidableEq V]

mutual
/-- `x` is the target of an `assignment-stmt` in `e`, at any depth. -/
def Expr.assigns : Expr V → V → Prop
  | .const _ _, _ | .ref _ _, _ | .atom _, _ => False
  | .operation _ args, x => args.assigns x
  | .isType e _, x | .not e, x | .paren e, x | .check e, x | .trap e, x => e.assigns x
  | .equal a b, x | .and a b, x | .or a b, x | .elvis a b, x | .letIn _ a b, x => a.assigns x ∨ b.assigns x
  | .ternary c a b, x => c.assigns x ∨ a.assigns x ∨ b.assigns x
  | .closure _ _ s, x | .query _ s, x => s.assigns x
def Args.assigns : Args V → V → Prop
  | .nil, _ => False
  | .cons e rest, x => e.assigns x ∨ rest.assigns x
def Stmt.assigns : Stmt V → V → Prop
  | .empty, _ | .declNoInit _, _ | .break, _ | .continue, _ => False
  | .seq s t, x => s.assigns x ∨ t.assigns x
  | .assign y e, x => x = y ∨ e.assigns x
  | .decl _ e, x | .expr e, x | .return e, x | .panic e, x | .fail e, x => e.assigns x
  | .ifElse e s t, x => e.assigns x ∨ s.assigns x ∨ t.assigns x
  | .while e s, x | .foreach _ _ e s, x => e.assigns x ∨ s.assigns x
  | .match e cs, x => e.assigns x ∨ cs.assigns x
  | .onFail s _ h, x => s.assigns x ∨ h.assigns x
  | .retry args s, x => args.assigns x ∨ s.assigns x
  | .transaction s, x => s.assigns x
def Clauses.assigns : Clauses V → V → Prop
  | .nil, _ => False
  | .clause _ _ s rest, x => s.assigns x ∨ rest.assigns x
  | .guarded _ _ g s rest, x => g.assigns x ∨ s.assigns x ∨ rest.assigns x
end

/-- The state of the function that runs. -/
structure State (V : Type) where
  /-- The value of each variable. -/
  val : V → Value
  /-- The variables that code made by a `closure` can assign. -/
  shared : V → Prop

namespace State

/-- `x` holds `v`. -/
def assign (σ : State V) (x : V) (v : Value) : State V := ⟨fun y => if y = x then v else σ.val y, σ.shared⟩

/-- A new variable `x` holds `v`. No closure has it yet. -/
def declare (σ : State V) (x : V) (v : Value) : State V :=
  ⟨fun y => if y = x then v else σ.val y, fun y => y ≠ x ∧ σ.shared y⟩

end State

/-- `τ` is `σ` after the variables `xs` are declared, each with a value of its declared type. -/
def DeclareAll (D : V → Ty) : List V → State V → State V → Prop
  | [], σ, τ => τ = σ
  | x :: xs, σ, τ => ∃ v, v ∈ D x ∧ DeclareAll D xs (σ.declare x v) τ

/-- What other code can do to the state while this code runs. It can mutate any value that it has a reference to. It can
assign a variable that it has captured, and what it assigns belongs to the declared type, `D`. -/
def OtherCode (D : V → Ty) (σ τ : State V) : Prop :=
  τ.shared = σ.shared ∧ ∀ x, Mutated (σ.val x) (τ.val x) ∨ (σ.shared x ∧ τ.val x ∈ D x)

/-- A statement or expression that does not complete normally. -/
inductive Jump where
  | brk | cont | fail | ret | panic
  /-- A clause of a query completes early with an error. -/
  | early
  deriving DecidableEq

/-- How an expression ends. -/
inductive ERes where
  /-- It completes normally with this value. -/
  | val (v : Value)
  | jump (j : Jump)
  /-- A variable reference in it gave a value that does not belong to the type that the compiler gave the reference. -/
  | wrongType

/-- How the operands of an operation end. -/
inductive ArgsRes where
  | vals (vs : List Value)
  | jump (j : Jump)
  | wrongType

/-- How a statement ends. -/
inductive SRes where
  /-- It completes normally. -/
  | normal
  | jump (j : Jump)
  | wrongType

/-- A run of `while`, over any number of iterations. `Ge` is the condition and `Gs` the body. -/
inductive WhileRun (Ge : State V → ERes → State V → Prop) (Gs : State V → SRes → State V → Prop) :
    State V → SRes → State V → Prop where
  | condJump {σ j τ} : Ge σ (.jump j) τ → WhileRun Ge Gs σ (.jump j) τ
  | condWrong {σ τ} : Ge σ .wrongType τ → WhileRun Ge Gs σ .wrongType τ
  | done {σ v τ} : Ge σ (.val v) τ → v ≠ .ofBool true → WhileRun Ge Gs σ .normal τ
  | break {σ σ₁ τ} : Ge σ (.val (.ofBool true)) σ₁ → Gs σ₁ (.jump .brk) τ → WhileRun Ge Gs σ .normal τ
  | bodyJump {σ σ₁ j τ} : Ge σ (.val (.ofBool true)) σ₁ → Gs σ₁ (.jump j) τ → j ≠ .brk → j ≠ .cont →
      WhileRun Ge Gs σ (.jump j) τ
  | bodyWrong {σ σ₁ τ} : Ge σ (.val (.ofBool true)) σ₁ → Gs σ₁ .wrongType τ → WhileRun Ge Gs σ .wrongType τ
  | next {σ σ₁ σ₂ r τ} : Ge σ (.val (.ofBool true)) σ₁ → (Gs σ₁ .normal σ₂ ∨ Gs σ₁ (.jump .cont) σ₂) →
      WhileRun Ge Gs σ₂ r τ → WhileRun Ge Gs σ r τ

/-- A run of `foreach`, over any number of members. Before each iteration it gets the next member, which runs other code
when it iterates over an object or a stream. This can panic. A member belongs to the declared type of `x`, as the
specification requires of the compiler.

A `from-clause` (`clause = true`) completes early if it gets an error in place of a member. A `break` or `continue` in the
`do` block of a query action is for the loop around the query. -/
inductive ForeachRun (D : V → Ty) (clause : Bool) (x : V) (Gs : State V → SRes → State V → Prop) :
    State V → SRes → State V → Prop where
  | done {σ τ} : OtherCode D σ τ → ForeachRun D clause x Gs σ .normal τ
  | nextPanic {σ τ} : OtherCode D σ τ → ForeachRun D clause x Gs σ (.jump .panic) τ
  | nextError {σ τ} : OtherCode D σ τ → clause = true → ForeachRun D clause x Gs σ (.jump .early) τ
  | break {σ σ₁ v τ} : OtherCode D σ σ₁ → v ∈ D x → Gs (σ₁.declare x v) (.jump .brk) τ → clause = false →
      ForeachRun D clause x Gs σ .normal τ
  | bodyJump {σ σ₁ v j τ} : OtherCode D σ σ₁ → v ∈ D x → Gs (σ₁.declare x v) (.jump j) τ →
      clause = true ∨ (j ≠ .brk ∧ j ≠ .cont) → ForeachRun D clause x Gs σ (.jump j) τ
  | bodyWrong {σ σ₁ v τ} : OtherCode D σ σ₁ → v ∈ D x → Gs (σ₁.declare x v) .wrongType τ →
      ForeachRun D clause x Gs σ .wrongType τ
  | next {σ σ₁ v σ₂ r τ} : OtherCode D σ σ₁ → v ∈ D x →
      (Gs (σ₁.declare x v) .normal σ₂ ∨ (clause = false ∧ Gs (σ₁.declare x v) (.jump .cont) σ₂)) →
      ForeachRun D clause x Gs σ₂ r τ → ForeachRun D clause x Gs σ r τ

/-- A run of the body of a `retry-stmt`, over any number of attempts. After an attempt that fails, `shouldRetry` runs. It
can panic. -/
inductive RetryRun (D : V → Ty) (Gs : State V → SRes → State V → Prop) : State V → SRes → State V → Prop where
  | last {σ r τ} : Gs σ r τ → RetryRun D Gs σ r τ
  | shouldRetryPanic {σ σ₁ τ} : Gs σ (.jump .fail) σ₁ → OtherCode D σ₁ τ → RetryRun D Gs σ (.jump .panic) τ
  | again {σ σ₁ σ₂ r τ} : Gs σ (.jump .fail) σ₁ → OtherCode D σ₁ σ₂ → RetryRun D Gs σ₂ r τ → RetryRun D Gs σ r τ

/-- A state in which the body of a closure made in the state `σ` can start. A variable that the function assigns
somewhere (`A`) can have been assigned since. Any other variable still holds the same value. Each parameter holds a value of
its declared type. -/
def LaterState (D : V → Ty) (A : V → Prop) (params : List V) (σ τ : State V) : Prop :=
  (∀ x, τ.shared x ↔ A x ∧ ¬ x ∈ params) ∧
  ∀ x, (x ∈ params → τ.val x ∈ D x) ∧ (¬ x ∈ params → Mutated (σ.val x) (τ.val x) ∨ (A x ∧ τ.val x ∈ D x))

section G
/- `D x` is the declared type of `x`, or for `var` the type inferred for it. `A x` says that the function assigns `x`
somewhere, after its declaration. -/
variable (D : V → Ty) (A : V → Prop)

mutual
/-- The runs of an expression. In `a == b`, the evaluation of `b` can mutate the value of `a` before the two are
compared. The second case of `closure` is not an outcome of the expression: it says that there is a later run of the body
that reads a value of the wrong type. -/
def GE : Expr V → State V → ERes → State V → Prop
  | .const u _, σ, r, τ => OtherCode D σ τ ∧ r = .val u
  | .ref x T, σ, r, τ =>
    OtherCode D σ τ ∧ ((τ.val x ∈ T ∧ r = .val (τ.val x)) ∨ (¬ τ.val x ∈ T ∧ r = .wrongType))
  | .atom T, σ, r, τ => OtherCode D σ τ ∧ ∃ v, v ∈ T ∧ r = .val v
  | .operation o args, σ, r, τ =>
    (∃ j, GArgs args σ (.jump j) τ ∧ r = .jump j) ∨ (GArgs args σ .wrongType τ ∧ r = .wrongType) ∨
    ∃ vs σ₁, GArgs args σ (.vals vs) σ₁ ∧ OtherCode D σ₁ τ ∧ (r = .jump .panic ∨ ∃ w, o.run vs w ∧ r = .val w)
  | .isType e T, σ, r, τ =>
    (∃ j, GE e σ (.jump j) τ ∧ r = .jump j) ∨ (GE e σ .wrongType τ ∧ r = .wrongType) ∨
    ∃ v b, GE e σ (.val v) τ ∧ (b = true ↔ v ∈ T) ∧ r = .val (.ofBool b)
  | .equal a b, σ, r, τ =>
    (∃ j, GE a σ (.jump j) τ ∧ r = .jump j) ∨ (GE a σ .wrongType τ ∧ r = .wrongType) ∨
    ∃ v σ₁, GE a σ (.val v) σ₁ ∧
      ((∃ j, GE b σ₁ (.jump j) τ ∧ r = .jump j) ∨ (GE b σ₁ .wrongType τ ∧ r = .wrongType) ∨
      ∃ w v' c, GE b σ₁ (.val w) τ ∧ Mutated v v' ∧ (c = true ↔ v'.shape = w.shape) ∧ r = .val (.ofBool c))
  | .not e, σ, r, τ =>
    (∃ j, GE e σ (.jump j) τ ∧ r = .jump j) ∨ (GE e σ .wrongType τ ∧ r = .wrongType) ∨
    ∃ b, GE e σ (.val (.ofBool b)) τ ∧ r = .val (.ofBool !b)
  | .and a b, σ, r, τ =>
    (∃ j, GE a σ (.jump j) τ ∧ r = .jump j) ∨ (GE a σ .wrongType τ ∧ r = .wrongType) ∨
    (GE a σ (.val (.ofBool false)) τ ∧ r = .val (.ofBool false)) ∨
    ∃ σ₁, GE a σ (.val (.ofBool true)) σ₁ ∧ GE b σ₁ r τ
  | .or a b, σ, r, τ =>
    (∃ j, GE a σ (.jump j) τ ∧ r = .jump j) ∨ (GE a σ .wrongType τ ∧ r = .wrongType) ∨
    (GE a σ (.val (.ofBool true)) τ ∧ r = .val (.ofBool true)) ∨
    ∃ σ₁, GE a σ (.val (.ofBool false)) σ₁ ∧ GE b σ₁ r τ
  | .ternary c a b, σ, r, τ =>
    (∃ j, GE c σ (.jump j) τ ∧ r = .jump j) ∨ (GE c σ .wrongType τ ∧ r = .wrongType) ∨
    (∃ σ₁, GE c σ (.val (.ofBool true)) σ₁ ∧ GE a σ₁ r τ) ∨ ∃ σ₁, GE c σ (.val (.ofBool false)) σ₁ ∧ GE b σ₁ r τ
  | .elvis a b, σ, r, τ =>
    (∃ j, GE a σ (.jump j) τ ∧ r = .jump j) ∨ (GE a σ .wrongType τ ∧ r = .wrongType) ∨
    (∃ v, GE a σ (.val v) τ ∧ v ≠ .nil ∧ r = .val v) ∨ ∃ σ₁, GE a σ (.val .nil) σ₁ ∧ GE b σ₁ r τ
  | .paren e, σ, r, τ => GE e σ r τ
  | .letIn x e body, σ, r, τ =>
    (∃ j, GE e σ (.jump j) τ ∧ r = .jump j) ∨ (GE e σ .wrongType τ ∧ r = .wrongType) ∨
    ∃ v σ₁, GE e σ (.val v) σ₁ ∧ GE body (σ₁.declare x v) r τ
  | .check e, σ, r, τ =>
    (∃ j, GE e σ (.jump j) τ ∧ r = .jump j) ∨ (GE e σ .wrongType τ ∧ r = .wrongType) ∨
    ∃ v, GE e σ (.val v) τ ∧ ((v ∈ Ty.error ∧ r = .jump .fail) ∨ (¬ v ∈ Ty.error ∧ r = .val v))
  | .trap e, σ, r, τ =>
    (GE e σ r τ ∧ r ≠ .jump .panic) ∨ (GE e σ (.jump .panic) τ ∧ ∃ v, v ∈ Ty.error ∧ r = .val v)
  | .closure T params body, σ, r, τ =>
    (∃ v σ₁, v ∈ T ∧ OtherCode D σ σ₁ ∧ τ = ⟨σ₁.val, fun x => σ₁.shared x ∨ body.assigns x⟩ ∧ r = .val v) ∨
    (∃ σ₁, LaterState D A params σ σ₁ ∧ GS body σ₁ .wrongType τ ∧ r = .wrongType)
  | .query T s, σ, r, τ =>
    (∃ j, GS s σ (.jump j) τ ∧ j ≠ .early ∧ r = .jump j) ∨ (GS s σ .wrongType τ ∧ r = .wrongType) ∨
    ∃ v, (GS s σ .normal τ ∨ GS s σ (.jump .early) τ) ∧ v ∈ T ∧ r = .val v

/-- The runs of the operands of an operation. -/
def GArgs : Args V → State V → ArgsRes → State V → Prop
  | .nil, σ, r, τ => τ = σ ∧ r = .vals []
  | .cons e rest, σ, r, τ =>
    (∃ j, GE e σ (.jump j) τ ∧ r = .jump j) ∨ (GE e σ .wrongType τ ∧ r = .wrongType) ∨
    ∃ v σ₁, GE e σ (.val v) σ₁ ∧
      ((∃ j, GArgs rest σ₁ (.jump j) τ ∧ r = .jump j) ∨ (GArgs rest σ₁ .wrongType τ ∧ r = .wrongType) ∨
      ∃ vs, GArgs rest σ₁ (.vals vs) τ ∧ r = .vals (v :: vs))

/-- The runs of a statement. -/
def GS : Stmt V → State V → SRes → State V → Prop
  | .empty, σ, r, τ => τ = σ ∧ r = .normal
  | .seq s t, σ, r, τ => (GS s σ r τ ∧ r ≠ .normal) ∨ ∃ σ₁, GS s σ .normal σ₁ ∧ GS t σ₁ r τ
  | .decl x e, σ, r, τ =>
    (∃ j, GE e σ (.jump j) τ ∧ r = .jump j) ∨ (GE e σ .wrongType τ ∧ r = .wrongType) ∨
    ∃ v σ₁, GE e σ (.val v) σ₁ ∧ τ = σ₁.declare x v ∧ r = .normal
  | .declNoInit x, σ, r, τ => ∃ v, v ∈ D x ∧ τ = σ.declare x v ∧ r = .normal
  | .assign x e, σ, r, τ =>
    (∃ j, GE e σ (.jump j) τ ∧ r = .jump j) ∨ (GE e σ .wrongType τ ∧ r = .wrongType) ∨
    ∃ v σ₁, GE e σ (.val v) σ₁ ∧ τ = σ₁.assign x v ∧ r = .normal
  | .expr e, σ, r, τ =>
    (∃ j, GE e σ (.jump j) τ ∧ r = .jump j) ∨ (GE e σ .wrongType τ ∧ r = .wrongType) ∨
    ∃ v, GE e σ (.val v) τ ∧ r = .normal
  | .ifElse e s t, σ, r, τ =>
    (∃ j, GE e σ (.jump j) τ ∧ r = .jump j) ∨ (GE e σ .wrongType τ ∧ r = .wrongType) ∨
    (∃ σ₁, GE e σ (.val (.ofBool true)) σ₁ ∧ GS s σ₁ r τ) ∨ ∃ σ₁, GE e σ (.val (.ofBool false)) σ₁ ∧ GS t σ₁ r τ
  | .while e s, σ, r, τ => WhileRun (GE e) (GS s) σ r τ
  | .foreach clause x e s, σ, r, τ =>
    (∃ j, GE e σ (.jump j) τ ∧ r = .jump j) ∨ (GE e σ .wrongType τ ∧ r = .wrongType) ∨
    ∃ v σ₁, GE e σ (.val v) σ₁ ∧ ForeachRun D clause x (GS s) σ₁ r τ
  | .match e cs, σ, r, τ =>
    (∃ j, GE e σ (.jump j) τ ∧ r = .jump j) ∨ (GE e σ .wrongType τ ∧ r = .wrongType) ∨
    ∃ v σ₁, GE e σ (.val v) σ₁ ∧ GClauses cs v.shape σ₁ r τ
  | .break, σ, r, τ => τ = σ ∧ r = .jump .brk
  | .continue, σ, r, τ => τ = σ ∧ r = .jump .cont
  | .return e, σ, r, τ =>
    (∃ j, GE e σ (.jump j) τ ∧ r = .jump j) ∨ (GE e σ .wrongType τ ∧ r = .wrongType) ∨
    ∃ v, GE e σ (.val v) τ ∧ r = .jump .ret
  | .panic e, σ, r, τ =>
    (∃ j, GE e σ (.jump j) τ ∧ r = .jump j) ∨ (GE e σ .wrongType τ ∧ r = .wrongType) ∨
    ∃ v, GE e σ (.val v) τ ∧ r = .jump .panic
  | .fail e, σ, r, τ =>
    (∃ j, GE e σ (.jump j) τ ∧ r = .jump j) ∨ (GE e σ .wrongType τ ∧ r = .wrongType) ∨
    ∃ v, GE e σ (.val v) τ ∧ r = .jump .fail
  | .onFail s x h, σ, r, τ =>
    (GS s σ r τ ∧ r ≠ .jump .fail) ∨ ∃ v σ₁, GS s σ (.jump .fail) σ₁ ∧ v ∈ D x ∧ GS h (σ₁.declare x v) r τ
  | .retry args s, σ, r, τ =>
    (∃ j, GArgs args σ (.jump j) τ ∧ r = .jump j) ∨ (GArgs args σ .wrongType τ ∧ r = .wrongType) ∨
    ∃ vs σ₁ σ₂, GArgs args σ (.vals vs) σ₁ ∧ OtherCode D σ₁ σ₂ ∧
      (r = .jump .panic ∧ τ = σ₂ ∨ RetryRun D (GS s) σ₂ r τ)
  | .transaction s, σ, r, τ => ∃ σ₁ σ₂, OtherCode D σ σ₁ ∧ GS s σ₁ r σ₂ ∧ OtherCode D σ₂ τ

/-- The runs of the clauses of a `match-stmt` whose target has the shape `t`. The clauses are tried in order. The
specification restricts the calls in a guard so that they do not mutate the target, and its rules take the shape
to be the same for every clause. So does this definition. The README lists this under the limits. -/
def GClauses : Clauses V → Shape → State V → SRes → State V → Prop
  | .nil, _, σ, r, τ => τ = σ ∧ r = .normal
  | .clause P xs s rest, t, σ, r, τ =>
    (P t ∧ ∃ σ₀, DeclareAll D xs σ σ₀ ∧ GS s σ₀ r τ) ∨ (¬ P t ∧ GClauses rest t σ r τ)
  | .guarded P xs g s rest, t, σ, r, τ =>
    (¬ P t ∧ GClauses rest t σ r τ) ∨
    (P t ∧ ∃ σ₀, DeclareAll D xs σ σ₀ ∧
      ((∃ j, GE g σ₀ (.jump j) τ ∧ r = .jump j) ∨ (GE g σ₀ .wrongType τ ∧ r = .wrongType) ∨
      (∃ σ₁, GE g σ₀ (.val (.ofBool true)) σ₁ ∧ GS s σ₁ r τ) ∨
      ∃ σ₁, GE g σ₀ (.val (.ofBool false)) σ₁ ∧ GClauses rest t σ₁ r τ))
end
end G

end TN
