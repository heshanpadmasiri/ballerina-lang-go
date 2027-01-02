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
import TypeNarrowing.Rules

/-!
# F < G

`Inv` is what holds wherever a run gets to: the value of each variable belongs to the type that F gives it there. `soundE`,
`soundArgs`, `soundS` and `soundClauses` prove it for each construct, by induction on the construct.
-/

namespace TN

open Classical

set_option linter.unusedSectionVars false

variable {V : Type} [DecidableEq V] {D : V → Ty} {A : V → Prop}

mutual
theorem Expr.mentions_of_assigns : (e : Expr V) → ∀ x, e.assigns x → e.mentions x
  | .const _ _, _, h | .ref _ _, _, h | .atom _, _, h => h.elim
  | .operation _ args, x, h => args.mentions_of_assigns x h
  | .isType e _, x, h | .not e, x, h | .paren e, x, h | .check e, x, h | .trap e, x, h => e.mentions_of_assigns x h
  | .equal a b, x, h | .and a b, x, h | .or a b, x, h | .elvis a b, x, h | .letIn _ a b, x, h =>
    h.imp (a.mentions_of_assigns x) (b.mentions_of_assigns x)
  | .ternary c a b, x, h =>
    h.imp (c.mentions_of_assigns x) (Or.imp (a.mentions_of_assigns x) (b.mentions_of_assigns x))
  | .closure _ _ s, x, h | .query _ s, x, h => s.mentions_of_assigns x h
theorem Args.mentions_of_assigns : (e : Args V) → ∀ x, e.assigns x → e.mentions x
  | .nil, _, h => h.elim
  | .cons e rest, x, h => h.imp (e.mentions_of_assigns x) (rest.mentions_of_assigns x)
theorem Stmt.mentions_of_assigns : (s : Stmt V) → ∀ x, s.assigns x → s.mentions x
  | .empty, _, h | .declNoInit _, _, h | .break, _, h | .continue, _, h => h.elim
  | .seq s t, x, h => h.imp (s.mentions_of_assigns x) (t.mentions_of_assigns x)
  | .assign _ e, x, h => h.imp id (e.mentions_of_assigns x)
  | .decl _ e, x, h | .expr e, x, h | .return e, x, h | .panic e, x, h | .fail e, x, h => e.mentions_of_assigns x h
  | .ifElse e s t, x, h =>
    h.imp (e.mentions_of_assigns x) (Or.imp (s.mentions_of_assigns x) (t.mentions_of_assigns x))
  | .while e s, x, h | .foreach _ _ e s, x, h => h.imp (e.mentions_of_assigns x) (s.mentions_of_assigns x)
  | .match e cs, x, h => h.imp (e.mentions_of_assigns x) (cs.mentions_of_assigns x)
  | .onFail s _ t, x, h => h.imp (s.mentions_of_assigns x) (t.mentions_of_assigns x)
  | .retry args s, x, h => h.imp (args.mentions_of_assigns x) (s.mentions_of_assigns x)
  | .transaction s, x, h => s.mentions_of_assigns x h
theorem Clauses.mentions_of_assigns : (c : Clauses V) → ∀ x, c.assigns x → c.mentions x
  | .nil, _, h => h.elim
  | .clause _ _ s rest, x, h => h.imp (s.mentions_of_assigns x) (rest.mentions_of_assigns x)
  | .guarded _ _ g s rest, x, h =>
    h.imp (g.mentions_of_assigns x) (Or.imp (s.mentions_of_assigns x) (rest.mentions_of_assigns x))
end

/-- An earlier state of the run, to compare with. -/
structure Base (V : Type) where
  state : State V
  /-- A bound on the variables that closures can assign, from that state to the current one. -/
  limit : V → Prop

/-- The state `σ` is as the rules say, where they give `Γ`. -/
structure Inv (D : V → Ty) (B : Base V) (Γ : Env V) (σ : State V) : Prop where
  reached : Γ.reached
  /-- Each value belongs to the declared type. -/
  decl : ∀ x, σ.val x ∈ D x
  /-- Each value belongs to the narrowed type. -/
  ty : ∀ x, σ.val x ∈ Γ.typeOf D x
  /-- Only a captured variable can be assigned by other code. -/
  shared : ∀ x, σ.shared x → Γ.captured x ∧ B.limit x
  /-- A variable that is not assigned has the value that it had in the state `B`, apart from mutation. -/
  kept : ∀ x, ¬ Γ.assigned x → ¬ σ.shared x → ¬ B.state.shared x ∧ Mutated (B.state.val x) (σ.val x)

/-- A comparison with `σ` itself. -/
def Base.at (σ : State V) (limit : V → Prop) : Base V := ⟨σ, limit⟩

theorem mem_typeOf {Γ : Env V} {x : V} {v : Value} (hr : Γ.reached) (hd : v ∈ D x)
    (h : ¬ Γ.captured x → v ∈ Γ.ty x) : v ∈ Γ.typeOf D x := by
  unfold Env.typeOf
  by_cases hc : Γ.captured x
  · rw [if_pos hc]; exact ⟨hr, hd⟩
  · rw [if_neg hc]; exact ⟨hr, h hc⟩

theorem typeOf_ty {Γ : Env V} {x : V} {v : Value} (h : v ∈ Γ.typeOf D x) (hc : ¬ Γ.captured x) : v ∈ Γ.ty x := by
  unfold Env.typeOf at h
  rw [if_neg hc] at h; exact h.2

namespace Inv

variable {B : Base V} {Γ Δ : Env V} {σ τ : State V}

theorem onlyIf {p : Prop} (h : Inv D B Γ σ) (hp : p) : Inv D B (Γ.onlyIf p) σ :=
  ⟨⟨hp, h.reached⟩, h.decl, fun x => mem_typeOf ⟨hp, h.reached⟩ (h.decl x) (typeOf_ty (Γ := Γ) (h.ty x)), h.shared, h.kept⟩

theorem joinLeft (h : Inv D B Γ σ) : Inv D B (Γ.join Δ) σ :=
  ⟨.inl h.reached, h.decl,
    fun x => mem_typeOf (.inl h.reached) (h.decl x) fun hc =>
      .inl ⟨h.reached, typeOf_ty (h.ty x) fun hg => hc (.inl ⟨h.reached, hg⟩)⟩,
    fun x hx => ⟨.inl ⟨h.reached, (h.shared x hx).1⟩, (h.shared x hx).2⟩,
    fun x ha => h.kept x fun hg => ha (.inl ⟨h.reached, hg⟩)⟩

theorem joinRight (h : Inv D B Δ σ) : Inv D B (Γ.join Δ) σ :=
  ⟨.inr h.reached, h.decl,
    fun x => mem_typeOf (.inr h.reached) (h.decl x) fun hc =>
      .inr ⟨h.reached, typeOf_ty (h.ty x) fun hg => hc (.inr ⟨h.reached, hg⟩)⟩,
    fun x hx => ⟨.inr ⟨h.reached, (h.shared x hx).1⟩, (h.shared x hx).2⟩,
    fun x ha => h.kept x fun hg => ha (.inr ⟨h.reached, hg⟩)⟩

theorem other (h : Inv D B Γ σ) (ho : OtherCode D σ τ) : Inv D B Γ τ where
  reached := h.reached
  decl x := by
    rcases ho.2 x with hm | hm
    · exact (D x).closed _ _ hm (h.decl x)
    · exact hm.2
  ty x := by
    rcases ho.2 x with hm | hm
    · exact (Γ.typeOf D x).closed _ _ hm (h.ty x)
    · exact mem_typeOf h.reached hm.2 fun hc => (hc (h.shared x hm.1).1).elim
  shared x hx := h.shared x (by rw [ho.1] at hx; exact hx)
  kept x ha hs := by
    rw [ho.1] at hs
    have hk := h.kept x ha hs
    rcases ho.2 x with hm | hm
    · exact ⟨hk.1, hk.2.trans hm⟩
    · exact (hs hm.1).elim

theorem declare {x : V} {v : Value} (h : Inv D B Γ σ) (hv : v ∈ D x) :
    Inv D B (Γ.declare x (D x)) (σ.declare x v) where
  reached := h.reached
  decl y := by
    show (if y = x then v else σ.val y) ∈ D y
    by_cases hy : y = x
    · rw [if_pos hy]; exact hy ▸ hv
    · rw [if_neg hy]; exact h.decl y
  ty y := by
    have hd : (if y = x then v else σ.val y) ∈ D y := by
      by_cases hy : y = x
      · rw [if_pos hy]; exact hy ▸ hv
      · rw [if_neg hy]; exact h.decl y
    refine mem_typeOf h.reached hd fun hc => ?_
    show (if y = x then v else σ.val y) ∈ (if y = x then D x else Γ.ty y)
    by_cases hy : y = x
    · rw [if_pos hy, if_pos hy]; exact hv
    · rw [if_neg hy, if_neg hy]; exact typeOf_ty (h.ty y) fun hg => hc ⟨hy, hg⟩
  shared y hy := ⟨⟨hy.1, (h.shared y hy.2).1⟩, (h.shared y hy.2).2⟩
  kept y ha hs := by
    have hy : y ≠ x := fun he => ha (.inl he)
    show _ ∧ Mutated _ (if y = x then v else σ.val y)
    rw [if_neg hy]
    exact h.kept y (fun hg => ha (.inr hg)) fun hg => hs ⟨hy, hg⟩

theorem assign {x : V} {v : Value} (h : Inv D B Γ σ) (hv : v ∈ D x) :
    Inv D B (Γ.assign x (D x)) (σ.assign x v) where
  reached := h.reached
  decl y := by
    show (if y = x then v else σ.val y) ∈ D y
    by_cases hy : y = x
    · rw [if_pos hy]; exact hy ▸ hv
    · rw [if_neg hy]; exact h.decl y
  ty y := by
    have hd : (if y = x then v else σ.val y) ∈ D y := by
      by_cases hy : y = x
      · rw [if_pos hy]; exact hy ▸ hv
      · rw [if_neg hy]; exact h.decl y
    refine mem_typeOf h.reached hd fun hc => ?_
    show (if y = x then v else σ.val y) ∈ (if y = x then D x else Γ.ty y)
    by_cases hy : y = x
    · rw [if_pos hy, if_pos hy]; exact hv
    · rw [if_neg hy, if_neg hy]; exact typeOf_ty (h.ty y) hc
  shared := h.shared
  kept y ha hs := by
    have hy : y ≠ x := fun he => ha (.inl he)
    show _ ∧ Mutated _ (if y = x then v else σ.val y)
    rw [if_neg hy]
    exact h.kept y (fun hg => ha (.inr hg)) hs

theorem declareAll : ∀ (xs : List V) {Γ : Env V} {σ τ : State V}, Inv D B Γ σ → DeclareAll D xs σ τ →
    Inv D B (Env.declareAll D xs Γ) τ
  | [], _, _, _, h, hd => by cases hd; exact h
  | x :: xs, _, _, _, h, ⟨_, hv, hd⟩ => declareAll xs (h.declare hv) hd

/-- The type of `x` changes to one that the value of `x` belongs to. -/
theorem narrow {e : Expr V} {f : Ty → Ty} (h : Inv D B Γ σ)
    (hf : ∀ x, e.isRef x → ¬ Γ.captured x → σ.val x ∈ f (Γ.ty x)) : Inv D B (Γ.narrow e f) σ := by
  cases e with
  | ref x T =>
    refine ⟨h.reached, h.decl, fun y => mem_typeOf h.reached (h.decl y) fun hc => ?_, h.shared, h.kept⟩
    show σ.val y ∈ (if y = x then f (Γ.ty x) else Γ.ty y)
    by_cases hy : y = x
    · rw [if_pos hy]; subst hy; exact hf y rfl hc
    · rw [if_neg hy]; exact typeOf_ty (h.ty y) hc
  | _ => exact h

theorem restart (h : Inv D B Γ σ) {limit : V → Prop} (hl : ∀ x, σ.shared x → limit x) :
    Inv D (.at σ limit) Γ.restart σ :=
  ⟨h.reached, h.decl, fun x => mem_typeOf h.reached (h.decl x) (typeOf_ty (Γ := Γ) (h.ty x)),
    fun x hx => ⟨(h.shared x hx).1, hl x hx⟩, fun _ _ hs => ⟨hs, .refl _⟩⟩

theorem capture {W : V → Prop} (h : Inv D B Γ σ) : Inv D B (Γ.capture W) σ :=
  ⟨h.reached, h.decl, fun x => mem_typeOf h.reached (h.decl x) fun hc => typeOf_ty (Γ := Γ) (h.ty x) fun hg => hc (.inl hg),
    fun x hx => ⟨.inl (h.shared x hx).1, (h.shared x hx).2⟩, h.kept⟩

/-- A closure that can assign `W` has been made. -/
theorem share {W W' : V → Prop} (h : Inv D B Γ σ) (hw : ∀ x, W' x → W x ∧ B.limit x) :
    Inv D B (Γ.capture W) ⟨σ.val, fun x => σ.shared x ∨ W' x⟩ where
  reached := h.reached
  decl := h.decl
  ty := h.capture.ty
  shared x hx := by
    rcases hx with hx | hx
    · exact ⟨.inl (h.shared x hx).1, (h.shared x hx).2⟩
    · exact ⟨.inr (hw x hx).1, (hw x hx).2⟩
  kept x ha hs := h.kept x ha fun hg => hs (.inl hg)

/-- From the comparison with a later state `σ₁` to the comparison with `B`. -/
theorem rebase {W limit : V → Prop} {σ₁ : State V} (h : Inv D (.at σ₁ limit) Γ σ) (hl : ∀ x, limit x → B.limit x)
    (hk : ∀ x, ¬ W x → ¬ σ₁.shared x → ¬ B.state.shared x ∧ Mutated (B.state.val x) (σ₁.val x)) :
    Inv D B (Γ.addAssigned W) σ where
  reached := h.reached
  decl := h.decl
  ty x := mem_typeOf h.reached (h.decl x) (typeOf_ty (Γ := Γ) (h.ty x))
  shared x hx := ⟨(h.shared x hx).1, hl x (h.shared x hx).2⟩
  kept x ha hs := by
    have h₁ := h.kept x (fun hg => ha (.inl hg)) hs
    have h₂ := hk x (fun hw => ha (.inr hw)) h₁.1
    exact ⟨h₂.1, h₂.2.trans h₁.2⟩

/-- The next iteration starts as the rules say. -/
theorem again {limit : V → Prop} {σ₁ : State V} (h₁ : Inv D (.at σ₁ limit) Γ σ₁) (h : Inv D (.at σ₁ limit) Δ σ)
    (hl : ∀ x, limit x → Γ.captured x) (hg : GoesRound D Γ Δ) : Inv D (.at σ limit) Γ σ where
  reached := h₁.reached
  decl := h.decl
  ty x := by
    by_cases ha : Δ.assigned x
    · exact hg x h.reached ha _ (h.decl x)
    · refine mem_typeOf h₁.reached (h.decl x) fun hc => ?_
      have hk := h.kept x ha fun hs => hc (hl x (h.shared x hs).2)
      exact (Γ.ty x).closed _ _ hk.2 (typeOf_ty (h₁.ty x) hc)
  shared x hx := ⟨hl x (h.shared x hx).2, (h.shared x hx).2⟩
  kept _ _ hs := ⟨hs, .refl _⟩

theorem later {params : List V} (h : Inv D B Γ σ) (hl : LaterState D A params σ τ) :
    Inv D (.at τ fun _ => True) (Γ.later D A params) τ := by
  have hd : ∀ x, τ.val x ∈ D x := fun x => by
    by_cases hx : x ∈ params
    · exact (hl.2 x).1 hx
    · rcases (hl.2 x).2 hx with hm | hm
      · exact (D x).closed _ _ hm (h.decl x)
      · exact hm.2
  refine ⟨h.reached, hd, fun x => mem_typeOf h.reached (hd x) fun hc => ?_, fun x hx => ⟨(hl.1 x).1 hx, trivial⟩,
    fun _ _ hs => ⟨hs, .refl _⟩⟩
  show τ.val x ∈ (if x ∈ params then D x else Γ.typeOf D x)
  by_cases hx : x ∈ params
  · rw [if_pos hx]; exact hd x
  · rw [if_neg hx]
    rcases (hl.2 x).2 hx with hm | hm
    · exact (Γ.typeOf D x).closed _ _ hm (h.ty x)
    · exact (hc ⟨hm.1, hx⟩).elim

end Inv

/-! ## What is proved for each kind of construct -/

/-- The outcome `r` of an expression, in the state `τ`, is as the rules `o` say. -/
def OkE (D : V → Ty) (B : Base V) (o : EOut V) (τ : State V) : ERes → Prop
  | .val v => v ∈ o.ty ∧ (v = .ofBool true → Inv D B o.onTrue τ) ∧ (v ≠ .ofBool true → Inv D B o.onFalse τ)
  | .jump j => Inv D B (o.jump j) τ
  | .wrongType => False

def OkArgs (D : V → Ty) (B : Base V) (o : ArgsOut V) (τ : State V) : ArgsRes → Prop
  | .vals vs => AllBelong vs o.tys ∧ Inv D B o.after τ
  | .jump j => Inv D B (o.jump j) τ
  | .wrongType => False

def OkS (D : V → Ty) (B : Base V) (o : SOut V) (τ : State V) : SRes → Prop
  | .normal => Inv D B o.normal τ
  | .jump j => Inv D B (o.jump j) τ
  | .wrongType => False

/-- `A` and `B` cover a construct that assigns `as` and has closures that mention `cs`. -/
def Fits (A : V → Prop) (B : Base V) (as cs : V → Prop) : Prop :=
  (∀ x, as x → A x) ∧ ∀ x, A x → cs x → B.limit x

theorem Fits.mono {B : Base V} {as cs as' cs' : V → Prop} (h : Fits A B as cs) (ha : ∀ x, as' x → as x)
    (hc : ∀ x, cs' x → cs x) : Fits A B as' cs' := ⟨fun x hx => h.1 x (ha x hx), fun x hA hx => h.2 x hA (hc x hx)⟩

def SoundE (D : V → Ty) (A : V → Prop) (e : Expr V) : Prop := ∀ Γ B σ r τ, Fits A B e.assigns e.captures →
  CheckE D A e Γ → Inv D B Γ σ → GE D A e σ r τ → OkE D B (FE D A e Γ) τ r

def SoundArgs (D : V → Ty) (A : V → Prop) (e : Args V) : Prop := ∀ Γ B σ r τ, Fits A B e.assigns e.captures →
  CheckArgs D A e Γ → Inv D B Γ σ → GArgs D A e σ r τ → OkArgs D B (FArgs D A e Γ) τ r

def SoundS (D : V → Ty) (A : V → Prop) (s : Stmt V) : Prop := ∀ Γ B σ r τ, Fits A B s.assigns s.captures →
  CheckS D A s Γ → Inv D B Γ σ → GS D A s σ r τ → OkS D B (FS D A s Γ) τ r

section lemmas
variable {B : Base V} {Γ Δ : Env V} {σ τ : State V} {o : EOut V} {v : Value}

theorem OkE.after (h : OkE D B o τ (.val v)) : Inv D B o.after τ := by
  by_cases hv : v = .ofBool true
  · exact (h.2.1 hv).joinLeft
  · exact (h.2.2 hv).joinRight

/-- A value of an expression with the rules `EOut.of T Γ Δ jump`. -/
theorem okOf {T : Ty} {jump : Jump → Env V} (hv : v ∈ T) (ht : v = .ofBool true → Inv D B Γ τ)
    (hf : v ≠ .ofBool true → Inv D B Δ τ) : OkE D B (.of T Γ Δ jump) τ (.val v) :=
  ⟨hv, fun h => (ht h).onlyIf (h ▸ hv), fun h => (hf h).onlyIf ⟨v, hv, h⟩⟩

theorem jumpLeft {j k : Jump → Env V} {i : Jump} (h : Inv D B (j i) τ) : Inv D B (joinJumps j k i) τ := h.joinLeft
theorem jumpRight {j k : Jump → Env V} {i : Jump} (h : Inv D B (k i) τ) : Inv D B (joinJumps j k i) τ := h.joinRight

theorem jumpKeep {jump : Jump → Env V} {i j : Jump} (h : Inv D B (jump j) τ) : Inv D B (addJump jump i Γ j) τ := by
  unfold addJump; split
  · exact h.joinLeft
  · exact h

theorem jumpAdd {jump : Jump → Env V} {i : Jump} (h : Inv D B Γ τ) : Inv D B (addJump jump i Γ i) τ := by
  unfold addJump; rw [if_pos rfl]; exact h.joinRight

theorem jumpDrop {jump : Jump → Env V} {i j : Jump} (h : Inv D B (jump j) τ) (hj : j ≠ i) :
    Inv D B (dropJump jump i j) τ := by
  unfold dropJump; rw [if_neg hj]; exact h

theorem mem_results {p q : Prop} {b : Bool} (ht : b = true → p) (hf : b = false → q) :
    Value.ofBool b ∈ Ty.results p q := by
  cases b
  · exact .inr ⟨rfl, hf rfl⟩
  · exact .inl ⟨rfl, ht rfl⟩

theorem ofBool_true_iff {b : Bool} : Value.ofBool b = .ofBool true ↔ b = true :=
  ⟨ofBool_inj, fun h => by rw [h]⟩

theorem false_ne_true : Value.ofBool false ≠ .ofBool true := fun h => by cases ofBool_inj h

/-- The value of a variable reference is the value of the variable. -/
theorem ref_value {e : Expr V} {x : V} (hx : e.isRef x) (h : GE D A e σ (.val v) τ) : v = τ.val x := by
  cases e with
  | ref y T =>
    cases (show x = y from hx)
    rcases h.2 with h | h
    · cases h.2; rfl
    · cases h.2
  | _ => exact (show False from hx).elim

end lemmas

/-! ## Expressions -/

section expressions
variable {B : Base V} {Γ : Env V} {σ τ : State V} {r : ERes}

theorem sound_const {u : Value} {h : u.shape.basic.simple = true} : SoundE D A (.const u h) := by
  rintro Γ B σ r τ - - hi ⟨ho, rfl⟩
  exact okOf (T := .single u h) rfl (fun _ => hi.other ho) fun _ => hi.other ho

theorem sound_ref {x : V} {T : Ty} : SoundE D A (.ref x T) := by
  rintro Γ B σ r τ - hc hi ⟨ho, h⟩
  have hi' := hi.other ho
  rcases h with ⟨_, rfl⟩ | ⟨hn, _⟩
  · exact okOf (hi'.ty x) (fun _ => hi') fun _ => hi'
  · exact (hn (hc _ (hi'.ty x))).elim

theorem sound_atom {T : Ty} : SoundE D A (.atom T) := by
  rintro Γ B σ r τ - - hi ⟨ho, v, hv, rfl⟩
  exact okOf hv (fun _ => hi.other ho) fun _ => hi.other ho

theorem sound_operation {o : Op} {args : Args V} (ih : SoundArgs D A args) : SoundE D A (.operation o args) := by
  intro Γ B σ r τ hf hc hi h
  rcases h with ⟨j, h, rfl⟩ | ⟨h, rfl⟩ | ⟨vs, σ₁, h, ho, h'⟩
  · exact jumpKeep (ih Γ B _ _ _ hf hc hi h)
  · exact ih Γ B _ _ _ hf hc hi h
  · have h₁ := ih Γ B _ _ _ hf hc hi h
    have h₂ := h₁.2.other ho
    rcases h' with rfl | ⟨w, hw, rfl⟩
    · exact jumpAdd (i := .panic) (jump := (FArgs D A args Γ).jump) h₂
    · exact okOf (o.sound _ _ _ h₁.1 hw) (fun _ => h₂) fun _ => h₂

theorem sound_isType {e : Expr V} {T : Ty} (ih : SoundE D A e) : SoundE D A (.isType e T) := by
  intro Γ B σ r τ hf hc hi h
  rcases h with ⟨j, h, rfl⟩ | ⟨h, rfl⟩ | ⟨v, b, h, hb, rfl⟩
  · exact ih Γ B _ _ _ hf hc hi h
  · exact ih Γ B _ _ _ hf hc hi h
  · have h₁ := ih Γ B _ _ _ hf hc hi h
    have h₂ := h₁.after
    refine okOf (mem_results (fun ht => ⟨v, h₁.1, hb.1 ht⟩) fun hn => ⟨v, h₁.1, fun hT => ?_⟩) (fun ht => ?_) fun hn => ?_
    · rw [hb.2 hT] at hn; cases hn
    · refine h₂.narrow fun x hx hcap => ⟨typeOf_ty (h₂.ty x) hcap, ?_⟩
      rw [← ref_value hx h]; exact hb.1 (ofBool_true_iff.1 ht)
    · refine h₂.narrow fun x hx hcap => ⟨typeOf_ty (h₂.ty x) hcap, fun hT => hn (ofBool_true_iff.2 (hb.2 ?_))⟩
      rw [ref_value hx h]; exact hT

theorem whenEqual_mem {A₀ B₀ : Ty} {v w : Value} (hv : v ∈ A₀) (hw : w ∈ B₀) (h : v.shape = w.shape) :
    v ∈ Ty.whenEqual B₀ A₀ := by
  unfold Ty.whenEqual
  split
  · next hs =>
    obtain ⟨u, hu, hb⟩ := hs
    have hwu := (hb w).1 hw
    have : v = w := Value.eq_of_simple h (by rw [h, hwu]; exact hu)
    exact ⟨hv, this ▸ hw⟩
  · exact hv

theorem whenNotEqual_mem {A₀ B₀ : Ty} {v w : Value} (hv : v ∈ A₀) (hw : w ∈ B₀) (h : v.shape ≠ w.shape) :
    v ∈ Ty.whenNotEqual B₀ A₀ := by
  unfold Ty.whenNotEqual
  split
  · next hs =>
    obtain ⟨u, _, hb⟩ := hs
    exact ⟨hv, fun hvb => h (by rw [(hb v).1 hvb, (hb w).1 hw])⟩
  · exact hv

theorem sound_equal {a b : Expr V} (iha : SoundE D A a) (ihb : SoundE D A b) : SoundE D A (.equal a b) := by
  intro Γ B σ r τ hf hc hi h
  have hfa := hf.mono (fun _ => .inl) (fun _ => .inl)
  have hfb := hf.mono (fun _ => .inr) (fun _ => .inr)
  rcases h with ⟨j, h, rfl⟩ | ⟨h, rfl⟩ | ⟨v, σ₁, h, h'⟩
  · exact jumpLeft (iha Γ B _ _ _ hfa hc.1 hi h)
  · exact iha Γ B _ _ _ hfa hc.1 hi h
  · have h₁ := iha Γ B _ _ _ hfa hc.1 hi h
    have i₁ := h₁.after
    rcases h' with ⟨j, h', rfl⟩ | ⟨h', rfl⟩ | ⟨w, v', c, h', hm, hc', rfl⟩
    · exact jumpRight (ihb _ B _ _ _ hfb hc.2.1 i₁ h')
    · exact ihb _ B _ _ _ hfb hc.2.1 i₁ h'
    · have h₂ := ihb _ B _ _ _ hfb hc.2.1 i₁ h'
      have i₂ := h₂.after
      have hv' := (FE D A a Γ).ty.closed _ _ hm h₁.1
      /- If `a` is a variable, it still holds `v`. -/
      have ha : ∀ x, a.isRef x → ¬ (FE D A b (FE D A a Γ).after).after.captured x → Mutated v (τ.val x) := by
        intro x hx hcap
        have hr := ihb _ (.at σ₁ fun _ => True) _ _ _ ⟨hfb.1, fun _ _ _ => trivial⟩ (hc.2.2 x hx).1
          (i₁.restart fun _ _ => trivial) h'
        rw [ref_value hx h]
        exact (hr.after.kept x (hc.2.2 x hx).2 fun hs => hcap (i₂.shared x hs).1).2
      have hb : ∀ x, b.isRef x → w = τ.val x := fun x hx => ref_value hx h'
      have both : ∀ (f : Ty → Ty → Ty), (∀ A₀ B₀, v' ∈ A₀ → w ∈ B₀ → v' ∈ f B₀ A₀) →
          (∀ A₀ B₀, w ∈ A₀ → v' ∈ B₀ → w ∈ f B₀ A₀) →
          Inv D B (((FE D A b (FE D A a Γ).after).after.narrow a (f (FE D A b (FE D A a Γ).after).ty)).narrow b
            (f (FE D A a Γ).ty)) τ := by
        intro f hf₁ hf₂
        have i₃ : Inv D B ((FE D A b (FE D A a Γ).after).after.narrow a (f (FE D A b (FE D A a Γ).after).ty)) τ := by
          refine i₂.narrow fun x hx hcap => ?_
          have hmx := hm.symm.trans (ha x hx hcap)
          exact (f _ _).closed _ _ hmx (hf₁ _ _ (Ty.closed _ _ _ hmx.symm (typeOf_ty (i₂.ty x) hcap)) h₂.1)
        refine i₃.narrow fun x hx hcap => ?_
        have hw := typeOf_ty (i₃.ty x) hcap
        rw [← hb x hx] at hw ⊢
        exact hf₂ _ _ hw hv'
      refine okOf (mem_results (fun ht => ⟨v', w, hv', h₂.1, hc'.1 ht⟩)
        fun hn => ⟨v', w, hv', h₂.1, fun he => ?_⟩) (fun ht => ?_) fun hn => ?_
      · rw [hc'.2 he] at hn; cases hn
      · have he := hc'.1 (ofBool_true_iff.1 ht)
        exact both _ (fun _ _ h₁ h₂ => whenEqual_mem h₁ h₂ he) fun _ _ h₁ h₂ => whenEqual_mem h₁ h₂ he.symm
      · have he : v'.shape ≠ w.shape := fun he => hn (ofBool_true_iff.2 (hc'.2 he))
        exact both _ (fun _ _ h₁ h₂ => whenNotEqual_mem h₁ h₂ he) fun _ _ h₁ h₂ => whenNotEqual_mem h₁ h₂ fun hs => he hs.symm

theorem sound_not {e : Expr V} (ih : SoundE D A e) : SoundE D A (.not e) := by
  intro Γ B σ r τ hf hc hi h
  rcases h with ⟨j, h, rfl⟩ | ⟨h, rfl⟩ | ⟨b, h, rfl⟩
  · exact ih Γ B _ _ _ hf hc.1 hi h
  · exact ih Γ B _ _ _ hf hc.1 hi h
  · have h₁ := ih Γ B _ _ _ hf hc.1 hi h
    cases b
    · exact okOf (.inl ⟨rfl, h₁.1⟩) (fun _ => h₁.2.2 false_ne_true) fun hn => (hn rfl).elim
    · exact okOf (.inr ⟨rfl, h₁.1⟩) (fun ht => (false_ne_true ht).elim) fun _ => h₁.2.1 rfl

/-- An outcome of the second part of an expression. -/
theorem okPart {o : EOut V} {T : Ty} {Γ' Δ' : Env V} {jump : Jump → Env V} (h : OkE D B o τ r) (hT : o.ty ⊆ T)
    (ht : Inv D B o.onTrue τ → Inv D B Γ' τ) (hf : Inv D B o.onFalse τ → Inv D B Δ' τ)
    (hj : ∀ j, Inv D B (o.jump j) τ → Inv D B (jump j) τ) : OkE D B (.of T Γ' Δ' jump) τ r := by
  cases r with
  | val v => exact okOf (hT _ h.1) (fun hv => ht (h.2.1 hv)) fun hv => hf (h.2.2 hv)
  | jump j => exact hj j h
  | wrongType => exact h

theorem sound_and {a b : Expr V} (iha : SoundE D A a) (ihb : SoundE D A b) : SoundE D A (.and a b) := by
  intro Γ B σ r τ hf hc hi h
  have hfa := hf.mono (fun _ => .inl) (fun _ => .inl)
  have hfb := hf.mono (fun _ => .inr) (fun _ => .inr)
  rcases h with ⟨j, h, rfl⟩ | ⟨h, rfl⟩ | ⟨h, rfl⟩ | ⟨σ₁, h, h'⟩
  · exact jumpLeft (iha Γ B _ _ _ hfa hc.1 hi h)
  · exact iha Γ B _ _ _ hfa hc.1 hi h
  · have h₁ := iha Γ B _ _ _ hfa hc.1 hi h
    exact okOf (.inl (.inr ⟨rfl, h₁.1⟩)) (fun ht => (false_ne_true ht).elim) fun _ => (h₁.2.2 false_ne_true).joinLeft
  · have h₁ := iha Γ B _ _ _ hfa hc.1 hi h
    exact okPart (ihb _ B _ _ _ hfb hc.2.2 (h₁.2.1 rfl) h') (fun _ hv => .inr ⟨h₁.1, hv⟩) id Inv.joinRight
      fun _ => jumpRight

theorem sound_or {a b : Expr V} (iha : SoundE D A a) (ihb : SoundE D A b) : SoundE D A (.or a b) := by
  intro Γ B σ r τ hf hc hi h
  have hfa := hf.mono (fun _ => .inl) (fun _ => .inl)
  have hfb := hf.mono (fun _ => .inr) (fun _ => .inr)
  rcases h with ⟨j, h, rfl⟩ | ⟨h, rfl⟩ | ⟨h, rfl⟩ | ⟨σ₁, h, h'⟩
  · exact jumpLeft (iha Γ B _ _ _ hfa hc.1 hi h)
  · exact iha Γ B _ _ _ hfa hc.1 hi h
  · have h₁ := iha Γ B _ _ _ hfa hc.1 hi h
    exact okOf (.inl (.inl ⟨rfl, h₁.1⟩)) (fun _ => (h₁.2.1 rfl).joinLeft) fun hn => (hn rfl).elim
  · have h₁ := iha Γ B _ _ _ hfa hc.1 hi h
    exact okPart (ihb _ B _ _ _ hfb hc.2.2 (h₁.2.2 false_ne_true) h') (fun _ hv => .inr ⟨h₁.1, hv⟩) Inv.joinRight id
      fun _ => jumpRight

theorem sound_ternary {c a b : Expr V} (ihc : SoundE D A c) (iha : SoundE D A a) (ihb : SoundE D A b) :
    SoundE D A (.ternary c a b) := by
  intro Γ B σ r τ hf hc hi h
  have hfc := hf.mono (fun _ => .inl) (fun _ => .inl)
  have hfa := hf.mono (fun _ h => .inr (.inl h)) (fun _ h => .inr (.inl h))
  have hfb := hf.mono (fun _ h => .inr (.inr h)) (fun _ h => .inr (.inr h))
  rcases h with ⟨j, h, rfl⟩ | ⟨h, rfl⟩ | ⟨σ₁, h, h'⟩ | ⟨σ₁, h, h'⟩
  · exact jumpLeft (ihc Γ B _ _ _ hfc hc.1 hi h)
  · exact ihc Γ B _ _ _ hfc hc.1 hi h
  · have h₁ := ihc Γ B _ _ _ hfc hc.1 hi h
    exact okPart (iha _ B _ _ _ hfa hc.2.2.1 (h₁.2.1 rfl) h') (fun _ hv => .inl ⟨h₁.1, hv⟩) Inv.joinLeft Inv.joinLeft
      fun _ hj => jumpRight (jumpLeft hj)
  · have h₁ := ihc Γ B _ _ _ hfc hc.1 hi h
    exact okPart (ihb _ B _ _ _ hfb hc.2.2.2 (h₁.2.2 false_ne_true) h') (fun _ hv => .inr ⟨h₁.1, hv⟩) Inv.joinRight
      Inv.joinRight fun _ hj => jumpRight (jumpRight hj)

theorem sound_elvis {a b : Expr V} (iha : SoundE D A a) (ihb : SoundE D A b) : SoundE D A (.elvis a b) := by
  intro Γ B σ r τ hf hc hi h
  have hfa := hf.mono (fun _ => .inl) (fun _ => .inl)
  have hfb := hf.mono (fun _ => .inr) (fun _ => .inr)
  rcases h with ⟨j, h, rfl⟩ | ⟨h, rfl⟩ | ⟨v, h, hn, rfl⟩ | ⟨σ₁, h, h'⟩
  · exact jumpLeft (iha Γ B _ _ _ hfa hc.1 hi h)
  · exact iha Γ B _ _ _ hfa hc.1 hi h
  · have h₁ := iha Γ B _ _ _ hfa hc.1 hi h
    exact okOf (.inl ⟨h₁.1, hn⟩) (fun ht => (h₁.2.1 ht).joinLeft) fun ht => (h₁.2.2 ht).joinLeft
  · have h₁ := iha Γ B _ _ _ hfa hc.1 hi h
    exact okPart (ihb _ B _ _ _ hfb hc.2 (h₁.2.2 (nil_ne_ofBool true)) h') (fun _ hv => .inr ⟨h₁.1, hv⟩) Inv.joinRight
      Inv.joinRight fun _ => jumpRight

theorem sound_letIn {x : V} {e body : Expr V} (ihe : SoundE D A e) (ihb : SoundE D A body) :
    SoundE D A (.letIn x e body) := by
  intro Γ B σ r τ hf hc hi h
  have hfa := hf.mono (fun _ => .inl) (fun _ => .inl)
  have hfb := hf.mono (fun _ => .inr) (fun _ => .inr)
  rcases h with ⟨j, h, rfl⟩ | ⟨h, rfl⟩ | ⟨v, σ₁, h, h'⟩
  · exact jumpLeft (ihe Γ B _ _ _ hfa hc.1 hi h)
  · exact ihe Γ B _ _ _ hfa hc.1 hi h
  · have h₁ := ihe Γ B _ _ _ hfa hc.1 hi h
    have h₂ := ihb _ B _ _ _ hfb hc.2.2 (h₁.after.declare (hc.2.1 _ h₁.1)) h'
    cases r with
    | val w => exact h₂
    | jump j => exact jumpRight h₂
    | wrongType => exact h₂

theorem sound_check {e : Expr V} (ih : SoundE D A e) : SoundE D A (.check e) := by
  intro Γ B σ r τ hf hc hi h
  rcases h with ⟨j, h, rfl⟩ | ⟨h, rfl⟩ | ⟨v, h, h'⟩
  · exact jumpKeep (ih Γ B _ _ _ hf hc hi h)
  · exact ih Γ B _ _ _ hf hc hi h
  · have h₁ := ih Γ B _ _ _ hf hc hi h
    rcases h' with ⟨he, rfl⟩ | ⟨he, rfl⟩
    · exact jumpAdd (i := .fail) (jump := (FE D A e Γ).jump) (h₁.after.onlyIf ⟨v, h₁.1, he⟩)
    · exact okOf ⟨h₁.1, he⟩ (fun _ => h₁.after) fun _ => h₁.after

theorem sound_trap {e : Expr V} (ih : SoundE D A e) : SoundE D A (.trap e) := by
  intro Γ B σ r τ hf hc hi h
  rcases h with ⟨h, hr⟩ | ⟨h, v, hv, rfl⟩
  · have h₁ := ih Γ B _ _ _ hf hc hi h
    cases r with
    | val v => exact okOf (.inl h₁.1) (fun _ => h₁.after.joinLeft) fun _ => h₁.after.joinLeft
    | jump j => exact jumpDrop (i := .panic) h₁ fun hj => hr (by rw [hj])
    | wrongType => exact h₁
  · have h₁ : Inv D B ((FE D A e Γ).jump .panic) τ := ih Γ B _ _ _ hf hc hi h
    exact okOf (.inr hv) (fun _ => h₁.joinRight) fun _ => h₁.joinRight

theorem sound_closure {T : Ty} {params : List V} {body : Stmt V} (ih : SoundS D A body) :
    SoundE D A (.closure T params body) := by
  intro Γ B σ r τ hf hc hi h
  rcases h with ⟨v, σ₁, hv, ho, rfl, rfl⟩ | ⟨σ₁, hl, h, _⟩
  · have h₁ := (hi.other ho).share (W := fun x => A x ∧ body.mentions x) (W' := body.assigns) fun x hx =>
      have hm := body.mentions_of_assigns x hx
      ⟨⟨hf.1 x hx, hm⟩, hf.2 x (hf.1 x hx) hm⟩
    exact okOf hv (fun _ => h₁) fun _ => h₁
  · exact (ih _ _ _ _ _ ⟨hf.1, fun _ _ _ => trivial⟩ hc (hi.later hl) h).elim

theorem sound_query {T : Ty} {s : Stmt V} (ih : SoundS D A s) : SoundE D A (.query T s) := by
  intro Γ B σ r τ hf hc hi h
  rcases h with ⟨j, h, hj, rfl⟩ | ⟨h, rfl⟩ | ⟨v, h, hv, rfl⟩
  · exact jumpDrop (i := .early) (ih Γ B _ _ _ hf hc hi h) hj
  · exact ih Γ B _ _ _ hf hc hi h
  · have h₁ : Inv D B ((FS D A s Γ).normal.join ((FS D A s Γ).jump .early)) τ := by
      rcases h with h | h
      · exact Inv.joinLeft (ih Γ B _ _ _ hf hc hi h)
      · exact Inv.joinRight (ih Γ B _ _ _ hf hc hi h)
    exact okOf hv (fun _ => h₁) fun _ => h₁

theorem sound_nil : SoundArgs D A (.nil : Args V) := by
  rintro Γ B σ r τ - - hi ⟨rfl, rfl⟩
  exact ⟨trivial, hi⟩

theorem sound_cons {e : Expr V} {rest : Args V} (ihe : SoundE D A e) (ihr : SoundArgs D A rest) :
    SoundArgs D A (.cons e rest) := by
  intro Γ B σ r τ hf hc hi h
  have hfa := hf.mono (fun _ => .inl) (fun _ => .inl)
  have hfb := hf.mono (fun _ => .inr) (fun _ => .inr)
  rcases h with ⟨j, h, rfl⟩ | ⟨h, rfl⟩ | ⟨v, σ₁, h, h'⟩
  · exact jumpLeft (ihe Γ B _ _ _ hfa hc.1 hi h)
  · exact ihe Γ B _ _ _ hfa hc.1 hi h
  · have h₁ := ihe Γ B _ _ _ hfa hc.1 hi h
    rcases h' with ⟨j, h', rfl⟩ | ⟨h', rfl⟩ | ⟨vs, h', rfl⟩
    · exact jumpRight (ihr _ B _ _ _ hfb hc.2 h₁.after h')
    · exact ihr _ B _ _ _ hfb hc.2 h₁.after h'
    · have h₂ := ihr _ B _ _ _ hfb hc.2 h₁.after h'
      exact ⟨⟨h₁.1, h₂.1⟩, h₂.2⟩

end expressions

/-! ## Statements -/

section statements
variable {B : Base V} {Γ : Env V} {σ τ : State V} {r : SRes}

/-- A statement that evaluates `e` and then makes a jump. -/
theorem okJump {e : Expr V} (ih : SoundE D A e) {k : Jump} (hf : Fits A B e.assigns e.captures)
    (hc : CheckE D A e Γ) (hi : Inv D B Γ σ)
    (h : (∃ j, GE D A e σ (.jump j) τ ∧ r = .jump j) ∨ (GE D A e σ .wrongType τ ∧ r = .wrongType) ∨
      ∃ v, GE D A e σ (.val v) τ ∧ r = .jump k) :
    OkS D B ⟨.unreached, addJump (FE D A e Γ).jump k (FE D A e Γ).after⟩ τ r := by
  rcases h with ⟨j, h, rfl⟩ | ⟨h, rfl⟩ | ⟨v, h, rfl⟩
  · exact jumpKeep (ih Γ B _ _ _ hf hc hi h)
  · exact ih Γ B _ _ _ hf hc hi h
  · exact jumpAdd (i := k) (jump := (FE D A e Γ).jump) (ih Γ B _ _ _ hf hc hi h).after

theorem okLeft {a b : SOut V} (h : OkS D B a τ r) :
    OkS D B ⟨a.normal.join b.normal, joinJumps a.jump b.jump⟩ τ r := by
  cases r with
  | normal => exact Inv.joinLeft h
  | jump j => exact jumpLeft h
  | wrongType => exact h

theorem okRight {a b : SOut V} (h : OkS D B b τ r) :
    OkS D B ⟨a.normal.join b.normal, joinJumps a.jump b.jump⟩ τ r := by
  cases r with
  | normal => exact Inv.joinRight h
  | jump j => exact jumpRight h
  | wrongType => exact h

theorem okJumpRight {n : Env V} {j k : Jump → Env V} (h : OkS D B ⟨n, k⟩ τ r) : OkS D B ⟨n, joinJumps j k⟩ τ r := by
  cases r with
  | normal => exact h
  | jump i => exact jumpRight h
  | wrongType => exact h

theorem sound_seq {s t : Stmt V} (ihs : SoundS D A s) (iht : SoundS D A t) : SoundS D A (.seq s t) := by
  intro Γ B σ r τ hf hc hi h
  have hfa := hf.mono (fun _ => .inl) (fun _ => .inl)
  have hfb := hf.mono (fun _ => .inr) (fun _ => .inr)
  rcases h with ⟨h, hr⟩ | ⟨σ₁, h, h'⟩
  · have h₁ := ihs Γ B _ _ _ hfa hc.1 hi h
    cases r with
    | normal => exact (hr rfl).elim
    | jump j => exact jumpLeft h₁
    | wrongType => exact h₁
  · have h₂ := iht _ B _ _ _ hfb hc.2 (ihs Γ B _ _ _ hfa hc.1 hi h) h'
    exact okJumpRight (n := (FS D A t (FS D A s Γ).normal).normal) h₂

theorem sound_decl {x : V} {e : Expr V} (ih : SoundE D A e) : SoundS D A (.decl x e) := by
  intro Γ B σ r τ hf hc hi h
  rcases h with ⟨j, h, rfl⟩ | ⟨h, rfl⟩ | ⟨v, σ₁, h, rfl, rfl⟩
  · exact ih Γ B _ _ _ hf hc.1 hi h
  · exact ih Γ B _ _ _ hf hc.1 hi h
  · have h₁ := ih Γ B _ _ _ hf hc.1 hi h
    exact h₁.after.declare (hc.2 _ h₁.1)

theorem sound_assign {x : V} {e : Expr V} (ih : SoundE D A e) : SoundS D A (.assign x e) := by
  intro Γ B σ r τ hf hc hi h
  have hf := hf.mono (fun _ => .inr) (fun _ => id)
  rcases h with ⟨j, h, rfl⟩ | ⟨h, rfl⟩ | ⟨v, σ₁, h, rfl, rfl⟩
  · exact ih Γ B _ _ _ hf hc.1 hi h
  · exact ih Γ B _ _ _ hf hc.1 hi h
  · have h₁ := ih Γ B _ _ _ hf hc.1 hi h
    exact h₁.after.assign (hc.2 _ h₁.1)

theorem sound_expr {e : Expr V} (ih : SoundE D A e) : SoundS D A (.expr e) := by
  intro Γ B σ r τ hf hc hi h
  rcases h with ⟨j, h, rfl⟩ | ⟨h, rfl⟩ | ⟨v, h, rfl⟩
  · exact ih Γ B _ _ _ hf hc hi h
  · exact ih Γ B _ _ _ hf hc hi h
  · exact (ih Γ B _ _ _ hf hc hi h).after

theorem sound_ifElse {e : Expr V} {s t : Stmt V} (ihe : SoundE D A e) (ihs : SoundS D A s) (iht : SoundS D A t) :
    SoundS D A (.ifElse e s t) := by
  intro Γ B σ r τ hf hc hi h
  have hfc := hf.mono (fun _ => .inl) (fun _ => .inl)
  have hfa := hf.mono (fun _ h => .inr (.inl h)) (fun _ h => .inr (.inl h))
  have hfb := hf.mono (fun _ h => .inr (.inr h)) (fun _ h => .inr (.inr h))
  rcases h with ⟨j, h, rfl⟩ | ⟨h, rfl⟩ | ⟨σ₁, h, h'⟩ | ⟨σ₁, h, h'⟩
  · exact jumpLeft (ihe Γ B _ _ _ hfc hc.1 hi h)
  · exact ihe Γ B _ _ _ hfc hc.1 hi h
  · have h₁ := ihe Γ B _ _ _ hfc hc.1 hi h
    exact okJumpRight (okLeft (ihs _ B _ _ _ hfa hc.2.2.1 (h₁.2.1 rfl) h'))
  · have h₁ := ihe Γ B _ _ _ hfc hc.1 hi h
    exact okJumpRight (okRight (iht _ B _ _ _ hfb hc.2.2.2 (h₁.2.2 false_ne_true) h'))

/-- The comparison of the start of an iteration with `B`. `W` is the variables that can have been assigned before it. -/
def KeptTo (B : Base V) (W : V → Prop) (σ : State V) : Prop :=
  ∀ x, ¬ W x → ¬ σ.shared x → ¬ B.state.shared x ∧ Mutated (B.state.val x) (σ.val x)

theorem KeptTo.next {W limit : V → Prop} {Δ : Env V} (hk : KeptTo B W σ) (h : Inv D (.at σ limit) Δ τ)
    (hw : ∀ x, Δ.assigned x → W x) : KeptTo B W τ := fun x hx hs =>
  have h₁ := h.kept x (fun ha => hx (hw x ha)) hs
  have h₂ := hk x hx h₁.1
  ⟨h₂.1, h₂.2.trans h₁.2⟩

theorem sound_while {e : Expr V} {s : Stmt V} (ihe : SoundE D A e) (ihs : SoundS D A s) :
    SoundS D A (.while e s) := by
  intro Γ B σ r τ hf hc hi h
  let Δ := Γ.loopStart A fun x => e.captures x ∨ s.captures x
  let limit := fun x => B.limit x ∧ Δ.captured x
  let a := FE D A e Δ
  let b := FS D A s a.onTrue
  let W := fun x => Γ.assigned x ∨ b.normal.assigned x ∨ (b.jump .cont).assigned x
  have hl : ∀ x, limit x → Δ.captured x := fun _ hx => hx.2
  have hB : ∀ x, limit x → B.limit x := fun _ hx => hx.1
  have hfe : ∀ σ, Fits A (.at σ limit) e.assigns e.captures := fun _ =>
    ⟨fun x hx => hf.1 x (.inl hx), fun x hA hx => ⟨hf.2 x hA (.inl hx), .inr ⟨hA, .inl hx⟩⟩⟩
  have hfs : ∀ σ, Fits A (.at σ limit) s.assigns s.captures := fun _ =>
    ⟨fun x hx => hf.1 x (.inr hx), fun x hA hx => ⟨hf.2 x hA (.inr hx), .inr ⟨hA, .inr hx⟩⟩⟩
  have hi₀ : Inv D (.at σ limit) Δ σ :=
    (hi.capture (W := fun x => A x ∧ (e.captures x ∨ s.captures x))).restart fun x hx =>
      ⟨(hi.shared x hx).2, .inl (hi.shared x hx).1⟩
  have hk₀ : KeptTo B W σ := fun x hx hs => hi.kept x (fun ha => hx (.inl ha)) hs
  have hc' : CheckE D A e Δ ∧ a.ty ⊆ .boolean ∧ CheckS D A s a.onTrue ∧ GoesRound D Δ b.normal ∧
      GoesRound D Δ (b.jump .cont) := hc
  show OkS D B ⟨(a.onFalse.join (b.jump .brk)).addAssigned W,
    fun j => (joinJumps a.jump (dropJump (dropJump b.jump .brk) .cont) j).addAssigned W⟩ τ r
  have h' : WhileRun (GE D A e) (GS D A s) σ r τ := h
  clear hi h hc
  induction h' with
  | condJump h => exact (jumpLeft (ihe _ _ _ _ _ (hfe _) hc'.1 hi₀ h)).rebase hB hk₀
  | condWrong h => exact ihe _ _ _ _ _ (hfe _) hc'.1 hi₀ h
  | done h hv => exact (((ihe _ _ _ _ _ (hfe _) hc'.1 hi₀ h).2.2 hv).joinLeft).rebase hB hk₀
  | «break» h h₁ =>
    have i₁ := (ihe _ _ _ _ _ (hfe _) hc'.1 hi₀ h).2.1 rfl
    have i₂ : Inv D _ (b.jump .brk) _ := ihs _ _ _ _ _ (hfs _) hc'.2.2.1 i₁ h₁
    exact i₂.joinRight.rebase hB hk₀
  | bodyJump h h₁ hb hn =>
    have i₁ := (ihe _ _ _ _ _ (hfe _) hc'.1 hi₀ h).2.1 rfl
    exact (jumpRight (jumpDrop (jumpDrop (ihs _ _ _ _ _ (hfs _) hc'.2.2.1 i₁ h₁) hb) hn)).rebase hB hk₀
  | bodyWrong h h₁ =>
    have i₁ := (ihe _ _ _ _ _ (hfe _) hc'.1 hi₀ h).2.1 rfl
    exact ihs _ _ _ _ _ (hfs _) hc'.2.2.1 i₁ h₁
  | next h h₁ _ ih =>
    have i₁ := (ihe _ _ _ _ _ (hfe _) hc'.1 hi₀ h).2.1 rfl
    rcases h₁ with h₁ | h₁
    · have i₂ : Inv D _ b.normal _ := ihs _ _ _ _ _ (hfs _) hc'.2.2.1 i₁ h₁
      exact ih (hi₀.again i₂ hl hc'.2.2.2.1) (hk₀.next i₂ fun x hx => .inr (.inl hx))
    · have i₂ : Inv D _ (b.jump .cont) _ := ihs _ _ _ _ _ (hfs _) hc'.2.2.1 i₁ h₁
      exact ih (hi₀.again i₂ hl hc'.2.2.2.2) (hk₀.next i₂ fun x hx => .inr (.inr hx))

theorem sound_foreach {clause : Bool} {x : V} {e : Expr V} {s : Stmt V} (ihe : SoundE D A e) (ihs : SoundS D A s) :
    SoundS D A (.foreach clause x e s) := by
  intro Γ B σ r τ hf hc hi h
  have hfa := hf.mono (fun _ => .inl) (fun _ => .inl)
  let a := FE D A e Γ
  let Δ := a.after.loopStart A s.captures
  let limit := fun x => B.limit x ∧ Δ.captured x
  let b := FS D A s (Δ.declare x (D x))
  let W := fun x => a.after.assigned x ∨ b.normal.assigned x ∨ (b.jump .cont).assigned x
  have hc' : CheckE D A e Γ ∧ CheckS D A s (Δ.declare x (D x)) ∧ GoesRound D Δ b.normal ∧
      (clause = false → GoesRound D Δ (b.jump .cont)) := hc
  /- The rules for the loop after `e`. -/
  let o : SOut V := if clause then
      ⟨Δ.addAssigned W, fun j => (addJump (addJump b.jump .panic Δ) .early Δ j).addAssigned W⟩
    else
      ⟨(Δ.join (b.jump .brk)).addAssigned W,
        fun j => (addJump (dropJump (dropJump b.jump .brk) .cont) .panic Δ j).addAssigned W⟩
  have ho : FS D A (.foreach clause x e s) Γ = ⟨o.normal, joinJumps a.jump o.jump⟩ := by
    cases clause <;> rfl
  rw [ho]
  rcases h with ⟨j, h, rfl⟩ | ⟨h, rfl⟩ | ⟨v, σ₁, h, h'⟩
  · exact jumpLeft (ihe Γ B _ _ _ hfa hc.1 hi h)
  · exact ihe Γ B _ _ _ hfa hc.1 hi h
  · have hi₁ := (ihe Γ B _ _ _ hfa hc.1 hi h).after
    have hl : ∀ x, limit x → Δ.captured x := fun _ hx => hx.2
    have hB : ∀ x, limit x → B.limit x := fun _ hx => hx.1
    have hfs : ∀ σ, Fits A (.at σ limit) s.assigns s.captures := fun _ =>
      ⟨fun x hx => hf.1 x (.inr hx), fun x hA hx => ⟨hf.2 x hA (.inr hx), .inr ⟨hA, hx⟩⟩⟩
    have hi₀ : Inv D (.at σ₁ limit) Δ σ₁ :=
      (hi₁.capture (W := fun x => A x ∧ s.captures x)).restart fun x hx =>
        ⟨(hi₁.shared x hx).2, .inl (hi₁.shared x hx).1⟩
    have hk₀ : KeptTo B W σ₁ := fun x hx hs => hi₁.kept x (fun ha => hx (.inl ha)) hs
    apply okJumpRight
    show OkS D B o τ r
    clear hi₁ h hc hi ho
    induction h' with
    | done h =>
      have i := hi₀.other h
      cases clause
      · exact i.joinLeft.rebase hB hk₀
      · exact i.rebase hB hk₀
    | nextPanic h =>
      have i := hi₀.other h
      cases clause
      · exact (jumpAdd (i := .panic) (jump := dropJump (dropJump b.jump .brk) .cont) i).rebase hB hk₀
      · exact (jumpKeep (i := .early) (jumpAdd (i := .panic) (jump := b.jump) i)).rebase hB hk₀
    | nextError h hq =>
      subst hq
      exact (jumpAdd (i := .early) (jump := addJump b.jump .panic Δ) (hi₀.other h)).rebase hB hk₀
    | «break» h hv h₁ hq =>
      subst hq
      have i : Inv D _ (b.jump .brk) _ := ihs _ _ _ _ _ (hfs _) hc'.2.1 ((hi₀.other h).declare hv) h₁
      exact i.joinRight.rebase hB hk₀
    | bodyJump h hv h₁ hq =>
      have i := ihs _ _ _ _ _ (hfs _) hc'.2.1 ((hi₀.other h).declare hv) h₁
      cases clause
      · rcases hq with hq | hq
        · cases hq
        · exact (jumpKeep (i := .panic) (jumpDrop (jumpDrop i hq.1) hq.2)).rebase hB hk₀
      · exact (jumpKeep (i := .early) (jumpKeep (i := .panic) i)).rebase hB hk₀
    | bodyWrong h hv h₁ => exact ihs _ _ _ _ _ (hfs _) hc'.2.1 ((hi₀.other h).declare hv) h₁
    | next h hv h₁ _ ih =>
      have i₁ := (hi₀.other h).declare hv
      rcases h₁ with h₁ | ⟨hq, h₁⟩
      · have i₂ : Inv D _ b.normal _ := ihs _ _ _ _ _ (hfs _) hc'.2.1 i₁ h₁
        exact ih (hi₀.again i₂ hl hc'.2.2.1) (hk₀.next i₂ fun x hx => .inr (.inl hx))
      · have i₂ : Inv D _ (b.jump .cont) _ := ihs _ _ _ _ _ (hfs _) hc'.2.1 i₁ h₁
        exact ih (hi₀.again i₂ hl (hc'.2.2.2 hq)) (hk₀.next i₂ fun x hx => .inr (.inr hx))

theorem sound_onFail {s h : Stmt V} {x : V} (ihs : SoundS D A s) (ihh : SoundS D A h) :
    SoundS D A (.onFail s x h) := by
  intro Γ B σ r τ hf hc hi hr
  have hfa := hf.mono (fun _ => .inl) (fun _ => .inl)
  have hfb := hf.mono (fun _ => .inr) (fun _ => .inr)
  rcases hr with ⟨h₁, hr⟩ | ⟨v, σ₁, h₁, hv, h₂⟩
  · have i := ihs Γ B _ _ _ hfa hc.1 hi h₁
    cases r with
    | normal => exact Inv.joinLeft i
    | jump j => exact jumpLeft (jumpDrop (i := .fail) i fun hj => hr (by rw [hj]))
    | wrongType => exact i
  · have i := ihs Γ B _ _ _ hfa hc.1 hi h₁
    have i₂ := ihh _ B _ _ _ hfb hc.2 (Inv.declare i hv) h₂
    cases r with
    | normal => exact Inv.joinRight i₂
    | jump j => exact jumpRight i₂
    | wrongType => exact i₂

theorem sound_retry {args : Args V} {s : Stmt V} (iha : SoundArgs D A args) (ihs : SoundS D A s) :
    SoundS D A (.retry args s) := by
  intro Γ B σ r τ hf hc hi h
  have hfa := hf.mono (fun _ => .inl) (fun _ => .inl)
  let a := FArgs D A args Γ
  let Δ := a.after.loopStart A s.captures
  let limit := fun x => B.limit x ∧ Δ.captured x
  let b := FS D A s Δ
  let W := fun x => a.after.assigned x ∨ (b.jump .fail).assigned x
  have hc' : CheckArgs D A args Γ ∧ CheckS D A s Δ ∧ GoesRound D Δ (b.jump .fail) := hc
  show OkS D B ⟨b.normal.addAssigned W, joinJumps a.jump
    fun j => (addJump (addJump b.jump .panic Δ) .panic (b.jump .fail) j).addAssigned W⟩ τ r
  rcases h with ⟨j, h, rfl⟩ | ⟨h, rfl⟩ | ⟨vs, σ₁, σ₂, h, ho, h'⟩
  · have i : Inv D B (a.jump j) τ := iha Γ B _ _ _ hfa hc.1 hi h
    exact i.joinLeft
  · exact iha Γ B _ _ _ hfa hc.1 hi h
  · have hi₁ := (iha Γ B _ _ _ hfa hc.1 hi h).2.other ho
    have hl : ∀ x, limit x → Δ.captured x := fun _ hx => hx.2
    have hB : ∀ x, limit x → B.limit x := fun _ hx => hx.1
    have hfs : ∀ σ, Fits A (.at σ limit) s.assigns s.captures := fun _ =>
      ⟨fun x hx => hf.1 x (.inr hx), fun x hA hx => ⟨hf.2 x hA (.inr hx), .inr ⟨hA, hx⟩⟩⟩
    have hi₀ : Inv D (.at σ₂ limit) Δ σ₂ :=
      (hi₁.capture (W := fun x => A x ∧ s.captures x)).restart fun x hx =>
        ⟨(hi₁.shared x hx).2, .inl (hi₁.shared x hx).1⟩
    have hk₀ : KeptTo B W σ₂ := fun x hx hs => hi₁.kept x (fun ha => hx (.inl ha)) hs
    apply okJumpRight
    rcases h' with ⟨rfl, rfl⟩ | h'
    · exact (jumpKeep (i := .panic) (jumpAdd (i := .panic) (jump := b.jump) hi₀)).rebase hB hk₀
    · clear hi₁ h hc hi ho
      induction h' with
      | @last _ r _ h =>
        have i := ihs _ _ _ _ _ (hfs _) hc'.2.1 hi₀ h
        cases r with
        | normal => exact Inv.rebase i hB hk₀
        | jump j => exact (jumpKeep (i := .panic) (jumpKeep (i := .panic) i)).rebase hB hk₀
        | wrongType => exact i
      | shouldRetryPanic h ho =>
        have i : Inv D _ (b.jump .fail) _ := ihs _ _ _ _ _ (hfs _) hc'.2.1 hi₀ h
        exact (jumpAdd (i := .panic) (jump := addJump b.jump .panic Δ) (i.other ho)).rebase hB hk₀
      | again h ho _ ih =>
        have i : Inv D _ (b.jump .fail) _ := ihs _ _ _ _ _ (hfs _) hc'.2.1 hi₀ h
        have i₂ := i.other ho
        exact ih (hi₀.again i₂ hl hc'.2.2) (hk₀.next i₂ fun x hx => .inr hx)

theorem sound_transaction {s : Stmt V} (ih : SoundS D A s) : SoundS D A (.transaction s) := by
  rintro Γ B σ r τ hf hc hi ⟨σ₁, σ₂, ho, h, ho'⟩
  have i := ih Γ B _ _ _ hf hc (hi.other ho) h
  cases r with
  | normal => exact Inv.other i ho'
  | jump j => exact Inv.other i ho'
  | wrongType => exact i

/-! ### `match` -/

/-- The clauses `cs` of `match e { ... }`, where the target is the value `v`. -/
def SoundClauses (D : V → Ty) (A : V → Prop) (cs : Clauses V) : Prop := ∀ e T N Γ B σ r τ v,
  Fits A B cs.assigns cs.captures → CheckClauses D A e T cs N Γ → Inv D B Γ σ → v ∈ T → ¬ N v.shape →
  (∀ x, e.isRef x → ¬ σ.shared x → Mutated v (σ.val x)) → GClauses D A cs v.shape σ r τ →
  OkS D B (FClauses D A e T cs N Γ) τ r

theorem Inv.clauseStart {e : Expr V} {T : Ty} {L : Shape → Prop} {xs : List V} {v : Value} {σ₀ : State V}
    (hi : Inv D B Γ σ) (hv : v ∈ T) (hL : L v.shape) (he : ∀ x, e.isRef x → ¬ σ.shared x → Mutated v (σ.val x))
    (hd : DeclareAll D xs σ σ₀) : Inv D B (Γ.clauseStart D e T L xs) σ₀ := by
  refine Inv.declareAll xs (Inv.onlyIf (hi.narrow fun x hx hcap => ?_) ⟨v, hv, hL⟩) hd
  have hm := he x hx fun hs => hcap (hi.shared x hs).1
  have hx' := typeOf_ty (hi.ty x) hcap
  have hv' : v ∈ Γ.ty x := (Γ.ty x).closed _ _ hm.symm hx'
  refine ((Γ.ty x).interRo L).closed _ _ hm ⟨hv', fun _ => hL, fun _ => ⟨v, hv', ⟨rfl, rfl⟩, hL⟩⟩

theorem sound_noClause : SoundClauses D A (.nil : Clauses V) := by
  rintro e T N Γ B σ r τ v - - hi hv hN - ⟨rfl, rfl⟩
  exact hi.onlyIf ⟨v, hv, hN⟩

theorem sound_clause {P : Shape → Prop} {xs : List V} {s : Stmt V} {rest : Clauses V} (ihs : SoundS D A s)
    (ihr : SoundClauses D A rest) : SoundClauses D A (.clause P xs s rest) := by
  intro e T N Γ B σ r τ v hf hc hi hv hN he h
  have hfa := hf.mono (fun _ => .inl) (fun _ => .inl)
  have hfb := hf.mono (fun _ => .inr) (fun _ => .inr)
  rcases h with ⟨hP, σ₀, hd, h⟩ | ⟨hP, h⟩
  · exact okLeft (ihs _ B _ _ _ hfa hc.1 (hi.clauseStart hv ⟨hP, hN⟩ he hd) h)
  · exact okRight (ihr _ _ _ _ B _ _ _ _ hfb hc.2 hi hv (fun hn => hn.elim hN hP) he h)

theorem sound_guarded {P : Shape → Prop} {xs : List V} {g : Expr V} {s : Stmt V} {rest : Clauses V}
    (ihg : SoundE D A g) (ihs : SoundS D A s) (ihr : SoundClauses D A rest) :
    SoundClauses D A (.guarded P xs g s rest) := by
  intro e T N Γ B σ r τ v hf hc hi hv hN he h
  have hfg := hf.mono (fun _ => .inl) (fun _ => .inl)
  have hfa := hf.mono (fun _ h => .inr (.inl h)) (fun _ h => .inr (.inl h))
  have hfb := hf.mono (fun _ h => .inr (.inr h)) (fun _ h => .inr (.inr h))
  rcases h with ⟨hP, h⟩ | ⟨hP, σ₀, hd, h⟩
  · exact okJumpRight (okRight (ihr _ _ _ _ B _ _ _ _ hfb hc.2.2.2.2 (Inv.onlyIf hi ⟨v, hv, hP, hN⟩).joinLeft hv
      (fun hn => hn.elim hN fun hn => hP hn.1) he h))
  · have i₀ := hi.clauseStart (L := fun t => P t ∧ ¬ N t) hv ⟨hP, hN⟩ he hd
    rcases h with ⟨j, h, rfl⟩ | ⟨h, rfl⟩ | ⟨σ₁, h, h'⟩ | ⟨σ₁, h, h'⟩
    · exact jumpLeft (ihg _ B _ _ _ hfg hc.1 i₀ h)
    · exact ihg _ B _ _ _ hfg hc.1 i₀ h
    · exact okJumpRight (okLeft (ihs _ B _ _ _ hfa hc.2.2.1 ((ihg _ B _ _ _ hfg hc.1 i₀ h).2.1 rfl) h'))
    · have i₁ := ihg _ B _ _ _ hfg hc.1 i₀ h
      refine okJumpRight (okRight (ihr _ _ _ _ B _ _ _ _ hfb hc.2.2.2.2 (i₁.2.2 false_ne_true).joinRight hv
        (fun hn => hn.elim hN fun hn => false_ne_true (hn.2 _ i₁.1)) (fun x hx hs => ?_) h'))
      /- The guard has not assigned the target. -/
      have hg := hc.2.2.2.1 x hx
      have i₂ := ihg _ (.at σ fun _ => True) _ _ _ ⟨hfg.1, fun _ _ _ => trivial⟩ hg.1
        ((hi.restart fun _ _ => trivial).clauseStart (L := fun t => P t ∧ ¬ N t) hv ⟨hP, hN⟩ he hd) h
      have hk := i₂.after.kept x hg.2 hs
      exact (he x hx hk.1).trans hk.2

theorem sound_match {e : Expr V} {cs : Clauses V} (ihe : SoundE D A e) (ihc : SoundClauses D A cs) :
    SoundS D A (.match e cs) := by
  intro Γ B σ r τ hf hc hi h
  have hfa := hf.mono (fun _ => .inl) (fun _ => .inl)
  have hfb := hf.mono (fun _ => .inr) (fun _ => .inr)
  rcases h with ⟨j, h, rfl⟩ | ⟨h, rfl⟩ | ⟨v, σ₁, h, h'⟩
  · exact jumpLeft (ihe Γ B _ _ _ hfa hc.1 hi h)
  · exact ihe Γ B _ _ _ hfa hc.1 hi h
  · have i := ihe Γ B _ _ _ hfa hc.1 hi h
    exact okJumpRight (n := (FClauses D A e (FE D A e Γ).ty cs (fun _ => False) (FE D A e Γ).after).normal)
      (ihc _ _ _ _ B _ _ _ _ hfb hc.2 i.after i.1 id
      (fun x hx _ => by rw [ref_value hx h]; exact .refl _) h')

end statements

/-! ## The theorems -/

mutual
theorem soundE : (e : Expr V) → SoundE D A e
  | .const _ _ => sound_const
  | .ref _ _ => sound_ref
  | .atom _ => sound_atom
  | .operation _ args => sound_operation (soundArgs args)
  | .isType e _ => sound_isType (soundE e)
  | .equal a b => sound_equal (soundE a) (soundE b)
  | .not e => sound_not (soundE e)
  | .and a b => sound_and (soundE a) (soundE b)
  | .or a b => sound_or (soundE a) (soundE b)
  | .ternary c a b => sound_ternary (soundE c) (soundE a) (soundE b)
  | .elvis a b => sound_elvis (soundE a) (soundE b)
  | .paren e => soundE e
  | .letIn _ e body => sound_letIn (soundE e) (soundE body)
  | .check e => sound_check (soundE e)
  | .trap e => sound_trap (soundE e)
  | .closure _ _ body => sound_closure (soundS body)
  | .query _ s => sound_query (soundS s)
theorem soundArgs : (e : Args V) → SoundArgs D A e
  | .nil => sound_nil
  | .cons e rest => sound_cons (soundE e) (soundArgs rest)
theorem soundS : (s : Stmt V) → SoundS D A s
  | .empty => by rintro Γ B σ r τ - - hi ⟨rfl, rfl⟩; exact hi
  | .seq s t => sound_seq (soundS s) (soundS t)
  | .decl _ e => sound_decl (soundE e)
  | .declNoInit _ => by rintro Γ B σ r τ - - hi ⟨v, hv, rfl, rfl⟩; exact Inv.declare hi hv
  | .assign _ e => sound_assign (soundE e)
  | .expr e => sound_expr (soundE e)
  | .ifElse e s t => sound_ifElse (soundE e) (soundS s) (soundS t)
  | .while e s => sound_while (soundE e) (soundS s)
  | .foreach _ _ e s => sound_foreach (soundE e) (soundS s)
  | .match e cs => sound_match (soundE e) (soundClauses cs)
  | .break => by
    rintro Γ B σ r τ - - hi ⟨rfl, rfl⟩; exact jumpAdd (i := .brk) (jump := noJump) hi
  | .continue => by
    rintro Γ B σ r τ - - hi ⟨rfl, rfl⟩; exact jumpAdd (i := .cont) (jump := noJump) hi
  | .return e => fun _ _ _ _ _ hf hc hi h => okJump (soundE e) hf hc hi h
  | .panic e => fun _ _ _ _ _ hf hc hi h => okJump (soundE e) hf hc hi h
  | .fail e => fun _ _ _ _ _ hf hc hi h => okJump (soundE e) hf hc hi h
  | .onFail s _ h => sound_onFail (soundS s) (soundS h)
  | .retry args s => sound_retry (soundArgs args) (soundS s)
  | .transaction s => sound_transaction (soundS s)
theorem soundClauses : (cs : Clauses V) → SoundClauses D A cs
  | .nil => sound_noClause
  | .clause _ _ s rest => sound_clause (soundS s) (soundClauses rest)
  | .guarded _ _ g s rest => sound_guarded (soundE g) (soundS s) (soundClauses rest)
end

/-- `σ` is a state that can occur where the narrowed types are `Γ`: the value of each variable belongs to its declared type
and to its narrowed type, and only a captured variable can be assigned by other code. -/
def Fine (D : V → Ty) (Γ : Env V) (σ : State V) : Prop :=
  Γ.reached ∧ (∀ x, σ.val x ∈ D x ∧ σ.val x ∈ Γ.typeOf D x) ∧ ∀ x, σ.shared x → Γ.captured x

theorem Inv.fine {B : Base V} {Γ : Env V} {σ : State V} (h : Inv D B Γ σ) : Fine D Γ σ :=
  ⟨h.reached, fun x => ⟨h.decl x, h.ty x⟩, fun x hx => (h.shared x hx).1⟩

theorem Fine.inv {Γ : Env V} {σ : State V} (h : Fine D Γ σ) : Inv D (.at σ fun _ => True) Γ σ :=
  ⟨h.1, fun x => (h.2.1 x).1, fun x => (h.2.1 x).2, fun x hx => ⟨h.2.2 x hx, trivial⟩, fun _ _ hs => ⟨hs, .refl _⟩⟩

/-- **F < G, for an expression.** Every run of a checked expression ends with a value of its static type, in a state that is
fine for the narrowed types that F gives for a value of `true`, or for any other value. Or a jump leaves it, in a state
that is fine for the narrowed types that F gives for the jump. -/
theorem F_sound_expr {e : Expr V} {Γ : Env V} {σ τ : State V} {r : ERes} (ha : ∀ x, e.assigns x → A x)
    (hc : CheckE D A e Γ) (hs : Fine D Γ σ) (h : GE D A e σ r τ) :
    (∃ v, r = .val v ∧ v ∈ (FE D A e Γ).ty ∧ (v = .ofBool true → Fine D (FE D A e Γ).onTrue τ) ∧
      (v ≠ .ofBool true → Fine D (FE D A e Γ).onFalse τ)) ∨
    ∃ j, r = .jump j ∧ Fine D ((FE D A e Γ).jump j) τ := by
  have i := soundE e Γ _ _ _ _ ⟨ha, fun _ _ _ => trivial⟩ hc hs.inv h
  cases r with
  | val v => exact .inl ⟨v, rfl, i.1, fun hv => (i.2.1 hv).fine, fun hv => (i.2.2 hv).fine⟩
  | jump j => exact .inr ⟨j, rfl, Inv.fine i⟩
  | wrongType => exact (show False from i).elim

/-- **F < G, for a statement.** -/
theorem F_sound {s : Stmt V} {Γ : Env V} {σ τ : State V} {r : SRes} (ha : ∀ x, s.assigns x → A x)
    (hc : CheckS D A s Γ) (hs : Fine D Γ σ) (h : GS D A s σ r τ) :
    (r = .normal ∧ Fine D (FS D A s Γ).normal τ) ∨ ∃ j, r = .jump j ∧ Fine D ((FS D A s Γ).jump j) τ := by
  have i := soundS s Γ _ _ _ _ ⟨ha, fun _ _ _ => trivial⟩ hc hs.inv h
  cases r with
  | normal => exact .inl ⟨rfl, Inv.fine i⟩
  | jump j => exact .inr ⟨j, rfl, Inv.fine i⟩
  | wrongType => exact (show False from i).elim

/-- **No reference has a value outside its type.** If the body `s` of a function passes the check, then no run of it reads a
value that does not belong to the type that the compiler gave the reference. The function starts with no closures and with a
value of the declared type in each variable. -/
theorem no_wrong_type {s : Stmt V} {σ τ : State V} (hc : CheckS D s.assigns s (.start D))
    (hd : ∀ x, σ.val x ∈ D x) (hs : ∀ x, ¬ σ.shared x) : ¬ GS D s.assigns s σ .wrongType τ := by
  intro h
  have hσ : Fine D (.start D) σ :=
    ⟨trivial, fun x => ⟨hd x, mem_typeOf trivial (hd x) fun _ => hd x⟩, fun x hx => (hs x hx).elim⟩
  rcases F_sound (fun _ => id) hc hσ h with ⟨h, _⟩ | ⟨_, h, _⟩ <;> cases h

end TN
