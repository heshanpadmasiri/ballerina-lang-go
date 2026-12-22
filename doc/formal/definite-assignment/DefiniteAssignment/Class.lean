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

The unit runs as a construct: each field initializer as an assignment of its field, `self.x = e`, then the call
of `init`, which binds its parameters for its body. The field initializers run before `init` is called, so they
start from `fieldStart`: every variable that is neither local nor a field, without the parameters of `init` and
without any field. A field without an initializer must be assigned by `init` on every path, and a reference
`self.x` is checked like a reference to a local variable. A field initializer may read other fields, so, as for
module initialization, the initializers may run in any order that puts each one after the fields it reads
directly, and the two-stage rule, `TwoStageClass`, is proved for every such order.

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

/-- The call of `init`, after the field initializers: its parameters are bound, as locals with a value, for its
body. -/
def ClassUnit.initCall (u : ClassUnit V) : C V := .localInitVarDeclStmt u.params .none u.body

/-- The class's initialization as one construct: the field initializers, then the call of `init`. -/
def ClassUnit.toC (u : ClassUnit V) : C V := runFields u.fields u.initCall

/-- The fields that have an initializer. -/
def ClassUnit.initialized (u : ClassUnit V) : List V := initsOf u.fields

/-- The set class initialization starts from: every variable that is neither local nor a field. No field has a
value yet, and neither do the parameters of `init`, which is called only after the field initializers. -/
def fieldStart (κ : V → VarKind) : VSet V := fun v => κ v ≠ .local ∧ κ v ≠ .field

/-- The fields, by the declaration table: every one must have a value when `init` ends. -/
def fieldVars (κ : V → VarKind) : VSet V := fun v => κ v = .field

/-- **The check for class initialization in written order, with `rd` for what code may read.** -/
def CheckedClassWith (rd : Defined → VSet V) (κ : V → VarKind) (u : ClassUnit V) : Prop :=
  Checked rd u.toC (fieldStart κ) ∧ fieldVars κ ⊆ F u.toC (fieldStart κ) ∧
    fieldVars κ ⊆ Fx u.toC (fieldStart κ) .ret

/-- **The check for class initialization in written order.** What code may read is given by the kinds. -/
def CheckedClass (κ : V → VarKind) (u : ClassUnit V) : Prop := CheckedClassWith (rdOf κ) κ u

/-- **No unassigned read while an object is built**, with the initializers in written order. -/
theorem class_no_unassigned_read (κ : V → VarKind) (u : ClassUnit V) (x : VSet V)
    (h : fieldStart κ ⊆ x) (hc : CheckedClass κ u) : ¬ ReadsUnassigned κ u.toC x :=
  no_unassigned_read u.toC _ x h hc.1

/-- **Building an object assigns every field**, when `init` completes or returns. -/
theorem class_assigns_all (κ : V → VarKind) (u : ClassUnit V) (x : VSet V)
    (h : fieldStart κ ⊆ x) (y : VSet V)
    (hF : fieldVars κ ⊆ F u.toC (fieldStart κ) ∧ fieldVars κ ⊆ Fx u.toC (fieldStart κ) .ret)
    (hy : G κ u.toC x y ∨ Gx κ u.toC x .ret y) : fieldVars κ ⊆ y :=
  hy.elim (fun hy => sub_trans hF.1 (Fx_sound u.toC _ x h .normal y hy))
    (fun hy => sub_trans hF.2 (Fx_sound u.toC _ x h .ret y hy))

/-- **A method body after `init`.** A body checked from the variables that are not local, the set a method
starts from before its parameters are added, reads no variable that has no value when it runs from where `init`
ended. -/
theorem method_safe_after_init (κ : V → VarKind) (u : ClassUnit V) (x y : VSet V)
    (h : fieldStart κ ⊆ x) (hc : CheckedClass κ u) (hy : G κ u.toC x y ∨ Gx κ u.toC x .ret y)
    (c : C V) (hb : Checked (rdOf κ) c (bodyStart κ [])) : ¬ ReadsUnassigned κ c y := by
  refine no_unassigned_read c _ y ?_ hb
  have hext : ∀ e, fieldStart κ ⊆ Fx u.toC (fieldStart κ) e := Fx_ext u.toC _
  intro v hv
  rcases hv with hv | hv
  · by_cases hf : κ v = .field
    · exact class_assigns_all κ u x h y hc.2 hy v hf
    · have hs : v ∈ fieldStart κ := ⟨hv, hf⟩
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
    (h : fieldStart κ ⊆ x) (hc : ImportsOnlyClass κ u) :
    ¬ ReadsUnassigned κ u.toC x ∧ ∀ y, G κ u.toC x y ∨ Gx κ u.toC x .ret y → fieldVars κ ⊆ y :=
  have hreal : CheckedClass κ u :=
    ⟨checked_of_importsOnly (rdOf κ) u.toC _ hc.1 hc.2.1, hc.2.2.1, hc.2.2.2⟩
  ⟨class_no_unassigned_read κ u x h hreal, fun y hy => class_assigns_all κ u x h y hreal.2 hy⟩

/-! ## Two stages and the order of the field initializers -/

theorem F_fieldAssign (v : V) (e : C V) (s : VSet V) :
    F (.fieldAssign v e) s = F e s ∪ ofList [v] := by
  simp [F, Fx, Fs.bind, Fs.leave]

/-- `ds` is an order the field initializers may run in: each declaration comes after every initialized field that
its initializer reads directly. `done` is the fields that the initializers before it assigned. -/
def RespectsC (u : ClassUnit V) : List V → List (Decl V) → Prop
  | _, [] => True
  | done, d :: ds =>
      (∀ e, d.init = some e → ∀ w, ReadsDirect w e → w ∈ u.initialized → w ∈ done) ∧
        RespectsC u (done ++ initsOf [d]) ds

/-- An order of the field declarations that respects direct reads. -/
def ValidOrderC (u : ClassUnit V) (ds : List (Decl V)) : Prop := ds.Perm u.fields ∧ RespectsC u [] ds

/-- What stage one may assume for the field initializer `e`: the variables that are neither local nor fields, and
the initialized fields `e` reads directly. Not the parameters of `init`. -/
def fieldStage1 (κ : V → VarKind) (u : ClassUnit V) (e : C V) : VSet V :=
  fun v => v ∈ fieldStart κ ∨ (v ∈ ofList u.initialized ∧ ReadsDirect v e)

/-- The set stage two calls `init` from: the variables that are neither local nor fields, and the initialized
fields. The call adds the parameters. -/
def fieldStage2 (κ : V → VarKind) (u : ClassUnit V) : VSet V := fieldStart κ ∪ ofList u.initialized

/-- **The two-stage rule for class init.** Stage one: each field initializer passes the check from `fieldStage1`,
and is an expression, which never returns. Stage two: the call of `init` passes the check from `fieldStage2`, and
every field is assigned when it completes or returns. -/
def TwoStageClass (κ : V → VarKind) (u : ClassUnit V) : Prop :=
  (∀ d ∈ u.fields, ∀ e, d.init = some e → Checked (rdOf κ) e (fieldStage1 κ u e) ∧ ∀ s, Fx e s .ret = univ) ∧
    Checked (rdOf κ) u.initCall (fieldStage2 κ u) ∧ fieldVars κ ⊆ F u.initCall (fieldStage2 κ u) ∧
    fieldVars κ ⊆ Fx u.initCall (fieldStage2 κ u) .ret

theorem twoStageClass_run (κ : V → VarKind) (u : ClassUnit V) (hc : TwoStageClass κ u) :
    ∀ (ds : List (Decl V)) (done : List V) (x : VSet V),
      (∀ d ∈ ds, d ∈ u.fields) → RespectsC u done ds →
      (∀ v, v ∈ u.initialized → v ∈ done ∨ v ∈ initsOf ds) →
      fieldStart κ ∪ ofList done ⊆ x → SafeEnds (Gx κ (runFields ds u.initCall) x) (fieldVars κ) := by
  intro ds
  induction ds with
  | nil =>
    intro done x _ _ hcov hx
    have h2 : fieldStage2 κ u ⊆ x := by
      intro v hv
      cases hv with
      | inl hv => exact hx v (Or.inl hv)
      | inr hv =>
        rcases hcov v hv with hd | hd
        · exact hx v (Or.inr hd)
        · simp [initsOf] at hd
    refine ⟨checked_safe u.initCall _ x h2 hc.2.1, fun y hy => ?_⟩
    rcases hy with hy | hy
    · exact sub_trans hc.2.2.1 (Fx_sound u.initCall _ x h2 .normal y hy)
    · exact sub_trans hc.2.2.2 (Fx_sound u.initCall _ x h2 .ret y hy)
  | cons d ds ih =>
    intro done x hmem hr hcov hx
    obtain ⟨v, i⟩ := d
    cases i with
    | none =>
      have hrest := ih done x (fun d hd => hmem d (List.mem_cons_of_mem _ hd))
        (by simpa [initsOf] using hr.2)
        (fun w hw => by simpa [initsOf] using hcov w hw) hx
      refine ⟨Safe.bind (Safe.leave x (by decide)) fun y hy => by rw [hy.2]; exact hrest.1, ?_⟩
      intro y hy
      rcases hy with (⟨hne, he⟩ | ⟨y₁, hy₁, hy⟩) | (⟨_, he⟩ | ⟨y₁, hy₁, hy⟩)
      · exact absurd rfl hne
      · rw [hy₁.2] at hy; exact hrest.2 y (Or.inl hy)
      · exact absurd he.1 (by decide)
      · rw [hy₁.2] at hy; exact hrest.2 y (Or.inr hy)
    | some e =>
      have hd : (⟨v, some e⟩ : Decl V) ∈ u.fields := hmem _ (List.mem_cons_self)
      obtain ⟨hce, hre⟩ := hc.1 _ hd e rfl
      have h1 : fieldStage1 κ u e ⊆ x := by
        intro w hw
        cases hw with
        | inl hw => exact hx w (Or.inl hw)
        | inr hw => exact hx w (Or.inr (hr.1 e rfl w hw.2 hw.1))
      have hS : ∀ y, Gx κ (.fieldAssign v e) x .normal y → fieldStart κ ∪ ofList (done ++ [v]) ⊆ y := by
        intro y hy w hw
        have hF := Fx_sound (κ := κ) (.fieldAssign v e) (fieldStart κ ∪ ofList done) x hx .normal y hy
        apply hF
        show w ∈ F (.fieldAssign v e) _
        rw [F_fieldAssign]
        rcases hw with hw | hw
        · exact Or.inl (Fx_ext e _ .normal w (Or.inl hw))
        · rcases List.mem_append.mp hw with hw | hw
          · exact Or.inl (Fx_ext e _ .normal w (Or.inr hw))
          · exact Or.inr hw
      have hrest : ∀ y, Gx κ (.fieldAssign v e) x .normal y →
          SafeEnds (Gx κ (runFields ds u.initCall) y) (fieldVars κ) := fun y hy =>
        ih (done ++ [v]) y (fun d hd => hmem d (List.mem_cons_of_mem _ hd))
          (by simpa [initsOf] using hr.2)
          (fun w hw => by
            rcases hcov w hw with h | h
            · exact Or.inl (List.mem_append_left _ h)
            · simp [initsOf] at h
              rcases h with h | h
              · exact Or.inl (List.mem_append_right _ (by simp [h]))
              · exact Or.inr (by simpa [initsOf] using h))
          (hS y hy)
      refine ⟨Safe.bind (Safe.bind (checked_safe e _ x h1 hce) fun _ _ => Safe.leave _ (by decide))
        fun y hy => (hrest y hy).1, ?_⟩
      intro y hy
      rcases hy with (⟨hne, _⟩ | ⟨y₁, hy₁, hy⟩) | (⟨_, he⟩ | ⟨y₁, hy₁, hy⟩)
      · exact absurd rfl hne
      · exact (hrest y₁ hy₁).2 y (Or.inl hy)
      · rcases he with ⟨_, he⟩ | ⟨_, _, he⟩
        · have := Fx_sound (κ := κ) e (fieldStart κ ∪ ofList done) x hx .ret y he
          rw [hre] at this
          exact fun w _ => this w trivial
        · exact absurd he.1 (by decide)
      · exact (hrest y₁ hy₁).2 y (Or.inr hy)

/-- **The two-stage rule gives definite assignment for class init, in every valid order.** If the class passes
it, then for every order the field initializers may run in, building an object reads no variable that has no
value, and when `init` completes or returns every field has a value. -/
theorem twoStageClass_sound (κ : V → VarKind) (u : ClassUnit V) (hc : TwoStageClass κ u)
    (ds : List (Decl V)) (hds : ValidOrderC u ds) (x : VSet V) (hx : fieldStart κ ⊆ x) :
    ¬ ReadsUnassigned κ (runFields ds u.initCall) x ∧
      ∀ y, G κ (runFields ds u.initCall) x y ∨ Gx κ (runFields ds u.initCall) x .ret y → fieldVars κ ⊆ y := by
  have h := twoStageClass_run κ u hc ds [] x (fun d hd => hds.1.mem_iff.mp hd) hds.2
    (fun v hv => Or.inr ((hds.1.filterMap _).mem_iff.mpr hv)) (fun v hv => hv.elim (hx v) (fun h => by cases h))
  exact ⟨fun ⟨y, hy⟩ => h.1 y hy, h.2⟩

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

theorem fieldStart_empty : fieldStart κF = none' :=
  funext fun _ => propext ⟨fun h => h.2 rfl, fun h => h.elim⟩

/-- `class C { int x; int y; function init() { self.y = self.x; self.x = 1; } }` -/
def readFirst : ClassUnit FV :=
  ⟨[⟨.x, none⟩, ⟨.y, none⟩], [], .sequence (.fieldAssign .y (.fieldRef .x)) (.fieldAssign .x one)⟩

/-- **A method's starting set is wrong for `init`.** Checked from the set a method body starts from, which has
every field, the body of `init` passes: `self.x` is in that set. -/
theorem readFirst_passes_from_method_start : Checked (rdOf κF) readFirst.body (bodyStart κF []) :=
  ⟨Or.inl (fun h => by cases h), fun t ht => by simp [one, Unchanged.target] at ht⟩

/-- But building the object reads `self.x` before it has a value. -/
theorem readFirst_reads_unassigned : ReadsUnassigned κF readFirst.toC none' :=
  ⟨_, Or.inr ⟨none', ⟨rfl, rfl⟩, Or.inr ⟨none', ⟨rfl, rfl⟩, ⟨_, Or.inr ⟨_, ⟨rfl, rfl⟩,
    Or.inl ⟨by decide, Or.inl ⟨by decide, ⟨Or.inr ⟨rfl, fun h => h.elim (fun h => h.1) (fun h => by cases h)⟩,
      rfl⟩⟩⟩⟩, rfl⟩⟩⟩⟩

/-- The check for class init, from `fieldStart`, rejects it. -/
theorem readFirst_not_checked : ¬ CheckedClass κF readFirst := fun h =>
  class_no_unassigned_read κF readFirst none' (fieldStart_empty ▸ sub_refl _) h readFirst_reads_unassigned

/-- `class C { int x; int y; function init() { self.x = 1; self.m(); self.y = 1; } }`, where `m` is a method of
this class that may read `self.y`. -/
def callsMethod : ClassUnit FV :=
  ⟨[⟨.x, none⟩, ⟨.y, none⟩], [],
    .sequence (.fieldAssign .x one) (.sequence (.operation .methodCallHere .none) (.fieldAssign .y one))⟩

/-- `self.m()` has a run that reads `self.y` before `init` assigns it. -/
theorem callsMethod_reads_unassigned : ReadsUnassigned κF callsMethod.toC none' := by
  refine ⟨_, Or.inr ⟨none', ⟨rfl, rfl⟩, Or.inr ⟨none', ⟨rfl, rfl⟩, ⟨_, Or.inr ⟨_, ⟨rfl, rfl⟩,
    Or.inr ⟨_, Or.inr ⟨_, ⟨rfl, rfl⟩, ⟨rfl, rfl⟩⟩,
    Or.inl ⟨by decide, Or.inl (Or.inr ⟨_, ⟨rfl, rfl⟩, ⟨Or.inr ⟨rfl, .y, (fun h => by cases h), ?_⟩, rfl⟩⟩)⟩⟩⟩, rfl⟩⟩⟩⟩
  rintro ((h | h) | h)
  · exact h.1
  · cases h
  · cases h with
    | tail _ h => cases h

/-- The imports-only rule rejects it: `self.m()` calls a method of this class. -/
theorem callsMethod_not_importsOnly : ¬ ImportsOnlyClass κF callsMethod :=
  fun h => h.1.2.2.2.2.1.1 rfl

/-- **A check that ignores code of this module is unsound for class init.** It accepts `callsMethod`. -/
theorem callsMethod_passes_ignoring_here : CheckedClassWith (noHere (rdOf κF)) κF callsMethod := by
  refine ⟨?_, ?_, ?_⟩
  · simp [Checked, callsMethod, ClassUnit.toC, ClassUnit.initCall, runFields, Decl.runField, one,
      Unchanged.target, Operation.target, noHere]
    exact fun _ h => h.elim
  · intro v _
    cases v <;> simp [callsMethod, ClassUnit.toC, ClassUnit.initCall, runFields, Decl.runField, F, Fx, Fs.bind,
      Fs.leave, Fs.op, Fs.read, Fs.restore, one, Unchanged.target, Operation.target]
    · exact Or.inl ⟨Or.inl (Or.inr (List.mem_singleton.mpr rfl)), fun h => by cases h⟩
    · exact Or.inl ⟨Or.inr (List.mem_singleton.mpr rfl), fun h => by cases h⟩
  · intro v _
    simp [callsMethod, ClassUnit.toC, ClassUnit.initCall, runFields, Decl.runField, Fx, Fs.bind, Fs.leave, Fs.op,
      Fs.read, Fs.restore, one, Unchanged.target, Operation.target]
    repeat' constructor
    all_goals exact fun h => by cases h

/-- The same `init` calling a method of an imported object instead: `self.x = 1; m:obj.m(); self.y = 1;`. -/
def callsImported : ClassUnit FV :=
  ⟨[⟨.x, none⟩, ⟨.y, none⟩], [],
    .sequence (.fieldAssign .x one) (.sequence (.operation .methodCallImported .none) (.fieldAssign .y one))⟩

/-- The imports-only rule accepts it. -/
theorem callsImported_importsOnly : ImportsOnlyClass κF callsImported := by
  refine ⟨by simp [ImportsOnly, callsImported, ClassUnit.toC, ClassUnit.initCall, runFields, Decl.runField, one,
    Operation.target, Unchanged.target], ?_, ?_, ?_⟩
  · simp [Checked, callsImported, ClassUnit.toC, ClassUnit.initCall, runFields, Decl.runField, one,
      Unchanged.target, Operation.target, noHere, rdOf, κF]
    exact fun _ h => h.elim
  · intro v _
    cases v <;> simp [callsImported, ClassUnit.toC, ClassUnit.initCall, runFields, Decl.runField, F, Fx, Fs.bind,
      Fs.leave, Fs.op, Fs.read, Fs.restore, one, Unchanged.target, Operation.target]
    · exact Or.inl ⟨Or.inl (Or.inr (List.mem_singleton.mpr rfl)), fun h => by cases h⟩
    · exact Or.inl ⟨Or.inr (List.mem_singleton.mpr rfl), fun h => by cases h⟩
  · intro v _
    simp [callsImported, ClassUnit.toC, ClassUnit.initCall, runFields, Decl.runField, Fx, Fs.bind, Fs.leave, Fs.op,
      Fs.read, Fs.restore, one, Unchanged.target, Operation.target]
    repeat' constructor
    all_goals exact fun h => by cases h

/-! ### The parameters of `init` and the order of the field initializers -/

/-- A field `x`, a field `f`, and the parameter `p` of `init`. -/
inductive CV where
  | x
  | f
  | p
  deriving DecidableEq

/-- `p` is a local of `init`; the others are fields. -/
def κC : CV → VarKind
  | .p => .local
  | _ => .field

/-- No variable has a value. -/
def noC : VSet CV := fun _ => False

theorem fieldStart_C : fieldStart κC = noC :=
  funext fun v => propext ⟨fun h => by cases v; exact h.2 rfl; exact h.2 rfl; exact h.1 rfl, fun h => h.elim⟩

/-- `class C { int x = p; function f = ...; function init(int p) { } }`: the initializer of `x` reads `p`. -/
def paramRead : ClassUnit CV := ⟨[⟨.x, some (.localRef .p)⟩, ⟨.f, some (.unchanged .literal)⟩], [.p], .none⟩

/-- **The field initializers run before `init` is called.** They read `p` while it has no value. -/
theorem paramRead_reads_unassigned : ReadsUnassigned κC paramRead.toC noC :=
  ⟨_, Or.inl ⟨by decide, Or.inl ⟨by decide, ⟨Or.inr ⟨rfl, id⟩, rfl⟩⟩⟩⟩

/-- So the check rejects it, in written order and under the two-stage rule. -/
theorem paramRead_not_checked : ¬ CheckedClass κC paramRead := fun h =>
  class_no_unassigned_read κC paramRead noC (fieldStart_C ▸ sub_refl _) h paramRead_reads_unassigned

/-- `class C { int x = 1; function () f = function () { _ = self.x; }; function init() { } }` -/
def lam : C CV := .deferred .explicitAnonymousFunctionExpr [] (.fieldRef .x)

def orderClass : ClassUnit CV := ⟨[⟨.x, some (.unchanged .literal)⟩, ⟨.f, some lam⟩], [], .none⟩

/-- `f` is initialized first: `f`'s initializer reads `x` only in a body that runs later, not directly, so this
order is valid. -/
def orderFX : List (Decl CV) := [⟨.f, some lam⟩, ⟨.x, some (.unchanged .literal)⟩]

theorem orderFX_valid : ValidOrderC orderClass orderFX :=
  ⟨List.Perm.swap _ _ _, (fun _ h _ hw => by cases h; simp [ReadsDirect, lam] at hw),
    (fun _ h _ hw => by cases h; simp [ReadsDirect] at hw), trivial⟩

/-- **The check in written order misses an order.** It accepts the class. -/
theorem orderClass_checked : CheckedClass κC orderClass := by
  refine ⟨⟨fun t ht => by simp [Unchanged.target] at ht, ?_, trivial, trivial⟩, ?_, ?_⟩
  · simp [Checked, Decl.runField, lam, F, Fx, Fs.bind, Fs.leave, Unchanged.target]
    exact Or.inl ⟨Or.inr (List.mem_singleton.mpr rfl), fun h => by cases h⟩
  · intro v hv
    cases v <;> first | (cases hv; done) | simp [orderClass, ClassUnit.toC, ClassUnit.initCall, runFields,
      Decl.runField, F, Fx, Fs.bind, Fs.leave, Fs.later, Fs.restore, lam, Unchanged.target]
    · exact Or.inl ⟨Or.inl ⟨Or.inl (Or.inr (List.mem_singleton.mpr rfl)), fun h => by cases h⟩, fun h => by cases h⟩
    · exact Or.inl ⟨Or.inl ⟨Or.inr (List.mem_singleton.mpr rfl), fun h => by cases h⟩, fun h => by cases h⟩
  · intro v hv
    simp [orderClass, ClassUnit.toC, ClassUnit.initCall, runFields, Decl.runField, Fx, Fs.bind, Fs.leave,
      Fs.later, Fs.restore, lam, Unchanged.target]
    repeat' constructor
    exact fun h => by cases h

/-- But running `f`'s initializer first reads `self.x` with no value. -/
theorem orderFX_reads_unassigned : ReadsUnassigned κC (runFields orderFX orderClass.initCall) noC :=
  ⟨_, Or.inl ⟨by decide, Or.inl ⟨by decide, Or.inr ⟨rfl, noC, sub_refl _,
    ⟨_, ⟨Or.inr ⟨rfl, fun h => h.elim (fun h => h.1) (fun h => nomatch h)⟩, rfl⟩, rfl⟩⟩⟩⟩⟩

/-- **The written order is not enough for class init.** -/
theorem classWrittenOrder_unsound :
    CheckedClass κC orderClass ∧ ValidOrderC orderClass orderFX ∧
      ReadsUnassigned κC (runFields orderFX orderClass.initCall) noC :=
  ⟨orderClass_checked, orderFX_valid, orderFX_reads_unassigned⟩

/-- The two-stage rule rejects it: `f`'s initializer reads `x` in its body, and `x` is not in the set stage one
assumes for `f`, because `f` does not read `x` directly. -/
theorem orderClass_not_twoStage : ¬ TwoStageClass κC orderClass :=
  fun h => (twoStageClass_sound κC orderClass h orderFX orderFX_valid noC (fieldStart_C ▸ sub_refl _)).1
    orderFX_reads_unassigned

/-- The two-stage rule rejects `paramRead` too: stage one has no parameter of `init`. -/
theorem paramRead_not_twoStage : ¬ TwoStageClass κC paramRead :=
  fun h => (twoStageClass_sound κC paramRead h paramRead.fields ⟨List.Perm.refl _,
    (fun _ h _ hw => by cases h; simp [ReadsDirect] at hw), (fun _ h _ hw => by cases h; simp [ReadsDirect] at hw),
    trivial⟩ noC (fieldStart_C ▸ sub_refl _)).1 paramRead_reads_unassigned

end ClassExample

end DA
