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

/-- A static type of a read that gives `d` for a missing member is accepted if it is safe: it needs `d` exactly when
some value of the narrowed type can lack the member. -/
theorem memberOpt_exact {s : RS V Val} {S : St V Val} {x : V} {K : Nat → Prop} {T : Ty Val} {d : Val}
    (ha : Agree κ s S) (h : Safe κ (.memberOpt x K T d) S) : Checked κ (.memberOpt x K T d) S := by
  refine ⟨?_, ?_⟩
  · rintro w ⟨v, k, hv, hk, hw⟩
    apply Classical.byContradiction
    intro hT
    exact h _ _ (agree_upd ha hv) (Run.optWrong (v := v) (by simp) hk hw hT)
  · rintro ⟨v, k, hv, hk, hm⟩
    apply Classical.byContradiction
    intro hT
    exact h _ _ (agree_upd ha hv) (Run.optNilWrong (v := v) (by simp) hk hm hT)

/-- A read of a member that can be missing can find it missing: the type of an index past the fixed members of a
list that can grow says nothing about whether the read completes. -/
theorem member_can_panic {s : RS V Val} {S : St V Val} {x : V} {K : Nat → Prop} {T : Ty Val} {v : Val} {k : Nat}
    (ha : Agree κ s S) (hv : S.eff κ x v) (hk : K k) (hm : (κ.W.cell v k).missing) :
    ∃ s₀, Agree κ s₀ S ∧ Run κ (.member x K T) s₀ .panic s₀ :=
  ⟨_, agree_upd ha hv, Run.memberAbsent (v := v) (by simp) hk hm⟩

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
  obtain ⟨v, hv, hw⟩ := h hr
  exact ⟨_, agree_upd ha hv, Run.writeOk (v := v) (by simp) hw⟩

/-- A write is rejected only if no run of it succeeds. -/
theorem write_exact {s s' : RS V Val} {S : St V Val} {x : V} {k : Nat} (ha : Agree κ s S) (hd : InD κ s.σ)
    (h : Run κ (.write x k) s .done s') : Checked κ (.write x k) S := by
  cases h with
  | writeOk hv hw => exact fun _ => ⟨_, ha.2 _ _ (hd _ _ hv) (Or.inl hv), hw⟩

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

/-- The point after `trap` of a call that returns `never` is reached: the panic is caught. -/
theorem trap_callNever_completes (s : RS V Val) : Run κ (.trap (.callNever .other)) s .tt s :=
  Run.trapPanic true (Run.callNever true (Run.other true s) (fun _ => Or.inr rfl) (fun _ _ _ => Or.inl rfl))

/-- So the static state there is not the unreachable one: it has the state of the panic. -/
theorem trap_keeps_panic_state (e : C V Val) (S : St V Val) (b : Bool) :
    le κ (Nx κ e S .panic) (Nx κ (.trap e) S (.ofBool b)) := by
  cases b <;> exact le_join_right κ _ _

/-- A stable variable that has a value cannot be assigned again. -/
theorem assign_stable_once {s s' : RS V Val} {x : V} {v : Val} {e : C V Val} (hx : κ.stable x)
    (hv : s.σ x = some v) (hne : ¬ Declares e x) : ¬ Run κ (.assign x e) s .done s' := by
  intro h
  cases h with
  | assign b hr hD hs =>
    have := Run.keeps_stable hr x v hx hne hv
    rw [hs hx] at this
    cases this
  | assignAbrupt _ ht => exact absurd ht (by decide)

/-- Its declaration can run again, as in the next iteration of a loop: that is a new variable. -/
theorem declare_again (s : RS V Val) (x : V) {v : Val} (hD : κ.D x v) :
    Run κ (.declare x .other) s .done ⟨upd s.σ x (some v), s.K⟩ :=
  Run.declare true (Run.other true s) hD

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
