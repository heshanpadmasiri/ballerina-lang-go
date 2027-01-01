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
import TypeNarrowing.Basic

/-!
# Constructs, the runtime rules and the static rules

`C` is the type of constructs. `Run κ c s t s'` is the runtime rule set: a run of `c` from the state `s` can leave
by the exit `t` in the state `s'`. `Nx κ c S t` is the static rule set: the static state at the exit `t` of `c`
when `S` is the static state before it. `Checked κ c S` is what the compiler has to enforce.
-/

namespace TN

open St

/-- The constructs. The other productions of the grammar are built from these: see the README. -/
inductive C (V Val : Type) : Type where
  /-- A statement that does nothing. -/
  | skip
  /-- A reference to the variable `x` that the type checker gave the static type `T`. -/
  | ref (x : V) (T : Ty Val)
  /-- `x is U` on a variable. -/
  | isTest (x : V) (U : Ty Val)
  /-- `x == c`, or a constant pattern `c` of a `match` on `x`. -/
  | eqTest (x : V) (c : Val)
  /-- A read of a member of `x` with a key in `K`, as `x[i]`, `x.f` or `x.remove(0)`, that the type checker gave the
  static type `T`. -/
  | member (x : V) (K : Nat → Prop) (T : Ty Val)
  /-- A read that gives `d` when there is no such member, as `x[k]` on a map and `x?.f` give nil. -/
  | memberOpt (x : V) (K : Nat → Prop) (T : Ty Val) (d : Val)
  /-- `x[k] = e` or `x.f = e`, after `e`. -/
  | write (x : V) (k : Nat)
  /-- The arguments of a call of the function value `x`: a value of `A`. The call is `call (args x A)`. -/
  | args (x : V) (A : Ty Val)
  /-- An operation with the operand `x`, of static type `T`, and the later operands `b`. The operator gets the
  value `x` had before `b`. -/
  | operand (x : V) (T : Ty Val) (b : C V Val)
  /-- The same operation as generated without a copy of `x`: the operator reads `x` after `b`. -/
  | lateOperand (x : V) (T : Ty Val) (b : C V Val)
  /-- `y.f = e` in a method, after `e`, where `y` is a symbol and `k` the field. -/
  | fieldWrite (y : V) (k : Nat) (locked : Bool)
  /-- The value `e` of an annotation. It is type checked here and is not evaluated here. -/
  | annot (e : C V Val)
  /-- The literals `true` and `false`. -/
  | lit (b : Bool)
  /-- An expression with no parts that reads no variable, such as another literal. -/
  | other
  /-- `!a`. -/
  | not (a : C V Val)
  /-- `a && b`. -/
  | and (a b : C V Val)
  /-- `a || b`. -/
  | or (a b : C V Val)
  /-- `if c { a } else { b }` and `c ? a : b`. -/
  | ifElse (c a b : C V Val)
  /-- `a` then `b`: two statements, or two operands evaluated in order. -/
  | seq (a b : C V Val)
  /-- An expression that evaluates `e` and computes a value from it. The value is not known, so as a condition it
  can be true or false, and it can panic. -/
  | value (e : C V Val)
  /-- An expression whose static type is the singleton `b`, so the type checker knows it evaluates to `b`. -/
  | known (b : Bool) (e : C V Val)
  /-- `x = e`, and the first assignment to a variable declared with no initializer. -/
  | assign (x : V) (e : C V Val)
  /-- A declaration of `x` with the initializer `e`, and the binding of a `foreach` variable or of the variable of
  a `from` clause. Each time it runs it makes a new variable. -/
  | declare (x : V) (e : C V Val)
  /-- `trap e`: a panic in `e` becomes an error value. -/
  | trap (e : C V Val)
  /-- `while e { b }`. `caps` are the variables that closures created in the loop refer to. -/
  | whileStmt (caps : V → Prop) (e b : C V Val)
  /-- `break`. -/
  | breakStmt
  /-- `continue`. -/
  | continueStmt
  /-- `return e`. -/
  | returnStmt (e : C V Val)
  /-- `panic e`. -/
  | panicStmt (e : C V Val)
  /-- A call, with `e` its arguments: a function or method call, `start`, `new`, a client action, or anything else
  that can run a closure. -/
  | call (e : C V Val)
  /-- A call of a function whose return type is `never`. It does not complete. -/
  | callNever (e : C V Val)
  /-- An anonymous function, or another body that runs later. `caps` are the variables of enclosing functions that
  the body refers to, and `L` the variables it declares, its parameters included. -/
  | lambda (caps L : V → Prop) (body : C V Val)
  /-- `check e`. -/
  | check (e : C V Val)
  /-- `b on fail { h }`. -/
  | onFail (b h : C V Val)

variable {V Val : Type} [DecidableEq V]

/-- `e` runs no code but operators on variables and literals, so it changes no variable. -/
def Inert : C V Val → Prop
  | .ref _ _ | .lit _ | .other | .isTest _ _ | .eqTest _ _ | .member _ _ _ | .memberOpt _ _ _ _ | .args _ _ => True
  | .not a | .value a | .known _ a | .trap a => Inert a
  | .and a b | .or a b | .seq a b => Inert a ∧ Inert b
  | .ifElse c a b => Inert c ∧ Inert a ∧ Inert b
  | _ => False

/-- `c` can run a declaration of `y`. The body of a closure does not run where the closure is created, and the value
of an annotation is not evaluated. -/
def Declares : C V Val → V → Prop
  | .declare x e, y => y = x ∨ Declares e y
  | .operand _ _ b, y | .lateOperand _ _ b, y => Declares b y
  | .not a, y | .value a, y | .known _ a, y | .trap a, y | .assign _ a, y | .returnStmt a, y | .panicStmt a, y
  | .call a, y | .callNever a, y | .check a, y => Declares a y
  | .and a b, y | .or a b, y | .seq a b, y | .onFail a b, y | .whileStmt _ a b, y => Declares a y ∨ Declares b y
  | .ifElse c a b, y => Declares c y ∨ Declares a y ∨ Declares b y
  | _, _ => False

/-- The runtime rules. -/
inductive Run (κ : Decl V Val) : C V Val → RS V Val → Exit → RS V Val → Prop where
  | skip (s : RS V Val) : Run κ .skip s .done s
  /-- A read of a value inside the static type of the reference. A variable with no value cannot be read. -/
  | refOk {s : RS V Val} {x : V} {T : Ty Val} {v : Val} (b : Bool) (hv : s.σ x = some v) (hT : T v) :
      Run κ (.ref x T) s (.ofBool b) s
  /-- A read of a value outside the static type of the reference. -/
  | refWrong {s : RS V Val} {x : V} {T : Ty Val} {v : Val} (hv : s.σ x = some v) (hT : ¬ T v) :
      Run κ (.ref x T) s .wrong s
  /-- A type test is true when the inherent type of the value is a subtype of the type. -/
  | isTrue {s : RS V Val} {x : V} {U : Ty Val} {v : Val} (hv : s.σ x = some v) (hU : κ.W.isT v U) :
      Run κ (.isTest x U) s .tt s
  | isFalse {s : RS V Val} {x : V} {U : Ty Val} {v : Val} (hv : s.σ x = some v) 
      (hU : ¬ κ.W.isT v U) : Run κ (.isTest x U) s .ff s
  | eqTrue {s : RS V Val} {x : V} {c v : Val} (hv : s.σ x = some v) (hc : κ.W.eqv v c) :
      Run κ (.eqTest x c) s .tt s
  /-- An immutable value is equal to itself at any time. For a mutable value the members decide. -/
  | eqFalse {s : RS V Val} {x : V} {c v : Val} (hv : s.σ x = some v) (hc : ¬ (κ.W.eqv v c ∧ κ.W.immut v)) :
      Run κ (.eqTest x c) s .ff s
  /-- The member has a value that the static type of the read has. -/
  | memberOk {s : RS V Val} {x : V} {K : Nat → Prop} {T : Ty Val} {v w : Val} {k : Nat} (b : Bool)
      (hv : s.σ x = some v) (hk : K k) (hw : (κ.W.cell v k).holds w) (hT : T w) :
      Run κ (.member x K T) s (.ofBool b) s
  | memberWrong {s : RS V Val} {x : V} {K : Nat → Prop} {T : Ty Val} {v w : Val} {k : Nat}
      (hv : s.σ x = some v) (hk : K k) (hw : (κ.W.cell v k).holds w) (hT : ¬ T w) :
      Run κ (.member x K T) s .wrong s
  /-- The member is not there: an index past the end of a list, or a field that is not set. A mutable member that
  need not be there can be missing at any time. -/
  | memberAbsent {s : RS V Val} {x : V} {K : Nat → Prop} {T : Ty Val} {v : Val} {k : Nat}
      (hv : s.σ x = some v) (hk : K k) (hw : (κ.W.cell v k).missing) : Run κ (.member x K T) s .panic s
  | optOk {s : RS V Val} {x : V} {K : Nat → Prop} {T : Ty Val} {d v w : Val} {k : Nat} (b : Bool)
      (hv : s.σ x = some v) (hk : K k) (hw : (κ.W.cell v k).holds w) (hT : T w) :
      Run κ (.memberOpt x K T d) s (.ofBool b) s
  | optWrong {s : RS V Val} {x : V} {K : Nat → Prop} {T : Ty Val} {d v w : Val} {k : Nat}
      (hv : s.σ x = some v) (hk : K k) (hw : (κ.W.cell v k).holds w) (hT : ¬ T w) :
      Run κ (.memberOpt x K T d) s .wrong s
  /-- The member is not there, and the read gives `d`. -/
  | optNil {s : RS V Val} {x : V} {K : Nat → Prop} {T : Ty Val} {d v : Val} {k : Nat} (b : Bool)
      (hv : s.σ x = some v) (hk : K k) (hw : (κ.W.cell v k).missing) (hT : T d) :
      Run κ (.memberOpt x K T d) s (.ofBool b) s
  | optNilWrong {s : RS V Val} {x : V} {K : Nat → Prop} {T : Ty Val} {d v : Val} {k : Nat}
      (hv : s.σ x = some v) (hk : K k) (hw : (κ.W.cell v k).missing) (hT : ¬ T d) :
      Run κ (.memberOpt x K T d) s .wrong s
  /-- Only a mutable member can be written. -/
  | writeOk {s : RS V Val} {x : V} {k : Nat} {v : Val} (hv : s.σ x = some v)
      (hw : (κ.W.cell v k).writable) : Run κ (.write x k) s .done s
  | writePanic {s : RS V Val} {x : V} {k : Nat} {v : Val} (hv : s.σ x = some v) :
      Run κ (.write x k) s .panic s
  | argsOk {s : RS V Val} {x : V} {A : Ty Val} {f a : Val} (b : Bool) (hv : s.σ x = some f) (ha : A a)
      (h : κ.W.accepts f a) : Run κ (.args x A) s (.ofBool b) s
  /-- The function gets an argument outside its parameter type. -/
  | argsWrong {s : RS V Val} {x : V} {A : Ty Val} {f a : Val} (hv : s.σ x = some f) (ha : A a)
      (h : ¬ κ.W.accepts f a) : Run κ (.args x A) s .wrong s
  | operandWrong {s : RS V Val} {x : V} {T : Ty Val} {b : C V Val} {v : Val} (hv : s.σ x = some v) (hT : ¬ T v) :
      Run κ (.operand x T b) s .wrong s
  | operandOk {s s' : RS V Val} {x : V} {T : Ty Val} {b : C V Val} {v : Val} (r b₀ : Bool) (hv : s.σ x = some v)
      (hT : T v) (h : Run κ b s (.ofBool b₀) s') : Run κ (.operand x T b) s (.ofBool r) s'
  | operandAbrupt {s s' : RS V Val} {x : V} {T : Ty Val} {b : C V Val} {t : Exit} (h : Run κ b s t s')
      (ht : t.abrupt = true) : Run κ (.operand x T b) s t s'
  /-- The operator gets another value than `x` had at its place in the source, or one outside the static type. -/
  | lateWrong {s s' : RS V Val} {x : V} {T : Ty Val} {b : C V Val} {v v' : Val} (b₀ : Bool) (hv : s.σ x = some v)
      (h : Run κ b s (.ofBool b₀) s') (hv' : s'.σ x = some v') (hT : v' ≠ v ∨ ¬ T v') :
      Run κ (.lateOperand x T b) s .wrong s'
  | lateOk {s s' : RS V Val} {x : V} {T : Ty Val} {b : C V Val} {v : Val} (r b₀ : Bool) (hv : s.σ x = some v)
      (h : Run κ b s (.ofBool b₀) s') (hv' : s'.σ x = some v) (hT : T v) :
      Run κ (.lateOperand x T b) s (.ofBool r) s'
  | lateAbrupt {s s' : RS V Val} {x : V} {T : Ty Val} {b : C V Val} {t : Exit} (h : Run κ b s t s')
      (ht : t.abrupt = true) : Run κ (.lateOperand x T b) s t s'
  | fieldWriteOk {s : RS V Val} {y : V} {k : Nat} {l : Bool} : Run κ (.fieldWrite y k l) s .done s
  /-- `self` is the same object whatever symbol names it. A second write to its final field, or a write to a field
  of an isolated object outside a `lock`, breaks the guarantee of the class. -/
  | fieldWriteWrong {s : RS V Val} {y : V} {k : Nat} {l : Bool} (hy : κ.orig y = κ.self)
      (hk : κ.finalField k ∨ (κ.isolated ∧ l = false)) : Run κ (.fieldWrite y k l) s .wrong s
  | annot (e : C V Val) (b : Bool) (s : RS V Val) : Run κ (.annot e) s (.ofBool b) s
  | lit (b : Bool) (s : RS V Val) : Run κ (.lit b) s (.ofBool b) s
  | other (b : Bool) (s : RS V Val) : Run κ .other s (.ofBool b) s
  | notVal {a : C V Val} {s s' : RS V Val} (b : Bool) (h : Run κ a s (.ofBool b) s') :
      Run κ (.not a) s (.ofBool (!b)) s'
  | notAbrupt {a : C V Val} {s s' : RS V Val} {t : Exit} (h : Run κ a s t s') (ht : t.abrupt = true) :
      Run κ (.not a) s t s'
  | andFalse {a b : C V Val} {s s' : RS V Val} (h : Run κ a s .ff s') : Run κ (.and a b) s .ff s'
  | andTrue {a b : C V Val} {s s₁ s₂ : RS V Val} {t : Exit} (h₁ : Run κ a s .tt s₁) (h₂ : Run κ b s₁ t s₂) :
      Run κ (.and a b) s t s₂
  | andAbrupt {a b : C V Val} {s s' : RS V Val} {t : Exit} (h : Run κ a s t s') (ht : t.abrupt = true) :
      Run κ (.and a b) s t s'
  | orTrue {a b : C V Val} {s s' : RS V Val} (h : Run κ a s .tt s') : Run κ (.or a b) s .tt s'
  | orFalse {a b : C V Val} {s s₁ s₂ : RS V Val} {t : Exit} (h₁ : Run κ a s .ff s₁) (h₂ : Run κ b s₁ t s₂) :
      Run κ (.or a b) s t s₂
  | orAbrupt {a b : C V Val} {s s' : RS V Val} {t : Exit} (h : Run κ a s t s') (ht : t.abrupt = true) :
      Run κ (.or a b) s t s'
  | ifTrue {c a b : C V Val} {s s₁ s₂ : RS V Val} {t : Exit} (h₁ : Run κ c s .tt s₁) (h₂ : Run κ a s₁ t s₂) :
      Run κ (.ifElse c a b) s t s₂
  | ifFalse {c a b : C V Val} {s s₁ s₂ : RS V Val} {t : Exit} (h₁ : Run κ c s .ff s₁) (h₂ : Run κ b s₁ t s₂) :
      Run κ (.ifElse c a b) s t s₂
  | ifAbrupt {c a b : C V Val} {s s' : RS V Val} {t : Exit} (h : Run κ c s t s') (ht : t.abrupt = true) :
      Run κ (.ifElse c a b) s t s'
  | seqNext {a b : C V Val} {s s₁ s₂ : RS V Val} {t₁ t : Exit} (h₁ : Run κ a s t₁ s₁) (ht : t₁.abrupt = false)
      (h₂ : Run κ b s₁ t s₂) : Run κ (.seq a b) s t s₂
  | seqAbrupt {a b : C V Val} {s s' : RS V Val} {t : Exit} (h : Run κ a s t s') (ht : t.abrupt = true) :
      Run κ (.seq a b) s t s'
  | valueVal {e : C V Val} {s s' : RS V Val} (b₀ b : Bool) (h : Run κ e s (.ofBool b₀) s') :
      Run κ (.value e) s (.ofBool b) s'
  | valuePanic {e : C V Val} {s s' : RS V Val} (b₀ : Bool) (h : Run κ e s (.ofBool b₀) s') :
      Run κ (.value e) s .panic s'
  | valueAbrupt {e : C V Val} {s s' : RS V Val} {t : Exit} (h : Run κ e s t s') (ht : t.abrupt = true) :
      Run κ (.value e) s t s'
  /-- Only the outcome the type checker knows. -/
  | knownVal {e : C V Val} {s s' : RS V Val} (b : Bool) (h : Run κ e s (.ofBool b) s') :
      Run κ (.known b e) s (.ofBool b) s'
  | knownAbrupt {e : C V Val} {s s' : RS V Val} {b : Bool} {t : Exit} (h : Run κ e s t s')
      (ht : t.abrupt = true) : Run κ (.known b e) s t s'
  /-- An assignment stores a value of the declared type. A stable variable is assigned only while it has no
  value. -/
  | assign {e : C V Val} {s s' : RS V Val} {x : V} {v : Val} (b : Bool) (h : Run κ e s (.ofBool b) s')
      (hD : κ.D x v) (hs : κ.stable x → s'.σ x = none) :
      Run κ (.assign x e) s .done ⟨upd s'.σ x (some v), s'.K⟩
  | assignAbrupt {e : C V Val} {s s' : RS V Val} {x : V} {t : Exit} (h : Run κ e s t s')
      (ht : t.abrupt = true) : Run κ (.assign x e) s t s'
  /-- A declaration makes a new variable, so it stores a value whatever the variable of an earlier run of the same
  declaration holds: the body of a loop declares its variables again in each iteration. A closure created before
  keeps the variable it captured. -/
  | declare {e : C V Val} {s s' : RS V Val} {x : V} {v : Val} (b : Bool) (h : Run κ e s (.ofBool b) s')
      (hD : κ.D x v) : Run κ (.declare x e) s .done ⟨upd s'.σ x (some v), s'.K⟩
  | declareAbrupt {e : C V Val} {s s' : RS V Val} {x : V} {t : Exit} (h : Run κ e s t s')
      (ht : t.abrupt = true) : Run κ (.declare x e) s t s'
  | trapVal {e : C V Val} {s s' : RS V Val} (b₀ b : Bool) (h : Run κ e s (.ofBool b₀) s') :
      Run κ (.trap e) s (.ofBool b) s'
  /-- The panic is caught where it happened: what ran before it stays done. -/
  | trapPanic {e : C V Val} {s s' : RS V Val} (b : Bool) (h : Run κ e s .panic s') :
      Run κ (.trap e) s (.ofBool b) s'
  | trapAbrupt {e : C V Val} {s s' : RS V Val} {t : Exit} (h : Run κ e s t s') (ht : t.abrupt = true)
      (hp : t ≠ .panic) : Run κ (.trap e) s t s'
  | whileFalse {caps : V → Prop} {e b : C V Val} {s s' : RS V Val} (h : Run κ e s .ff s') :
      Run κ (.whileStmt caps e b) s .done s'
  | whileBreak {caps : V → Prop} {e b : C V Val} {s s₁ s₂ : RS V Val} (h₁ : Run κ e s .tt s₁)
      (h₂ : Run κ b s₁ .brk s₂) : Run κ (.whileStmt caps e b) s .done s₂
  /-- One iteration that reaches the end of the body or a `continue`, then the loop again. -/
  | whileNext {caps : V → Prop} {e b : C V Val} {s s₁ s₂ s₃ : RS V Val} {t₁ t : Exit} (h₁ : Run κ e s .tt s₁)
      (h₂ : Run κ b s₁ t₁ s₂) (ht : t₁ = .done ∨ t₁ = .cont) (h₃ : Run κ (.whileStmt caps e b) s₂ t s₃) :
      Run κ (.whileStmt caps e b) s t s₃
  | whileCondLeaves {caps : V → Prop} {e b : C V Val} {s s' : RS V Val} {t : Exit} (h : Run κ e s t s')
      (ht : t.leaves = true) : Run κ (.whileStmt caps e b) s t s'
  | whileBodyLeaves {caps : V → Prop} {e b : C V Val} {s s₁ s₂ : RS V Val} {t : Exit} (h₁ : Run κ e s .tt s₁)
      (h₂ : Run κ b s₁ t s₂) (ht : t.leaves = true) : Run κ (.whileStmt caps e b) s t s₂
  | breakStmt (s : RS V Val) : Run κ .breakStmt s .brk s
  | continueStmt (s : RS V Val) : Run κ .continueStmt s .cont s
  | returnStmt {e : C V Val} {s s' : RS V Val} {t : Exit} (h : Run κ e s t s') (ht : t.abrupt = false) :
      Run κ (.returnStmt e) s .ret s'
  | returnAbrupt {e : C V Val} {s s' : RS V Val} {t : Exit} (h : Run κ e s t s') (ht : t.abrupt = true) :
      Run κ (.returnStmt e) s t s'
  | panicStmt {e : C V Val} {s s' : RS V Val} {t : Exit} (h : Run κ e s t s') (ht : t.abrupt = false) :
      Run κ (.panicStmt e) s .panic s'
  | panicAbrupt {e : C V Val} {s s' : RS V Val} {t : Exit} (h : Run κ e s t s') (ht : t.abrupt = true) :
      Run κ (.panicStmt e) s t s'
  /-- A call runs code that is not known. It may run any closure created so far, so it may assign any captured
  variable that is not stable, with a value of its declared type. It changes no other variable. -/
  | call {e : C V Val} {s s' : RS V Val} {σ : Store V Val} (b₀ b : Bool) (h : Run κ e s (.ofBool b₀) s')
      (hk : ∀ x, (s'.K x ∧ ¬ κ.stable x) ∨ σ x = s'.σ x) (hD : ∀ x v, σ x = some v → σ x = s'.σ x ∨ κ.D x v) :
      Run κ (.call e) s (.ofBool b) ⟨σ, s'.K⟩
  | callPanic {e : C V Val} {s s' : RS V Val} {σ : Store V Val} (b₀ : Bool) (h : Run κ e s (.ofBool b₀) s')
      (hk : ∀ x, (s'.K x ∧ ¬ κ.stable x) ∨ σ x = s'.σ x) (hD : ∀ x v, σ x = some v → σ x = s'.σ x ∨ κ.D x v) :
      Run κ (.call e) s .panic ⟨σ, s'.K⟩
  | callAbrupt {e : C V Val} {s s' : RS V Val} {t : Exit} (h : Run κ e s t s') (ht : t.abrupt = true) :
      Run κ (.call e) s t s'
  /-- A call of a function that returns `never` can only panic. -/
  | callNever {e : C V Val} {s s' : RS V Val} {σ : Store V Val} (b₀ : Bool) (h : Run κ e s (.ofBool b₀) s')
      (hk : ∀ x, (s'.K x ∧ ¬ κ.stable x) ∨ σ x = s'.σ x) (hD : ∀ x v, σ x = some v → σ x = s'.σ x ∨ κ.D x v) :
      Run κ (.callNever e) s .panic ⟨σ, s'.K⟩
  | callNeverAbrupt {e : C V Val} {s s' : RS V Val} {t : Exit} (h : Run κ e s t s') (ht : t.abrupt = true) :
      Run κ (.callNever e) s t s'
  /-- Creating a closure changes no variable. From here on its captured variables can be assigned by a call. -/
  | lambda (caps L : V → Prop) (body : C V Val) (b : Bool) (s : RS V Val) :
      Run κ (.lambda caps L body) s (.ofBool b) ⟨s.σ, fun x => s.K x ∨ caps x⟩
  | checkVal {e : C V Val} {s s' : RS V Val} (b : Bool) (h : Run κ e s (.ofBool b) s') :
      Run κ (.check e) s (.ofBool b) s'
  | checkFail {e : C V Val} {s s' : RS V Val} (b : Bool) (h : Run κ e s (.ofBool b) s') :
      Run κ (.check e) s .fail s'
  | checkAbrupt {e : C V Val} {s s' : RS V Val} {t : Exit} (h : Run κ e s t s') (ht : t.abrupt = true) :
      Run κ (.check e) s t s'
  | onFailPass {b h : C V Val} {s s' : RS V Val} {t : Exit} (h₁ : Run κ b s t s') (ht : t ≠ .fail) :
      Run κ (.onFail b h) s t s'
  | onFailHandle {b h : C V Val} {s s₁ s₂ : RS V Val} {t : Exit} (h₁ : Run κ b s .fail s₁)
      (h₂ : Run κ h s₁ t s₂) : Run κ (.onFail b h) s t s₂

/-- `S` at the exits of an expression that completes, the unreachable state elsewhere. -/
def valAt (S : St V Val) : Exit → St V Val
  | .tt | .ff => S
  | _ => bot

/-- The exits of a part that also leave the construct around it. -/
def abr (A : Exit → St V Val) (t : Exit) : St V Val := if t.abrupt then A t else bot

/-- The state after an expression evaluated for its value: both outcomes merged. -/
def valueN (A : Exit → St V Val) : St V Val := A .tt ⊔ A .ff

/-- The state after a part that completed, as an expression or as a statement. -/
def normal (A : Exit → St V Val) : St V Val := A .tt ⊔ A .ff ⊔ A .done

/-- The static rules: the static state at each exit of a construct.

The rules for the type test, `!`, `&&`, `||`, `if-else`, a sequence and assignment are those of section 7.12 of
the language specification. The specification has no rule of its own for the rest, and says only that a narrowing
ends where the variable may have been assigned. The rules here for a known condition, the exit of a loop, a
call, a closure, `check` and `on fail` extend it: each says where a variable may have been assigned, or which
path cannot be taken. -/
def Nx (κ : Decl V Val) : C V Val → St V Val → Exit → St V Val
  | .skip, S, t => if t = .done then S else bot
  | .ref _ _, S, t => valAt S t
  | .isTest x U, S, t =>
    match t with
    | .tt => narrowT x U S
    | .ff => narrowF κ x U S
    | _ => bot
  | .eqTest x c, S, t =>
    match t with
    | .tt => narrowEq κ x c S
    | .ff => narrowF κ x (fun v => v = c ∧ κ.W.immut v) S
    | _ => bot
  | .member _ _ _, S, t => if t = .tt ∨ t = .ff ∨ t = .panic then S else bot
  | .memberOpt _ _ _ _, S, t => valAt S t
  | .write _ _, S, t => if t = .done ∨ t = .panic then S else bot
  | .args _ _, S, t => valAt S t
  | .operand _ _ b, S, t => abr (Nx κ b S) t ⊔ (if t = .tt ∨ t = .ff then valueN (Nx κ b S) else bot)
  | .lateOperand _ _ b, S, t => abr (Nx κ b S) t ⊔ (if t = .tt ∨ t = .ff then valueN (Nx κ b S) else bot)
  | .fieldWrite _ _ _, S, t => if t = .done then S else bot
  | .annot _, S, t => valAt S t
  | .lit b, S, t => if t = .ofBool b then S else bot
  | .other, S, t => valAt S t
  | .not a, S, t =>
    match t with
    | .tt => Nx κ a S .ff
    | .ff => Nx κ a S .tt
    | t => Nx κ a S t
  | .and a b, S, t =>
    match t with
    | .tt => Nx κ b (Nx κ a S .tt) .tt
    | t => Nx κ a S t ⊔ Nx κ b (Nx κ a S .tt) t
  | .or a b, S, t =>
    match t with
    | .ff => Nx κ b (Nx κ a S .ff) .ff
    | t => Nx κ a S t ⊔ Nx κ b (Nx κ a S .ff) t
  | .ifElse c a b, S, t => abr (Nx κ c S) t ⊔ (Nx κ a (Nx κ c S .tt) t ⊔ Nx κ b (Nx κ c S .ff) t)
  | .seq a b, S, t => abr (Nx κ a S) t ⊔ Nx κ b (normal (Nx κ a S)) t
  | .value e, S, t =>
    abr (Nx κ e S) t ⊔ (if t = .tt ∨ t = .ff ∨ t = .panic then valueN (Nx κ e S) else bot)
  | .known b e, S, t => if t = .ofBool (!b) then bot else Nx κ e S t
  | .assign x e, S, t => abr (Nx κ e S) t ⊔ (if t = .done then setD κ x (valueN (Nx κ e S)) else bot)
  | .declare x e, S, t => abr (Nx κ e S) t ⊔ (if t = .done then setD κ x (valueN (Nx κ e S)) else bot)
  | .trap e, S, t =>
    match t with
    | .tt | .ff => valueN (Nx κ e S) ⊔ Nx κ e S .panic
    | .panic => bot
    | t => Nx κ e S t
  | .whileStmt caps e b, S, t =>
    match t with
    | .done =>
      withAsg S.asg (Nx κ e (clearAsg (addCaps caps S)) .ff ⊔
        Nx κ b (Nx κ e (clearAsg (addCaps caps S)) .tt) .brk ⊔
        Nx κ b (Nx κ e (clearAsg (addCaps caps S)) .tt) .done)
    | .ret | .fail | .panic | .wrong =>
      withAsg S.asg (Nx κ e (clearAsg (addCaps caps S)) t ⊔
        Nx κ b (Nx κ e (clearAsg (addCaps caps S)) .tt) t)
    | _ => bot
  | .breakStmt, S, t => if t = .brk then S else bot
  | .continueStmt, S, t => if t = .cont then S else bot
  | .returnStmt e, S, t => abr (Nx κ e S) t ⊔ (if t = .ret then normal (Nx κ e S) else bot)
  | .panicStmt e, S, t => abr (Nx κ e S) t ⊔ (if t = .panic then normal (Nx κ e S) else bot)
  | .call e, S, t =>
    abr (Nx κ e S) t ⊔ (if t = .tt ∨ t = .ff ∨ t = .panic then valueN (Nx κ e S) else bot)
  | .callNever e, S, t => abr (Nx κ e S) t ⊔ (if t = .panic then valueN (Nx κ e S) else bot)
  | .lambda caps _ _, S, t => valAt (addCaps caps S) t
  | .check e, S, t =>
    match t with
    | .fail => Nx κ e S .fail ⊔ valueN (Nx κ e S)
    | t => Nx κ e S t
  | .onFail b h, S, t => (if t = .fail then bot else Nx κ b S t) ⊔ Nx κ h (Nx κ b S .fail) t

/-- What the compiler enforces. Each reference has a static type that contains the type narrowing gives the
variable there. For a loop, the rule of the specification: an assignment to a variable narrowed outside the loop
does not reach the end of the loop body or a `continue`.

A type test needs a type that can be written, and a constant is immutable. A write is rejected when no value of the
narrowed type can take it. An operand may be read late only if no later operand can assign it. A read that gives nil
for a missing member has nil in its type when a value of the narrowed type can lack the member. -/
def Checked (κ : Decl V Val) : C V Val → St V Val → Prop
  | .skip, _ => True
  | .ref x T, S => ∀ v, S.eff κ x v → T v
  | .isTest _ U, _ => κ.W.Written U
  | .eqTest _ c, _ => κ.W.immut c
  | .member x K T, S => ∀ w, κ.W.memTy (S.eff κ x) K w → T w
  | .memberOpt x K T d, S =>
    (∀ w, κ.W.memTy (S.eff κ x) K w → T w) ∧ ((∃ v k, S.eff κ x v ∧ K k ∧ (κ.W.cell v k).missing) → T d)
  | .write x k, S => (∃ v, S.eff κ x v) → ∃ v, S.eff κ x v ∧ (κ.W.cell v k).writable
  | .args x A, S => ∀ f a, S.eff κ x f → A a → κ.W.accepts f a
  | .operand x T b, S => (∀ v, S.eff κ x v → T v) ∧ Checked κ b S
  | .lateOperand x T b, S =>
    (∀ v, S.eff κ x v → T v) ∧ ((κ.stable x ∧ ¬ Declares b x) ∨ Inert b) ∧ Checked κ b S
  | .fieldWrite y k l, _ => κ.isSelf y → ¬ κ.finalField k ∧ (κ.isolated → l = true)
  | .annot e, S => Checked κ e S
  | .lit _, _ => True
  | .other, _ => True
  | .not a, S => Checked κ a S
  | .and a b, S => Checked κ a S ∧ Checked κ b (Nx κ a S .tt)
  | .or a b, S => Checked κ a S ∧ Checked κ b (Nx κ a S .ff)
  | .ifElse c a b, S => Checked κ c S ∧ Checked κ a (Nx κ c S .tt) ∧ Checked κ b (Nx κ c S .ff)
  | .seq a b, S => Checked κ a S ∧ Checked κ b (normal (Nx κ a S))
  | .value e, S => Checked κ e S
  | .known _ e, S => Checked κ e S
  | .assign _ e, S => Checked κ e S
  | .declare _ e, S => Checked κ e S
  | .trap e, S => Checked κ e S
  | .whileStmt caps e b, S =>
    Checked κ e (clearAsg (addCaps caps S)) ∧ Checked κ b (Nx κ e (clearAsg (addCaps caps S)) .tt) ∧
      loopOk κ (clearAsg (addCaps caps S)) (Nx κ b (Nx κ e (clearAsg (addCaps caps S)) .tt) .done) ∧
      loopOk κ (clearAsg (addCaps caps S)) (Nx κ b (Nx κ e (clearAsg (addCaps caps S)) .tt) .cont)
  | .breakStmt, _ => True
  | .continueStmt, _ => True
  | .returnStmt e, S => Checked κ e S
  | .panicStmt e, S => Checked κ e S
  | .call e, S => Checked κ e S
  | .callNever e, S => Checked κ e S
  | .lambda _ L body, S => Checked κ body (bodyStart κ L S)
  | .check e, S => Checked κ e S
  | .onFail b h, S => Checked κ b S ∧ Checked κ h (Nx κ b S .fail)

end TN
