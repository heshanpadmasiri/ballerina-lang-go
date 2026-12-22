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
import DefiniteAssignment.Init

/-!
# Class initialization: the fields of an object

A class's field initializers run in order when an object is built, and then its `init` method. A method body
starts with the fields of `self` in its starting set; this file proves that for the code that gives them their
values, the same way `Init.lean` does for module variables.

The unit runs as a construct: each field initializer as an assignment of its field, `self.x = e`, then the `init`
body. The only difference from a method body is the starting set: `classStart` has the parameters of `init` and
every variable that is neither local nor a field, and no field. A field without an initializer must be assigned
by `init` on every path, and a reference `self.x` is checked like a reference to a local variable.

Code of this module may read any variable that is not local, fields included, so a call into this module during
`init`, `self.m()` among them, must find every field assigned. The imports-only rule for class init forbids such
code instead: calls, method calls, method references, `new`, `start`, client actions and records built with
defaults may target only imported modules, and no call goes through a function value.
-/

namespace DA

open VSet

variable {V : Type}

/-- A class: its field declarations in the order their initializers run, then the parameters and body of `init`.
-/
structure ClassUnit (V : Type) where
  /-- The field declarations. -/
  fields : List (Decl V)
  /-- The parameters of `init`. -/
  params : List V
  /-- The body of `init`. -/
  body : C V

/-- What a field declaration does when its initializer runs: `self.x = e`, or nothing. -/
def Decl.runField : Decl V → C V
  | ⟨_, none⟩ => .none
  | ⟨v, some e⟩ => .fieldAssign v e

/-- The field initializers of `ds` in order, then `body`. -/
def runFields : List (Decl V) → C V → C V
  | [], body => body
  | d :: ds, body => .sequence d.runField (runFields ds body)

/-- The class's initialization as one construct. -/
def ClassUnit.toC (u : ClassUnit V) : C V := runFields u.fields u.body

/-- The set class initialization starts from: every variable that is neither local nor a field, and the
parameters of `init`. No field has a value yet. -/
def classStart (κ : V → VarKind) (ps : List V) : VSet V := fun v => (κ v ≠ .local ∧ κ v ≠ .field) ∨ v ∈ ps

/-- The fields, by the declaration table: every one must have a value when `init` ends. -/
def fieldVars (κ : V → VarKind) : VSet V := fun v => κ v = .field

/-- **The check for class initialization, with `rd` for what code may read.** -/
def CheckedClassWith (rd : Defined → VSet V) (κ : V → VarKind) (u : ClassUnit V) : Prop :=
  Checked rd u.toC (classStart κ u.params) ∧ fieldVars κ ⊆ F u.toC (classStart κ u.params) ∧
    fieldVars κ ⊆ Fx u.toC (classStart κ u.params) .ret

/-- **The check for class initialization.** What code may read is given by the kinds, as `rdOf κ`. -/
def CheckedClass (κ : V → VarKind) (u : ClassUnit V) : Prop := CheckedClassWith (rdOf κ) κ u

/-- **No unassigned read while an object is built.** -/
theorem class_no_unassigned_read (κ : V → VarKind) (u : ClassUnit V) (x : VSet V)
    (h : classStart κ u.params ⊆ x) (hc : CheckedClass κ u) : ¬ ReadsUnassigned κ u.toC x :=
  no_unassigned_read u.toC _ x h hc.1

/-- **Building an object assigns every field**, when `init` completes or returns. -/
theorem class_assigns_all (κ : V → VarKind) (u : ClassUnit V) (x : VSet V)
    (h : classStart κ u.params ⊆ x) (y : VSet V)
    (hF : fieldVars κ ⊆ F u.toC (classStart κ u.params) ∧ fieldVars κ ⊆ Fx u.toC (classStart κ u.params) .ret)
    (hy : G κ u.toC x y ∨ Gx κ u.toC x .ret y) : fieldVars κ ⊆ y :=
  hy.elim (fun hy => sub_trans hF.1 (Fx_sound u.toC _ x h .normal y hy))
    (fun hy => sub_trans hF.2 (Fx_sound u.toC _ x h .ret y hy))

/-- **A method body after `init`.** A body checked from the variables that are not local, the set a method
starts from before its parameters are added, reads no variable that has no value when it runs from where `init`
ended. -/
theorem method_safe_after_init (κ : V → VarKind) (u : ClassUnit V) (x y : VSet V)
    (h : classStart κ u.params ⊆ x) (hc : CheckedClass κ u) (hy : G κ u.toC x y ∨ Gx κ u.toC x .ret y)
    (c : C V) (hb : Checked (rdOf κ) c (bodyStart κ [])) : ¬ ReadsUnassigned κ c y := by
  refine no_unassigned_read c _ y ?_ hb
  have hext : ∀ e, classStart κ u.params ⊆ Fx u.toC (classStart κ u.params) e := Fx_ext u.toC _
  intro v hv
  rcases hv with hv | hv
  · by_cases hf : κ v = .field
    · exact class_assigns_all κ u x h y hc.2 hy v hf
    · have hs : v ∈ classStart κ u.params := Or.inl ⟨hv, hf⟩
      exact hy.elim (fun hy => Fx_sound u.toC _ x h .normal y hy v (hext .normal v hs))
        (fun hy => Fx_sound u.toC _ x h .ret y hy v (hext .ret v hs))
  · cases hv

/-- **The imports-only rule for class initialization.** No code of this module runs or is referred to while the
object is built, no call goes through a function value, and the unit passes the check that takes code of this
module to read nothing. -/
def ImportsOnlyClass (κ : V → VarKind) (u : ClassUnit V) : Prop :=
  ImportsOnly u.toC ∧ CheckedClassWith (noHere (rdOf κ)) κ u

/-- **The imports-only rule gives definite assignment for class init.** Its proof uses the restriction, through
`checked_of_importsOnly`. -/
theorem importsOnlyClass_sound (κ : V → VarKind) (u : ClassUnit V) (x : VSet V)
    (h : classStart κ u.params ⊆ x) (hc : ImportsOnlyClass κ u) :
    ¬ ReadsUnassigned κ u.toC x ∧ ∀ y, G κ u.toC x y ∨ Gx κ u.toC x .ret y → fieldVars κ ⊆ y :=
  have hreal : CheckedClass κ u :=
    ⟨checked_of_importsOnly (rdOf κ) u.toC _ hc.1 hc.2.1, hc.2.2.1, hc.2.2.2⟩
  ⟨class_no_unassigned_read κ u x h hreal, fun y hy => class_assigns_all κ u x h y hreal.2 hy⟩

namespace ClassExample

/-- Two fields, `x` and `y`. -/
inductive FV where
  | x
  | y
  deriving DecidableEq

/-- Both are fields. -/
def κF : FV → VarKind := fun _ => .field

/-- No variable has a value. -/
def none' : VSet FV := fun _ => False

/-- `1`. -/
def one : C FV := .unchanged .literal

theorem classStart_empty : classStart κF [] = none' :=
  funext fun v => propext ⟨fun h => h.elim (fun h => h.2 rfl) (fun h => by cases h), fun h => h.elim⟩

/-- `class C { int x; int y; function init() { self.y = self.x; self.x = 1; } }` -/
def readFirst : ClassUnit FV :=
  ⟨[⟨.x, none⟩, ⟨.y, none⟩], [], .sequence (.fieldAssign .y (.fieldRef .x)) (.fieldAssign .x one)⟩

/-- **A method's starting set is wrong for `init`.** Checked from the set a method body starts from, which has
every field, `init` passes: `self.x` is in that set. -/
theorem readFirst_passes_from_method_start : Checked (rdOf κF) readFirst.toC (bodyStart κF []) :=
  ⟨trivial, trivial, Or.inl (fun h => by cases h), fun t ht => by simp [one, Unchanged.target] at ht⟩

/-- But building the object reads `self.x` before it has a value. -/
theorem readFirst_reads_unassigned : ReadsUnassigned κF readFirst.toC none' :=
  ⟨_, Or.inr ⟨none', ⟨rfl, rfl⟩, Or.inr ⟨none', ⟨rfl, rfl⟩,
    Or.inl ⟨by decide, Or.inl ⟨by decide, Or.inr ⟨rfl, id⟩, rfl⟩⟩⟩⟩⟩

/-- The check for class init, from `classStart`, rejects it. -/
theorem readFirst_not_checked : ¬ CheckedClass κF readFirst := fun h =>
  class_no_unassigned_read κF readFirst none' (classStart_empty ▸ sub_refl _) h readFirst_reads_unassigned

/-- `class C { int x; int y; function init() { self.x = 1; self.m(); self.y = 1; } }`, where `m` is a method of
this class that may read `self.y`. -/
def callsMethod : ClassUnit FV :=
  ⟨[⟨.x, none⟩, ⟨.y, none⟩], [],
    .sequence (.fieldAssign .x one) (.sequence (.operation .methodCallHere .none) (.fieldAssign .y one))⟩

/-- `self.m()` has a run that reads `self.y` before `init` assigns it. -/
theorem callsMethod_reads_unassigned : ReadsUnassigned κF callsMethod.toC none' := by
  refine ⟨_, Or.inr ⟨none', ⟨rfl, rfl⟩, Or.inr ⟨none', ⟨rfl, rfl⟩, Or.inr ⟨none' ∪ VSet.ofList [FV.x],
    Or.inr ⟨none', ⟨rfl, rfl⟩, ⟨rfl, rfl⟩⟩,
    Or.inl ⟨by decide, Or.inl (Or.inr ⟨_, ⟨rfl, rfl⟩, ⟨Or.inr ⟨rfl, .y, (fun h => by cases h), ?_⟩, rfl⟩⟩)⟩⟩⟩⟩⟩
  rintro (h | h)
  · exact h
  · cases h with
    | tail _ h => cases h

/-- **A check that ignores code of this module is unsound for class init.** It accepts `callsMethod`. -/
theorem callsMethod_passes_ignoring_here : CheckedClassWith (noHere (rdOf κF)) κF callsMethod := by
  refine ⟨⟨trivial, trivial, ?_, ⟨trivial, fun t ht v hv => by cases ht; exact hv.elim⟩, ?_⟩, ?_, ?_⟩
  · intro t ht; simp [one, Unchanged.target] at ht
  · intro t ht; simp [one, Unchanged.target] at ht
  · intro v _
    cases v <;> simp [callsMethod, ClassUnit.toC, runFields, Decl.runField, F, Fx, Fs.bind, Fs.leave, Fs.op,
      Fs.read, one, Unchanged.target, Operation.target]
    · exact Or.inl (Or.inr (List.mem_singleton.mpr rfl))
    · exact Or.inr (List.mem_singleton.mpr rfl)
  · intro v _
    simp [callsMethod, ClassUnit.toC, runFields, Decl.runField, Fx, Fs.bind, Fs.leave, Fs.op, Fs.read, one,
      Unchanged.target, Operation.target]
    repeat' constructor

/-- The imports-only rule rejects it: `self.m()` calls a method of this class. -/
theorem callsMethod_not_importsOnly : ¬ ImportsOnlyClass κF callsMethod :=
  fun h => h.1.2.2.2.1.1 rfl

/-- The same `init` calling a method of an imported object instead: `self.x = 1; m:obj.m(); self.y = 1;`. -/
def callsImported : ClassUnit FV :=
  ⟨[⟨.x, none⟩, ⟨.y, none⟩], [],
    .sequence (.fieldAssign .x one) (.sequence (.operation .methodCallImported .none) (.fieldAssign .y one))⟩

/-- The imports-only rule accepts it. -/
theorem callsImported_importsOnly : ImportsOnlyClass κF callsImported := by
  refine ⟨by simp [ImportsOnly, callsImported, ClassUnit.toC, runFields, Decl.runField, one, Operation.target,
    Unchanged.target], ⟨trivial, trivial, ?_, ⟨trivial, fun t ht v hv => by cases ht; cases hv⟩, ?_⟩, ?_, ?_⟩
  · intro t ht; simp [one, Unchanged.target] at ht
  · intro t ht; simp [one, Unchanged.target] at ht
  · intro v _
    cases v <;> simp [callsImported, ClassUnit.toC, runFields, Decl.runField, F, Fx, Fs.bind, Fs.leave, Fs.op,
      Fs.read, one, Unchanged.target, Operation.target]
    · exact Or.inl (Or.inr (List.mem_singleton.mpr rfl))
    · exact Or.inr (List.mem_singleton.mpr rfl)
  · intro v _
    simp [callsImported, ClassUnit.toC, runFields, Decl.runField, Fx, Fs.bind, Fs.leave, Fs.op, Fs.read, one,
      Unchanged.target, Operation.target]
    repeat' constructor

end ClassExample

end DA
