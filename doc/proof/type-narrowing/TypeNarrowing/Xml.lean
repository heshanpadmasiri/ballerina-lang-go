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
# Sequences of XML items

An `xml` value is an item or a sequence of items. The type checker keeps the items of a type apart from its sequences
of two or more, and represents those by the kinds of items they may have: a path has the kinds allowed by its positive
atoms and a list of excluded sets of kinds. Narrowing by a difference puts a set on the excluded list. The theorem here
says when a path has a sequence. Without it, a failed test against each item type would leave nothing, although a
sequence of two items is none of them.
-/

namespace TN.Xml

variable {K : Type}

/-- No two text items are next to each other: adjacent text items are one item. -/
def NoTextPair (text : K) : List K → Prop
  | a :: b :: t => ¬ (a = text ∧ b = text) ∧ NoTextPair text (b :: t)
  | _ => True

/-- A sequence of two or more items, given by the kind of each. -/
def Seq (text : K) (l : List K) : Prop := 2 ≤ l.length ∧ NoTextPair text l

/-- The sequence has only items of the kinds `M`: it belongs to `xml<M>`. -/
def seqTy (M : K → Prop) (l : List K) : Prop := ∀ k, k ∈ l → M k

/-- The path has a sequence: one with only items of the kinds `P` that belongs to no excluded `xml<N>`. -/
def Inhabited (text : K) (P : K → Prop) (Ns : List (K → Prop)) : Prop :=
  ∃ l, Seq text l ∧ seqTy P l ∧ ∀ N, N ∈ Ns → ¬ seqTy N l

/-- A path has a sequence exactly when it allows a kind that is not text, and each excluded set leaves out a kind that
it allows. The item that is not text goes between the others, so that they can all be in one sequence. -/
theorem path_inhabited_exact (text : K) (P : K → Prop) (Ns : List (K → Prop)) :
    Inhabited text P Ns ↔ (∃ e, P e ∧ e ≠ text) ∧ ∀ N, N ∈ Ns → ∃ k, P k ∧ ¬ N k := by
  constructor
  · rintro ⟨l, ⟨hlen, hpair⟩, hP, hN⟩
    refine ⟨?_, fun N hM => ?_⟩
    · match l, hlen, hpair, hP with
      | a :: b :: t, _, hpair, hP =>
        have ha := hP a (by simp)
        have hb := hP b (by simp)
        by_cases hat : a = text
        · exact ⟨b, hb, fun hbt => hpair.1 ⟨hat, hbt⟩⟩
        · exact ⟨a, ha, hat⟩
    · apply Classical.byContradiction
      intro hno
      refine hN N hM (fun k hk => ?_)
      apply Classical.byContradiction
      intro hk'
      exact hno ⟨k, hP k hk, hk'⟩
  · rintro ⟨⟨e, he, het⟩, hN⟩
    have build : ∀ Ns : List (K → Prop), (∀ N, N ∈ Ns → ∃ k, P k ∧ ¬ N k) →
        ∃ t, NoTextPair text (e :: t) ∧ seqTy P (e :: t) ∧ ∀ N, N ∈ Ns → ¬ seqTy N (e :: t) := by
      intro Ns
      induction Ns with
      | nil =>
        intro _
        exact ⟨[], trivial, fun k hk => by simp at hk; rw [hk]; exact he, fun _ h => by simp at h⟩
      | cons N Ns ih =>
        intro h
        obtain ⟨t, hpair, hP, hNs⟩ := ih (fun M hM => h M (List.mem_cons_of_mem _ hM))
        obtain ⟨k, hk, hnk⟩ := h N (List.mem_cons_self ..)
        refine ⟨k :: e :: t, ⟨fun hh => het hh.1, fun hh => het hh.2, hpair⟩, fun j hj => ?_, fun M hM hs => ?_⟩
        · rcases List.mem_cons.1 hj with rfl | hj
          · exact he
          · rcases List.mem_cons.1 hj with rfl | hj
            · exact hk
            · exact hP j hj
        · rcases List.mem_cons.1 hM with rfl | hM
          · exact hnk (hs k (by simp))
          · exact hNs M hM (fun j hj => hs j (by
              rcases List.mem_cons.1 hj with rfl | hj
              · simp
              · simp [hj]))
    obtain ⟨t, hpair, hP, hNs⟩ := build Ns hN
    refine ⟨e :: e :: t, ⟨by simp, fun hh => het hh.1, hpair⟩, fun j hj => ?_, fun M hM hs => ?_⟩
    · rcases List.mem_cons.1 hj with rfl | hj
      · exact he
      · exact hP j hj
    · exact hNs M hM (fun j hj => hs j (List.mem_cons_of_mem _ hj))

/-- A test against each item type can fail for one value: the tests take the items out of `xml` and leave every
sequence. So the code after them is not unreachable. -/
theorem sequences_remain (text e : K) (he : e ≠ text) : Inhabited text (fun _ => True) [] :=
  (path_inhabited_exact text _ _).2 ⟨⟨e, trivial, he⟩, fun _ h => by simp at h⟩

/-- `xml<xml:Element|xml:Text>` with `xml<xml:Element>` and `xml<xml:Text>` excluded still has the sequences with
both. -/
theorem mixed_remain (text e : K) (he : e ≠ text) :
    Inhabited text (fun k => k = e ∨ k = text) [fun k => k = e, fun k => k = text] := by
  refine (path_inhabited_exact text _ _).2 ⟨⟨e, Or.inl rfl, he⟩, fun N hN => ?_⟩
  simp at hN
  rcases hN with rfl | rfl
  · exact ⟨text, Or.inr rfl, fun h => he h.symm⟩
  · exact ⟨e, Or.inl rfl, he⟩

/-- Only text: nothing, as a sequence of texts is one text. -/
theorem text_only_empty (text : K) (Ns : List (K → Prop)) : ¬ Inhabited text (fun k => k = text) Ns := by
  intro h
  obtain ⟨⟨e, he, het⟩, _⟩ := (path_inhabited_exact text _ _).1 h
  exact het he

end TN.Xml
