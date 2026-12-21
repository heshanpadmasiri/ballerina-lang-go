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
import DefiniteAssignment.Core

/-!
# Soundness of the static rule

Both theorems are by induction on the construct, so they hold for every construct that `C` can build, of any size
and nesting. No program is enumerated.
-/

namespace DA

open VSet

variable {V : Type}

/-- The static rule never drops a variable: whatever is definitely assigned before a construct is definitely
assigned at each of its exits. -/
theorem F_ext (c : C V) : ∀ s, Ext s (F c s) := by
  induction c with
  | leaf => intro s; exact Ext.leave .normal s
  | ref v => intro s; exact Ext.ref v s
  | op e ih =>
    intro s
    exact Ext.bind .normal (ih s) (Ext.meet (Ext.leave .normal _) (Ext.leave .panic _))
  | seq c₁ c₂ ih₁ ih₂ => intro s; exact Ext.bind .normal (ih₁ s) (ih₂ _)
  | alt c₁ c₂ ih₁ ih₂ => intro s; exact Ext.meet (ih₁ s) (ih₂ s)
  | ite k e c₁ c₂ ihe ih₁ ih₂ =>
    intro s
    exact Ext.bind .normal (ihe s)
      (Ext.meet (Ext.mono (k.sub_onTrue _) (ih₁ _)) (Ext.mono (k.sub_onFalse _) (ih₂ _)))
  | loop k e c ihe ihc => intro s; exact Ext.loop k (ihe s) (ihc _)
  | brk => intro s; exact Ext.leave .brk s
  | cont => intro s; exact Ext.leave .cont s
  | ret e ih => intro s; exact Ext.bind .normal (ih s) (Ext.leave .ret _)
  | panic e ih => intro s; exact Ext.bind .normal (ih s) (Ext.leave .panic _)
  | fail e ih => intro s; exact Ext.bind .normal (ih s) (Ext.leave .fail _)
  | check e ih =>
    intro s
    exact Ext.bind .normal (ih s) (Ext.meet (Ext.leave .normal _) (Ext.leave .fail _))
  | trap e ih => intro s; exact Ext.bind .panic (ih s) (Ext.leave .normal _)
  | onFail c h ihc ihh => intro s; exact Ext.bind .fail (ihc s) (ihh _)
  | retry c ih => intro s; exact ih s
  | decl vs c ih => intro s; exact Ext.restore vs (ih _)
  | assign vs e ih =>
    intro s
    exact Ext.bind .normal (ih s) (Ext.mono (sub_union_left _ _) (Ext.leave .normal _))
  | closure c _ => intro s; exact Ext.closure s _

/-- **Soundness.** If every variable the compiler takes as definitely assigned before `c` has a value when `c`
starts, then the static result for `c` is sound for everything `c` can do at runtime. -/
theorem sound (c : C V) : ∀ s x, s ⊆ x → Sound (F c s) (G c x) := by
  induction c with
  | leaf => intro s x h; exact Sound.leave .normal h
  | ref v => intro s x h; exact Sound.ref v h
  | op e ih =>
    intro s x h
    exact Sound.bind .normal (ih s x h) fun y hy =>
      Sound.meet (Sound.leave .normal hy) (Sound.leave .panic hy)
  | seq c₁ c₂ ih₁ ih₂ =>
    intro s x h
    exact Sound.bind .normal (ih₁ s x h) fun y hy => ih₂ _ y hy
  | alt c₁ c₂ ih₁ ih₂ => intro s x h; exact Sound.meet (ih₁ s x h) (ih₂ s x h)
  | ite k e c₁ c₂ ihe ih₁ ih₂ =>
    intro s x h
    refine Sound.bind .normal (ihe s x h) fun y hy => Sound.meet ?_ ?_
    · refine Sound.guard _ fun hk => ih₁ _ y ?_
      rw [Cond.onTrue_of_ne hk]
      exact hy
    · refine Sound.guard _ fun hk => ih₂ _ y ?_
      rw [Cond.onFalse_of_ne hk]
      exact hy
  | loop k e c ihe ihc =>
    intro s x h
    exact Sound.loop (F_ext e s .normal) (F_ext c _) (ihe s) (ihc _) x h
  | brk => intro s x h; exact Sound.leave .brk h
  | cont => intro s x h; exact Sound.leave .cont h
  | ret e ih => intro s x h; exact Sound.bind .normal (ih s x h) fun y hy => Sound.leave .ret hy
  | panic e ih => intro s x h; exact Sound.bind .normal (ih s x h) fun y hy => Sound.leave .panic hy
  | fail e ih => intro s x h; exact Sound.bind .normal (ih s x h) fun y hy => Sound.leave .fail hy
  | check e ih =>
    intro s x h
    exact Sound.bind .normal (ih s x h) fun y hy =>
      Sound.meet (Sound.leave .normal hy) (Sound.leave .fail hy)
  | trap e ih => intro s x h; exact Sound.bind .panic (ih s x h) fun y hy => Sound.leave .normal hy
  | onFail c h ihc ihh =>
    intro s x hsx
    exact Sound.bind .fail (ihc s x hsx) fun y hy => ihh _ y hy
  | retry c ih => intro s x h; exact Sound.retry (F_ext c s .fail) (ih s) x h
  | decl vs c ih => intro s x h; exact Sound.restore vs h (ih _ _ (diff_sub_diff _ h))
  | assign vs e ih =>
    intro s x h
    exact Sound.bind .normal (ih s x h) fun y hy =>
      Sound.leave .normal fun v hv => hv.elim (fun hv => Or.inl (hy v hv)) Or.inr
  | closure c ih => intro s x h; exact Sound.closure h (ih s)

/-- At every exit, a variable the compiler says is definitely assigned has a value in every execution that
leaves that way. -/
theorem definitely_assigned {c : C V} {s x y : VSet V} {e : Exit}
    (h : s ⊆ x) (hy : (G c x).out e y) : (F c s).out e ⊆ y :=
  (sound c s x h).1 e y hy

/-- If the compiler accepts `c`, no execution of `c` reads a variable that has no value. -/
theorem no_uninitialized_read {c : C V} {s x : VSet V}
    (h : s ⊆ x) (hok : (F c s).ok) : ¬ (G c x).bad :=
  (sound c s x h).2 hok

end DA
