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

/-!
# Values, types, stores and static states

A type is a set of values. A value has members, and each member is a cell: it is either fixed for good, or open and
then only its inherent type is fixed. An open member of a list that can grow, of a map, or of an optional field need
not be there. What `v is U`, `v == c`, a member read, a member write and a call do is defined
from the cells (`World`), so that membership in a type is a consequence of them and not an assumption.

A store gives each variable its value, or nothing when it has none yet. A static state gives each variable the
type narrowing has for it, and the set of variables that a closure may have captured.
-/

namespace TN

/-- A type: a set of values. -/
abbrev Ty (Val : Type) : Type := Val → Prop

/-- How a construct is left. An expression completes with `tt` or `ff`, a statement with `done`. -/
inductive Exit where
  /-- An expression completed. As a condition, it evaluated to true. -/
  | tt
  /-- An expression completed. As a condition, it evaluated to false. -/
  | ff
  /-- A statement completed. -/
  | done
  /-- `break`. -/
  | brk
  /-- `continue`. -/
  | cont
  /-- `return`. -/
  | ret
  /-- A failed `check`. -/
  | fail
  /-- A panic. -/
  | panic
  /-- A variable reference read a value outside the static type the reference has. Soundness is that no run
  leaves this way. -/
  | wrong
  deriving DecidableEq, Repr

/-- A member of a value. -/
inductive Cell (Val : Type) where
  /-- The value has no such member. -/
  | absent
  /-- An immutable member: it is `w` as long as the value exists. -/
  | ro (w : Val)
  /-- A mutable member: it may hold any value of `T` at any time. `T` is its inherent type and never changes. -/
  | rw (T : Ty Val)
  /-- A mutable member that need not be there: a member of a list past its fixed ones, a member of a map, an optional
  field. It may hold any value of `T` at any time, and at any time it may be missing. So neither the length of such a
  list nor the keys of such a mapping are part of its inherent type. -/
  | opt (T : Ty Val)

namespace Cell

variable {Val : Type}

/-- `w` can be read from the member at some time. -/
def holds : Cell Val → Val → Prop
  | absent, _ => False
  | ro w, v => v = w
  | rw T, v => T v
  | opt T, v => T v

/-- A read can find no member. -/
def missing : Cell Val → Prop
  | absent | opt _ => True
  | _ => False

/-- A write can succeed. -/
def writable : Cell Val → Prop
  | rw _ | opt _ => True
  | _ => False

/-- The cell `a` is within the cell `b`. An immutable member is within another only if it is the same value. A
mutable member holds what its inherent type allows. A member that must be there is within one that need not be, and
not the other way round: a list that can grow is not within a list of a fixed length, whatever its length is now. -/
def within : Cell Val → Cell Val → Prop
  | absent, absent => True
  | absent, opt _ => True
  | ro w, ro w' => w = w'
  | ro w, rw T => T w
  | ro w, opt T => T w
  | rw T, rw T' => ∀ v, T v → T' v
  | rw T, opt T' => ∀ v, T v → T' v
  | opt T, opt T' => ∀ v, T v → T' v
  | _, _ => False

theorem within_refl (c : Cell Val) : within c c := by
  cases c <;> simp [within]

theorem within_trans {a b c : Cell Val} (h₁ : within a b) (h₂ : within b c) : within a c := by
  cases a <;> cases b <;> cases c <;> simp_all [within]

end Cell

/-- What the runtime knows of the values. Members are numbered: a number is an index of a list, or stands for the
name of a field. -/
structure World (Val : Type) where
  /-- The basic type: list, mapping, error, function, int and so on. -/
  kind : Val → Nat
  /-- A value with no members, such as an int or a function. -/
  simple : Val → Prop
  /-- The members. Those of an error are the fields of its detail. -/
  cell : Val → Nat → Cell Val
  /-- The type the constructor of the value was given for a member. Only `is` could look at it, and must not. -/
  built : Val → Nat → Ty Val
  /-- The value belongs to `readonly`. -/
  immut : Val → Prop
  immut_cell : ∀ v k, immut v → ¬ (cell v k).writable
  /-- The arguments a function value accepts. -/
  accepts : Val → Ty Val
  /-- `v == c` can be true. It compares the members `v` has at that time. -/
  eqv : Val → Val → Prop
  eqv_refl : ∀ v, eqv v v
  eqv_kind : ∀ v c, eqv v c → kind v = kind c
  /-- An immutable value has no identity of its own, so two that are equal are the same value. -/
  eqv_immut : ∀ v c, eqv v c → immut v → immut c → v = c

namespace World

variable {Val : Type}

/-- `v'` is in the inherent type of `v`. The inherent type of an immutable member is the singleton type of its
value, not the type it was constructed with. -/
def Within (W : World Val) (v' v : Val) : Prop :=
  W.kind v' = W.kind v ∧ (W.simple v → v' = v) ∧ ∀ k, Cell.within (W.cell v' k) (W.cell v k)

theorem within_refl (W : World Val) (v : Val) : W.Within v v :=
  ⟨rfl, fun _ => rfl, fun _ => Cell.within_refl _⟩

/-- `v is U`: the inherent type of `v` is a subtype of `U`. -/
def isT (W : World Val) (v : Val) (U : Ty Val) : Prop := ∀ v', W.Within v' v → U v'

/-- `U` can be written as a type descriptor: with a value it has everything in the inherent type of that value. A
narrowed type need not be one: `(int|string)[] - int[]` has the mutable lists of `int|string` but not every list
in their inherent type. -/
def Written (W : World Val) (U : Ty Val) : Prop := ∀ v v', U v → W.Within v' v → U v'

/-- For a type that can be written, the test decides membership. -/
theorem isT_iff (W : World Val) {U : Ty Val} (hU : W.Written U) (v : Val) : W.isT v U ↔ U v :=
  ⟨fun h => h v (W.within_refl v), fun h v' hv => hU v v' h hv⟩

/-- The type of the members of a value of `T` at the keys `K`. -/
def memTy (W : World Val) (T : Ty Val) (K : Nat → Prop) : Ty Val :=
  fun w => ∃ v k, T v ∧ K k ∧ (W.cell v k).holds w

end World

namespace Exit

/-- The exit of a condition that evaluated to `b`. -/
def ofBool : Bool → Exit
  | true => tt
  | false => ff

/-- Every exit but completion. -/
def abrupt : Exit → Bool
  | tt | ff | done => false
  | _ => true

/-- The exits that leave an enclosing loop as they are. -/
def leaves : Exit → Bool
  | ret | fail | panic | wrong => true
  | _ => false

end Exit

/-- The declarations of a function: the declared type of each variable, and what the compiler knows of each
declaration. With them, the values (`W`) and the read-only difference of the
language specification, written `T −ro U` there. The specification defines it by cases on the uniform types.
The model takes it as given, with the two facts the specification states about it. -/
structure Decl (V Val : Type) where
  /-- The values. -/
  W : World Val
  /-- The declared type. -/
  D : V → Ty Val
  /-- Parameters and `final` variables. -/
  fin : V → Prop
  /-- The program has an assignment to the variable other than its initializer. -/
  reassigned : V → Prop
  /-- The variable a symbol stands for. Narrowing gives a variable a new symbol. -/
  orig : V → V
  /-- `self`, in a method. -/
  self : V
  /-- The `final` fields of the class. -/
  finalField : Nat → Prop
  /-- The class is isolated: its mutable fields are used only in a `lock`. -/
  isolated : Prop
  /-- The read-only difference `T −ro U`. -/
  rodiff : Ty Val → Ty Val → Ty Val
  /-- "If a value x belongs to T but does not belong to S, then x belongs to T −ro S." -/
  rodiff_has : ∀ (T U : Ty Val) (v : Val), T v → ¬ U v → rodiff T U v
  /-- The read-only difference is a subtype of `T`. -/
  rodiff_sub : ∀ (T U : Ty Val) (v : Val), rodiff T U v → T v

/-- The variables that are never assigned once they have a value: parameters, `final` variables, and variables the
program assigns nowhere but in their initializer. -/
def Decl.stable {V Val : Type} (κ : Decl V Val) (x : V) : Prop := κ.fin x ∨ ¬ κ.reassigned x

/-- The symbol `y` is `self`, narrowed or not. -/
def Decl.isSelf {V Val : Type} (κ : Decl V Val) (y : V) : Prop := κ.orig y = κ.self

/-- A store: the value of each variable, if it has one. -/
abbrev Store (V Val : Type) : Type := V → Option Val

/-- The runtime state: the store, and the variables captured by a closure created so far. -/
structure RS (V Val : Type) where
  /-- The store. -/
  σ : Store V Val
  /-- The variables that some closure created so far refers to. -/
  K : V → Prop

/-- The static state at a program point. -/
structure St (V Val : Type) where
  /-- The narrowed type of each variable. -/
  nar : V → Ty Val
  /-- The variables that a closure created on some path to this point may refer to. -/
  cap : V → Prop
  /-- The variables that may have been assigned on some path to this point, counted from the start of the
  function or of the innermost enclosing loop. -/
  asg : V → Prop

variable {V Val : Type}

/-- `f` with the value at `x` replaced. -/
def upd [DecidableEq V] {α : Type} (f : V → α) (x : V) (a : α) : V → α := fun y => if y = x then a else f y

@[simp] theorem upd_same [DecidableEq V] {α : Type} (f : V → α) (x : V) (a : α) : upd f x a x = a := by
  simp [upd]

theorem upd_other [DecidableEq V] {α : Type} (f : V → α) {x y : V} (a : α) (h : y ≠ x) : upd f x a y = f y := by
  simp [upd, h]

/-- Every value in a store belongs to the declared type of its variable. -/
def InD (κ : Decl V Val) (σ : Store V Val) : Prop := ∀ x v, σ x = some v → κ.D x v

namespace St

/-- The type a reference to `x` has: its narrowed type, widened to the declared type when a closure may
assign `x`. A stable variable is never widened, because nothing assigns it. -/
def eff (κ : Decl V Val) (S : St V Val) (x : V) : Ty Val :=
  fun v => S.nar x v ∨ (S.cap x ∧ ¬ κ.stable x ∧ κ.D x v)

/-- The state of a point no run reaches: every type is `never`. -/
def bot : St V Val := ⟨fun _ _ => False, fun _ => False, fun _ => False⟩

/-- The state where two paths merge: the union of the types. -/
def join (S T : St V Val) : St V Val :=
  ⟨fun x v => S.nar x v ∨ T.nar x v, fun x => S.cap x ∨ T.cap x, fun x => S.asg x ∨ T.asg x⟩

@[inherit_doc] infixl:65 " ⊔ " => join

/-- `S` is at least as narrow as `T`. -/
def le (κ : Decl V Val) (S T : St V Val) : Prop :=
  (∀ x, S.cap x → T.cap x) ∧ ∀ x v, S.eff κ x v → T.eff κ x v

/-- The true outcome of `x is U`. -/
def narrowT [DecidableEq V] (x : V) (U : Ty Val) (S : St V Val) : St V Val :=
  { S with nar := upd S.nar x (fun v => S.nar x v ∧ U v) }

/-- The false outcome of `x is U`: the read-only difference. -/
def narrowF [DecidableEq V] (κ : Decl V Val) (x : V) (U : Ty Val) (S : St V Val) : St V Val :=
  { S with nar := upd S.nar x (κ.rodiff (S.nar x) U) }

/-- The true outcome of `x == c`: `x` is `c`, or a mutable value of the same basic type, which can have equal members
without belonging to the type of `c`. -/
def narrowEq [DecidableEq V] (κ : Decl V Val) (x : V) (c : Val) (S : St V Val) : St V Val :=
  { S with nar := upd S.nar x (fun v => S.nar x v ∧ (v = c ∨ (¬ κ.W.immut v ∧ κ.W.kind v = κ.W.kind c))) }

/-- After an assignment to `x`: its declared type. -/
def setD [DecidableEq V] (κ : Decl V Val) (x : V) (S : St V Val) : St V Val :=
  { S with nar := upd S.nar x (κ.D x), asg := fun y => S.asg y ∨ y = x }

/-- The state a loop is checked from: no variable is assigned within the loop yet. -/
def clearAsg (S : St V Val) : St V Val := { S with asg := fun _ => False }

/-- The state after a loop: the variables assigned before it count as assigned again. -/
def withAsg (a : V → Prop) (S : St V Val) : St V Val := { S with asg := fun x => S.asg x ∨ a x }

/-- The loop rule of the specification, for the state `E` at the end of the loop body or at a `continue`, and
the state `S` the loop is checked from: a variable that may have been assigned within the loop is not narrowed
at the top of the loop, where a captured variable that is not stable counts as not narrowed. With it, the rule for closures: one created in the loop is known at the top. -/
def loopOk (κ : Decl V Val) (S E : St V Val) : Prop :=
  (∀ x, E.cap x → S.cap x) ∧ ∀ x, E.asg x → ∀ v, κ.D x v → S.eff κ x v

/-- After a closure that refers to the variables `c` is created. -/
def addCaps (c : V → Prop) (S : St V Val) : St V Val :=
  { S with cap := fun x => S.cap x ∨ c x }

/-- The state a closure body starts from, when the closure is created at `S` and `L` are the variables the body
declares, its parameters included. A stable variable of an enclosing function keeps its type. Every other
variable has its declared type, and those of enclosing functions count as captured for the whole body. -/
def bodyStart (κ : Decl V Val) (L : V → Prop) (S : St V Val) : St V Val :=
  ⟨fun x v => (κ.stable x ∧ ¬ L x ∧ S.eff κ x v) ∨ ((¬ κ.stable x ∨ L x) ∧ κ.D x v), fun x => ¬ L x, fun _ => False⟩

theorem le_refl (κ : Decl V Val) (S : St V Val) : le κ S S := ⟨fun _ h => h, fun _ _ h => h⟩

theorem le_trans {κ : Decl V Val} {S T U : St V Val} (h₁ : le κ S T) (h₂ : le κ T U) : le κ S U :=
  ⟨fun x h => h₂.1 x (h₁.1 x h), fun x v h => h₂.2 x v (h₁.2 x v h)⟩

theorem le_join_left (κ : Decl V Val) (S T : St V Val) : le κ S (S ⊔ T) :=
  ⟨fun _ h => Or.inl h, fun _ _ h => h.elim (fun h => Or.inl (Or.inl h)) (fun h => Or.inr ⟨Or.inl h.1, h.2⟩)⟩

theorem le_join_right (κ : Decl V Val) (S T : St V Val) : le κ T (S ⊔ T) :=
  ⟨fun _ h => Or.inr h, fun _ _ h => h.elim (fun h => Or.inl (Or.inr h)) (fun h => Or.inr ⟨Or.inr h.1, h.2⟩)⟩

theorem le_addCaps (κ : Decl V Val) (c : V → Prop) (S : St V Val) : le κ S (addCaps c S) := by
  refine ⟨fun _ h => Or.inl h, fun x v h => ?_⟩
  unfold eff addCaps at *
  rcases h with h | h
  · exact Or.inl h
  · exact Or.inr ⟨Or.inl h.1, h.2⟩

theorem addCaps_idem (c : V → Prop) (S : St V Val) : addCaps c (addCaps c S) = addCaps c S := by
  simp only [addCaps]
  congr 1
  funext x
  exact propext ⟨fun h => h.elim id Or.inr, Or.inl⟩

theorem loopStart_idem (c : V → Prop) (S : St V Val) :
    clearAsg (addCaps c (clearAsg (addCaps c S))) = clearAsg (addCaps c S) := by
  simp only [addCaps, clearAsg]
  congr 1
  funext x
  exact propext ⟨fun h => h.elim id Or.inr, Or.inl⟩

/-- `R` follows `S` on some path: a variable not assigned on the way is at least as narrow as it was. This is
the specification's rule that narrowing lasts until a possible assignment, and that a construct with no rule of
its own leaves the type as it was. -/
def Fr (S R : St V Val) : Prop := ∀ x v, R.nar x v → (R.asg x ∨ S.nar x v) ∧ (S.asg x → R.asg x)

theorem Fr.refl (S : St V Val) : Fr S S := fun _ _ h => ⟨Or.inr h, id⟩

theorem Fr.trans {S A R : St V Val} (h₁ : Fr S A) (h₂ : Fr A R) : Fr S R := by
  intro x v hr
  obtain ⟨h, hm⟩ := h₂ x v hr
  rcases h with h | h
  · exact ⟨Or.inl h, fun _ => h⟩
  · obtain ⟨h', hm'⟩ := h₁ x v h
    exact ⟨h'.elim (fun h' => Or.inl (hm h')) Or.inr, fun hs => hm (hm' hs)⟩

theorem Fr.bot (S : St V Val) : Fr S bot := fun _ _ h => h.elim

theorem Fr.join {S A B : St V Val} (h₁ : Fr S A) (h₂ : Fr S B) : Fr S (A ⊔ B) := by
  intro x v hr
  rcases hr with hr | hr
  · obtain ⟨h, hm⟩ := h₁ x v hr
    exact ⟨h.elim (fun h => Or.inl (Or.inl h)) Or.inr, fun hs => Or.inl (hm hs)⟩
  · obtain ⟨h, hm⟩ := h₂ x v hr
    exact ⟨h.elim (fun h => Or.inl (Or.inr h)) Or.inr, fun hs => Or.inr (hm hs)⟩

end St

/-- The store and the static state agree: every captured variable is known as captured, and the type of each
variable has its value. A variable with no value yet is not narrowed: its type has every value of the declared
type, so whatever is assigned to it later is covered. -/
def Agree (κ : Decl V Val) (s : RS V Val) (S : St V Val) : Prop :=
  (∀ x, s.K x → S.cap x) ∧ ∀ x v, κ.D x v → (s.σ x = some v ∨ s.σ x = none) → S.eff κ x v

theorem Agree.mono {κ : Decl V Val} {s : RS V Val} {S T : St V Val} (h : Agree κ s S) (hle : St.le κ S T) :
    Agree κ s T :=
  ⟨fun x hx => hle.1 x (h.1 x hx), fun x v hd hv => hle.2 x v (h.2 x v hd hv)⟩

/-- The loop rule lets a run go back to the top of the loop: the store at the end of the body agrees with the
state the loop was checked from. -/
theorem Agree.back {κ : Decl V Val} {s : RS V Val} {S E : St V Val} (h : Agree κ s E) (hf : St.Fr S E)
    (hok : St.loopOk κ S E) : Agree κ s S := by
  refine ⟨fun x hx => hok.1 x (h.1 x hx), fun x v hd hv => ?_⟩
  rcases h.2 x v hd hv with h0 | h0
  · rcases (hf x v h0).1 with h1 | h1
    · exact hok.2 x h1 v hd
    · exact Or.inl h1
  · exact Or.inr ⟨hok.1 x h0.1, h0.2⟩

/-- Agreement does not depend on the set of assigned variables. -/
theorem Agree.of_eq {κ : Decl V Val} {s : RS V Val} {S T : St V Val} (h : Agree κ s S) (hn : S.nar = T.nar)
    (hc : S.cap = T.cap) : Agree κ s T := by
  unfold Agree St.eff at *
  rw [← hn, ← hc]
  exact h

theorem Agree.clearAsg {κ : Decl V Val} {s : RS V Val} {S : St V Val} (h : Agree κ s S) :
    Agree κ s (St.clearAsg S) := h.of_eq rfl rfl

theorem Agree.withAsg {κ : Decl V Val} {s : RS V Val} {S : St V Val} (h : Agree κ s S) (a : V → Prop) :
    Agree κ s (St.withAsg a S) := h.of_eq rfl rfl

theorem Agree.join_left {κ : Decl V Val} {s : RS V Val} {S : St V Val} (h : Agree κ s S) (T : St V Val) :
    Agree κ s (S ⊔ T) := h.mono (St.le_join_left κ S T)

theorem Agree.join_right {κ : Decl V Val} {s : RS V Val} {T : St V Val} (h : Agree κ s T) (S : St V Val) :
    Agree κ s (S ⊔ T) := h.mono (St.le_join_right κ S T)

end TN
