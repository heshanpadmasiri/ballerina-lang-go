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
# Sets of variables, exits and the two result domains

`F` (the static rule) and `G` (the runtime behaviour) are both defined by recursion over the constructs of the
language. This file defines what each of them returns, and the operations that the rules are built from. Every
operation on the static side has a counterpart on the runtime side, and each pair is proved sound here once, so
the proof for a construct only combines the proofs for the operations its two rules use.
-/

namespace DA

/-- A set of variables. -/
def VSet (V : Type) : Type := V → Prop

namespace VSet

variable {V : Type}

instance : Membership V (VSet V) := ⟨fun s v => s v⟩
instance : HasSubset (VSet V) := ⟨fun a b => ∀ v, v ∈ a → v ∈ b⟩
instance : Inter (VSet V) := ⟨fun a b v => v ∈ a ∧ v ∈ b⟩
instance : Union (VSet V) := ⟨fun a b v => v ∈ a ∨ v ∈ b⟩
instance : SDiff (VSet V) := ⟨fun a b v => v ∈ a ∧ ¬ v ∈ b⟩

/-- The universal set: every variable. It is what the static rule gives for a point no execution reaches. -/
def univ : VSet V := fun _ => True

/-- The variables in a list. -/
def ofList (vs : List V) : VSet V := fun v => v ∈ vs

theorem sub_refl (a : VSet V) : a ⊆ a := fun _ h => h

theorem sub_trans {a b c : VSet V} (h₁ : a ⊆ b) (h₂ : b ⊆ c) : a ⊆ c := fun v h => h₂ v (h₁ v h)

theorem sub_univ (a : VSet V) : a ⊆ univ := fun _ _ => trivial

theorem inter_sub_left (a b : VSet V) : a ∩ b ⊆ a := fun _ h => h.1

theorem inter_sub_right (a b : VSet V) : a ∩ b ⊆ b := fun _ h => h.2

theorem sub_inter {a b c : VSet V} (h₁ : a ⊆ b) (h₂ : a ⊆ c) : a ⊆ b ∩ c := fun v h => ⟨h₁ v h, h₂ v h⟩

theorem sub_union_left (a b : VSet V) : a ⊆ a ∪ b := fun _ h => Or.inl h

/-- Leaving the scope of `vs` keeps the order between a static set and a runtime set. -/
theorem restore_sub {s x a y : VSet V} (vs : List V) (hsx : s ⊆ x) (hay : a ⊆ y) :
    (a \ ofList vs) ∪ (s ∩ ofList vs) ⊆ (y \ ofList vs) ∪ (x ∩ ofList vs) := by
  intro v h
  cases h with
  | inl h => exact Or.inl ⟨hay v h.1, h.2⟩
  | inr h => exact Or.inr ⟨hsx v h.1, h.2⟩

/-- Entering and then leaving the scope of `vs` loses no variable. -/
theorem sub_restore {s a : VSet V} (vs : List V) (h : s \ ofList vs ⊆ a) :
    s ⊆ (a \ ofList vs) ∪ (s ∩ ofList vs) := by
  intro v hv
  cases Classical.em (v ∈ ofList vs) with
  | inl hin => exact Or.inr ⟨hv, hin⟩
  | inr hout => exact Or.inl ⟨h v ⟨hv, hout⟩, hout⟩

theorem diff_sub_diff {s x : VSet V} (b : VSet V) (h : s ⊆ x) : s \ b ⊆ x \ b :=
  fun v hv => ⟨h v hv.1, hv.2⟩

end VSet

open VSet

/-- The ways execution can leave a construct. -/
inductive Exit where
  /-- Execution continues with whatever follows the construct. -/
  | normal
  /-- A `break` leaves the nearest enclosing loop. -/
  | brk
  /-- A `continue` starts the next iteration of the nearest enclosing loop. -/
  | cont
  /-- A `fail` statement or a failed `check` goes to the nearest enclosing `on fail` clause. -/
  | fail
  /-- A `return` leaves the function. -/
  | ret
  /-- A panic goes to the nearest enclosing `trap`. -/
  | panic
  deriving DecidableEq, Repr

/-- What the compiler knows about a condition from its static type. -/
inductive Cond where
  /-- The type is `boolean`: the condition can be true or false. -/
  | any
  /-- The type is the singleton `true`. -/
  | tt
  /-- The type is the singleton `false`. -/
  | ff
  deriving DecidableEq, Repr

namespace Cond

variable {V : Type}

/-- The static set on the branch taken when the condition is true. No execution takes it if the type is `false`. -/
def onTrue (k : Cond) (n : VSet V) : VSet V :=
  match k with
  | .ff => univ
  | _ => n

/-- The static set on the branch taken when the condition is false. No execution takes it if the type is `true`. -/
def onFalse (k : Cond) (n : VSet V) : VSet V :=
  match k with
  | .tt => univ
  | _ => n

theorem onTrue_of_ne {k : Cond} (h : k ≠ .ff) (n : VSet V) : k.onTrue n = n := by
  cases k <;> first | rfl | exact absurd rfl h

theorem onFalse_of_ne {k : Cond} (h : k ≠ .tt) (n : VSet V) : k.onFalse n = n := by
  cases k <;> first | rfl | exact absurd rfl h

theorem sub_onTrue (k : Cond) (n : VSet V) : n ⊆ k.onTrue n := by
  cases k
  · exact sub_refl n
  · exact sub_refl n
  · exact sub_univ n

theorem sub_onFalse (k : Cond) (n : VSet V) : n ⊆ k.onFalse n := by
  cases k
  · exact sub_refl n
  · exact sub_univ n
  · exact sub_refl n

end Cond

/-! ## The static domain: what `F` returns -/

/-- The result of the static rule for a construct. -/
structure FR (V : Type) where
  /-- Every variable reference in the construct is to a variable that is definitely assigned there. -/
  ok : Prop
  /-- For each exit, the variables that are definitely assigned when the construct is left that way. -/
  out : Exit → VSet V

namespace FR

variable {V : Type}

/-- Leave by exit `t` with `s`. No other exit is reachable, so each of them has every variable. -/
def leave (t : Exit) (s : VSet V) : FR V :=
  ⟨True, fun e => if e = t then s else univ⟩

/-- Read variable `v`. -/
def ref (v : V) (s : VSet V) : FR V :=
  ⟨v ∈ s, (leave .normal s).out⟩

/-- Run `A`, then run `k` from the place where `A` leaves by exit `t`. -/
def bind (t : Exit) (A : FR V) (k : VSet V → FR V) : FR V :=
  ⟨A.ok ∧ (k (A.out t)).ok,
   fun e => if e = t then (k (A.out t)).out t else A.out e ∩ (k (A.out t)).out e⟩

/-- Run either `A` or `B`. -/
def meet (A B : FR V) : FR V :=
  ⟨A.ok ∧ B.ok, fun e => A.out e ∩ B.out e⟩

/-- Leave the scope of the variables `vs`, which was entered with `s`. -/
def restore (vs : List V) (s : VSet V) (A : FR V) : FR V :=
  ⟨A.ok, fun e => (A.out e \ ofList vs) ∪ (s ∩ ofList vs)⟩

/-- A loop with condition `A` and body `B`. -/
def loop (k : Cond) (A B : FR V) : FR V :=
  ⟨A.ok ∧ B.ok, fun e =>
    match e with
    | .normal => k.onFalse (A.out .normal) ∩ B.out .brk
    | .brk => A.out .brk
    | .cont => A.out .cont
    | e => A.out e ∩ B.out e⟩

/-- Create a function or worker whose body is `A`. The body runs later, so it changes nothing here. -/
def closure (s : VSet V) (A : FR V) : FR V :=
  ⟨A.ok, (leave .normal s).out⟩

end FR

/-! ## The runtime domain: what `G` returns -/

/-- The possible behaviours of a construct at runtime. -/
structure GR (V : Type) where
  /-- Some execution reads a variable that has no value. -/
  bad : Prop
  /-- `out e y`: some execution leaves the construct by exit `e` with exactly the variables in `y` assigned. -/
  out : Exit → VSet V → Prop

namespace GR

variable {V : Type}

/-- Leave by exit `t` with `x`. -/
def leave (t : Exit) (x : VSet V) : GR V :=
  ⟨False, fun e y => e = t ∧ y = x⟩

/-- Read variable `v`. -/
def ref (v : V) (x : VSet V) : GR V :=
  ⟨¬ v ∈ x, (leave .normal x).out⟩

/-- Run `R`, then run `k` from each place where `R` leaves by exit `t`. -/
def bind (t : Exit) (R : GR V) (k : VSet V → GR V) : GR V :=
  ⟨R.bad ∨ ∃ y, R.out t y ∧ (k y).bad,
   fun e z => (e ≠ t ∧ R.out e z) ∨ ∃ y, R.out t y ∧ (k y).out e z⟩

/-- Run either `R` or `S`. -/
def join (R S : GR V) : GR V :=
  ⟨R.bad ∨ S.bad, fun e y => R.out e y ∨ S.out e y⟩

/-- Run `R`, but only if `p` holds. -/
def guard (p : Prop) (R : GR V) : GR V :=
  ⟨p ∧ R.bad, fun e y => p ∧ R.out e y⟩

/-- Leave the scope of the variables `vs`, which was entered with `x`. -/
def restore (vs : List V) (x : VSet V) (R : GR V) : GR V :=
  ⟨R.bad, fun e z => ∃ y, R.out e y ∧ z = (y \ ofList vs) ∪ (x ∩ ofList vs)⟩

/-- The exits of a loop that starts an iteration with `x`. `Ge` is the condition and `Gc` the body. -/
inductive LoopOut (k : Cond) (Ge Gc : VSet V → GR V) : VSet V → Exit → VSet V → Prop where
  /-- The condition does not complete normally. -/
  | condAbrupt {x e y} : e ≠ .normal → (Ge x).out e y → LoopOut k Ge Gc x e y
  /-- The condition is false. -/
  | done {x y} : k ≠ .tt → (Ge x).out .normal y → LoopOut k Ge Gc x .normal y
  /-- The body breaks. -/
  | brk {x x₁ y} : k ≠ .ff → (Ge x).out .normal x₁ → (Gc x₁).out .brk y → LoopOut k Ge Gc x .normal y
  /-- The body fails, returns or panics. -/
  | bodyAbrupt {x x₁ e y} : k ≠ .ff → (Ge x).out .normal x₁ → e ≠ .normal → e ≠ .brk → e ≠ .cont →
      (Gc x₁).out e y → LoopOut k Ge Gc x e y
  /-- The body completes normally or continues, and the loop goes round again. -/
  | next {x x₁ x₂ e y} : k ≠ .ff → (Ge x).out .normal x₁ →
      ((Gc x₁).out .normal x₂ ∨ (Gc x₁).out .cont x₂) → LoopOut k Ge Gc x₂ e y → LoopOut k Ge Gc x e y

/-- A loop that starts an iteration with `x` reads a variable that has no value. -/
inductive LoopBad (k : Cond) (Ge Gc : VSet V → GR V) : VSet V → Prop where
  | cond {x} : (Ge x).bad → LoopBad k Ge Gc x
  | body {x x₁} : k ≠ .ff → (Ge x).out .normal x₁ → (Gc x₁).bad → LoopBad k Ge Gc x
  | next {x x₁ x₂} : k ≠ .ff → (Ge x).out .normal x₁ →
      ((Gc x₁).out .normal x₂ ∨ (Gc x₁).out .cont x₂) → LoopBad k Ge Gc x₂ → LoopBad k Ge Gc x

/-- A loop with condition `Ge` and body `Gc`, over any number of iterations. -/
def loop (k : Cond) (Ge Gc : VSet V → GR V) (x : VSet V) : GR V :=
  ⟨LoopBad k Ge Gc x, LoopOut k Ge Gc x⟩

/-- The exits of a `retry` whose current attempt starts with `x`. -/
inductive RetryOut (Gc : VSet V → GR V) : VSet V → Exit → VSet V → Prop where
  /-- This attempt is the last one, whichever way it leaves. -/
  | last {x e y} : (Gc x).out e y → RetryOut Gc x e y
  /-- This attempt fails and the body is run again. -/
  | again {x x₁ e y} : (Gc x).out .fail x₁ → RetryOut Gc x₁ e y → RetryOut Gc x e y

/-- A `retry` whose current attempt starts with `x` reads a variable that has no value. -/
inductive RetryBad (Gc : VSet V → GR V) : VSet V → Prop where
  | here {x} : (Gc x).bad → RetryBad Gc x
  | again {x x₁} : (Gc x).out .fail x₁ → RetryBad Gc x₁ → RetryBad Gc x

/-- A `retry` with body `Gc`, over any number of attempts. -/
def retry (Gc : VSet V → GR V) (x : VSet V) : GR V :=
  ⟨RetryBad Gc x, RetryOut Gc x⟩

/-- Create a function or worker with body `Gc`. The body runs later, when at least `x` is assigned. -/
def closure (Gc : VSet V → GR V) (x : VSet V) : GR V :=
  ⟨∃ x', x ⊆ x' ∧ (Gc x').bad, (leave .normal x).out⟩

end GR

/-! ## Soundness of each operation -/

variable {V : Type}

/-- The static result `A` is sound for the runtime behaviour `R`: at every exit, each variable `A` says is
definitely assigned is assigned in every execution that leaves that way, and if `A` accepts the construct then no
execution reads a variable that has no value. -/
def Sound (A : FR V) (R : GR V) : Prop :=
  (∀ e y, R.out e y → A.out e ⊆ y) ∧ (A.ok → ¬ R.bad)

/-- The static result `A` keeps every variable of `s` at every exit. -/
def Ext (s : VSet V) (A : FR V) : Prop :=
  ∀ e, s ⊆ A.out e

theorem Ext.mono {s s' : VSet V} {A : FR V} (h : s' ⊆ s) (hA : Ext s A) : Ext s' A :=
  fun e => sub_trans h (hA e)

theorem Ext.leave (t : Exit) (s : VSet V) : Ext s (FR.leave t s) := by
  intro e
  show s ⊆ (if e = t then s else univ)
  split
  · exact sub_refl s
  · exact sub_univ s

theorem Ext.ref (v : V) (s : VSet V) : Ext s (FR.ref v s) :=
  Ext.leave .normal s

theorem Ext.bind {s : VSet V} {A : FR V} {k : VSet V → FR V} (t : Exit)
    (hA : Ext s A) (hk : Ext (A.out t) (k (A.out t))) : Ext s (A.bind t k) := by
  intro e
  show s ⊆ (if e = t then (k (A.out t)).out t else A.out e ∩ (k (A.out t)).out e)
  split
  · exact sub_trans (hA t) (hk t)
  · exact sub_inter (hA e) (sub_trans (hA t) (hk e))

theorem Ext.meet {s : VSet V} {A B : FR V} (hA : Ext s A) (hB : Ext s B) : Ext s (A.meet B) :=
  fun e => sub_inter (hA e) (hB e)

theorem Ext.restore {s : VSet V} {A : FR V} (vs : List V) (hA : Ext (s \ ofList vs) A) :
    Ext s (A.restore vs s) :=
  fun e => sub_restore vs (hA e)

theorem Ext.loop {s : VSet V} {A B : FR V} (k : Cond)
    (hA : Ext s A) (hB : Ext (k.onTrue (A.out .normal)) B) : Ext s (FR.loop k A B) := by
  have hsB : ∀ e, s ⊆ B.out e :=
    fun e => sub_trans (hA .normal) (sub_trans (k.sub_onTrue _) (hB e))
  intro e
  cases e
  · exact sub_inter (sub_trans (hA .normal) (k.sub_onFalse _)) (hsB .brk)
  · exact hA .brk
  · exact hA .cont
  · exact sub_inter (hA .fail) (hsB .fail)
  · exact sub_inter (hA .ret) (hsB .ret)
  · exact sub_inter (hA .panic) (hsB .panic)

theorem Ext.closure (s : VSet V) (A : FR V) : Ext s (FR.closure s A) :=
  Ext.leave .normal s

theorem Sound.leave {s x : VSet V} (t : Exit) (h : s ⊆ x) : Sound (FR.leave t s) (GR.leave t x) := by
  refine ⟨?_, fun _ hbad => hbad⟩
  rintro e y ⟨rfl, hy⟩
  show (if e = e then s else univ) ⊆ y
  rw [if_pos rfl, hy]
  exact h

theorem Sound.ref {s x : VSet V} (v : V) (h : s ⊆ x) : Sound (FR.ref v s) (GR.ref v x) :=
  ⟨(Sound.leave .normal h).1, fun hok hbad => hbad (h v hok)⟩

theorem Sound.bind {A : FR V} {R : GR V} {kF : VSet V → FR V} {kG : VSet V → GR V} (t : Exit)
    (hA : Sound A R) (hk : ∀ y, A.out t ⊆ y → Sound (kF (A.out t)) (kG y)) :
    Sound (A.bind t kF) (R.bind t kG) := by
  constructor
  · intro e z h
    show (if e = t then (kF (A.out t)).out t else A.out e ∩ (kF (A.out t)).out e) ⊆ z
    cases h with
    | inl h =>
      rw [if_neg h.1]
      exact sub_trans (inter_sub_left _ _) (hA.1 e z h.2)
    | inr h =>
      obtain ⟨y, hy, hz⟩ := h
      have hB := (hk y (hA.1 t y hy)).1 e z hz
      split
      · next heq => subst heq; exact hB
      · exact sub_trans (inter_sub_right _ _) hB
  · intro hok hbad
    cases hbad with
    | inl h => exact hA.2 hok.1 h
    | inr h =>
      obtain ⟨y, hy, hb⟩ := h
      exact (hk y (hA.1 t y hy)).2 hok.2 hb

theorem Sound.meet {A B : FR V} {R S : GR V} (hA : Sound A R) (hB : Sound B S) :
    Sound (A.meet B) (R.join S) := by
  constructor
  · intro e y h
    cases h with
    | inl h => exact sub_trans (inter_sub_left _ _) (hA.1 e y h)
    | inr h => exact sub_trans (inter_sub_right _ _) (hB.1 e y h)
  · intro hok hbad
    cases hbad with
    | inl h => exact hA.2 hok.1 h
    | inr h => exact hB.2 hok.2 h

theorem Sound.guard {A : FR V} {R : GR V} (p : Prop) (h : p → Sound A R) : Sound A (R.guard p) :=
  ⟨fun e y hout => (h hout.1).1 e y hout.2, fun hok hbad => (h hbad.1).2 hok hbad.2⟩

theorem Sound.restore {s x : VSet V} {A : FR V} {R : GR V} (vs : List V) (hsx : s ⊆ x) (h : Sound A R) :
    Sound (A.restore vs s) (R.restore vs x) := by
  refine ⟨?_, h.2⟩
  rintro e z ⟨y, hy, rfl⟩
  exact restore_sub vs hsx (h.1 e y hy)

theorem Sound.loop {k : Cond} {s : VSet V} {A B : FR V} {Ge Gc : VSet V → GR V}
    (hsA : s ⊆ A.out .normal)
    (hB : Ext (k.onTrue (A.out .normal)) B)
    (hE : ∀ x, s ⊆ x → Sound A (Ge x))
    (hC : ∀ x, k.onTrue (A.out .normal) ⊆ x → Sound B (Gc x))
    (x : VSet V) (hx : s ⊆ x) :
    Sound (FR.loop k A B) (GR.loop k Ge Gc x) := by
  -- A state that the body can hand to the next iteration still has every variable of `s`.
  have hnext : ∀ {x x₁ x₂ : VSet V}, s ⊆ x → k ≠ .ff → (Ge x).out .normal x₁ →
      ((Gc x₁).out .normal x₂ ∨ (Gc x₁).out .cont x₂) → s ⊆ x₂ := by
    intro x x₁ x₂ hx hk he hc
    have h₁ : k.onTrue (A.out .normal) ⊆ x₁ := by
      rw [Cond.onTrue_of_ne hk]
      exact (hE x hx).1 .normal x₁ he
    have hs : s ⊆ k.onTrue (A.out .normal) := sub_trans hsA (k.sub_onTrue _)
    cases hc with
    | inl hc => exact sub_trans hs (sub_trans (hB .normal) ((hC x₁ h₁).1 .normal x₂ hc))
    | inr hc => exact sub_trans hs (sub_trans (hB .cont) ((hC x₁ h₁).1 .cont x₂ hc))
  have hbody : ∀ {x x₁ : VSet V}, s ⊆ x → k ≠ .ff → (Ge x).out .normal x₁ → Sound B (Gc x₁) := by
    intro x x₁ hx hk he
    apply hC
    rw [Cond.onTrue_of_ne hk]
    exact (hE x hx).1 .normal x₁ he
  constructor
  · intro e y h
    have key : ∀ x e y, GR.LoopOut k Ge Gc x e y → s ⊆ x → (FR.loop k A B).out e ⊆ y := by
      intro x e y h
      induction h with
      | condAbrupt hne ho =>
        intro hx
        have hA := (hE _ hx).1 _ _ ho
        rename_i e y
        cases e
        · exact absurd rfl hne
        · exact hA
        · exact hA
        · exact sub_trans (inter_sub_left _ _) hA
        · exact sub_trans (inter_sub_left _ _) hA
        · exact sub_trans (inter_sub_left _ _) hA
      | done hk ho =>
        intro hx
        have hA := (hE _ hx).1 _ _ ho
        show k.onFalse (A.out .normal) ∩ B.out .brk ⊆ _
        rw [Cond.onFalse_of_ne hk]
        exact sub_trans (inter_sub_left _ _) hA
      | brk hk he hb =>
        intro hx
        exact sub_trans (inter_sub_right _ _) ((hbody hx hk he).1 _ _ hb)
      | bodyAbrupt hk he hn hb hc ho =>
        intro hx
        have hBe := (hbody hx hk he).1 _ _ ho
        rename_i e y
        cases e
        · exact absurd rfl hn
        · exact absurd rfl hb
        · exact absurd rfl hc
        · exact sub_trans (inter_sub_right _ _) hBe
        · exact sub_trans (inter_sub_right _ _) hBe
        · exact sub_trans (inter_sub_right _ _) hBe
      | next hk he hc _ ih =>
        intro hx
        exact ih (hnext hx hk he hc)
    exact key x e y h hx
  · intro hok hbad
    have key : ∀ x, GR.LoopBad k Ge Gc x → s ⊆ x → False := by
      intro x h
      induction h with
      | cond hb => intro hx; exact (hE _ hx).2 hok.1 hb
      | body hk he hb => intro hx; exact (hbody hx hk he).2 hok.2 hb
      | next hk he hc _ ih => intro hx; exact ih (hnext hx hk he hc)
    exact key x hbad hx

theorem Sound.retry {s : VSet V} {A : FR V} {Gc : VSet V → GR V}
    (hsA : s ⊆ A.out .fail)
    (hC : ∀ x, s ⊆ x → Sound A (Gc x))
    (x : VSet V) (hx : s ⊆ x) :
    Sound A (GR.retry Gc x) := by
  constructor
  · intro e y h
    have key : ∀ x e y, GR.RetryOut Gc x e y → s ⊆ x → A.out e ⊆ y := by
      intro x e y h
      induction h with
      | last ho => intro hx; exact (hC _ hx).1 _ _ ho
      | again hf _ ih => intro hx; exact ih (sub_trans hsA ((hC _ hx).1 _ _ hf))
    exact key x e y h hx
  · intro hok hbad
    have key : ∀ x, GR.RetryBad Gc x → s ⊆ x → False := by
      intro x h
      induction h with
      | here hb => intro hx; exact (hC _ hx).2 hok hb
      | again hf _ ih => intro hx; exact ih (sub_trans hsA ((hC _ hx).1 _ _ hf))
    exact key x hbad hx

theorem Sound.closure {s x : VSet V} {A : FR V} {Gc : VSet V → GR V}
    (hsx : s ⊆ x) (hC : ∀ x', s ⊆ x' → Sound A (Gc x')) :
    Sound (FR.closure s A) (GR.closure Gc x) := by
  refine ⟨(Sound.leave .normal hsx).1, ?_⟩
  rintro hok ⟨x', hx', hb⟩
  exact (hC x' (sub_trans hsx hx')).2 hok hb

end DA
