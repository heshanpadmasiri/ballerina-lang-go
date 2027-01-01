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

import TypeNarrowing.Exact
import TypeNarrowing.Member
import TypeNarrowing.Derived

/-!
# What the runtime model had wrong

Each section is about one thing the runtime rules said that a Ballerina program does not do, found by running programs
against the rules. The theorems state what is right, on a program that shows the difference. `mutation_test.py` puts
the wrong rule of each back.
-/

namespace TN.Found

open St

inductive Val where
  | int
  | str
  | nil
  /-- `int[] a = [..]`: a list that can grow. Its inherent type is `int[]` whatever its length is. -/
  | grow
  /-- `[int] a = [1]`: a list of a fixed length. -/
  | tuple
  deriving DecidableEq

def isInt : Ty Val := fun v => v = .int
def isStr : Ty Val := fun v => v = .str
def intStr : Ty Val := fun v => v = .int ∨ v = .str

def kindOf : Val → Nat
  | .int => 0
  | .str => 1
  | .nil => 2
  | .grow | .tuple => 3

/-- Every member of `grow` is mutable and may be missing. -/
def cellOf : Val → Nat → Cell Val
  | .grow, _ => .opt isInt
  | .tuple, 0 => .rw isInt
  | _, _ => .absent

def W : World Val where
  kind := kindOf
  simple v := kindOf v ≤ 2
  cell := cellOf
  built _ _ := isInt
  immut v := kindOf v ≤ 2
  immut_cell v k h := by
    cases v <;> simp [kindOf] at h <;> simp [cellOf, Cell.writable]
  accepts _ _ := False
  eqv v c := v = c ∨ (kindOf v = 3 ∧ kindOf c = 3)
  eqv_refl _ := Or.inl rfl
  eqv_kind v c h := by
    rcases h with h | h
    · rw [h]
    · rw [h.1, h.2]
  eqv_immut v c h hv _ := by
    rcases h with h | h
    · exact h
    · rw [h.1] at hv; exact absurd hv (by decide)

inductive Var where
  | x
  /-- A variable declared in a loop, with no other assignment. -/
  | y
  deriving DecidableEq

/-- `x` has the declared type `T`. No variable is assigned but in its declaration. -/
def decl (T : Ty Val) : Decl Var Val where
  W := W
  D v := match v with | .x => T | .y => fun _ => True
  fin _ := False
  reassigned _ := False
  orig v := v
  self := .y
  finalField _ := False
  isolated := False
  rodiff T U v := T v ∧ ¬ U v
  rodiff_has _ _ _ h₁ h₂ := ⟨h₁, h₂⟩
  rodiff_sub _ _ _ h := h.1

/-- The store in which `x` holds `v`. -/
def st (v : Val) : RS Var Val := ⟨fun _ => some v, fun _ => False⟩

macro "rules" : tactic =>
  `(tactic| simp [Checked, Nx, abr, normal, valueN, valAt, join, eff, Decl.stable, setD, narrowT, narrowF, start, upd,
      bot, Exit.abrupt, Exit.ofBool, World.memTy, decl])

/-! ## The length of a list that can grow -/

/-- The lists whose members are in the atom. -/
def listTy (A : Atom Val) : Ty Val := fun v => kindOf v = 3 ∧ A.has (cellOf v)

/-- `[]` -/
def emptyAtom : Atom Val := fun _ => cellTyOpt true (fun _ => False)

/-- `int[]` -/
def intsAtom : Atom Val := fun _ => cellTyOpt true isInt

/-- `[int, int...]` -/
def nonEmptyAtom : Atom Val := fun k => if k = 0 then cellTy true isInt else cellTyOpt true isInt

theorem emptyAtom_closed : emptyAtom.Closed := fun _ _ _ h hw => cellTyOpt_closed _ _ h hw

theorem nonEmptyAtom_closed : nonEmptyAtom.Closed := by
  intro k c c' h hw
  unfold nonEmptyAtom at *
  by_cases hk : k = 0
  · simp only [hk, if_true] at *; exact cellTy_closed _ _ h hw
  · simp only [hk, if_false] at *; exact cellTyOpt_closed _ _ h hw

/-- A list type can be written. -/
theorem listTy_written {A : Atom Val} (hA : A.Closed) : W.Written (listTy A) := by
  rintro v v' ⟨hk, hc⟩ h
  exact ⟨h.1.trans hk, fun k => hA k _ _ (hc k) (h.2.2 k)⟩

/-- `x is []` is false for a list of type `int[]`, also when it is empty: it can grow. -/
theorem grow_is_not_empty : ¬ W.isT .grow (listTy emptyAtom) := by
  intro h
  have h0 := (h .grow (W.within_refl _)).2 0
  simp [emptyAtom, cellTyOpt, cellOf, isInt] at h0

/-- `x is [int, int...]` is false for it too, also when it has members: it can lose them. -/
theorem grow_is_not_nonEmpty : ¬ W.isT .grow (listTy nonEmptyAtom) := by
  intro h
  have h0 := (h .grow (W.within_refl _)).2 0
  simp [nonEmptyAtom, cellTy, cellOf] at h0

/-- A list of a fixed length does have its length in its type. -/
theorem tuple_is_nonEmpty : W.isT .tuple (listTy nonEmptyAtom) := by
  rintro v' ⟨hk, _, hc⟩
  refine ⟨hk, fun k => ?_⟩
  have h := hc k
  cases k with
  | zero =>
    simp only [nonEmptyAtom, if_true]
    exact cellTy_closed true isInt (c := .rw isInt) (by simp [cellTy]) h
  | succ n =>
    simp only [nonEmptyAtom, Nat.succ_ne_zero, if_false]
    exact cellTyOpt_closed true isInt (c := .absent) (by simp [cellTyOpt]) h

/-- `if x is [] { return; } [int, int...] y = x;` for `int[] x`. -/
def progLength : C Var Val :=
  .seq (.ifElse (.isTest .x (listTy emptyAtom)) (.returnStmt .other) .skip) (.ref .x (listTy nonEmptyAtom))

/-- With the list `[]` of type `int[]`, the test is false and `y` gets a list that is not a `[int, int...]`. -/
theorem length_reads_wrong : ∃ s', Run (decl (listTy intsAtom)) progLength (st .grow) .wrong s' :=
  ⟨_, Run.seqNext (t₁ := .done) (Run.ifFalse (Run.isFalse (v := .grow) rfl grow_is_not_empty) (Run.skip _)) rfl
    (Run.refWrong (v := .grow) rfl (fun h => by
      have h0 := h.2 0
      simp [nonEmptyAtom, cellTy, cellOf] at h0))⟩

/-- The rules reject it: the failed test leaves the list in the type. -/
theorem length_not_checked : ¬ Checked (decl (listTy intsAtom)) progLength (start (decl (listTy intsAtom))) := by
  intro h
  have h' := h.2 .grow
  revert h'
  rules
  refine ⟨⟨rfl, fun k => by simp [intsAtom, cellTyOpt, cellOf]⟩, fun h => ?_, fun h => ?_⟩
  · have h0 := h.2 0
    simp [emptyAtom, cellTyOpt, cellOf, isInt] at h0
  · have h0 := h.2 0
    simp [nonEmptyAtom, cellTy, cellOf] at h0

/-- The difference that takes the length `0` out of `int[]` is not one the rules can use: a list of `int[]` that is
not a `[]` need not have a member. -/
theorem length_difference_unsound :
    ¬ ∀ v, listTy intsAtom v → ¬ listTy emptyAtom v → listTy nonEmptyAtom v := by
  intro h
  have h' := h .grow ⟨rfl, fun k => by simp [intsAtom, cellTyOpt, cellOf]⟩ (fun h => by
    have h0 := h.2 0
    simp [emptyAtom, cellTyOpt, cellOf, isInt] at h0)
  have h0 := h'.2 0
  simp [nonEmptyAtom, cellTy, cellOf] at h0

/-- On the representation: `int[]` with `[]` excluded is not a subtype of `[int, int...]`. The type checker has to
leave out an excluded atom that does not have the whole of a list type that can grow (`mutable_diff_subtype`). -/
theorem length_not_narrowed :
    ¬ ∀ f, Path.has ⟨Atom.below (fun _ => .opt isInt), [emptyAtom]⟩ f → nonEmptyAtom.has f := by
  intro h
  rcases (mutable_diff_subtype _ _ _ (by
    intro N hN
    simp at hN
    subst hN
    exact emptyAtom_closed) nonEmptyAtom_closed).1 h with ⟨N, hN, hf⟩ | hf
  · simp at hN
    subst hN
    have h0 := hf 0
    simp [emptyAtom, cellTyOpt, isInt] at h0
  · have h0 := hf 0
    simp [nonEmptyAtom, cellTy] at h0

/-! ## A read of a member that is not there -/

/-- The first member. -/
def first : Nat → Prop := fun k => k = 0

/-- `x[0]` on a list panics when the list has no such member, whatever type the read has. -/
theorem list_read_can_panic : Run (decl (listTy intsAtom)) (.member .x first isInt) (st .grow) .panic (st .grow) :=
  Run.memberAbsent (v := .grow) (k := 0) rfl rfl trivial

/-- `m["a"]` on a map gives nil when there is no such member. Here a list stands for the map: its members may be
missing. With the static type `int` the read gives a value outside its type. -/
theorem map_read_gives_nil :
    Run (decl (listTy intsAtom)) (.memberOpt .x first isInt .nil) (st .grow) .wrong (st .grow) :=
  Run.optNilWrong (v := .grow) (k := 0) rfl rfl trivial (by simp [isInt])

/-- So the rules ask for nil in the type of such a read. -/
theorem map_read_int_not_checked :
    ¬ Checked (decl (listTy intsAtom)) (.memberOpt .x first isInt .nil) (start (decl (listTy intsAtom))) := by
  intro h
  have h' := h.2 ⟨.grow, 0, Or.inl ⟨rfl, fun k => by simp [intsAtom, cellTyOpt, cellOf]⟩, rfl, trivial⟩
  simp [isInt] at h'

theorem map_read_optional_checked :
    Checked (decl (listTy intsAtom)) (.memberOpt .x first (fun v => v = .int ∨ v = .nil) .nil)
      (start (decl (listTy intsAtom))) := by
  refine ⟨?_, fun _ => Or.inr rfl⟩
  rintro w ⟨v, k, hv, hk, hw⟩
  have hk0 : k = 0 := hk
  subst hk0
  cases v <;> simp [decl, W, cellOf, Cell.holds, isInt] at hw <;> exact Or.inl hw

/-! ## A declaration in a loop -/

/-- `y` is never assigned but in its declaration, so it is stable. -/
theorem y_stable (T : Ty Val) : (decl T).stable .y := Or.inr (by simp [decl])

/-- As an assignment, the declaration could run only once: the second iteration of the loop had no run, and the
theorems said nothing about it. -/
theorem second_assignment_has_no_run (T : Ty Val) (s s' : RS Var Val) :
    ¬ Run (decl T) (.seq (.assign .y .other) (.assign .y .other)) s .done s' := by
  intro h
  cases h with
  | seqNext h₁ ht h₂ =>
    cases h₁ with
    | assign b hr hD hs =>
      rename_i s₁ v
      exact assign_stable_once (v := v) (y_stable T) (by simp) (by simp [Declares]) h₂
    | assignAbrupt _ ht' => rw [ht'] at ht; cases ht
  | seqAbrupt _ ht => cases ht

/-- A declaration makes a new variable each time, so the body of a loop runs again. -/
theorem second_declaration_runs (T : Ty Val) (s : RS Var Val) :
    ∃ s', Run (decl T) (.seq (.declare .y .other) (.declare .y .other)) s .done s' :=
  ⟨_, Run.seqNext (t₁ := .done) (Run.declare (v := .int) true (Run.other true _) trivial) rfl
    (Run.declare (v := .str) true (Run.other true _) trivial)⟩

/-- `foreach var y in c { if y is int { } else { int z = y; } }`: the body is checked, and is safe, with `y` at its
declared type at the start of every iteration, although `y` is stable. -/
def progForeach : C Var Val :=
  foreachStmt (fun _ => False) .y .other (.ifElse (.isTest .y isInt) .skip (.ref .y isInt))

theorem foreach_not_checked (T : Ty Val) : ¬ Checked (decl T) progForeach (start (decl T)) := by
  intro h
  have h' := (foreach_body_declared h).2.2 .str
  revert h'
  rules
  simp [isInt]

/-! ## `trap` -/

/-- `if x is string { error? e = trap stop(); } int y = x;` with `function stop() returns never`. -/
def progTrap : C Var Val :=
  .seq (.ifElse (.isTest .x isStr) (.trap (.callNever .other)) .skip) (.ref .x isInt)

/-- The panic is caught, so the string reaches `y`. -/
theorem trap_reads_wrong : ∃ s', Run (decl intStr) progTrap (st .str) .wrong s' :=
  ⟨_, Run.seqNext (t₁ := .tt)
    (Run.ifTrue (Run.isTrue (v := .str) rfl (fun v' h => by
      have := h.2.1 (by simp [decl, W, kindOf]); rw [this]; rfl)) (trap_callNever_completes _)) rfl
    (Run.refWrong (v := .str) rfl (by simp [isInt]))⟩

/-- The rules reject it: the state after `trap` has the state of the panic. -/
theorem trap_not_checked : ¬ Checked (decl intStr) progTrap (start (decl intStr)) := by
  intro h
  have h' := h.2 .str
  revert h'
  rules
  simp [isStr, isInt, intStr]

end TN.Found
