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
import TypeNarrowing.Values

/-!
# The difference in the specification

The specification takes a type to be a set of shapes. `Belongs v T` is its definition of belonging to such a type: the
value looks like the type however it is mutated (spec, "Values, types and shapes"). This file compares its read-only difference with the
difference that the rules use.
-/

namespace TN

/-- A type, as a set of shapes. -/
abbrev Shapes := Shape → Prop

/-- `v` belongs to the type with the shapes `T`. -/
def Belongs (v : Value) (T : Shapes) : Prop := ∀ s, v.inherent s → T s

/-- The values that belong to the type with the shapes `T`. -/
def Ty.ofShapes (T : Shapes) : Ty := ⟨fun v => Belongs v T, fun _ _ h hv => by
  show ∀ s, _ → _
  rw [← h.2]; exact hv⟩

/-- `T −ro S` of the specification, for types as sets of values: for an immutable value the difference, and for a mutable value
nothing if every value of its uniform type that belongs to `T` belongs to `S`, and `T` if not. -/
def Ty.roDiff (T S : Ty) : Ty :=
  ⟨fun v => v ∈ T ∧ (v.readonly = true → ¬ v ∈ S) ∧ (v.readonly = false → ∃ w, w ∈ T ∧ SameUniform v w ∧ ¬ w ∈ S),
    fun v w hm ⟨h₁, h₂, h₃⟩ => by
      refine ⟨T.closed v w hm h₁, fun hr hw => h₂ (hm.1.trans hr) (S.closed _ _ hm.symm hw), fun hr => ?_⟩
      obtain ⟨u, hu, hs, hn⟩ := h₃ (hm.1.trans hr)
      exact ⟨u, hu, ⟨hm.1.symm.trans hs.1, hm.basic.symm.trans hs.2⟩, hn⟩⟩

/-- The difference that the rules use is never larger than the read-only difference. -/
theorem diff_sub_roDiff (T S : Ty) : T.diff S ⊆ T.roDiff S :=
  fun v hv => ⟨hv.1, fun _ => hv.2, fun _ => ⟨v, hv.1, ⟨rfl, rfl⟩, hv.2⟩⟩

/-- So the rule of the specification for `x is T` is sound too: a value of `T` that does not belong to `S` belongs to
`T −ro S`. -/
theorem roDiff_sound {T S : Ty} {v : Value} (hT : v ∈ T) (hS : ¬ v ∈ S) : v ∈ T.roDiff S := diff_sub_roDiff T S v ⟨hT, hS⟩

/-- On immutable values the two are the same. -/
theorem roDiff_immutable {T S : Ty} {v : Value} (hr : v.readonly = true) : v ∈ T.roDiff S ↔ v ∈ T.diff S :=
  ⟨fun h => ⟨h.1, h.2.1 hr⟩, diff_sub_roDiff T S v⟩

/-- A list with one member, an `int` or a `string`, that can be mutated: a value of inherent type `[int|string]`. -/
def intOrStringList : Value where
  shape := .list [.int 1]
  readonly := false
  inherent := fun s => (∃ i, s = .list [.int i]) ∨ ∃ t, s = .list [.string t]
  looks := .inl ⟨1, rfl⟩
  sameBasic := fun _ h => by rcases h with ⟨_, rfl⟩ | ⟨_, rfl⟩ <;> rfl
  fixed := fun h => by cases h
  immutable := fun h => by cases h

/-- The shapes of `[int]`. -/
def intList : Shapes := fun s => ∃ i, s = .list [.int i]
/-- The shapes of `[string]`. -/
def stringList : Shapes := fun s => ∃ t, s = .list [.string t]

/-- The difference of sets of shapes is unsound: the value belongs to `[int|string]` and not to `[int]`, and it does not
belong to the type of the shapes that are in the first and not in the second
([ballerina-spec#828](https://github.com/ballerina-platform/ballerina-spec/issues/828)). -/
theorem shapeDifference_unsound :
    Belongs intOrStringList (fun s => intList s ∨ stringList s) ∧ ¬ Belongs intOrStringList intList ∧
    ¬ Belongs intOrStringList fun s => (intList s ∨ stringList s) ∧ ¬ intList s := by
  refine ⟨fun _ => id, fun h => ?_, fun h => (h _ (.inl ⟨1, rfl⟩)).2 ⟨1, rfl⟩⟩
  obtain ⟨_, h⟩ := h _ (.inr ⟨"a", rfl⟩); cases h

/-- Where the two notions of a type differ: with sets of shapes, `[int|string]` is the same type as `[int]|[string]`. With
sets of values, as in nutcracker, this value belongs to the first and not to the second. -/
theorem union_differs :
    intOrStringList ∈ Ty.ofShapes (fun s => intList s ∨ stringList s) ∧
    ¬ intOrStringList ∈ (Ty.ofShapes intList).union (Ty.ofShapes stringList) := by
  refine ⟨fun _ => id, fun h => ?_⟩
  rcases h with h | h
  · obtain ⟨_, h⟩ := h _ (.inr ⟨"a", rfl⟩); cases h
  · obtain ⟨_, h⟩ := h _ (.inl ⟨1, rfl⟩); cases h

/-- So `match` must not narrow with `&`. The value of `x` belongs to `[int|string]` and matches the pattern `[var n]` for an
`int` `n`, but it does not belong to `[int]`. The rule gives a type that it belongs to
([nutcracker#1393](https://github.com/ballerina-nutcracker/ballerina/issues/1393)). -/
theorem match_intersection_unsound :
    let T := Ty.ofShapes fun s => intList s ∨ stringList s
    intOrStringList ∈ T ∧ intList intOrStringList.shape ∧ ¬ intOrStringList ∈ T.inter (.ofShapes intList) ∧
      intOrStringList ∈ T.interRo intList := by
  refine ⟨fun _ => id, ⟨1, rfl⟩, (fun h => ?_), fun _ => id,
    (fun h => by cases h), fun _ => ⟨intOrStringList, fun _ => id, ⟨rfl, rfl⟩, 1, rfl⟩⟩
  obtain ⟨_, h⟩ := h.2 _ (.inr ⟨"a", rfl⟩); cases h

end TN
