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
Module initialization is worked out here; class initialization is in `Class.lean`.

`F` and `G` are unchanged. The unit runs as a construct: each initializer, as an assignment of the variable it
initializes, in the order of `decls`, and then the `init` body. The only difference from a function body is the
starting set: it does not have the variables of the unit. A variable declared without an initializer is then like
a local variable declared without one: the `init` body must assign it on every path, and a reference to a
variable of the unit is checked like a reference to a local variable.

`G` models a call, a reference, a `start`, a `new`, a client action, or a record built with the defaults of
this module as code that may read any variable that `rdOf κ` gives for where it is defined, from the declaration
table `κ`: `rdOf κ .here` for this module, `rdOf κ .imported` for an imported one. For module initialization
`rdOf κ .here` holds the module's variables and `rdOf κ .imported` none of them, since imports have no cycles. The
check requires every variable that such code may read to be assigned where it runs. The imports-only rule forbids
code of this module instead, and its proof uses that to drop the requirement for `rdOf κ .here`.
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

/-- The variables of `ds` that have an initializer. -/
def initsOf (ds : List (Decl V)) : List V := ds.filterMap fun d => d.init.map fun _ => d.v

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
def initialized (u : InitUnit V) : List V := initsOf u.decls

end InitUnit

/-- The set module initialization starts from: the variables of other modules, which initialized first. No
variable of this module has a value yet, whether or not a declaration lists it. -/
def initStart (κ : V → VarKind) : VSet V := fun v => κ v = .external ∨ κ v = .configurable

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
    (hc : CheckedInit κ u) : ¬ ReadsUnassigned κ u.toC x :=
  no_unassigned_read u.toC (initStart κ) x h hc.1

/-- **Initialization assigns every variable of the module**, declared or not, when `init` completes or returns. -/
theorem init_assigns_all (κ : V → VarKind) (u : InitUnit V) (x : VSet V)
    (h : initStart κ ⊆ x) (y : VSet V)
    (hF : moduleVars κ ⊆ F u.toC (initStart κ) ∧ moduleVars κ ⊆ Fx u.toC (initStart κ) .ret)
    (hy : G κ u.toC x y ∨ Gx κ u.toC x .ret y) : moduleVars κ ⊆ y :=
  hy.elim (fun hy => sub_trans hF.1 (Fx_sound u.toC (initStart κ) x h .normal y hy))
    (fun hy => sub_trans hF.2 (Fx_sound u.toC (initStart κ) x h .ret y hy))

/-- **A function body after initialization.** A body checked from the module and external variables, the set a
function of the module starts from before its parameters are added, reads no variable that has no value when it
runs from where initialization ended. -/
theorem body_safe_after_init (κ : V → VarKind) (u : InitUnit V) (x y : VSet V) (h : initStart κ ⊆ x)
    (hc : CheckedInit κ u) (hy : G κ u.toC x y ∨ Gx κ u.toC x .ret y) (c : C V)
    (hb : Checked (rdOf κ) c (initStart κ ∪ moduleVars κ)) : ¬ ReadsUnassigned κ c y := by
  refine no_unassigned_read c _ y ?_ hb
  have hext : ∀ e, initStart κ ⊆ Fx u.toC (initStart κ) e := Fx_ext u.toC (initStart κ)
  intro v hv
  cases hv with
  | inl hv =>
    exact hy.elim (fun hy => Fx_sound u.toC _ x h .normal y hy v (hext .normal v hv))
      (fun hy => Fx_sound u.toC _ x h .ret y hy v (hext .ret v hv))
  | inr hv => exact init_assigns_all κ u x h y hc.2 hy v hv

/-- **The weak rule.** Every variable that has an initializer counts as assigned from the start, the initializers
are not checked, and the `init` body is checked as a function body in which the other variables are declared
without an initializer. -/
def WeakCheckedInit (κ : V → VarKind) (u : InitUnit V) : Prop :=
  Checked (rdOf κ) u.body (initStart κ ∪ ofList u.initialized) ∧
    moduleVars κ ⊆ F u.body (initStart κ ∪ ofList u.initialized) ∧
    moduleVars κ ⊆ Fx u.body (initStart κ ∪ ofList u.initialized) .ret

/-! ## Two stages: the initializers in any valid order, then `init`

The initializers run in an order the compiler picks: any order in which each comes after every initialized
variable that its expression reads directly. Such an order exists, because a cycle is rejected before this
analysis. `G` has the runs of every such order, as it has the runs of both branches of an `if`.

Stage one checks each initializer from the variables of other modules and the initialized variables it reads
directly, which every valid order has assigned before it. Stage two checks `init` as a function body whose
starting set has, of this module's variables, only those that have an initializer. -/

/-- `c` reads the module variable or field `v` directly: a `moduleRef v` or `fieldRef v`, or `v op= e` to it,
outside a body that runs later. -/
def ReadsDirect (v : V) : C V → Prop
  | .none => False
  | .sequence first rest => ReadsDirect v first ∨ ReadsDirect v rest
  | .unchanged _ => False
  | .localRef _ => False
  | .moduleRef w => w = v
  | .fieldRef w => w = v
  | .externalRef _ => False
  | .configurableRef _ => False
  | .deferred _ _ _ => False
  | .wrapper _ part => ReadsDirect v part
  | .operation _ parts => ReadsDirect v parts
  | .letExpr _ value body => ReadsDirect v value ∨ ReadsDirect v body
  | .logicalExpr a b => ReadsDirect v a ∨ ReadsDirect v b
  | .nilConditionalExpr a b => ReadsDirect v a ∨ ReadsDirect v b
  | .ternaryConditionalExpr c a b => ReadsDirect v c ∨ ReadsDirect v a ∨ ReadsDirect v b
  | .checkExpr e => ReadsDirect v e
  | .trapExpr e => ReadsDirect v e
  | .fromClause _ e rest => ReadsDirect v e ∨ ReadsDirect v rest
  | .whereClause e rest => ReadsDirect v e ∨ ReadsDirect v rest
  | .letClause _ e rest => ReadsDirect v e ∨ ReadsDirect v rest
  | .joinClause _ e l r rest => ReadsDirect v e ∨ ReadsDirect v l ∨ ReadsDirect v r ∨ ReadsDirect v rest
  | .groupByClause _ keys rest => ReadsDirect v keys ∨ ReadsDirect v rest
  | .localInitVarDeclStmt _ e rest => ReadsDirect v e ∨ ReadsDirect v rest
  | .localNoInitVarDeclStmt _ rest => ReadsDirect v rest
  | .localAssign _ e => ReadsDirect v e
  | .moduleAssign _ e => ReadsDirect v e
  | .fieldAssign _ e => ReadsDirect v e
  | .localCompound _ e => ReadsDirect v e
  | .moduleCompound w e => w = v ∨ ReadsDirect v e
  | .fieldCompound w e => w = v ∨ ReadsDirect v e
  | .destructuringAssignmentStmt _ e => ReadsDirect v e
  | .ifElseStmt e thenBlock elseBlock => ReadsDirect v e ∨ ReadsDirect v thenBlock ∨ ReadsDirect v elseBlock
  | .matchExhaustive e clauses => ReadsDirect v e ∨ ReadsDirect v clauses
  | .matchNonExhaustive e clauses => ReadsDirect v e ∨ ReadsDirect v clauses
  | .matchClause _ guard body rest => ReadsDirect v guard ∨ ReadsDirect v body ∨ ReadsDirect v rest
  | .noClause => False
  | .foreachStmt _ e body => ReadsDirect v e ∨ ReadsDirect v body
  | .foreachObjectHere _ e body => ReadsDirect v e ∨ ReadsDirect v body
  | .foreachObjectImported _ e body => ReadsDirect v e ∨ ReadsDirect v body
  | .fromObjectHere _ e rest => ReadsDirect v e ∨ ReadsDirect v rest
  | .fromObjectImported _ e rest => ReadsDirect v e ∨ ReadsDirect v rest
  | .joinObjectHere _ e l r rest => ReadsDirect v e ∨ ReadsDirect v l ∨ ReadsDirect v r ∨ ReadsDirect v rest
  | .joinObjectImported _ e l r rest =>
      ReadsDirect v e ∨ ReadsDirect v l ∨ ReadsDirect v r ∨ ReadsDirect v rest
  | .whileStmt e body => ReadsDirect v e ∨ ReadsDirect v body
  | .breakStmt => False
  | .continueStmt => False
  | .panicStmt e => ReadsDirect v e
  | .returnStmt e => ReadsDirect v e
  | .failStmt e => ReadsDirect v e
  | .retryStmt m q body => ReadsDirect v m ∨ ReadsDirect v q ∨ ReadsDirect v body
  | .retryTransactionStmt m q body => ReadsDirect v m ∨ ReadsDirect v q ∨ ReadsDirect v body
  | .stmtWithOnFail stmt _ handler => ReadsDirect v stmt ∨ ReadsDirect v handler

/-- `ds` is an order the initializers may run in: each declaration comes after every initialized variable of the
module that its initializer reads directly. `done` is the variables that the initializers before it assigned. -/
def Respects (u : InitUnit V) : List V → List (Decl V) → Prop
  | _, [] => True
  | done, d :: ds =>
      (∀ e, d.init = some e → ∀ w, ReadsDirect w e → w ∈ u.initialized → w ∈ done) ∧
        Respects u (done ++ initsOf [d]) ds

/-- An order of the declarations that respects direct reads. -/
def ValidOrder (u : InitUnit V) (ds : List (Decl V)) : Prop := ds.Perm u.decls ∧ Respects u [] ds

/-- What stage one may assume for the initializer `e`: the variables of other modules, and the initialized
variables `e` reads directly. -/
def stage1Set (κ : V → VarKind) (u : InitUnit V) (e : C V) : VSet V :=
  fun v => v ∈ initStart κ ∨ (v ∈ u.initialized ∧ ReadsDirect v e)

/-- The set stage two starts `init` from: the variables of other modules and the initialized variables. -/
def stage2Set (κ : V → VarKind) (u : InitUnit V) : VSet V := initStart κ ∪ ofList u.initialized

/-- **The two-stage rule.** Stage one: each initializer passes the check from `stage1Set`, and is an expression,
which never returns. Stage two: `init` passes the check from `stage2Set`, and every variable of the module is
assigned when it completes or returns. -/
def TwoStage (κ : V → VarKind) (u : InitUnit V) : Prop :=
  (∀ d ∈ u.decls, ∀ e, d.init = some e → Checked (rdOf κ) e (stage1Set κ u e) ∧ ∀ s, Fx e s .ret = univ) ∧
    Checked (rdOf κ) u.body (stage2Set κ u) ∧ moduleVars κ ⊆ F u.body (stage2Set κ u) ∧
    moduleVars κ ⊆ Fx u.body (stage2Set κ u) .ret

/-- `R` never reads a variable that has no value, and every variable of `T` has a value where it completes or
returns. -/
def SafeEnds (R : Gs V) (T : VSet V) : Prop := Safe R ∧ ∀ y, R .normal y ∨ R .ret y → T ⊆ y

theorem twoStage_run (κ : V → VarKind) (u : InitUnit V) (hc : TwoStage κ u) :
    ∀ (ds : List (Decl V)) (done : List V) (x : VSet V),
      (∀ d ∈ ds, d ∈ u.decls) → Respects u done ds →
      (∀ v, v ∈ u.initialized → v ∈ done ∨ v ∈ initsOf ds) →
      initStart κ ∪ ofList done ⊆ x → SafeEnds (Gx κ (runAll ds u.body) x) (moduleVars κ) := by
  intro ds
  induction ds with
  | nil =>
    intro done x _ _ hcov hx
    have h2 : stage2Set κ u ⊆ x := by
      intro v hv
      cases hv with
      | inl hv => exact hx v (Or.inl hv)
      | inr hv =>
        rcases hcov v hv with hd | hd
        · exact hx v (Or.inr hd)
        · simp [initsOf] at hd
    refine ⟨checked_safe u.body _ x h2 hc.2.1, fun y hy => ?_⟩
    rcases hy with hy | hy
    · exact sub_trans hc.2.2.1 (Fx_sound u.body _ x h2 .normal y hy)
    · exact sub_trans hc.2.2.2 (Fx_sound u.body _ x h2 .ret y hy)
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
      have hd : (⟨v, some e⟩ : Decl V) ∈ u.decls := hmem _ (List.mem_cons_self)
      obtain ⟨hce, hre⟩ := hc.1 _ hd e rfl
      have h1 : stage1Set κ u e ⊆ x := by
        intro w hw
        cases hw with
        | inl hw => exact hx w (Or.inl hw)
        | inr hw => exact hx w (Or.inr (hr.1 e rfl w hw.2 hw.1))
      have hS : ∀ y, Gx κ (.moduleAssign v e) x .normal y → initStart κ ∪ ofList (done ++ [v]) ⊆ y := by
        intro y hy w hw
        have hF := Fx_sound (κ := κ) (.moduleAssign v e) (initStart κ ∪ ofList done) x hx .normal y hy
        apply hF
        show w ∈ F (.moduleAssign v e) _
        rw [F_moduleAssign]
        rcases hw with hw | hw
        · exact Or.inl (Fx_ext e _ .normal w (Or.inl hw))
        · rcases List.mem_append.mp hw with hw | hw
          · exact Or.inl (Fx_ext e _ .normal w (Or.inr hw))
          · exact Or.inr hw
      have hrest : ∀ y, Gx κ (.moduleAssign v e) x .normal y →
          SafeEnds (Gx κ (runAll ds u.body) y) (moduleVars κ) := fun y hy =>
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
        · have := Fx_sound (κ := κ) e (initStart κ ∪ ofList done) x hx .ret y he
          rw [hre] at this
          exact fun w _ => this w trivial
        · exact absurd he.1 (by decide)
      · exact (hrest y₁ hy₁).2 y (Or.inr hy)

/-- **The two-stage rule gives definite assignment, in every valid order.** If the module passes it, then for
every order the initializers may run in, no execution reads a variable that has no value, and when `init`
completes or returns every module variable has a value. -/
theorem twoStage_sound (κ : V → VarKind) (u : InitUnit V) (hc : TwoStage κ u)
    (ds : List (Decl V)) (hds : ValidOrder u ds) (x : VSet V) (hx : initStart κ ⊆ x) :
    ¬ ReadsUnassigned κ (runAll ds u.body) x ∧
      ∀ y, G κ (runAll ds u.body) x y ∨ Gx κ (runAll ds u.body) x .ret y → moduleVars κ ⊆ y := by
  have h := twoStage_run κ u hc ds [] x (fun d hd => hds.1.mem_iff.mp hd) hds.2
    (fun v hv => Or.inr ((hds.1.filterMap _).mem_iff.mpr hv)) (fun v hv => hv.elim (hx v) (fun h => by cases h))
  exact ⟨fun ⟨y, hy⟩ => h.1 y hy, h.2⟩

/-! ## A variable without an initializer as a local of `init` -/

/-- `body` with the variables `vs` declared as its locals, without an initializer. -/
def asLocals : List V → C V → C V
  | [], body => body
  | v :: vs, body => .localNoInitVarDeclStmt v (asLocals vs body)

/-- **For the reads, yes.** Declaring the variables without an initializer as locals of `init` gives the same
check, since they are not in the starting set. -/
theorem asLocals_checked (rd : Defined → VSet V) (body : C V) :
    ∀ (vs : List V) (s : VSet V), (∀ v ∈ vs, ¬ v ∈ s) → (Checked rd (asLocals vs body) s ↔ Checked rd body s) := by
  intro vs
  induction vs with
  | nil => intro s _; exact Iff.rfl
  | cons v vs ih =>
    intro s h
    have hs : s \ ofList [v] = s := by
      funext w
      exact propext ⟨fun hw => hw.1, fun hw => ⟨hw, fun hv => by
        have : w = v := List.mem_singleton.mp hv
        subst this; exact h w (List.mem_cons_self) hw⟩⟩
    show Checked rd (asLocals vs body) (s \ ofList [v]) ↔ _
    rw [hs]
    exact ih s (fun w hw => h w (List.mem_cons_of_mem _ hw))

/-- **For the end, no.** A local leaves its scope when `init` ends, so `F` at every exit of `init` has none of
them: that each is assigned when `init` completes or returns has to be required of the body itself, as
`TwoStage` does. -/
theorem asLocals_drops (body : C V) :
    ∀ (vs : List V) (s : VSet V) (v : V), v ∈ vs → ¬ v ∈ s → ∀ e, ¬ v ∈ Fx (asLocals vs body) s e := by
  intro vs
  induction vs with
  | nil => intro s v hv; cases hv
  | cons w vs ih =>
    intro s v hv hs e h
    show False
    have h' : v ∈ (Fx (asLocals vs body) (s \ ofList [w]) e \ ofList [w]) ∪ (s ∩ ofList [w]) := h
    rcases h' with ⟨h₁, h₂⟩ | ⟨h₁, _⟩
    · rcases List.mem_cons.mp hv with rfl | hv
      · exact h₂ (List.mem_singleton.mpr rfl)
      · exact ih _ v hv (fun h => hs h.1) e h₁
    · exact hs h₁

/-! ## The imports-only rule for module initialization -/

/-- No code in `c` that is defined in this module runs or is referred to, and no call goes through a function
value: every call, method call, method reference, `start`, client action and `new` has an imported target, and
every record is of an imported type or gives every field. A function reference is allowed: it runs nothing and
reads nothing. -/
def ImportsOnly : C V → Prop
  | .none => True
  | .sequence first rest => ImportsOnly first ∧ ImportsOnly rest
  | .unchanged _ => True
  | .localRef _ => True
  | .moduleRef _ => True
  | .fieldRef _ => True
  | .externalRef _ => True
  | .configurableRef _ => True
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
  | .ifElseStmt e thenBlock elseBlock => ImportsOnly e ∧ ImportsOnly thenBlock ∧ ImportsOnly elseBlock
  | .matchExhaustive e clauses => ImportsOnly e ∧ ImportsOnly clauses
  | .matchNonExhaustive e clauses => ImportsOnly e ∧ ImportsOnly clauses
  | .matchClause _ guard body rest => ImportsOnly guard ∧ ImportsOnly body ∧ ImportsOnly rest
  | .noClause => True
  | .foreachStmt _ e body => ImportsOnly e ∧ ImportsOnly body
  | .foreachObjectHere _ _ _ => False
  | .foreachObjectImported _ e body => ImportsOnly e ∧ ImportsOnly body
  | .fromObjectHere _ _ _ => False
  | .fromObjectImported _ e rest => ImportsOnly e ∧ ImportsOnly rest
  | .joinObjectHere _ _ _ _ _ => False
  | .joinObjectImported _ e l r rest => ImportsOnly e ∧ ImportsOnly l ∧ ImportsOnly r ∧ ImportsOnly rest
  | .whileStmt e body => ImportsOnly e ∧ ImportsOnly body
  | .breakStmt => True
  | .continueStmt => True
  | .panicStmt e => ImportsOnly e
  | .returnStmt e => ImportsOnly e
  | .failStmt e => ImportsOnly e
  | .retryStmt m q body => ImportsOnly m ∧ ImportsOnly q ∧ ImportsOnly body
  | .retryTransactionStmt m q body => ImportsOnly m ∧ ImportsOnly q ∧ ImportsOnly body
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
    simp [Unchanged.target] at ht
  case operation p parts ih =>
    refine ⟨ih s hi.2.2 hc.1, fun t ht => ?_⟩
    cases t with
    | here => exact absurd ht hi.1
    | imported => exact hc.2 .imported ht
    | unknown => exact absurd ht hi.2.1
  case foreachObjectImported vs e body ihe ihb =>
    exact ⟨ihe s hi.1 hc.1, hc.2.1, ihb _ hi.2 hc.2.2⟩
  case fromObjectImported vs e rest ihe ihr =>
    exact ⟨ihe s hi.1 hc.1, hc.2.1, ihr _ hi.2 hc.2.2⟩
  case joinObjectImported vs e l r rest ihe ihl ihr ihrest =>
    exact ⟨ihe s hi.1 hc.1, hc.2.1, ihl _ hi.2.1 hc.2.2.1, ihr _ hi.2.2.1 hc.2.2.2.1, ihrest _ hi.2.2.2 hc.2.2.2.2⟩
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
    ¬ ReadsUnassigned κ u.toC x ∧
      ∀ y, G κ u.toC x y ∨ Gx κ u.toC x .ret y → moduleVars κ ⊆ y :=
  have hreal : CheckedInit κ u :=
    ⟨checked_of_importsOnly (rdOf κ) u.toC _ hc.1 hc.2.1, hc.2.2.1, hc.2.2.2⟩
  ⟨init_no_unassigned_read κ u x h hreal, fun y hy => init_assigns_all κ u x h y hreal.2 hy⟩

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
  funext fun _ => propext ⟨fun h => (by rcases h with h | h <;> cases h), fun h => h.elim⟩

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
theorem direct_reads_unassigned : ReadsUnassigned κM direct.toC empty :=
  ⟨empty, Or.inr ⟨empty, ⟨rfl, rfl⟩,
    Or.inl ⟨by decide, Or.inl ⟨by decide, ⟨Or.inr ⟨rfl, id⟩, rfl⟩⟩⟩⟩⟩

/-- `int a = f();` has a run in which `f` reads `b` before `init` assigns it. -/
theorem viaCall_reads_unassigned : ReadsUnassigned κM viaCall.toC empty :=
  ⟨empty, Or.inr ⟨empty, ⟨rfl, rfl⟩,
    Or.inl ⟨by decide, Or.inl ⟨by decide, Or.inl (Or.inr ⟨empty, ⟨rfl, rfl⟩,
      ⟨Or.inr ⟨rfl, .b, (fun h => by cases h), id⟩, rfl⟩⟩)⟩⟩⟩⟩

/-- `R a = {};` has a run in which the default of `x` reads `b` before `init` assigns it. -/
theorem viaRecord_reads_unassigned : ReadsUnassigned κM viaRecord.toC empty :=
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
    CheckedInitWith (noHere rdM) κM viaCall ∧ ReadsUnassigned κM viaCall.toC empty ∧
      CheckedInitWith (noHere rdM) κM viaRecord ∧ ReadsUnassigned κM viaRecord.toC empty :=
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
  fun h => init_no_unassigned_read κM direct empty (fun _ h => by rcases h with h | h <;> cases h) h direct_reads_unassigned

theorem viaCall_not_checked : ¬ CheckedInit κM viaCall :=
  fun h => init_no_unassigned_read κM viaCall empty (fun _ h => by rcases h with h | h <;> cases h) h viaCall_reads_unassigned

theorem viaRecord_not_checked : ¬ CheckedInit κM viaRecord :=
  fun h => init_no_unassigned_read κM viaRecord empty (fun _ h => by rcases h with h | h <;> cases h) h viaRecord_reads_unassigned

/-- The imports-only rule rejects `int a = f();` and `R a = {};`: both run code of this module. -/
theorem viaCall_not_importsOnly : ¬ ImportsOnlyInit κM viaCall :=
  fun h => h.1.2.1.1 rfl

theorem viaRecord_not_importsOnly : ¬ ImportsOnlyInit κM viaRecord :=
  fun h => h.1.2.1.1 rfl

/-- The call through the function value has a run that reads `b` before `init` assigns it. -/
theorem viaValue_reads_unassigned : ReadsUnassigned κM viaValue.toC empty :=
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
    CheckedInitWith (noHere rdM) κM viaValue ∧ ReadsUnassigned κM viaValue.toC empty := by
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
theorem kindMiss_reads_unassigned : ReadsUnassigned κC kindMiss.toC (initStart κC) :=
  ⟨_, Or.inl ⟨by decide, Or.inl ⟨by decide, ⟨Or.inr ⟨rfl, fun h => by rcases h with h | h <;> cases h⟩, rfl⟩⟩⟩⟩

/-- **The kinds decide it.** `c` is a module variable, so it is not in the set initialization starts from, and
the check rejects `int a = c;`, though no declaration lists `c`. -/
theorem kindMiss_not_checked : ¬ CheckedInit κC kindMiss :=
  fun h => init_no_unassigned_read κC kindMiss _ (sub_refl _) h kindMiss_reads_unassigned

/-- `int a = 1; function () returns int g = function () returns int { return a; };` -/
def lam : C MV := .deferred .explicitAnonymousFunctionExpr [] (.moduleRef .a)

def orderMod : InitUnit MV := ⟨[⟨.a, some one⟩, ⟨.b, some lam⟩], .none⟩

/-- `b` (the variable `g` above) is initialized first: `b`'s initializer reads `a` only in a body that runs later,
not directly, so this order is valid. -/
def orderBA : List (Decl MV) := [⟨.b, some lam⟩, ⟨.a, some one⟩]

theorem orderBA_valid : ValidOrder orderMod orderBA :=
  ⟨List.Perm.swap _ _ _, (fun _ h _ hw => by cases h; simp [ReadsDirect, lam] at hw),
    (fun _ h _ hw => by cases h; simp [ReadsDirect, one] at hw), trivial⟩

/-- **The check in written order misses an order.** It accepts the module: in written order `a` has a value
when the anonymous function is made. -/
theorem orderMod_checked : CheckedInit κM orderMod := by
  refine ⟨⟨lit_ok _ _, ?_, trivial⟩, ?_, ?_⟩
  · show Checked rdM (.moduleRef .a) (((F one (initStart κM) ∪ ofList [MV.a]) \ ofList []) ∪ ofList [])
    exact Or.inl ⟨Or.inr (List.mem_singleton.mpr rfl), fun h => by cases h⟩
  · intro v _
    simp [orderMod, InitUnit.toC, runAll, Decl.run, F, Fx, Fs.bind, Fs.leave, Fs.later, one, lam,
      Unchanged.target]
    cases v with
    | a => exact Or.inl (Or.inr (List.mem_singleton.mpr rfl))
    | b => exact Or.inr (List.mem_singleton.mpr rfl)
  · intro v _
    simp [orderMod, InitUnit.toC, runAll, Decl.run, Fx, Fs.bind, Fs.leave, Fs.later, one, lam,
      Unchanged.target]
    repeat' constructor

/-- But in the valid order `b`, `a`, the function is made before `a` has a value, and `G` lets its body run from
any later state that has at least that one: a run reads `a` with no value. -/
theorem orderBA_reads_unassigned : ReadsUnassigned κM (runAll orderBA orderMod.body) empty :=
  ⟨_, Or.inl ⟨by decide, Or.inl ⟨by decide, Or.inr ⟨rfl, empty, sub_refl _,
    ⟨_, ⟨Or.inr ⟨rfl, fun h => h.elim (fun h => h.1) (fun h => nomatch h)⟩, rfl⟩, rfl⟩⟩⟩⟩⟩

/-- The two-stage rule rejects the module: `b`'s initializer reads `a` in its body, and `a` is not in the set
stage one assumes for `b`, because `b` does not read `a` directly. -/
theorem orderMod_not_twoStage : ¬ TwoStage κM orderMod :=
  fun h => (twoStage_sound κM orderMod h orderBA orderBA_valid empty (fun _ h => by rcases h with h | h <;> cases h)).1
    orderBA_reads_unassigned

/-- `int b; function () g = f; function init() { b = 1; }`, where `f` is a function of this module: `g`'s
initializer takes a reference to `f` and calls nothing. -/
def viaFnRef : InitUnit MV := ⟨[⟨.b, none⟩, ⟨.a, some (.unchanged .functionReferenceHere)⟩], initB⟩

/-- **Taking a reference to a function reads nothing.** The check accepts `g = f`: a function always has a value,
and calling the value is a function-value call, which is a construct of its own. -/
theorem viaFnRef_checked : CheckedInit κM viaFnRef :=
  withInit_checked _ _ (fun s t ht => by simp [Unchanged.target] at ht)
    (fun _ => by simp [Fx, Fs.leave, Unchanged.target])

/-- `int b; int a = 1; function init() { retry<R> () { b = 1; } }`, where `R` is a retry manager class of this
module, whose `init` may read `b`. -/
def viaRetry : InitUnit MV :=
  ⟨[⟨.b, none⟩, ⟨.a, some one⟩],
    .retryStmt (.operation .newHere .none) (.operation .methodCallHere .none) initB⟩

/-- Building `R` has a run that reads `b` before the body of the `retry` assigns it. -/
theorem viaRetry_reads_unassigned : ReadsUnassigned κM viaRetry.toC empty := by
  refine ⟨_, Or.inr ⟨empty, ⟨rfl, rfl⟩, Or.inr ⟨empty ∪ VSet.ofList [MV.a], Or.inr ⟨empty, ⟨rfl, rfl⟩, ⟨rfl, rfl⟩⟩,
    Or.inl ⟨by decide, Or.inl (Or.inr ⟨_, ⟨rfl, rfl⟩, ⟨Or.inr ⟨rfl, .b, (fun h => by cases h), ?_⟩, rfl⟩⟩)⟩⟩⟩⟩
  rintro (h | h)
  · exact h
  · cases h with
    | tail _ h => cases h

/-- The imports-only rule rejects it: building `R` is a `new` of a class of this module. -/
theorem viaRetry_not_importsOnly : ¬ ImportsOnlyInit κM viaRetry :=
  fun h => h.1.2.2.1.1 rfl

/-- The same with a retry manager class of an imported module. -/
def viaRetryImported : InitUnit MV :=
  ⟨[⟨.b, none⟩, ⟨.a, some one⟩],
    .retryStmt (.operation .newImported .none) (.operation .methodCallImported .none) initB⟩

theorem viaRetryImported_importsOnly : ImportsOnlyInit κM viaRetryImported := by
  refine ⟨by simp [ImportsOnly, viaRetryImported, InitUnit.toC, runAll, Decl.run, one, initB, Operation.target,
    Unchanged.target], ?_, ?_, ?_⟩
  · simp [Checked, viaRetryImported, InitUnit.toC, runAll, Decl.run, one, initB, Unchanged.target,
      Operation.target, noHere, rdOf, κM]
    exact ⟨fun _ h => h.elim, fun _ h => h.elim⟩
  · intro v _
    cases v <;> simp [viaRetryImported, InitUnit.toC, runAll, Decl.run, F, Fx, Fs.bind, Fs.leave, Fs.op, Fs.read,
      initB, one, Unchanged.target, Operation.target, initStart]
    · exact ⟨Or.inl (Or.inr (List.mem_singleton.mpr rfl)), trivial⟩
    · exact ⟨Or.inr (List.mem_singleton.mpr rfl), trivial⟩
  · intro v _
    simp [viaRetryImported, InitUnit.toC, runAll, Decl.run, Fx, Fs.bind, Fs.leave, Fs.op, Fs.read, initB, one,
      Unchanged.target, Operation.target]
    repeat' constructor

/-- `int b; object {} a = object { function init() { _ = b; } }; function init() { b = 1; }`: the object
constructor's `init` is code of this module. -/
def viaObject : InitUnit MV := ⟨[⟨.b, none⟩, ⟨.a, some (.operation .objectConstructorExpr .none)⟩], initB⟩

/-- Building the object has a run that reads `b` before `init` assigns it. -/
theorem viaObject_reads_unassigned : ReadsUnassigned κM viaObject.toC empty :=
  ⟨empty, Or.inr ⟨empty, ⟨rfl, rfl⟩,
    Or.inl ⟨by decide, Or.inl ⟨by decide, Or.inl (Or.inr ⟨empty, ⟨rfl, rfl⟩,
      ⟨Or.inr ⟨rfl, .b, (fun h => by cases h), id⟩, rfl⟩⟩)⟩⟩⟩⟩

/-- The imports-only rule rejects it. -/
theorem viaObject_not_importsOnly : ¬ ImportsOnlyInit κM viaObject :=
  fun h => h.1.2.1.1 rfl

/-- `int b; int a = 1; function init() { foreach var _ in a { } b = 1; }`, iterating over an object of a class
of this module, whose `iterator()` may read `b`. -/
def viaIter : InitUnit MV :=
  ⟨[⟨.b, none⟩, ⟨.a, some one⟩], .sequence (.foreachObjectHere [] (.moduleRef .a) .none) initB⟩

/-- The call of `iterator()` has a run that reads `b` before `init` assigns it. -/
theorem viaIter_reads_unassigned : ReadsUnassigned κM viaIter.toC empty := by
  refine ⟨_, Or.inr ⟨empty, ⟨rfl, rfl⟩, Or.inr ⟨empty ∪ VSet.ofList [MV.a], Or.inr ⟨empty, ⟨rfl, rfl⟩, ⟨rfl, rfl⟩⟩,
    Or.inl ⟨by decide, Or.inl ⟨by decide, Or.inl (Or.inr ⟨_, ⟨Or.inl rfl, rfl⟩,
      ⟨Or.inr ⟨rfl, .b, (fun h => by cases h), ?_⟩, rfl⟩⟩)⟩⟩⟩⟩⟩
  rintro (h | h)
  · exact h
  · cases h with
    | tail _ h => cases h

/-- The imports-only rule rejects it: the object's class is of this module. -/
theorem viaIter_not_importsOnly : ¬ ImportsOnlyInit κM viaIter :=
  fun h => h.1.2.2.1.elim

/-- `int b; int[] a = from var _ in obj select 1; function init() { b = 1; }`, where `obj` is an iterable object
of a class of this module whose `iterator()` may read `b`. -/
def viaFromObject : InitUnit MV := withInit (.fromObjectHere [] one .none)

/-- The call of `iterator()` has a run that reads `b` before `init` assigns it. -/
theorem viaFromObject_reads_unassigned : ReadsUnassigned κM viaFromObject.toC empty :=
  ⟨empty, Or.inr ⟨empty, ⟨rfl, rfl⟩,
    Or.inl ⟨by decide, Or.inl ⟨by decide, Or.inl ⟨by decide, Or.inl (Or.inr ⟨empty, ⟨rfl, rfl⟩,
      ⟨Or.inr ⟨rfl, .b, (fun h => by cases h), id⟩, rfl⟩⟩)⟩⟩⟩⟩⟩

/-- The imports-only rule rejects it. -/
theorem viaFromObject_not_importsOnly : ¬ ImportsOnlyInit κM viaFromObject :=
  fun h => h.1.2.1.elim

/-- The same with `join var _ in obj on 1 equals 1` in the query. -/
def viaJoinObject : InitUnit MV := withInit (.fromClause [] one (.joinObjectHere [] one one one .none))

/-- The imports-only rule rejects it. -/
theorem viaJoinObject_not_importsOnly : ¬ ImportsOnlyInit κM viaJoinObject :=
  fun h => h.1.2.1.2.elim

/-- `match a { P₁ => { b = 1; } P₂ => { b = 1; } _ => { panic error("unknown"); } }` -/
def matchClauses : C MV := clausesOf [initB, initB, .panicStmt (.operation .errorConstructorExpr one)]

/-- `int b; int a = 1; function init() { match a { ... _ => { panic error("unknown"); } } }`, the shape of the
corpus test `init-panic-match-module-var-v.bal`. The `_` clause makes the match exhaustive. -/
def viaMatch : InitUnit MV := ⟨[⟨.b, none⟩, ⟨.a, some one⟩], .matchExhaustive (.moduleRef .a) matchClauses⟩

/-- **The check accepts it.** `b` is assigned by each clause that completes, and the last one never does. -/
theorem viaMatch_checked : CheckedInit κM viaMatch := by
  refine ⟨⟨trivial, lit_ok _ _, Or.inr (List.mem_singleton.mpr rfl), ⟨trivial, lit_ok _ _, trivial, lit_ok _ _,
    trivial, ⟨lit_ok _ _, fun t ht => by simp [Operation.target] at ht⟩, trivial⟩⟩, ?_, ?_⟩
  · intro v _
    show v ∈ F (.matchExhaustive (.moduleRef .a) matchClauses) _
    refine (F_exhaustive_bodies _ _ _ v).mpr fun b hb => ?_
    cases v with
    | a =>
      refine Fx_ext b _ .normal _ (Fx_ext (.moduleRef .a) _ .normal _ ?_)
      exact Or.inr (List.mem_singleton.mpr rfl)
    | b =>
      simp only [List.mem_cons, List.not_mem_nil, or_false] at hb
      rcases hb with rfl | rfl | rfl
      · exact Or.inr (List.mem_singleton.mpr rfl)
      · exact Or.inr (List.mem_singleton.mpr rfl)
      · trivial
  · intro v _
    simp [viaMatch, matchClauses, clausesOf, InitUnit.toC, runAll, Decl.run, initB, one, Fx, Fs.bind, Fs.leave,
      Fs.meet, Fs.optional, Fs.bound, Fs.restore, Fs.read, Fs.op, Operation.target, Unchanged.target]
    have hi : ∀ a b : VSet MV, (v ∈ a ∩ b) = (v ∈ a ∧ v ∈ b) := fun _ _ => rfl
    have hu : ∀ a b : VSet MV, (v ∈ a ∪ b) = (v ∈ a ∨ v ∈ b) := fun _ _ => rfl
    have hd : ∀ a b : VSet MV, (v ∈ a \ b) = (v ∈ a ∧ ¬ v ∈ b) := fun _ _ => rfl
    have hn : (v ∈ (ofList [] : VSet MV)) = False := propext ⟨fun h => (by cases h), False.elim⟩
    have ht : (v ∈ (univ : VSet MV)) = True := rfl
    simp only [hi, hu, hd, hn, ht, and_true, true_or, not_false_eq_true]

/-- With the rule for a non-exhaustive match, the same module is rejected. -/
theorem viaMatch_not_checked_nonExhaustive :
    ¬ CheckedInit κM ⟨viaMatch.decls, .matchNonExhaustive (.moduleRef .a) matchClauses⟩ := by
  intro h
  have hb : MV.b ∈ F (.matchNonExhaustive (.moduleRef .a) matchClauses)
      (F (.moduleAssign .a one) (F .none (initStart κM))) := h.2.1 .b rfl
  rw [F_matchNonExhaustive] at hb
  rcases hb with (h | h) | h
  · cases h
  · cases h
  · cases List.mem_singleton.mp h

end InitExample

/-- **The written order is not enough.** The check in written order accepts a module that, in another order the
initializers may run in, reads a variable that has no value. -/
theorem writtenOrder_unsound :
    CheckedInit InitExample.κM InitExample.orderMod ∧ ValidOrder InitExample.orderMod InitExample.orderBA ∧
      ReadsUnassigned InitExample.κM (runAll InitExample.orderBA InitExample.orderMod.body) InitExample.empty :=
  ⟨InitExample.orderMod_checked, InitExample.orderBA_valid, InitExample.orderBA_reads_unassigned⟩

/-- **The weak rule is unsound.** It accepts `int b; int a = b; function init() { b = 1; }`, whose initialization
reads `b` before it has a value. -/
theorem weakInit_unsound :
    WeakCheckedInit InitExample.κM InitExample.direct ∧
      ReadsUnassigned InitExample.κM InitExample.direct.toC InitExample.empty :=
  ⟨InitExample.weak_accepts _, InitExample.direct_reads_unassigned⟩

namespace CfgExample
/-- `configurable int c = ?;` and `int a = c;`. -/
inductive CV where | c | a deriving DecidableEq
/-- `c` is configurable, `a` a module variable. -/
def κ : CV → VarKind | .c => .configurable | .a => .module
/-- `int a = c;`, with no `init`. -/
def u : InitUnit CV := ⟨[⟨.a, some (.configurableRef .c)⟩], .none⟩
/-- **A configurable has its value when the module starts.** The check accepts `int a = c;`. -/
theorem configurable_checked : CheckedInit κ u := by
  refine ⟨?_, ?_, ?_⟩
  · simp [u, InitUnit.toC, runAll, Decl.run, Checked]
    exact Or.inr rfl
  · intro v hv
    simp [u, InitUnit.toC, runAll, Decl.run, F, Fx, Fs.bind, Fs.leave]
    cases v with
    | a => exact Or.inr (List.mem_singleton.mpr rfl)
    | c => cases hv
  · intro v _
    simp [u, InitUnit.toC, runAll, Decl.run, Fx, Fs.bind, Fs.leave]
    repeat' constructor
/-- The old start set, other modules' variables only. -/
def oldStart : VSet CV := fun v => κ v = .external
/-- **Failure first.** From the start set before configurables, other modules' variables only, the same read of
`c` is rejected, though `c` has its value before the module initializes. -/
theorem configurable_rejected_by_old_start : ¬ Checked (rdOf κ) u.toC oldStart := by
  simp [u, InitUnit.toC, runAll, Decl.run, Checked]
  intro h; cases h
end CfgExample

end DA
