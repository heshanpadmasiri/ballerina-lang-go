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
# Member types and parameter types, as the type checker computes them

`World.memTy` and the rules for `write` and `args` are stated on the set of values of a type. The type checker has a
representation of that set instead: a union of paths, where a path is one positive atom (the intersection of the
positive ones) and a list of excluded atoms. Narrowing by a difference is what puts atoms on the excluded list. The
algorithms here are the ones of `semtypes`, and the theorems say that they give exactly the types of the rules.
-/

namespace TN

variable {Val : Type}

/-- The type of a cell: a set of cells. -/
abbrev CellTy (Val : Type) : Type := Cell Val → Prop

/-- The members of a value. -/
abbrev Shape (Val : Type) : Type := Nat → Cell Val

/-- The cells of a member declared with the type `T`. A mutable one has the mutable cells whose inherent type is
within `T`, and the immutable ones too: `readonly & T[]` is a subtype of `T[]`. -/
def cellTy (mutable : Bool) (T : Ty Val) : CellTy Val
  | .absent => False
  | .ro w => T w
  | .rw I => mutable = true ∧ ∀ w, I w → T w
  | .opt _ => False

/-- The cells of a member that need not be there: a member of a list past the fixed ones, a member of a map, an
optional field. The member can be missing, and a mutable one can come and go. -/
def cellTyOpt (mutable : Bool) (T : Ty Val) : CellTy Val
  | .absent => True
  | .ro w => T w
  | .rw I => mutable = true ∧ ∀ w, I w → T w
  | .opt I => mutable = true ∧ ∀ w, I w → T w

/-- A value within a value of the member type is of the member type. -/
theorem cellTy_closed (m : Bool) (T : Ty Val) {c c' : Cell Val} (h : cellTy m T c) (hw : c'.within c) :
    cellTy m T c' := by
  cases c <;> cases c' <;> simp_all [cellTy, Cell.within]

theorem cellTyOpt_closed (m : Bool) (T : Ty Val) {c c' : Cell Val} (h : cellTyOpt m T c) (hw : c'.within c) :
    cellTyOpt m T c' := by
  cases c <;> cases c' <;> simp_all [cellTyOpt, Cell.within]

/-- A list or mapping atom: a cell type for each member. -/
abbrev Atom (Val : Type) : Type := Nat → CellTy Val

/-- The shape `f` belongs to the atom. -/
def Atom.has (A : Atom Val) (f : Shape Val) : Prop := ∀ k, A k (f k)

/-- A path of the representation. -/
structure Path (Val : Type) where
  /-- The intersection of the positive atoms. -/
  pos : Atom Val
  /-- The excluded atoms. -/
  neg : List (Atom Val)

/-- The shape `f` is in the positive atom and in no excluded one. -/
def Path.has (p : Path Val) (f : Shape Val) : Prop := p.pos.has f ∧ ∀ N, N ∈ p.neg → ¬ N.has f

/-- The atom `P` with the cells of `N` taken out of the member `i`. -/
def without (P N : Atom Val) (i : Nat) : Atom Val := upd P i (fun c => P i c ∧ ¬ N i c)

/-- The cells of the member `k` over all shapes of a path. An excluded atom is avoided at some member `i`, so its
cell type is taken out there. The difference is taken on cells, mutability included, and not on what they hold. -/
def cellProj : Atom Val → List (Atom Val) → Nat → CellTy Val
  | P, [], k => fun c => P k c ∧ ∀ j, ∃ c', P j c'
  | P, N :: Ns, k => fun c => ∃ i, cellProj (without P N i) Ns k c

/-- The projection has exactly the cells that some shape of the path has. -/
theorem cellProj_exact (P : Atom Val) (Ns : List (Atom Val)) (k : Nat) (c : Cell Val) :
    cellProj P Ns k c ↔ ∃ f, Path.has ⟨P, Ns⟩ f ∧ f k = c := by
  induction Ns generalizing P with
  | nil =>
    constructor
    · rintro ⟨hc, hall⟩
      refine ⟨upd (fun j => Classical.choose (hall j)) k c, ⟨fun j => ?_, by simp⟩, by simp⟩
      by_cases hj : j = k
      · subst hj; simpa using hc
      · simpa [upd_other _ _ hj] using Classical.choose_spec (hall j)
    · rintro ⟨f, hf, rfl⟩
      exact ⟨hf.1 k, fun j => ⟨f j, hf.1 j⟩⟩
  | cons N Ns ih =>
    constructor
    · rintro ⟨i, hi⟩
      obtain ⟨f, hf, hk⟩ := (ih _).1 hi
      have hi' : P i (f i) ∧ ¬ N i (f i) := by simpa [without] using hf.1 i
      refine ⟨f, ⟨fun j => ?_, fun M hM => ?_⟩, hk⟩
      · by_cases hj : j = i
        · subst hj; exact hi'.1
        · simpa [without, upd_other _ _ hj] using hf.1 j
      · rcases List.mem_cons.1 hM with h | h
        · subst h; exact fun h => hi'.2 (h i)
        · exact hf.2 M h
    · rintro ⟨f, hf, hk⟩
      have hN := hf.2 N (List.mem_cons_self ..)
      obtain ⟨i, hi⟩ := Classical.not_forall.1 hN
      refine ⟨i, (ih _).2 ⟨f, ⟨fun j => ?_, fun M hM => hf.2 M (List.mem_cons_of_mem _ hM)⟩, hk⟩⟩
      by_cases hj : j = i
      · subst hj; simpa [without] using ⟨hf.1 j, hi⟩
      · simpa [without, upd_other _ _ hj] using hf.1 j

/-- Two members that no atom of the path tells apart have the same projection. So the type checker may sample the
members, provided it has a sample of the key for every way to avoid the excluded atoms at other members. -/
theorem cellProj_same (P : Atom Val) (Ns : List (Atom Val)) {k k' : Nat} (c : Cell Val) (hP : P k = P k')
    (hN : ∀ N, N ∈ Ns → N k = N k') : cellProj P Ns k c → cellProj P Ns k' c := by
  intro h
  obtain ⟨f, hf, hk⟩ := (cellProj_exact P Ns k c).1 h
  have hswap : ∀ A : Atom Val, A k = A k' → ∀ g : Shape Val, A.has g →
      A.has (fun j => if j = k then g k' else if j = k' then g k else g j) := by
    intro A hA g hg j
    by_cases h1 : j = k
    · subst h1; simp; rw [hA]; exact hg k'
    · by_cases h2 : j = k'
      · subst h2; simp [h1]; rw [← hA]; exact hg k
      · simp [h1, h2]; exact hg j
  refine (cellProj_exact P Ns k' c).2 ⟨_, ⟨hswap P hP f hf.1, fun N hM h' => hf.2 N hM ?_⟩, ?_⟩
  · have h2 := hswap N (hN N hM) _ h'
    intro j
    have h3 := h2 j
    by_cases h1 : j = k
    · subst h1; by_cases h4 : k' = j <;> simp_all
    · by_cases h4 : j = k'
      · subst h4; simp_all
      · simpa [h1, h4] using h3
  · by_cases h1 : k' = k
    · subst h1; simpa using hk
    · simpa [h1] using hk

/-- The member type a list of paths has at the keys `K`. -/
def memProj (ps : List (Path Val)) (K : Nat → Prop) : Ty Val :=
  fun w => ∃ p, p ∈ ps ∧ ∃ k c, K k ∧ cellProj p.pos p.neg k c ∧ c.holds w

/-- `ps` represents `T`: the values of `T` are those with a shape in one of the paths, and every such shape is the
shape of a value. -/
def Represents (W : World Val) (T : Ty Val) (ps : List (Path Val)) : Prop :=
  (∀ v, T v → ∃ p, p ∈ ps ∧ p.has (W.cell v)) ∧
    ∀ p, p ∈ ps → ∀ f, p.has f → ∃ v, T v ∧ W.cell v = f

/-- The computed member type is the one the rules ask for: it has every member a value of the type can have, and
nothing else. -/
theorem memProj_exact {W : World Val} {T : Ty Val} {ps : List (Path Val)} (h : Represents W T ps) (K : Nat → Prop)
    (w : Val) : memProj ps K w ↔ W.memTy T K w := by
  constructor
  · rintro ⟨p, hp, k, c, hk, hc, hw⟩
    obtain ⟨f, hf, rfl⟩ := (cellProj_exact _ _ _ _).1 hc
    obtain ⟨v, hv, rfl⟩ := h.2 p hp f hf
    exact ⟨v, k, hv, hk, hw⟩
  · rintro ⟨v, k, hv, hk, hw⟩
    obtain ⟨p, hp, hf⟩ := h.1 v hv
    exact ⟨p, hp, k, _, hk, (cellProj_exact _ _ _ _).2 ⟨_, hf, rfl⟩, hw⟩

/-- No value of the type can take a write to the member `k`. -/
def memberImmutable (ps : List (Path Val)) (k : Nat) : Prop :=
  ∀ p, p ∈ ps → ∀ c, c.writable → ¬ cellProj p.pos p.neg k c

/-- This is the condition under which the rules reject a write. A path with no values does not count. -/
theorem memberImmutable_exact {W : World Val} {T : Ty Val} {ps : List (Path Val)} (h : Represents W T ps) (k : Nat) :
    memberImmutable ps k ↔ ¬ ∃ v, T v ∧ (W.cell v k).writable := by
  constructor
  · rintro hi ⟨v, hv, hc⟩
    obtain ⟨p, hp, hf⟩ := h.1 v hv
    exact hi p hp _ hc ((cellProj_exact _ _ _ _).2 ⟨_, hf, rfl⟩)
  · intro hn p hp c hw hc
    obtain ⟨f, hf, hk⟩ := (cellProj_exact _ _ _ _).1 hc
    obtain ⟨v, hv, rfl⟩ := h.2 p hp f hf
    exact hn ⟨v, hv, hk ▸ hw⟩

/-- Some value of the type can lack a member at the keys `K`, so a read that gives nil for a missing member can give
nil. -/
def memMissing (ps : List (Path Val)) (K : Nat → Prop) : Prop :=
  ∃ p, p ∈ ps ∧ ∃ k c, K k ∧ cellProj p.pos p.neg k c ∧ c.missing

theorem memMissing_exact {W : World Val} {T : Ty Val} {ps : List (Path Val)} (h : Represents W T ps)
    (K : Nat → Prop) : memMissing ps K ↔ ∃ v k, T v ∧ K k ∧ (W.cell v k).missing := by
  constructor
  · rintro ⟨p, hp, k, c, hk, hc, hm⟩
    obtain ⟨f, hf, rfl⟩ := (cellProj_exact _ _ _ _).1 hc
    obtain ⟨v, hv, rfl⟩ := h.2 p hp f hf
    exact ⟨v, k, hv, hk, hm⟩
  · rintro ⟨v, k, hv, hk, hm⟩
    obtain ⟨p, hp, hf⟩ := h.1 v hv
    exact ⟨p, hp, k, _, hk, (cellProj_exact _ _ _ _).2 ⟨_, hf, rfl⟩, hm⟩

/-! ## The difference of a mutable type -/

/-- The atom is a type that can be written: with a shape it has every shape within it. -/
def Atom.Closed (A : Atom Val) : Prop := ∀ k c c', A k c → c'.within c → A k c'

/-- The shapes within `f`. This is the atom of a list or mapping type all of whose members are mutable, with `f` its
widest shape: each member mutable with the whole member type as its inherent type, and those past the fixed members
of a list, or not required in a mapping, free to be missing. -/
def Atom.below (f : Shape Val) : Atom Val := fun k c => c.within (f k)

/-- Excluding types from a type whose members are all mutable leaves, as far as any type that can be written can tell,
either nothing or everything. A value with the widest inherent type is in an excluded type only if the whole type is,
and it is in every type the difference is a subtype of. So a failed test of such a value against a narrower type, or
one with other lengths, removes nothing: not a member type, and not a length. -/
theorem mutable_diff_subtype (f₀ : Shape Val) (Ns : List (Atom Val)) (Q : Atom Val)
    (hN : ∀ N, N ∈ Ns → N.Closed) (hQ : Q.Closed) :
    (∀ f, Path.has ⟨Atom.below f₀, Ns⟩ f → Q.has f) ↔ (∃ N, N ∈ Ns ∧ N.has f₀) ∨ Q.has f₀ := by
  constructor
  · intro h
    by_cases hex : ∃ N, N ∈ Ns ∧ N.has f₀
    · exact Or.inl hex
    · exact Or.inr (h f₀ ⟨fun k => Cell.within_refl _, fun N hM hf => hex ⟨N, hM, hf⟩⟩)
  · rintro (⟨N, hM, hf⟩ | hq) f hp
    · exact absurd (fun k => hN N hM k _ _ (hf k) (hp.1 k)) (hp.2 N hM)
    · exact fun k => hQ k _ _ (hq k) (hp.1 k)

/-- Taking a cell type out of a mutable member leaves what the member can hold as it was, if it leaves anything
mutable: the inherent type can be all of `T`, and then the member can hold all of `T`. -/
theorem mutable_diff_holds {m : Bool} {T U : Ty Val} (h : ¬ cellTy m U (.rw T)) (w : Val) :
    (∃ c, (cellTy true T c ∧ ¬ cellTy m U c) ∧ c.holds w) ↔ T w := by
  constructor
  · rintro ⟨c, ⟨hc, _⟩, hw⟩
    cases c with
    | absent => exact hw.elim
    | ro v => cases hw; exact hc
    | rw I => exact hc.2 w hw
    | opt I => exact hc.elim
  · intro hw
    exact ⟨.rw T, ⟨by simp [cellTy], h⟩, hw⟩

/-- For an immutable member it leaves the plain difference. -/
theorem immutable_diff_holds {m : Bool} {T U : Ty Val} (w : Val) :
    (∃ c, (cellTy false T c ∧ ¬ cellTy m U c) ∧ c.holds w) ↔ T w ∧ ¬ U w := by
  constructor
  · rintro ⟨c, ⟨hc, hn⟩, hw⟩
    cases c with
    | absent => exact hw.elim
    | ro v => cases hw; exact ⟨hc, hn⟩
    | rw I => exact absurd hc.1 (by simp)
    | opt I => exact hc.elim
  · intro hw
    exact ⟨.ro w, hw, rfl⟩

/-! ## Keys -/

/-- The type of a key: listed names, or every name but the listed ones. `key != "a"` gives the second form. -/
inductive KeySet where
  | only (ns : List Nat)
  | except (ns : List Nat)

/-- The name `k` is in the set. -/
def KeySet.has : KeySet → Nat → Prop
  | only ns, k => k ∈ ns
  | except ns, k => k ∉ ns

/-- The declared fields a key can name. -/
def KeySet.fields (names : List Nat) : KeySet → List Nat
  | only ns => names.filter (fun n => ns.contains n)
  | except ns => names.filter (fun n => !ns.contains n)

/-- The key can name something that is not declared, so the rest type counts. -/
def KeySet.rest (names : List Nat) : KeySet → Bool
  | only ns => ns.any (fun n => !names.contains n)
  | except _ => true

/-- There is a name outside any list. -/
theorem fresh (l : List Nat) : ∃ n, n ∉ l := by
  refine ⟨l.sum + 1, fun h => ?_⟩
  have : ∀ (l : List Nat) n, n ∈ l → n ≤ l.sum := by
    intro l
    induction l with
    | nil => simp
    | cons a l ih =>
      intro n hn
      rcases List.mem_cons.1 hn with h | h
      · subst h; simp
      · have := ih n h; simp; omega
  have := this l _ h
  omega

/-- The declared fields and the rest type found for a key are exactly those it can reach. -/
theorem key_coverage_exact (names : List Nat) (K : KeySet) (F : Nat → Ty Val) (R : Ty Val) (w : Val) :
    ((∃ k, k ∈ K.fields names ∧ F k w) ∨ (K.rest names = true ∧ R w)) ↔
      ∃ k, K.has k ∧ ((k ∈ names ∧ F k w) ∨ (k ∉ names ∧ R w)) := by
  cases K with
  | only ns =>
    simp only [KeySet.fields, KeySet.rest, KeySet.has]
    constructor
    · rintro (⟨k, hk, hw⟩ | ⟨hr, hw⟩)
      · simp at hk; exact ⟨k, hk.2, Or.inl ⟨hk.1, hw⟩⟩
      · simp at hr; obtain ⟨k, hk, hn⟩ := hr; exact ⟨k, hk, Or.inr ⟨hn, hw⟩⟩
    · rintro ⟨k, hk, ⟨hn, hw⟩ | ⟨hn, hw⟩⟩
      · exact Or.inl ⟨k, by simp [hn, hk], hw⟩
      · exact Or.inr ⟨by simp; exact ⟨k, hk, hn⟩, hw⟩
  | except ns =>
    simp only [KeySet.fields, KeySet.rest, KeySet.has]
    constructor
    · rintro (⟨k, hk, hw⟩ | ⟨_, hw⟩)
      · simp at hk; exact ⟨k, hk.2, Or.inl ⟨hk.1, hw⟩⟩
      · obtain ⟨n, hn⟩ := fresh (ns ++ names)
        simp at hn
        exact ⟨n, hn.1, Or.inr ⟨hn.2, hw⟩⟩
    · rintro ⟨k, hk, ⟨hn, hw⟩ | ⟨_, hw⟩⟩
      · exact Or.inl ⟨k, by simp [hn, hk], hw⟩
      · exact Or.inr ⟨trivial, hw⟩

/-! ## Functions -/

/-- A function value: the arguments it accepts, and the results it can give for each. -/
structure FnShape (Val : Type) where
  dom : Ty Val
  res : Val → Ty Val

/-- A function type. -/
structure FnAtom (Val : Type) where
  par : Ty Val
  ret : Ty Val

/-- The function accepts the parameters and returns results of the return type. -/
def FnAtom.has (A : FnAtom Val) (f : FnShape Val) : Prop :=
  (∀ a, A.par a → f.dom a) ∧ ∀ a r, A.par a → f.res a r → A.ret r

/-- A path: the positive and the excluded function types. -/
structure FnPath (Val : Type) where
  pos : List (FnAtom Val)
  neg : List (FnAtom Val)

/-- The function is in every positive type and in no excluded one. -/
def FnPath.has (p : FnPath Val) (f : FnShape Val) : Prop :=
  (∀ A, A ∈ p.pos → A.has f) ∧ ∀ N, N ∈ p.neg → ¬ N.has f

/-- The arguments a call is allowed: those of some positive type in each path that is not empty. -/
def params (ps : List (FnPath Val)) : Ty Val :=
  fun a => ∀ p, p ∈ ps → (∃ f, p.has f) → ∃ A, A ∈ p.pos ∧ A.par a

/-- They are exactly the arguments every function of the type accepts. An empty path, which a difference can leave,
must not restrict them, and the excluded types of the others do not matter. -/
theorem params_exact (ps : List (FnPath Val)) (a : Val) :
    params ps a ↔ ∀ p, p ∈ ps → ∀ f, p.has f → f.dom a := by
  constructor
  · intro h p hp f hf
    obtain ⟨A, hA, ha⟩ := h p hp ⟨f, hf⟩
    exact (hf.1 A hA).1 a ha
  · rintro h p hp ⟨f, hf⟩
    refine h p hp ⟨fun a => ∃ A, A ∈ p.pos ∧ A.par a, fun a r => ∀ A, A ∈ p.pos → A.par a → A.ret r⟩
      ⟨fun A hA => ⟨fun a ha => ⟨A, hA, ha⟩, fun a r ha hr => hr A hA ha⟩, fun N hN hg => hf.2 N hN ?_⟩
    refine ⟨fun a ha => ?_, fun a r ha hr => hg.2 a r ha (fun A hA hp => (hf.1 A hA).2 a r hp hr)⟩
    obtain ⟨A, hA, hp⟩ := hg.1 a ha
    exact (hf.1 A hA).1 a hp

end TN
