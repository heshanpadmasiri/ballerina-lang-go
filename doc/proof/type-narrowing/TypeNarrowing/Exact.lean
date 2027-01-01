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
import TypeNarrowing.Sound

/-!
# Exactness

Soundness says that what the rules accept is safe. A rule that accepts too little is also sound, so it says nothing
about valid programs that are rejected. The theorems here are the other direction, construct by construct: where the
rules reject, some state that agrees with the static state has a run that goes wrong, and where the rules leave a
value in a type, some run gives the variable that value.
-/

namespace TN

open St

variable {V Val : Type} [DecidableEq V] {κ : Decl V Val}

/-- Every value of the type of `x` is the value of `x` in some state that agrees with the static state. -/
theorem agree_upd {s : RS V Val} {S : St V Val} {x : V} {v : Val} (ha : Agree κ s S) (hv : S.eff κ x v) :
    Agree κ ⟨upd s.σ x (some v), s.K⟩ S := by
  refine ⟨ha.1, fun y w hd hw => ?_⟩
  by_cases hy : y = x
  · subst hy
    simp at hw
    subst hw
    exact hv
  · simp only [upd_other _ _ hy] at hw
    exact ha.2 y w hd hw

/-- `c` has no wrong run from a state that agrees with `S`. -/
def Safe (κ : Decl V Val) (c : C V Val) (S : St V Val) : Prop :=
  ∀ s s', Agree κ s S → ¬ Run κ c s .wrong s'

/-- A static type of a reference is accepted if it is safe: the narrowed type is the smallest safe one. -/
theorem ref_exact {s : RS V Val} {S : St V Val} {x : V} {T : Ty Val} (ha : Agree κ s S)
    (h : Safe κ (.ref x T) S) : Checked κ (.ref x T) S := by
  intro v hv
  apply Classical.byContradiction
  intro hT
  exact h _ _ (agree_upd ha hv) (Run.refWrong (v := v) (by simp) hT)

/-- A static type of a member read is accepted if it is safe. -/
theorem member_exact {s : RS V Val} {S : St V Val} {x : V} {K : Nat → Prop} {T : Ty Val} (ha : Agree κ s S)
    (h : Safe κ (.member x K T) S) : Checked κ (.member x K T) S := by
  rintro w ⟨v, k, hv, hk, hw⟩
  apply Classical.byContradiction
  intro hT
  exact h _ _ (agree_upd ha hv) (Run.memberWrong (v := v) (by simp) hk hw hT)

/-- Arguments are accepted if every function the variable can hold accepts them. -/
theorem args_exact {s : RS V Val} {S : St V Val} {x : V} {A : Ty Val} (ha : Agree κ s S)
    (h : Safe κ (.args x A) S) : Checked κ (.args x A) S := by
  intro f a hf hA
  apply Classical.byContradiction
  intro hn
  exact h _ _ (agree_upd ha hf) (Run.argsWrong (f := f) (by simp) hA hn)

/-- A field write in a method is accepted if it is safe, whatever symbol names `self`. -/
theorem fieldWrite_exact {s : RS V Val} {S : St V Val} {y : V} {k : Nat} {l : Bool} (ha : Agree κ s S)
    (h : Safe κ (.fieldWrite y k l) S) : Checked κ (.fieldWrite y k l) S := by
  intro hy
  have h' := fun hk => h _ s ha (Run.fieldWriteWrong hy hk)
  exact ⟨fun hk => h' (Or.inl hk), fun hi => by cases l <;> simp_all⟩

/-- A write that is accepted, at a point that can be reached, can succeed. -/
theorem write_can_succeed {s : RS V Val} {S : St V Val} {x : V} {k : Nat} (ha : Agree κ s S)
    (hr : ∃ v, S.eff κ x v) (h : Checked κ (.write x k) S) : ∃ s₀, Agree κ s₀ S ∧ Run κ (.write x k) s₀ .done s₀ := by
  obtain ⟨v, T, hv, hw⟩ := h hr
  exact ⟨_, agree_upd ha hv, Run.writeOk (v := v) (by simp) hw⟩

/-- A write is rejected only if no run of it succeeds. -/
theorem write_exact {s s' : RS V Val} {S : St V Val} {x : V} {k : Nat} (ha : Agree κ s S) (hd : InD κ s.σ)
    (h : Run κ (.write x k) s .done s') : Checked κ (.write x k) S := by
  cases h with
  | writeOk hv hw => exact fun _ => ⟨_, _, ha.2 _ _ (hd _ _ hv) (Or.inl hv), hw⟩

/-- The value of an annotation is checked with the types at the annotation. -/
theorem annot_exact {S : St V Val} {x : V} {T : Ty Val} : Checked κ (.annot (.ref x T)) S ↔ ∀ v, S.eff κ x v → T v :=
  Iff.rfl

/-- The true outcome of a type test has only values for which the test is true. -/
theorem isTest_tt_exact {s : RS V Val} {S : St V Val} {x : V} {U : Ty Val} {v : Val} (ha : Agree κ s S)
    (hU : κ.W.Written U) (h : (Nx κ (.isTest x U) S .tt).nar x v) :
    ∃ s₀, Agree κ s₀ S ∧ s₀.σ x = some v ∧ Run κ (.isTest x U) s₀ .tt s₀ := by
  simp [Nx, narrowT] at h
  exact ⟨_, agree_upd ha (Or.inl h.1), by simp, Run.isTrue (v := v) (by simp) ((κ.W.isT_iff hU v).2 h.2)⟩

/-- The false outcome has only values for which the test is false, when the difference has no value of the tested
type. The plain difference has none. -/
theorem isTest_ff_exact {s : RS V Val} {S : St V Val} {x : V} {U : Ty Val} {v : Val} (ha : Agree κ s S)
    (hU : κ.W.Written U) (hro : ∀ T U v, κ.rodiff T U v → ¬ U v) (h : (Nx κ (.isTest x U) S .ff).nar x v) :
    ∃ s₀, Agree κ s₀ S ∧ s₀.σ x = some v ∧ Run κ (.isTest x U) s₀ .ff s₀ := by
  simp [Nx, narrowF] at h
  exact ⟨_, agree_upd ha (Or.inl (κ.rodiff_sub _ _ _ h)), by simp,
    Run.isFalse (v := v) (by simp) (fun h' => hro _ _ _ h ((κ.W.isT_iff hU v).1 h'))⟩

/-- The point after a call of a function that returns `never` is unreachable. -/
theorem callNever_unreachable (e : C V Val) (S : St V Val) : normal (Nx κ (.callNever e) S) = bot := by
  simp [normal, Nx, abr, Exit.abrupt, join, bot]

/-- No run reaches it. -/
theorem callNever_never_completes {e : C V Val} {s s' : RS V Val} {t : Exit} (h : Run κ (.callNever e) s t s') :
    t.abrupt = true := by
  cases h with
  | callNever => rfl
  | callNeverAbrupt _ ht => exact ht

omit [DecidableEq V] in
/-- A variable the program assigns nowhere but in its initializer keeps its narrowing in a closure body. -/
theorem never_reassigned_keeps_narrowing {S : St V Val} {L : V → Prop} {x : V} {v : Val}
    (hx : ¬ κ.reassigned x) (hL : ¬ L x) (h : (bodyStart κ L S).eff κ x v) : S.nar x v := by
  have hs : κ.stable x := Or.inr hx
  simp [bodyStart, eff, hs, hL] at h
  exact h

/-- A captured variable that the program assigns can have any value of its declared type after a call. So its
narrowing has to end. -/
theorem call_exact {s : RS V Val} {x : V} {v : Val} (hK : s.K x) (hx : ¬ κ.stable x) (hv : κ.D x v) :
    ∃ s', Run κ (.call .other) s .tt s' ∧ s'.σ x = some v := by
  refine ⟨⟨upd s.σ x (some v), s.K⟩, Run.call true true (Run.other true s) (fun y => ?_) (fun y w hw => ?_), by simp⟩
  · by_cases hy : y = x
    · subst hy; exact Or.inl ⟨hK, hx⟩
    · exact Or.inr (upd_other _ _ hy)
  · by_cases hy : y = x
    · subst hy
      simp at hw
      subst hw
      exact Or.inr hv
    · exact Or.inl (upd_other _ _ hy)

end TN
