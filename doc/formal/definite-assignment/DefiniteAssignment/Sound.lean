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
import DefiniteAssignment.Constructs

/-!
# Soundness of F

`F_sound` is the statement: for every construct `c`, any variable in the result of `F` is in all the sets of `G`.
It is proved by induction on `c`, so it holds for every construct the grammar can build.
-/

namespace DA

open VSet

variable {V : Type} {κ : V → VarKind}

/-- `F` never drops a variable, whichever way the construct is left. -/
theorem Fx_ext (c : C V) : ∀ s, Ext s (Fx c s) := by
  induction c with
  | none => intro s; exact Ext.leave .normal s
  | sequence first rest ih₁ ih₂ => intro s; exact Ext.bind .normal (ih₁ s) (ih₂ _)
  | unchanged p =>
    intro s
    show Ext s (match p.target with | some _ => Fs.read s | none => Fs.leave .normal s)
    split
    · exact Ext.read s
    · exact Ext.leave .normal s
  | localRef v => intro s; exact Ext.read s
  | moduleRef v => intro s; exact Ext.read s
  | fieldRef v => intro s; exact Ext.read s
  | externalRef v => intro s; exact Ext.read s
  | configurableRef v => intro s; exact Ext.read s
  | deferred p vs body ih => intro s; exact Ext.later (Ext.bound vs (ih _))
  | wrapper p part ih => intro s; exact ih s
  | operation p parts ih =>
    intro s
    show Ext s (match p.target with
      | some _ => ((Fx parts s).bind .normal Fs.read).op | none => (Fx parts s).op)
    split
    · exact Ext.op (Ext.bind .normal (ih s) (Ext.read _))
    · exact Ext.op (ih s)
  | letExpr vs value body ihv ihb =>
    intro s
    exact Ext.restore vs (Ext.bind .normal (ihv _) (Ext.mono (sub_union_left _ _) (ihb _)))
  | logicalExpr a b iha ihb =>
    intro s; exact Ext.bind .normal (iha s) (Ext.optional (sub_refl _) (ihb _))
  | nilConditionalExpr a b iha ihb =>
    intro s; exact Ext.bind .normal (iha s) (Ext.optional (sub_refl _) (ihb _))
  | ternaryConditionalExpr c a b ihc iha ihb =>
    intro s; exact Ext.bind .normal (ihc s) (Ext.meet (iha _) (ihb _))
  | checkExpr e ih => intro s; exact Ext.check (ih s)
  | trapExpr e ih => intro s; exact Ext.bind .panic (ih s) (Ext.leave .normal _)
  | fromClause vs e rest ihe ihr => intro s; exact Ext.bind .normal (ihe s) (Ext.each vs ihr)
  | whereClause e rest ihe ihr =>
    intro s; exact Ext.bind .normal (ihe s) (Ext.optional (sub_refl _) (ihr _))
  | letClause vs e rest ihe ihr =>
    intro s
    exact Ext.restore vs (Ext.bind .normal (ihe _) (Ext.mono (sub_union_left _ _) (ihr _)))
  | joinClause vs e l r rest ihe ihl ihr ihrest =>
    intro s
    exact Ext.bind .normal (ihe s) (Ext.each vs fun m =>
      Ext.bind .normal (Ext.op (Ext.bind .normal (ihl m) (ihr _)))
        (Ext.optional (sub_refl _) (ihrest _)))
  | fromObjectHere vs e rest ihe ihr => intro s; exact Ext.overObject vs (ihe s) ihr
  | joinObjectHere vs e l r rest ihe ihl ihr ihrest =>
    intro s
    exact Ext.overObject vs (ihe s) fun m =>
      Ext.bind .normal (Ext.op (Ext.bind .normal (ihl m) (ihr _))) (Ext.optional (sub_refl _) (ihrest _))
  | fromObjectImported vs e rest ihe ihr => intro s; exact Ext.overObject vs (ihe s) ihr
  | joinObjectImported vs e l r rest ihe ihl ihr ihrest =>
    intro s
    exact Ext.overObject vs (ihe s) fun m =>
      Ext.bind .normal (Ext.op (Ext.bind .normal (ihl m) (ihr _))) (Ext.optional (sub_refl _) (ihrest _))
  | groupByClause vs keys rest ihk ihr =>
    intro s; exact Ext.bind .normal (Ext.op (ihk s)) (Ext.bound vs (ihr _))
  | localInitVarDeclStmt vs e rest ihe ihr =>
    intro s
    exact Ext.restore vs (Ext.bind .normal (ihe _) (Ext.mono (sub_union_left _ _) (ihr _)))
  | localNoInitVarDeclStmt v rest ih => intro s; exact Ext.restore [v] (ih _)
  | localAssign v e ih =>
    intro s
    exact Ext.bind .normal (ih s) (Ext.mono (sub_union_left _ _) (Ext.leave .normal _))
  | moduleAssign v e ih =>
    intro s
    exact Ext.bind .normal (ih s) (Ext.mono (sub_union_left _ _) (Ext.leave .normal _))
  | fieldAssign v e ih =>
    intro s
    exact Ext.bind .normal (ih s) (Ext.mono (sub_union_left _ _) (Ext.leave .normal _))
  | localCompound v e ih =>
    intro s
    exact Ext.bind .normal (Ext.op (Ext.bind .normal (Ext.read s) (ih s)))
      (Ext.mono (sub_union_left _ _) (Ext.leave .normal _))
  | moduleCompound v e ih =>
    intro s
    exact Ext.bind .normal (Ext.op (Ext.bind .normal (Ext.read s) (ih s)))
      (Ext.mono (sub_union_left _ _) (Ext.leave .normal _))
  | fieldCompound v e ih =>
    intro s
    exact Ext.bind .normal (Ext.op (Ext.bind .normal (Ext.read s) (ih s)))
      (Ext.mono (sub_union_left _ _) (Ext.leave .normal _))
  | destructuringAssignmentStmt vs e ih =>
    intro s
    exact Ext.bind .normal (ih s) (Ext.mono (sub_union_left _ _) (Ext.leave .normal _))
  | ifElseStmt e thenBlock elseBlock ihe iht ihf =>
    intro s
    exact Ext.bind .normal (ihe s)
      (Ext.meet (Ext.mono ((condOf e).sub_onTrue _) (iht _)) (Ext.mono ((condOf e).sub_onFalse _) (ihf _)))
  | matchStmt e clauses ihe ihc => intro s; exact Ext.bind .normal (ihe s) (ihc _)
  | matchClause vs guard body rest ihg ihb ihr =>
    intro s
    exact Ext.meet (Ext.bound vs (Ext.bind .normal (ihg _) (ihb _)))
      (Ext.bind .normal (Ext.optional (sub_refl s) (Ext.bound vs (ihg _))) (ihr _))
  | foreachStmt vs e body ihe ihb => intro s; exact Ext.bind .normal (ihe s) (Ext.each vs ihb)
  | foreachObjectHere vs e body ihe ihb => intro s; exact Ext.overObject vs (ihe s) ihb
  | foreachObjectImported vs e body ihe ihb => intro s; exact Ext.overObject vs (ihe s) ihb
  | whileStmt e body ihe ihb => intro s; exact Ext.loop (condOf e) (ihe s) (ihb _)
  | breakStmt => intro s; exact Ext.leave .brk s
  | continueStmt => intro s; exact Ext.leave .cont s
  | panicStmt e ih => intro s; exact Ext.bind .normal (ih s) (Ext.leave .panic _)
  | returnStmt e ih => intro s; exact Ext.bind .normal (ih s) (Ext.leave .ret _)
  | failStmt e ih => intro s; exact Ext.bind .normal (ih s) (Ext.leave .fail _)
  | retryStmt m q body ihm ihq ihb =>
    intro s
    exact Ext.bind .normal (ihm s) (Ext.bind .fail (ihb _) (Ext.bind .normal (ihq _) (Ext.leave .fail _)))
  | retryTransactionStmt m q body ihm ihq ihb =>
    intro s
    exact Ext.bind .normal (ihm s) (Ext.bind .fail (ihb _) (Ext.bind .normal (ihq _) (Ext.leave .fail _)))
  | stmtWithOnFail stmt vs handler ihs ihh =>
    intro s; exact Ext.bind .fail (ihs s) (Ext.bound vs (ihh _))

/-- Soundness for every way of leaving a construct. -/
theorem Fx_sound (c : C V) : ∀ s x, s ⊆ x → Sound (Fx c s) (Gx κ c x) := by
  induction c with
  | none => intro s x h; exact Sound.leave .normal h
  | sequence first rest ih₁ ih₂ =>
    intro s x h; exact Sound.bind .normal (ih₁ s x h) fun y hy => ih₂ _ y hy
  | unchanged p =>
    intro s x h
    show Sound (match p.target with | some _ => Fs.read s | none => Fs.leave .normal s)
      (match p.target with | some t => Gs.readsAny (rdOf κ t) x | none => Gs.leave .normal x)
    split
    · exact Sound.readsAny _ h
    · exact Sound.leave .normal h
  | localRef v => intro s x h; exact Sound.read v h
  | moduleRef v => intro s x h; exact Sound.read v h
  | fieldRef v => intro s x h; exact Sound.read v h
  | externalRef v => intro s x h; exact Sound.read v h
  | configurableRef v => intro s x h; exact Sound.read v h
  | deferred p vs body ih => intro s x h; exact Sound.later h fun x' hx' => Sound.bound vs hx' ih
  | wrapper p part ih => intro s x h; exact ih s x h
  | operation p parts ih =>
    intro s x h
    show Sound (match p.target with
        | some _ => ((Fx parts s).bind .normal Fs.read).op | none => (Fx parts s).op)
      (match p.target with
        | some t => ((Gx κ parts x).bind .normal (Gs.readsAny (rdOf κ t))).op | none => (Gx κ parts x).op)
    split
    · exact Sound.op (Sound.bind .normal (ih s x h) fun y hy => Sound.readsAny _ hy)
    · exact Sound.op (ih s x h)
  | letExpr vs value body ihv ihb =>
    intro s x h
    exact Sound.restore vs h (Sound.bind .normal (ihv _ _ (diff_sub_diff _ h)) fun y hy =>
      ihb _ _ (union_sub_union _ hy))
  | logicalExpr a b iha ihb =>
    intro s x h
    exact Sound.bind .normal (iha s x h) fun y hy => Sound.optional hy (ihb _ y hy)
  | nilConditionalExpr a b iha ihb =>
    intro s x h
    exact Sound.bind .normal (iha s x h) fun y hy => Sound.optional hy (ihb _ y hy)
  | ternaryConditionalExpr c a b ihc iha ihb =>
    intro s x h
    exact Sound.bind .normal (ihc s x h) fun y hy => Sound.meet (iha _ y hy) (ihb _ y hy)
  | checkExpr e ih => intro s x h; exact Sound.check (ih s x h)
  | trapExpr e ih =>
    intro s x h; exact Sound.bind .panic (ih s x h) fun y hy => Sound.leave .normal hy
  | fromClause vs e rest ihe ihr =>
    intro s x h
    exact Sound.bind .normal (ihe s x h) fun y hy => Sound.each vs (Fx_ext rest) ihr hy
  | whereClause e rest ihe ihr =>
    intro s x h
    exact Sound.bind .normal (ihe s x h) fun y hy => Sound.optional hy (ihr _ y hy)
  | letClause vs e rest ihe ihr =>
    intro s x h
    exact Sound.restore vs h (Sound.bind .normal (ihe _ _ (diff_sub_diff _ h)) fun y hy =>
      ihr _ _ (union_sub_union _ hy))
  | joinClause vs e l r rest ihe ihl ihr ihrest =>
    intro s x h
    refine Sound.bind .normal (ihe s x h) fun y hy => Sound.each vs ?_ ?_ hy
    · intro m
      exact Ext.bind .normal (Ext.op (Ext.bind .normal (Fx_ext l m) (Fx_ext r _)))
        (Ext.optional (sub_refl _) (Fx_ext rest _))
    · intro s' x' h'
      exact Sound.bind .normal (Sound.op (Sound.bind .normal (ihl s' x' h') fun y₂ hy₂ => ihr _ y₂ hy₂))
        fun p hp => Sound.optional hp (ihrest _ p hp)
  | fromObjectHere vs e rest ihe ihr =>
    intro s x h; exact Sound.overObject _ vs (ihe s x h) (Fx_ext rest) ihr
  | joinObjectHere vs e l r rest ihe ihl ihr ihrest =>
    intro s x h
    refine Sound.overObject _ vs (ihe s x h) ?_ ?_
    · intro m
      exact Ext.bind .normal (Ext.op (Ext.bind .normal (Fx_ext l m) (Fx_ext r _)))
        (Ext.optional (sub_refl _) (Fx_ext rest _))
    · intro s' x' h'
      exact Sound.bind .normal (Sound.op (Sound.bind .normal (ihl s' x' h') fun y₂ hy₂ => ihr _ y₂ hy₂))
        fun p hp => Sound.optional hp (ihrest _ p hp)
  | fromObjectImported vs e rest ihe ihr =>
    intro s x h; exact Sound.overObject _ vs (ihe s x h) (Fx_ext rest) ihr
  | joinObjectImported vs e l r rest ihe ihl ihr ihrest =>
    intro s x h
    refine Sound.overObject _ vs (ihe s x h) ?_ ?_
    · intro m
      exact Ext.bind .normal (Ext.op (Ext.bind .normal (Fx_ext l m) (Fx_ext r _)))
        (Ext.optional (sub_refl _) (Fx_ext rest _))
    · intro s' x' h'
      exact Sound.bind .normal (Sound.op (Sound.bind .normal (ihl s' x' h') fun y₂ hy₂ => ihr _ y₂ hy₂))
        fun p hp => Sound.optional hp (ihrest _ p hp)
  | groupByClause vs keys rest ihk ihr =>
    intro s x h
    exact Sound.bind .normal (Sound.op (ihk s x h)) fun y hy => Sound.bound vs hy ihr
  | localInitVarDeclStmt vs e rest ihe ihr =>
    intro s x h
    exact Sound.restore vs h (Sound.bind .normal (ihe _ _ (diff_sub_diff _ h)) fun y hy =>
      ihr _ _ (union_sub_union _ hy))
  | localNoInitVarDeclStmt v rest ih =>
    intro s x h
    exact Sound.restore [v] h (ih _ _ (by first | exact diff_sub_diff _ h | exact fun u hu => h u hu.1))
  | localAssign v e ih =>
    intro s x h
    exact Sound.bind .normal (ih s x h) fun y hy => Sound.leave .normal (union_sub_union _ hy)
  | moduleAssign v e ih =>
    intro s x h
    exact Sound.bind .normal (ih s x h) fun y hy => Sound.leave .normal (union_sub_union _ hy)
  | fieldAssign v e ih =>
    intro s x h
    exact Sound.bind .normal (ih s x h) fun y hy => Sound.leave .normal (union_sub_union _ hy)
  | localCompound v e ih =>
    intro s x h
    exact Sound.bind .normal (Sound.op (Sound.bind .normal (Sound.read v h) fun y hy => ih s y hy))
      fun y hy => Sound.leave .normal (union_sub_union _ hy)
  | moduleCompound v e ih =>
    intro s x h
    exact Sound.bind .normal (Sound.op (Sound.bind .normal (Sound.read v h) fun y hy => ih s y hy))
      fun y hy => Sound.leave .normal (union_sub_union _ hy)
  | fieldCompound v e ih =>
    intro s x h
    exact Sound.bind .normal (Sound.op (Sound.bind .normal (Sound.read v h) fun y hy => ih s y hy))
      fun y hy => Sound.leave .normal (union_sub_union _ hy)
  | destructuringAssignmentStmt vs e ih =>
    intro s x h
    exact Sound.bind .normal (ih s x h) fun y hy => Sound.leave .normal (union_sub_union _ hy)
  | ifElseStmt e thenBlock elseBlock ihe iht ihf =>
    intro s x h
    refine Sound.bind .normal (ihe s x h) fun y hy => Sound.meet ?_ ?_
    · refine Sound.guard _ fun hk => iht _ y ?_
      rw [condOf_eq_runCond, Cond.onTrue_of_ne hk]
      exact hy
    · refine Sound.guard _ fun hk => ihf _ y ?_
      rw [condOf_eq_runCond, Cond.onFalse_of_ne hk]
      exact hy
  | matchStmt e clauses ihe ihc =>
    intro s x h; exact Sound.bind .normal (ihe s x h) fun y hy => ihc _ y hy
  | matchClause vs guard body rest ihg ihb ihr =>
    intro s x h
    exact Sound.meet
      (Sound.bound vs h fun s' x' h' => Sound.bind .normal (ihg s' x' h') fun y hy => ihb _ y hy)
      (Sound.bind .normal (Sound.optional h (Sound.bound vs h ihg)) fun y hy => ihr _ y hy)
  | foreachStmt vs e body ihe ihb =>
    intro s x h
    exact Sound.bind .normal (ihe s x h) fun y hy => Sound.each vs (Fx_ext body) ihb hy
  | foreachObjectHere vs e body ihe ihb =>
    intro s x h; exact Sound.overObject _ vs (ihe s x h) (Fx_ext body) ihb
  | foreachObjectImported vs e body ihe ihb =>
    intro s x h; exact Sound.overObject _ vs (ihe s x h) (Fx_ext body) ihb
  | whileStmt e body ihe ihb =>
    intro s x h
    exact Sound.loop (Fx_ext e s .normal) (Fx_ext body _) (ihe s) (ihb _) x h
  | breakStmt => intro s x h; exact Sound.leave .brk h
  | continueStmt => intro s x h; exact Sound.leave .cont h
  | panicStmt e ih =>
    intro s x h; exact Sound.bind .normal (ih s x h) fun y hy => Sound.leave .panic hy
  | returnStmt e ih =>
    intro s x h; exact Sound.bind .normal (ih s x h) fun y hy => Sound.leave .ret hy
  | failStmt e ih =>
    intro s x h; exact Sound.bind .normal (ih s x h) fun y hy => Sound.leave .fail hy
  | retryStmt m q body ihm ihq ihb =>
    intro s x h
    exact Sound.bind .normal (ihm s x h) fun y hy =>
      Sound.retry ((Ext.bind .fail (Fx_ext body _) (Ext.bind .normal (Fx_ext q _) (Ext.leave .fail _))) .fail)
        (fun x' hx' => Sound.bind .fail (ihb _ x' hx') fun f hf =>
          Sound.bind .normal (ihq _ f hf) fun z hz => Sound.leave .fail hz) y hy
  | retryTransactionStmt m q body ihm ihq ihb =>
    intro s x h
    exact Sound.bind .normal (ihm s x h) fun y hy =>
      Sound.retry ((Ext.bind .fail (Fx_ext body _) (Ext.bind .normal (Fx_ext q _) (Ext.leave .fail _))) .fail)
        (fun x' hx' => Sound.bind .fail (ihb _ x' hx') fun f hf =>
          Sound.bind .normal (ihq _ f hf) fun z hz => Sound.leave .fail hz) y hy
  | stmtWithOnFail stmt vs handler ihs ihh =>
    intro s x h
    exact Sound.bind .fail (ihs s x h) fun y hy => Sound.bound vs hy ihh

/-- **F is sound.** For every construct `c`: if every variable in `s` has a value before `c` runs, then any
variable in the result of `F` is in all the sets of `G`. -/
theorem F_sound (c : C V) (s x : VSet V) (h : s ⊆ x) :
    ∀ y, G κ c x y → ∀ v, v ∈ F c s → v ∈ y :=
  fun y hy => Fx_sound c s x h .normal y hy

/-! ## The rules in the form they were first written down -/

/-- `F: (a then b) s = F: b (F: a s)`. -/
theorem F_sequence (a b : C V) (s : VSet V) : F (.sequence a b) s = F b (F a s) := by
  simp [F, Fx, Fs.bind]

/-- One attempt of a `retry`: the body, then, if it fails, the call of `shouldRetry`, after which the attempt
fails. -/
theorem attempt_ext (body q : C V) (n : VSet V) :
    n ⊆ ((Fx body n).bind .fail fun f => (Fx q f).bind .normal (.leave .fail)) .fail :=
  (Ext.bind .fail (Fx_ext body n) (Ext.bind .normal (Fx_ext q _) (Ext.leave .fail _))) .fail

theorem attempt_sound (body q : C V) (n : VSet V) :
    ∀ x, n ⊆ x → Sound ((Fx body n).bind .fail fun f => (Fx q f).bind .normal (.leave .fail))
      ((Gx κ body x).bind .fail fun f => (Gx κ q f).bind .normal (.leave .fail)) :=
  fun x hx => Sound.bind .fail (Fx_sound body n x hx) fun f hf =>
    Sound.bind .normal (Fx_sound q _ f hf) fun _ hz => Sound.leave .fail hz

/-- `F: while s = F: conditional-expr s`, for a condition that can be true or false. -/
theorem F_while (e body : C V) (s : VSet V) (hk : condOf e = .any) :
    Same (F (.whileStmt e body) s) (F e s) := by
  have heq : F (.whileStmt e body) s = Fs.loop .any (Fx e s) (Fx body (Fx e s .normal)) .normal := by
    simp [F, Fx, hk, Cond.onTrue]
  rw [heq]
  exact ⟨inter_sub_left _ _, sub_inter (sub_refl _)
    (sub_inter (sub_inter (Fx_ext body _ .brk) (Fx_ext body _ .cont)) (Fx_ext body _ .normal))⟩

/-- `F: if-else s = F: cond s | (F: if-true (F: cond s) & F: if-false (F: cond s))`. -/
theorem F_ifElse (e thenBlock elseBlock : C V) (s : VSet V) (hk : condOf e = .any) :
    Same (F (.ifElseStmt e thenBlock elseBlock) s)
      (F e s ∪ (F thenBlock (F e s) ∩ F elseBlock (F e s))) := by
  have heq : F (.ifElseStmt e thenBlock elseBlock) s
      = F thenBlock (F e s) ∩ F elseBlock (F e s) := by
    simp [F, Fx, Fs.bind, Fs.meet, hk, Cond.onTrue, Cond.onFalse]
  rw [heq]
  exact ⟨fun v hv => Or.inr hv, fun v hv =>
    hv.elim (fun hn => ⟨Fx_ext thenBlock _ .normal v hn, Fx_ext elseBlock _ .normal v hn⟩) id⟩

/-- `F: foreach s = F: collection s`: like `while`, a `foreach` adds nothing that holds on every path. -/
theorem F_foreach (vs : List V) (e body : C V) (s : VSet V) :
    Same (F (.foreachStmt vs e body) s) (F e s) := by
  have heq : F (.foreachStmt vs e body) s = Fs.each vs (F e s) (Fx body) .normal := by
    simp [F, Fx, Fs.bind]
  rw [heq]
  have hb := Ext.bound vs (Fx_ext body _) (s := F e s)
  exact ⟨inter_sub_left _ _, sub_inter (sub_refl _) (sub_inter (sub_inter (hb .brk) (hb .cont)) (hb .normal))⟩

/-- `F: (v = e) s = F: e s | {v}`. -/
theorem F_assignment (v : V) (e : C V) (s : VSet V) :
    F (.localAssign v e) s = F e s ∪ ofList [v] := by
  simp [F, Fx, Fs.bind, Fs.leave]

/-- `F: (v = e) s = F: e s | {v}` for a module variable `v`. -/
theorem F_moduleAssign (v : V) (e : C V) (s : VSet V) :
    F (.moduleAssign v e) s = F e s ∪ ofList [v] := by
  simp [F, Fx, Fs.bind, Fs.leave]

/-- `F: break s` is the universal set, and `G: break x` has no set. -/
theorem F_break (s : VSet V) : F (.breakStmt : C V) s = univ := by
  simp [F, Fx, Fs.leave]

theorem G_break (x y : VSet V) : ¬ G κ (.breakStmt : C V) x y := by
  intro h
  exact absurd h.1 (by decide)

/-- `G: (a then b) x` is every set of `G: b y₁`, for each `y₁` in `G: a x`. -/
theorem G_sequence (a b : C V) (x y : VSet V) :
    G κ (.sequence a b) x y ↔ ∃ y₁, G κ a x y₁ ∧ G κ b y₁ y := by
  constructor
  · intro h
    cases h with
    | inl h => exact absurd rfl h.1
    | inr h => exact h
  · exact Or.inr

/-- `G: if-else x = [G: if-true (G: cond x), G: if-false (G: cond x)]`. -/
theorem G_ifElse (e thenBlock elseBlock : C V) (x y : VSet V) (hk : condOf e = .any) :
    G κ (.ifElseStmt e thenBlock elseBlock) x y ↔
      ∃ y₁, G κ e x y₁ ∧ (G κ thenBlock y₁ y ∨ G κ elseBlock y₁ y) := by
  constructor
  · intro h
    cases h with
    | inl h => exact absurd rfl h.1
    | inr h =>
      obtain ⟨y₁, h₁, h₂⟩ := h
      exact ⟨y₁, h₁, h₂.elim (fun h => Or.inl h.2) (fun h => Or.inr h.2)⟩
  · rintro ⟨y₁, h₁, h₂⟩
    exact Or.inr ⟨y₁, h₁, h₂.elim (fun h => Or.inl ⟨by rw [← condOf_eq_runCond, hk]; decide, h⟩) (fun h => Or.inr ⟨by rw [← condOf_eq_runCond, hk]; decide, h⟩)⟩

/-- `G: while x` has the sets of `G: cond x`: the loop that runs no iteration. -/
theorem G_while_zero (e body : C V) (x y : VSet V) (hk : condOf e = .any) (h : G κ e x y) :
    G κ (.whileStmt e body) x y :=
  Gs.loop.done (by rw [← condOf_eq_runCond, hk]; decide) h

/-- `G: while x` has the sets reached after one more iteration: if the condition gives `y₁`, the body then gives
`y₂`, and the loop from `y₂` gives `y`, then the loop from `x` gives `y`. So it has the sets for every number of
iterations. -/
theorem G_while_next (e body : C V) (x y₁ y₂ y : VSet V) (hk : condOf e = .any)
    (h₁ : G κ e x y₁) (h₂ : G κ body y₁ y₂) (h₃ : G κ (.whileStmt e body) y₂ y) :
    G κ (.whileStmt e body) x y :=
  Gs.loop.next (by rw [← condOf_eq_runCond, hk]; decide) h₁ (Or.inr (Or.inr h₂)) h₃

end DA
