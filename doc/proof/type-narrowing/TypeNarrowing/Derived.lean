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
# Constructs built from the others

`foreach`, `match` and a query need no rule of their own. Every theorem about `C` covers them.
-/

namespace TN

open St

variable {V Val : Type} [DecidableEq V]

/-- `foreach v in coll { body }`: the collection is evaluated once, then the body runs any number of times, each
time with a new variable `v`. Whether there is a next member is not known, so the condition is `other`. -/
def foreachStmt (caps : V → Prop) (v : V) (coll body : C V Val) : C V Val :=
  .seq coll (.whileStmt caps .other (.seq (.declare v .other) body))

/-- `from var r in coll where w row limit/collect fin`. Each row has a new variable `r`. The clauses `row` after the
`where` run once for each row that passes it. `fin`, the expression of a `limit` or a `collect`, runs once after all
rows are filtered: also when there is no row, and when none passed. -/
def queryStmt (caps : V → Prop) (r : V) (coll w row fin : C V Val) : C V Val :=
  .seq coll (.seq (.whileStmt caps .other (.seq (.declare r .other) (.ifElse w row .continueStmt))) fin)

/-- The clauses of a `match`, each a pattern, a guard and a body, tried in order, then `rest`. A clause with no
guard has the guard `true`.

The pattern is a condition. When the matched expression is a variable `x`, a constant pattern `c` is `eqTest x c`, as
matching is `==`, and the wildcard is `isTest x any`. When the matched expression is not a variable the pattern
narrows nothing, so it is `other`. -/
def matchClauses : List (C V Val × C V Val × C V Val) → C V Val → C V Val
  | [], rest => rest
  | (p, g, b) :: cs, rest => .ifElse (.and p g) b (matchClauses cs rest)

/-- A `match` whose clauses may all fail to match: then nothing runs. -/
def matchNonExhaustive (e : C V Val) (cs : List (C V Val × C V Val × C V Val)) : C V Val :=
  .seq e (matchClauses cs .skip)

/-- A `match` that the type checker knows is exhaustive: when no earlier clause matched, the body of the last
one runs. -/
def matchExhaustive (e : C V Val) (cs : List (C V Val × C V Val × C V Val)) (last : C V Val) : C V Val :=
  .seq e (matchClauses cs last)

omit [DecidableEq V] in
theorem join_bot (S : St V Val) : S ⊔ bot = S := by
  cases S
  simp [join, bot]

/-- The body of a clause with no guard is checked with the matched variable narrowed to the type of the
pattern. -/
theorem match_body_narrowed {κ : Decl V Val} {x : V} {P : Ty Val} {b rest : C V Val}
    {cs : List (C V Val × C V Val × C V Val)} {S : St V Val}
    (h : Checked κ (matchClauses ((.isTest x P, .lit true, b) :: cs) rest) S) :
    Checked κ b (narrowT x P S) := by
  have h' := h.2.1
  simpa [Nx, Exit.ofBool] using h'

/-- The clauses after a clause with no guard are checked with the type of its pattern taken out of the type of
the matched variable. -/
theorem match_rest_narrowed {κ : Decl V Val} {x : V} {P : Ty Val} {b rest : C V Val}
    {cs : List (C V Val × C V Val × C V Val)} {S : St V Val}
    (h : Checked κ (matchClauses ((.isTest x P, .lit true, b) :: cs) rest) S) :
    Checked κ (matchClauses cs rest) (narrowF κ x P S) := by
  have h' := h.2.2
  simpa [Nx, Exit.ofBool, join_bot] using h'

/-- The guard of a clause is checked with the matched variable narrowed to the type of the pattern, and the body
from the true outcome of the guard. -/
theorem match_guard_narrowed {κ : Decl V Val} {x : V} {P : Ty Val} {g b rest : C V Val}
    {cs : List (C V Val × C V Val × C V Val)} {S : St V Val}
    (h : Checked κ (matchClauses ((.isTest x P, g, b) :: cs) rest) S) :
    Checked κ g (narrowT x P S) ∧ Checked κ b (Nx κ g (narrowT x P S) .tt) := by
  have h₁ := h.1.2
  have h₂ := h.2.1
  exact ⟨by simpa [Nx] using h₁, by simpa [Nx] using h₂⟩

/-- The body of a clause with a constant pattern and no guard is checked with the matched variable narrowed to the
constant and the mutable values of its basic type: the specification's `T &ro L`. -/
theorem match_const_narrowed {κ : Decl V Val} {x : V} {c : Val} {b rest : C V Val}
    {cs : List (C V Val × C V Val × C V Val)} {S : St V Val}
    (h : Checked κ (matchClauses ((.eqTest x c, .lit true, b) :: cs) rest) S) :
    Checked κ b (narrowEq κ x c S) := by
  have h' := h.2.1
  simpa [Nx, Exit.ofBool] using h'

/-- A pattern of a match on something other than a variable narrows nothing: the body of a clause
with no guard is checked from the static state before the clauses. -/
theorem match_body_not_narrowed {κ : Decl V Val} {b rest : C V Val} {cs : List (C V Val × C V Val × C V Val)}
    {S : St V Val} (h : Checked κ (matchClauses ((.other, .lit true, b) :: cs) rest) S) : Checked κ b S := by
  have h' := h.2.1
  simpa [Nx, valAt, Exit.ofBool] using h'

/-- The false outcome of a test is at least as narrow as the state before it. After a clause with a guard, and
after a match that is not exhaustive, the compiler uses the state before the clause in place of the false outcome
of its pattern, and joins it with the false outcome of the guard as the rules do. By this theorem that state is
wider than what the rules give for the pattern, so the join is wider too. -/
theorem narrowF_le (κ : Decl V Val) (x : V) (P : Ty Val) (S : St V Val) : le κ (narrowF κ x P S) S := by
  refine ⟨fun _ h => h, fun y v h => ?_⟩
  rcases h with h | h
  · by_cases hy : y = x
    · subst hy
      exact Or.inl (κ.rodiff_sub _ _ _ (by simpa [narrowF] using h))
    · exact Or.inl (by simpa [narrowF, upd_other _ _ hy] using h)
  · exact Or.inr h

omit [DecidableEq V] in
theorem bot_join (S : St V Val) : bot ⊔ S = S := by
  cases S
  simp [join, bot]

/-- After a declaration that completes, the variable has its declared type. -/
theorem normal_declare (κ : Decl V Val) (x : V) (R : St V Val) :
    normal (Nx κ (.declare x .other) R) = setD κ x R := by
  have h : valueN (fun t => valAt R t) = R := by
    cases R
    simp [valueN, valAt, join]
  simp [normal, Nx, abr, Exit.abrupt, h, join_bot, bot_join]

/-- After a `foreach` that completes, the static state has the state before the loop, for the run with no
iteration. -/
theorem foreach_keeps_entry {κ : Decl V Val} {caps : V → Prop} {v : V} {coll body : C V Val} {S : St V Val} :
    le κ (addCaps caps (normal (Nx κ coll S))) (Nx κ (foreachStmt caps v coll body) S .done) := by
  simp only [foreachStmt, Nx, valAt]
  exact le_trans (le_trans (le_join_left κ _ _) (le_join_left κ _ _)) (le_join_right κ _ _)

/-- The body of a `foreach` is checked with the loop variable at its declared type, in every iteration. -/
theorem foreach_body_declared {κ : Decl V Val} {caps : V → Prop} {v : V} {coll body : C V Val} {S : St V Val}
    (h : Checked κ (foreachStmt caps v coll body) S) :
    Checked κ body (setD κ v (clearAsg (addCaps caps (normal (Nx κ coll S))))) := by
  have h' : Checked κ body (normal (Nx κ (.declare v .other) (clearAsg (addCaps caps (normal (Nx κ coll S)))))) :=
    h.2.2.1.2
  rwa [normal_declare] at h'

/-- The clauses after a `where` are checked from its true outcome. -/
theorem query_row_narrowed {κ : Decl V Val} {caps : V → Prop} {r : V} {coll w row fin : C V Val} {S : St V Val}
    (h : Checked κ (queryStmt caps r coll w row fin) S) :
    Checked κ row (Nx κ w (setD κ r (clearAsg (addCaps caps (normal (Nx κ coll S))))) .tt) := by
  have h' : Checked κ row (Nx κ w (normal (Nx κ (.declare r .other)
      (clearAsg (addCaps caps (normal (Nx κ coll S)))))) .tt) := h.2.1.2.1.2.2.1
  rwa [normal_declare] at h'

/-- The expression of a `limit` or `collect` is checked from a state at least as wide as the one before the rows, so
the `where` narrows nothing there. -/
theorem query_fin_not_narrowed {κ : Decl V Val} {caps : V → Prop} {r : V} {coll w row fin : C V Val} {S : St V Val}
    (h : Checked κ (queryStmt caps r coll w row fin) S) :
    ∃ R, le κ (addCaps caps (normal (Nx κ coll S))) R ∧ Checked κ fin R := by
  refine ⟨_, ?_, h.2.2⟩
  simp only [Nx, valAt]
  exact le_trans (le_trans (le_join_left κ _ _) (le_join_left κ _ _)) (le_join_right κ _ _)

end TN
