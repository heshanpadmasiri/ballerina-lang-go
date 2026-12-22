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
import DefiniteAssignment.References

/-!
# Initialization: module variables and object fields

A function body starts with the module variables and the fields of `self` in its starting set: they have a value
before the body runs. This file proves that for the code that gives them their values: a module's variable
initializers followed by its `init` function, and a class's field initializers followed by its `init` method.
Both are an `InitUnit`. Module initialization is the case worked out here; class initialization uses the same
definitions with kind `field`, and its rule is left for later.

`F` and `G` are unchanged. The unit runs as a construct: each initializer, as an assignment of the variable it
initializes, in the order of `decls`, and then the `init` body. The only difference from a function body is the
starting set: it does not have the variables of the unit. A variable declared without an initializer is then like
a local variable declared without one: the `init` body must assign it on every path, and a reference to a
variable of the unit is checked like a reference to a local variable.

`G` models a call, a reference, a `start`, a `new`, a client action, or a record built with the defaults of
this module as code that may read any variable that `rd` gives for where it is defined: `rd .here` for this
module, `rd .imported` for an imported one. For module initialization `rd .here` holds the module's variables and
`rd .imported` none of them, since imports have no cycles. The check requires every variable that such code may
read to be assigned where it runs. The imports-only rule forbids code of this module instead, and its proof uses
that to drop the requirement for `rd .here`.
-/

namespace DA

open VSet

variable {V : Type}

/-- A variable of the module, with its initializer if it has one. -/
structure Decl (V : Type) where
  /-- The variable. -/
  v : V
  /-- Its initializer, or `none` for a declaration without one. -/
  init : Option (C V)

/-- A module: its variables, in the order their initializers run, and the body of its `init` function. A module
without `init` has `none` as its body. -/
structure InitUnit (V : Type) where
  /-- The declarations, in the order their initializers run. -/
  decls : List (Decl V)
  /-- The body of `init`. -/
  body : C V

/-- What a declaration does when its initializer runs: it assigns the module variable, or does nothing. -/
def Decl.run : Decl V → C V
  | ⟨_, none⟩ => .none
  | ⟨v, some e⟩ => .moduleAssign v e

/-- The initializers of `ds` in order, then `body`. -/
def runAll : List (Decl V) → C V → C V
  | [], body => body
  | d :: ds, body => .sequence d.run (runAll ds body)

namespace InitUnit

/-- The construct that runs when the module initializes. -/
def toC (u : InitUnit V) : C V := runAll u.decls u.body

/-- The variables the module declares. -/
def vars (u : InitUnit V) : List V := u.decls.map (·.v)

/-- The declared variables that have an initializer. -/
def initialized (u : InitUnit V) : List V := u.decls.filterMap fun d => d.init.map fun _ => d.v

end InitUnit

/-- The set module initialization starts from: the variables of other modules, which initialized first. No
variable of this module has a value yet, whether or not a declaration lists it. -/
def initStart (κ : V → VarKind) : VSet V := fun v => κ v = .external

/-- The variables of this module, by the declaration table: every one must have a value when `init` ends. -/
def moduleVars (κ : V → VarKind) : VSet V := fun v => κ v = .module

/-- **The check for module initialization, with `rd` for what code may read.** Every read in the initializers
and `init`, and every variable that code they run may read, is checked from `initStart κ`, and every variable of
the module is assigned when `init` completes or returns. -/
def CheckedInitWith (rd : Defined → VSet V) (κ : V → VarKind) (u : InitUnit V) : Prop :=
  Checked rd u.toC (initStart κ) ∧ moduleVars κ ⊆ F u.toC (initStart κ) ∧
    moduleVars κ ⊆ Fx u.toC (initStart κ) .ret

/-- **The check for module initialization.** What code may read is given by the kinds, as `rdOf κ`. -/
def CheckedInit (κ : V → VarKind) (u : InitUnit V) : Prop := CheckedInitWith (rdOf κ) κ u

/-- **No unassigned read during initialization.** When the module starts to initialize, the variables of other
modules have a value. -/
theorem init_no_unassigned_read (κ : V → VarKind) (u : InitUnit V) (x : VSet V) (h : initStart κ ⊆ x)
    (hc : CheckedInit κ u) : ¬ ReadsUnassigned (rdOf κ) u.toC x :=
  no_unassigned_read u.toC (initStart κ) x h hc.1

/-- **Initialization assigns every variable of the module**, declared or not, when `init` completes or returns. -/
theorem init_assigns_all (rd : Defined → VSet V) (κ : V → VarKind) (u : InitUnit V) (x : VSet V)
    (h : initStart κ ⊆ x) (y : VSet V)
    (hF : moduleVars κ ⊆ F u.toC (initStart κ) ∧ moduleVars κ ⊆ Fx u.toC (initStart κ) .ret)
    (hy : G rd u.toC x y ∨ Gx rd u.toC x .ret y) : moduleVars κ ⊆ y :=
  hy.elim (fun hy => sub_trans hF.1 (Fx_sound u.toC (initStart κ) x h .normal y hy))
    (fun hy => sub_trans hF.2 (Fx_sound u.toC (initStart κ) x h .ret y hy))

/-- **A function body after initialization.** A body checked from the module and external variables, the set a
function of the module starts from before its parameters are added, reads no variable that has no value when it
runs from where initialization ended. -/
theorem body_safe_after_init (κ : V → VarKind) (u : InitUnit V) (x y : VSet V) (h : initStart κ ⊆ x)
    (hc : CheckedInit κ u) (hy : G (rdOf κ) u.toC x y ∨ Gx (rdOf κ) u.toC x .ret y) (c : C V)
    (hb : Checked (rdOf κ) c (initStart κ ∪ moduleVars κ)) : ¬ ReadsUnassigned (rdOf κ) c y := by
  refine no_unassigned_read c _ y ?_ hb
  have hext : ∀ e, initStart κ ⊆ Fx u.toC (initStart κ) e := Fx_ext u.toC (initStart κ)
  intro v hv
  cases hv with
  | inl hv =>
    exact hy.elim (fun hy => Fx_sound u.toC _ x h .normal y hy v (hext .normal v hv))
      (fun hy => Fx_sound u.toC _ x h .ret y hy v (hext .ret v hv))
  | inr hv => exact init_assigns_all _ κ u x h y hc.2 hy v hv

/-- **The weak rule.** Every variable that has an initializer counts as assigned from the start, the initializers
are not checked, and the `init` body is checked as a function body in which the other variables are declared
without an initializer. -/
def WeakCheckedInit (κ : V → VarKind) (u : InitUnit V) : Prop :=
  Checked (rdOf κ) u.body (initStart κ ∪ ofList u.initialized) ∧
    moduleVars κ ⊆ F u.body (initStart κ ∪ ofList u.initialized) ∧
    moduleVars κ ⊆ Fx u.body (initStart κ ∪ ofList u.initialized) .ret

/-! ## The imports-only rule for module initialization -/

/-- No code in `c` that is defined in this module runs or is referred to, and no call goes through a function
value: every call, method call, function or method reference, `start`, client action and `new` has an imported
target, and every record is of an imported type or gives every field. -/
def ImportsOnly : C V → Prop
  | .none => True
  | .sequence first rest => ImportsOnly first ∧ ImportsOnly rest
  | .unchanged p => p.target ≠ some .here ∧ p.target ≠ some .unknown
  | .localRef _ => True
  | .moduleRef _ => True
  | .fieldRef _ => True
  | .externalRef _ => True
  | .deferred _ _ body => ImportsOnly body
  | .wrapper _ part => ImportsOnly part
  | .operation p parts => p.target ≠ some .here ∧ p.target ≠ some .unknown ∧ ImportsOnly parts
  | .letExpr _ value body => ImportsOnly value ∧ ImportsOnly body
  | .logicalExpr a b => ImportsOnly a ∧ ImportsOnly b
  | .nilConditionalExpr a b => ImportsOnly a ∧ ImportsOnly b
  | .ternaryConditionalExpr c a b => ImportsOnly c ∧ ImportsOnly a ∧ ImportsOnly b
  | .checkExpr e => ImportsOnly e
  | .trapExpr e => ImportsOnly e
  | .fromClause _ e rest => ImportsOnly e ∧ ImportsOnly rest
  | .whereClause e rest => ImportsOnly e ∧ ImportsOnly rest
  | .letClause _ e rest => ImportsOnly e ∧ ImportsOnly rest
  | .joinClause _ e l r rest => ImportsOnly e ∧ ImportsOnly l ∧ ImportsOnly r ∧ ImportsOnly rest
  | .groupByClause _ keys rest => ImportsOnly keys ∧ ImportsOnly rest
  | .localInitVarDeclStmt _ e rest => ImportsOnly e ∧ ImportsOnly rest
  | .localNoInitVarDeclStmt _ rest => ImportsOnly rest
  | .localAssign _ e => ImportsOnly e
  | .moduleAssign _ e => ImportsOnly e
  | .fieldAssign _ e => ImportsOnly e
  | .localCompound _ e => ImportsOnly e
  | .moduleCompound _ e => ImportsOnly e
  | .fieldCompound _ e => ImportsOnly e
  | .destructuringAssignmentStmt _ e => ImportsOnly e
  | .ifElseStmt _ e thenBlock elseBlock => ImportsOnly e ∧ ImportsOnly thenBlock ∧ ImportsOnly elseBlock
  | .matchStmt e clauses => ImportsOnly e ∧ ImportsOnly clauses
  | .matchClause _ guard body rest => ImportsOnly guard ∧ ImportsOnly body ∧ ImportsOnly rest
  | .foreachStmt _ e body => ImportsOnly e ∧ ImportsOnly body
  | .whileStmt _ e body => ImportsOnly e ∧ ImportsOnly body
  | .breakStmt => True
  | .continueStmt => True
  | .panicStmt e => ImportsOnly e
  | .returnStmt e => ImportsOnly e
  | .failStmt e => ImportsOnly e
  | .retryStmt args body => ImportsOnly args ∧ ImportsOnly body
  | .retryTransactionStmt args body => ImportsOnly args ∧ ImportsOnly body
  | .stmtWithOnFail stmt _ handler => ImportsOnly stmt ∧ ImportsOnly handler

/-- What the imports-only rule checks: code of this module is taken to read nothing, so the check needs no
knowledge of it. -/
def noHere (rd : Defined → VSet V) : Defined → VSet V
  | .here => fun _ => False
  | .imported => rd .imported
  | .unknown => fun _ => False

/-- **Where the rule is used.** With no code of this module in `c`, the check that takes that code to read
nothing is the real check. -/
theorem checked_of_importsOnly (rd : Defined → VSet V) (c : C V) :
    ∀ s, ImportsOnly c → Checked (noHere rd) c s → Checked rd c s := by
  induction c <;> intro s hi hc
  case unchanged p =>
    intro t ht
    cases t with
    | here => exact absurd ht hi.1
    | imported => exact hc .imported ht
    | unknown => exact absurd ht hi.2
  case operation p parts ih =>
    refine ⟨ih s hi.2.2 hc.1, fun t ht => ?_⟩
    cases t with
    | here => exact absurd ht hi.1
    | imported => exact hc.2 .imported ht
    | unknown => exact absurd ht hi.2.1
  all_goals simp_all [ImportsOnly, Checked]

/-- **The imports-only rule for a module.** The initializers and `init` run and refer to no code of this module
and call through no function value, and pass the check that takes such code to read nothing. A read of the
module's own variables is checked as a read of a local variable is. -/
def ImportsOnlyInit (κ : V → VarKind) (u : InitUnit V) : Prop :=
  ImportsOnly u.toC ∧ CheckedInitWith (noHere (rdOf κ)) κ u

/-- **The imports-only rule gives definite assignment.** If the module passes the rule, no execution of its
initializers and `init` reads a variable that has no value, and when `init` completes or returns every module
variable has a value. -/
theorem importsOnly_sound (κ : V → VarKind) (u : InitUnit V) (x : VSet V) (h : initStart κ ⊆ x)
    (hc : ImportsOnlyInit κ u) :
    ¬ ReadsUnassigned (rdOf κ) u.toC x ∧
      ∀ y, G (rdOf κ) u.toC x y ∨ Gx (rdOf κ) u.toC x .ret y → moduleVars κ ⊆ y :=
  have hreal : CheckedInit κ u :=
    ⟨checked_of_importsOnly (rdOf κ) u.toC _ hc.1 hc.2.1, hc.2.2.1, hc.2.2.2⟩
  ⟨init_no_unassigned_read κ u x h hreal, fun y hy => init_assigns_all _ κ u x h y hreal.2 hy⟩

/-! ## Examples -/

namespace InitExample

/-- The module's two variables. -/
inductive MV where
  | a
  | b
  deriving DecidableEq

/-- No variable. -/
def empty : VSet MV := fun _ => False

/-- Both variables are variables of this module. -/
def κM : MV → VarKind := fun _ => .module

/-- So code of this module, and a function value, may read either; code of an imported module reads neither. -/
abbrev rdM : Defined → VSet MV := rdOf κM

/-- `1`. -/
def one : C MV := .unchanged .literal

/-- `function init() { b = 1; }` -/
def initB : C MV := .moduleAssign .b one

/-- `f()`, where `f` is defined in this module. -/
def callHere : C MV := .operation .functionCallHere .none

/-- `int b; int a = b; function init() { b = 1; }` -/
def direct : InitUnit MV := ⟨[⟨.b, none⟩, ⟨.a, some (.moduleRef .b)⟩], initB⟩

/-- `int b; int a = f(); function init() { b = 1; }`, where `f` is defined in this module. -/
def viaCall : InitUnit MV := ⟨[⟨.b, none⟩, ⟨.a, some callHere⟩], initB⟩

/-- `int b; type R record {| int x = b; |}; R a = {}; function init() { b = 1; }` -/
def viaRecord : InitUnit MV :=
  ⟨[⟨.b, none⟩, ⟨.a, some (.operation .recordHereWithDefaults .none)⟩], initB⟩

/-- `int b; R a = {x: 1}; function init() { b = 1; }`, every field given. -/
def viaRecordAllGiven : InitUnit MV :=
  ⟨[⟨.b, none⟩, ⟨.a, some (.operation .recordHereAllGiven one)⟩], initB⟩

/-- `int b; int a = m:pick()(); function init() { b = 1; }`: `a`'s initializer calls the function value that the
imported `m:pick` returns, whatever function that is. -/
def viaValue : InitUnit MV :=
  ⟨[⟨.b, none⟩, ⟨.a, some (.operation .functionValueCallExpr
    (.operation .functionCallImported .none))⟩], initB⟩

/-- `int b; int a = m:f(); function init() { b = 1; }`, where `m:f` is imported. -/
def viaImport : InitUnit MV :=
  ⟨[⟨.b, none⟩, ⟨.a, some (.operation .functionCallImported .none)⟩], initB⟩

/-- `int b; int a; function init() { b = 1; a = 1; f(); }`, where `f` is defined in this module. -/
def callLast : InitUnit MV :=
  ⟨[⟨.b, none⟩, ⟨.a, none⟩],
    .sequence initB (.sequence (.moduleAssign .a one) callHere)⟩

theorem empty_start : initStart κM = empty :=
  funext fun _ => propext ⟨fun h => (by cases h), fun h => h.elim⟩

theorem lit_ok (rd : Defined → VSet MV) (s : VSet MV) : Checked rd one s := by
  intro _ h; simp [one, Unchanged.target] at h

/-- The weak rule accepts both modules whose `a` initializer reads `b`, directly or through `f`. -/
theorem weak_accepts (e : C MV) : WeakCheckedInit κM ⟨[⟨.b, none⟩, ⟨.a, some e⟩], initB⟩ := by
  refine ⟨lit_ok _ _, ?_, ?_⟩
  · intro v _
    show v ∈ F (.moduleAssign .b one) _
    rw [F_moduleAssign]
    cases v with
    | a => exact Or.inl (Or.inr (by simp [InitUnit.initialized]; exact List.mem_singleton.mpr rfl))
    | b => exact Or.inr (List.mem_singleton.mpr rfl)
  · intro v _
    exact ⟨by simp [one, Fx, Fs.leave, Unchanged.target]; trivial, trivial⟩

/-- `int a = b;` reads `b` before `init` assigns it. -/
theorem direct_reads_unassigned : ReadsUnassigned rdM direct.toC empty :=
  ⟨empty, Or.inr ⟨empty, ⟨rfl, rfl⟩,
    Or.inl ⟨by decide, Or.inl ⟨by decide, ⟨Or.inr ⟨rfl, id⟩, rfl⟩⟩⟩⟩⟩

/-- `int a = f();` has a run in which `f` reads `b` before `init` assigns it. -/
theorem viaCall_reads_unassigned : ReadsUnassigned rdM viaCall.toC empty :=
  ⟨empty, Or.inr ⟨empty, ⟨rfl, rfl⟩,
    Or.inl ⟨by decide, Or.inl ⟨by decide, Or.inl (Or.inr ⟨empty, ⟨rfl, rfl⟩,
      ⟨Or.inr ⟨rfl, .b, (fun h => by cases h), id⟩, rfl⟩⟩)⟩⟩⟩⟩

/-- `R a = {};` has a run in which the default of `x` reads `b` before `init` assigns it. -/
theorem viaRecord_reads_unassigned : ReadsUnassigned rdM viaRecord.toC empty :=
  ⟨empty, Or.inr ⟨empty, ⟨rfl, rfl⟩,
    Or.inl ⟨by decide, Or.inl ⟨by decide, Or.inl (Or.inr ⟨empty, ⟨rfl, rfl⟩,
      ⟨Or.inr ⟨rfl, .b, (fun h => by cases h), id⟩, rfl⟩⟩)⟩⟩⟩⟩

/-- The module `int b; int a = <e>; function init() { b = 1; }`. -/
def withInit (e : C MV) : InitUnit MV := ⟨[⟨.b, none⟩, ⟨.a, some e⟩], initB⟩

/-- `withInit e` passes the check for `rd` when `e` does from every set and never returns. -/
theorem withInit_checked (rd : Defined → VSet MV) (e : C MV) (hc : ∀ s, Checked rd e s)
    (hret : ∀ s, Fx e s .ret = univ) : CheckedInitWith rd κM (withInit e) := by
  refine ⟨⟨trivial, hc _, lit_ok _ _⟩, ?_, ?_⟩
  · intro v _
    show v ∈ F (.sequence .none (.sequence (.moduleAssign .a e) initB)) _
    rw [F_sequence, F_sequence, initB, F_moduleAssign, F_moduleAssign]
    cases v with
    | a => exact Or.inl (Fx_ext one _ .normal _ (Or.inr (List.mem_singleton.mpr rfl)))
    | b => exact Or.inr (List.mem_singleton.mpr rfl)
  · intro v _
    simp [withInit, InitUnit.toC, runAll, Decl.run, Fx, Fs.bind, Fs.leave, hret, initB, one, Unchanged.target]
    repeat' constructor

/-- Code of this module, taken to read nothing, passes the check anywhere. -/
theorem here_ok (p : Operation) (hp : p.target = some .here) (s : VSet MV) :
    Checked (noHere rdM) (.operation p .none) s :=
  ⟨trivial, fun t ht v hv => by rw [hp] at ht; cases ht; exact hv.elim⟩

theorem univ_inter_univ : (univ ∩ univ : VSet MV) = univ :=
  funext fun _ => propext ⟨fun _ => trivial, fun _ => ⟨trivial, trivial⟩⟩

/-- **A check that ignores code of this module is unsound.** It accepts `int a = f();` and `R a = {};`, and each
has a run that reads `b` before `init` assigns it. -/
theorem ignoring_here_unsound :
    CheckedInitWith (noHere rdM) κM viaCall ∧ ReadsUnassigned rdM viaCall.toC empty ∧
      CheckedInitWith (noHere rdM) κM viaRecord ∧ ReadsUnassigned rdM viaRecord.toC empty :=
  ⟨withInit_checked _ _ (here_ok _ rfl) (fun _ => by
      simp [callHere, Fx, Fs.op, Fs.bind, Fs.leave, Fs.read, Operation.target, univ_inter_univ]),
    viaCall_reads_unassigned,
    withInit_checked _ _ (here_ok _ rfl) (fun _ => by
      simp [Fx, Fs.op, Fs.bind, Fs.leave, Fs.read, Operation.target, univ_inter_univ]),
    viaRecord_reads_unassigned⟩

/-- The imports-only rule accepts `int a = m:f();` and `R a = {x: 1};`. -/
theorem viaImport_importsOnly : ImportsOnlyInit κM viaImport := by
  refine ⟨by simp [viaImport, InitUnit.toC, runAll, Decl.run, ImportsOnly, Operation.target,
    Unchanged.target, initB, one], withInit_checked _ _ ?_ ?_⟩
  · intro s
    refine ⟨trivial, fun t ht v hv => ?_⟩
    cases ht
    cases hv
  · intro s; simp [Fx, Fs.op, Fs.bind, Fs.leave, Fs.read, Operation.target, univ_inter_univ]

theorem viaRecordAllGiven_importsOnly : ImportsOnlyInit κM viaRecordAllGiven := by
  refine ⟨by simp [viaRecordAllGiven, InitUnit.toC, runAll, Decl.run, ImportsOnly, Operation.target,
    Unchanged.target, initB, one], withInit_checked _ _ ?_ ?_⟩
  · intro s
    refine ⟨lit_ok _ _, fun t ht => ?_⟩
    cases ht
  · intro s; simp [Fx, Fs.op, Fs.bind, Fs.leave, Fs.read, Operation.target, Unchanged.target, one,
      univ_inter_univ]

/-- The real check rejects all three. -/
theorem direct_not_checked : ¬ CheckedInit κM direct :=
  fun h => init_no_unassigned_read κM direct empty (fun _ h => by cases h) h direct_reads_unassigned

theorem viaCall_not_checked : ¬ CheckedInit κM viaCall :=
  fun h => init_no_unassigned_read κM viaCall empty (fun _ h => by cases h) h viaCall_reads_unassigned

theorem viaRecord_not_checked : ¬ CheckedInit κM viaRecord :=
  fun h => init_no_unassigned_read κM viaRecord empty (fun _ h => by cases h) h viaRecord_reads_unassigned

/-- The imports-only rule rejects `int a = f();` and `R a = {};`: both run code of this module. -/
theorem viaCall_not_importsOnly : ¬ ImportsOnlyInit κM viaCall :=
  fun h => h.1.2.1.1 rfl

theorem viaRecord_not_importsOnly : ¬ ImportsOnlyInit κM viaRecord :=
  fun h => h.1.2.1.1 rfl

/-- The call through the function value has a run that reads `b` before `init` assigns it. -/
theorem viaValue_reads_unassigned : ReadsUnassigned rdM viaValue.toC empty :=
  ⟨empty, Or.inr ⟨empty, ⟨rfl, rfl⟩,
    Or.inl ⟨by decide, Or.inl ⟨by decide, Or.inl (Or.inr ⟨empty,
      Or.inl (Or.inr ⟨empty, ⟨rfl, rfl⟩, ⟨Or.inl rfl, rfl⟩⟩),
      ⟨Or.inr ⟨rfl, .b, (fun h => by cases h), id⟩, rfl⟩⟩)⟩⟩⟩⟩

theorem viaValue_ret (s : VSet MV) :
    Fx (.operation .functionValueCallExpr (.operation .functionCallImported .none)) s .ret = univ := by
  simp [Fx, Fs.op, Fs.bind, Fs.leave, Fs.read, Operation.target, univ_inter_univ]

/-- **A call through a function value needs the ban.** The module calls no function of this module, and passes
the check that takes unknown code to read nothing, yet it reads `b` with no value. -/
theorem ignoring_value_calls_unsound :
    CheckedInitWith (noHere rdM) κM viaValue ∧ ReadsUnassigned rdM viaValue.toC empty := by
  refine ⟨withInit_checked _ _ ?_ viaValue_ret, viaValue_reads_unassigned⟩
  intro s
  refine ⟨⟨trivial, fun t ht v hv => ?_⟩, fun t ht v hv => ?_⟩
  · cases ht; cases hv
  · cases ht; exact hv.elim

/-- The imports-only rule rejects it: init may make no call through a function value. -/
theorem viaValue_not_importsOnly : ¬ ImportsOnlyInit κM viaValue :=
  fun h => h.1.2.1.2.1 rfl

/-- `int a = c;`, where `c` is a variable of this module that no declaration lists and nothing assigns. -/
inductive MC where
  | a
  | c
  deriving DecidableEq

/-- Both are variables of this module. -/
def κC : MC → VarKind := fun _ => .module

def kindMiss : InitUnit MC := ⟨[⟨.a, some (.moduleRef .c)⟩], .none⟩

/-- `int a = c;` reads `c` when it has no value. -/
theorem kindMiss_reads_unassigned : ReadsUnassigned (rdOf κC) kindMiss.toC (initStart κC) :=
  ⟨_, Or.inl ⟨by decide, Or.inl ⟨by decide, ⟨Or.inr ⟨rfl, fun h => by cases h⟩, rfl⟩⟩⟩⟩

/-- **The kinds decide it.** `c` is a module variable, so it is not in the set initialization starts from, and
the check rejects `int a = c;`, though no declaration lists `c`. -/
theorem kindMiss_not_checked : ¬ CheckedInit κC kindMiss :=
  fun h => init_no_unassigned_read κC kindMiss _ (sub_refl _) h kindMiss_reads_unassigned

end InitExample

/-- **The weak rule is unsound.** It accepts `int b; int a = b; function init() { b = 1; }`, whose initialization
reads `b` before it has a value. -/
theorem weakInit_unsound :
    WeakCheckedInit InitExample.κM InitExample.direct ∧
      ReadsUnassigned InitExample.rdM InitExample.direct.toC InitExample.empty :=
  ⟨InitExample.weak_accepts _, InitExample.direct_reads_unassigned⟩

end DA
