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

`foreach` and `match` need no rule of their own. Every theorem about `C` covers them.
-/

namespace TN

open St

variable {V Val : Type} [DecidableEq V]

/-- `foreach v in coll { body }`: the collection is evaluated once, then the body runs any number of times.
Whether there is a next member is not known, so the condition is `other`. -/
def foreachStmt (caps : V → Prop) (coll body : C V Val) : C V Val :=
  .seq coll (.whileStmt caps .other body)

/-- The clauses of a `match`, each a guard and a body, tried in order, then `rest`. Whether a pattern matches is
not known and narrows nothing, so it is `other`. A clause with no guard has the guard `true`. -/
def matchClauses : List (C V Val × C V Val) → C V Val → C V Val
  | [], rest => rest
  | (g, b) :: cs, rest => .ifElse (.and .other g) b (matchClauses cs rest)

/-- A `match` whose clauses may all fail to match: then nothing runs. -/
def matchNonExhaustive (e : C V Val) (cs : List (C V Val × C V Val)) : C V Val :=
  .seq e (matchClauses cs .skip)

/-- A `match` that the type checker knows is exhaustive: when no earlier clause matched, the body of the last
one runs. -/
def matchExhaustive (e : C V Val) (cs : List (C V Val × C V Val)) (last : C V Val) : C V Val :=
  .seq e (matchClauses cs last)

/-- The body of a clause with no guard is checked from the static state before the clauses: the pattern narrows
nothing. -/
theorem match_body_not_narrowed {κ : Decl V Val} {b rest : C V Val} {cs : List (C V Val × C V Val)}
    {S : St V Val} (h : Checked κ (matchClauses ((.lit true, b) :: cs) rest) S) : Checked κ b S := by
  have h' := h.2.1
  simpa [Nx, valAt, Exit.ofBool] using h'

/-- After a `foreach` that completes, the static state has the state before the loop, for the run with no
iteration. -/
theorem foreach_keeps_entry {κ : Decl V Val} {caps : V → Prop} {coll body : C V Val} {S : St V Val} :
    le κ (addCaps caps (normal (Nx κ coll S))) (Nx κ (foreachStmt caps coll body) S .done) := by
  simp only [foreachStmt, Nx, valAt]
  exact le_trans (le_trans (le_join_left κ _ _) (le_join_left κ _ _)) (le_join_right κ _ _)

end TN
