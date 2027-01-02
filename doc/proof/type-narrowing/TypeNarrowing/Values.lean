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
# Values and types

A value has a shape and a read-only bit. A structured value or an object also has an inherent type: the shapes that it
can take when it is mutated. A value looks like a type if its shape is in the type now. It belongs to a type if it
looks like the type however it is mutated.

A variable of type `T` only ever holds values that belong to `T`. So in this proof a type is the set of values that
belong to it. `T & S`, `T | S` and `T - S` are the intersection, the union and the difference of these sets. This is
what nutcracker computes, since a mutable member is a cell in its types. `Shapes.lean` compares it with the read-only
difference of the specification.
-/

namespace TN

/-- The basic types (spec 5). -/
inductive Basic where
  | nil | boolean | int | float | decimal
  | string | xml | regexp
  | list | mapping | table
  | error | function | future | object | typedesc | handle | stream
  deriving DecidableEq, Repr

/-- The shape of a value, without its read-only bit. Where the proof needs nothing but the identity of a shape, the
shape is a number. -/
inductive Shape where
  | nil
  | boolean (b : Bool)
  | int (i : Int)
  | float (n : Nat)
  | decimal (n : Nat)
  | string (s : String)
  | xml (n : Nat)
  | regexp (n : Nat)
  | list (members : List Shape)
  /-- A list whose shape is infinite, such as one that is a member of itself. -/
  | cyclicList (n : Nat)
  | mapping (n : Nat)
  | table (n : Nat)
  | error (n : Nat)
  | function (n : Nat)
  | future (n : Nat)
  | object (n : Nat)
  | typedesc (n : Nat)
  | handle (n : Nat)
  | stream (n : Nat)

/-- The basic type that a shape is of. -/
def Shape.basic : Shape → Basic
  | .nil => .nil
  | .boolean _ => .boolean
  | .int _ => .int
  | .float _ => .float
  | .decimal _ => .decimal
  | .string _ => .string
  | .xml _ => .xml
  | .regexp _ => .regexp
  | .list _ | .cyclicList _ => .list
  | .mapping _ => .mapping
  | .table _ => .table
  | .error _ => .error
  | .function _ => .function
  | .future _ => .future
  | .object _ => .object
  | .typedesc _ => .typedesc
  | .handle _ => .handle
  | .stream _ => .stream

/-- The simple basic types, and string. A value of one of these is never mutable, and its shape is all there is to
it. -/
def Basic.simple : Basic → Bool
  | .nil | .boolean | .int | .float | .decimal | .string => true
  | _ => false

/-- The basic types that are inherently immutable. -/
def Basic.inherentlyImmutable : Basic → Bool
  | .error | .function | .typedesc | .handle | .regexp => true
  | b => b.simple

/-- A value at one moment. -/
structure Value where
  /-- Its shape at this moment. -/
  shape : Shape
  /-- Its read-only bit. -/
  readonly : Bool
  /-- Its inherent type: the shapes that it can take. -/
  inherent : Shape → Prop
  /-- It looks like its inherent type. -/
  looks : inherent shape
  /-- Mutation does not change its basic type. -/
  sameBasic : ∀ s, inherent s → s.basic = shape.basic
  /-- The inherent type of an immutable value is a singleton. -/
  fixed : readonly = true → ∀ s, inherent s → s = shape
  /-- The read-only bit of a value of an inherently immutable basic type is on. -/
  immutable : shape.basic.inherentlyImmutable = true → readonly = true

/-- `w` is the value `v` after any number of mutations. Its shape may differ, its inherent type does not. -/
def Mutated (v w : Value) : Prop := v.readonly = w.readonly ∧ v.inherent = w.inherent

/-- `v` and `w` are of the same uniform type: the basic type and the read-only bit. -/
def SameUniform (v w : Value) : Prop := v.readonly = w.readonly ∧ v.shape.basic = w.shape.basic

/-- A type: the set of values that belong to it. Mutation does not take a value out of a type that it belongs to. -/
structure Ty where
  mem : Value → Prop
  closed : ∀ v w, Mutated v w → mem v → mem w

instance : Membership Value Ty := ⟨fun T v => T.mem v⟩

/-- `S` is a subtype of `T`. -/
instance : HasSubset Ty := ⟨fun S T => ∀ v, v ∈ S → v ∈ T⟩

theorem Basic.immutable_of_simple {b : Basic} (h : b.simple = true) : b.inherentlyImmutable = true := by
  cases b <;> first | rfl | exact h

theorem Value.simple (v : Value) (h : v.shape.basic.simple = true) : v.readonly = true :=
  v.immutable (Basic.immutable_of_simple h)

/-- The value of simple basic type, or the string, whose shape is `s`. -/
def Value.ofSimple (s : Shape) (_ : s.basic.simple = true) : Value where
  shape := s
  readonly := true
  inherent := fun t => t = s
  looks := rfl
  sameBasic := fun _ h => by rw [h]
  fixed := fun _ _ h => h
  immutable := fun _ => rfl

/-- The value `true` or `false`. -/
def Value.ofBool (b : Bool) : Value := .ofSimple (.boolean b) rfl

/-- The value `()`. -/
def Value.nil : Value := .ofSimple .nil rfl

theorem Mutated.refl (v : Value) : Mutated v v := ⟨rfl, rfl⟩

theorem Mutated.symm {v w : Value} (h : Mutated v w) : Mutated w v := ⟨h.1.symm, h.2.symm⟩

theorem Mutated.trans {u v w : Value} (h₁ : Mutated u v) (h₂ : Mutated v w) : Mutated u w :=
  ⟨h₁.1.trans h₂.1, h₁.2.trans h₂.2⟩

/-- Mutation does not change the basic type. -/
theorem Mutated.basic {v w : Value} (h : Mutated v w) : v.shape.basic = w.shape.basic :=
  w.sameBasic _ (h.2 ▸ v.looks)

theorem Mutated.uniform {v w : Value} (h : Mutated v w) : SameUniform v w := ⟨h.1, h.basic⟩

/-- Mutation does not change an immutable value. -/
theorem Mutated.shape {v w : Value} (h : Mutated v w) (hv : v.readonly = true) : w.shape = v.shape :=
  v.fixed hv _ (h.2 ▸ w.looks)

theorem Value.ext {v w : Value} (h₁ : v.shape = w.shape) (h₂ : v.readonly = w.readonly)
    (h₃ : v.inherent = w.inherent) : v = w := by
  cases v; cases w; cases h₁; cases h₂; cases h₃; rfl

theorem Mutated.eq_of_readonly {v w : Value} (h : Mutated v w) (hv : v.readonly = true) : v = w :=
  Value.ext (h.shape hv).symm h.1 h.2

/-- A simple value is determined by its shape. -/
theorem Value.eq_of_simple {v w : Value} (h : v.shape = w.shape) (hs : v.shape.basic.simple = true) : v = w := by
  have hv := v.simple hs
  have hw := w.simple (h ▸ hs)
  refine Value.ext h (hv.trans hw.symm) (funext fun s => propext ⟨fun hi => ?_, fun hi => ?_⟩)
  · rw [v.fixed hv s hi, h]; exact w.looks
  · rw [w.fixed hw s hi, ← h]; exact v.looks

theorem ofBool_inj {a b : Bool} (h : Value.ofBool a = Value.ofBool b) : a = b := by
  have : Shape.boolean a = Shape.boolean b := congrArg Value.shape h
  injection this

theorem nil_ne_ofBool (b : Bool) : Value.nil ≠ Value.ofBool b := by
  intro h
  have : Shape.nil = Shape.boolean b := congrArg Value.shape h
  cases this

namespace Ty

/-- The type `never`. -/
def never : Ty := ⟨fun _ => False, fun _ _ _ h => h⟩

/-- `A & B`. -/
def inter (A B : Ty) : Ty := ⟨fun v => v ∈ A ∧ v ∈ B, fun v w h hv => ⟨A.closed v w h hv.1, B.closed v w h hv.2⟩⟩

/-- `A | B`. -/
def union (A B : Ty) : Ty := ⟨fun v => v ∈ A ∨ v ∈ B, fun v w h hv => hv.imp (A.closed v w h) (B.closed v w h)⟩

/-- `A - B`: the values that belong to `A` and do not belong to `B`. -/
def diff (A B : Ty) : Ty :=
  ⟨fun v => v ∈ A ∧ ¬ v ∈ B, fun v w h hv => ⟨A.closed v w h hv.1, fun hw => hv.2 (B.closed w v h.symm hw)⟩⟩

/-- `A` if `p` holds, and `never` if it does not. -/
def onlyIf (p : Prop) (A : Ty) : Ty := ⟨fun v => p ∧ v ∈ A, fun v w h hv => ⟨hv.1, A.closed v w h hv.2⟩⟩

/-- The singleton type of a simple value or a string. -/
def single (u : Value) (h : u.shape.basic.simple = true) : Ty :=
  ⟨fun v => v = u, fun v w hm hv => by
    have : v.readonly = true := by rw [hv]; exact u.simple h
    rw [← hm.eq_of_readonly this]; exact hv⟩

/-- The type `boolean`. -/
def boolean : Ty :=
  ⟨fun v => ∃ b, v = .ofBool b, fun v w hm ⟨b, hv⟩ =>
    ⟨b, by rw [← hm.eq_of_readonly (by rw [hv]; rfl)]; exact hv⟩⟩

/-- The type `()`. -/
def nil : Ty := single .nil rfl

/-- The type `error`. -/
def error : Ty := ⟨fun v => v.shape.basic = .error, fun _ _ hm hv => hm.basic.symm.trans hv⟩

/-- The results that a boolean expression can have, as a type: `true` if `p`, and `false` if `q`. This is `boolean`, a
singleton, or `never`. -/
def results (p q : Prop) : Ty :=
  ⟨fun v => (v = .ofBool true ∧ p) ∨ (v = .ofBool false ∧ q), fun v w hm hv => by
    have : v = w := hm.eq_of_readonly (by rcases hv with h | h <;> (rw [h.1]; rfl))
    exact this ▸ hv⟩

/-- The read-only intersection of `T` with the shapes `L`: the type of a value that belongs to `T` and
looks like `L`. An immutable value is in it if its shape is in `L`. A mutable value is in it if it belongs to `T`, and
some value of its uniform type belongs to `T` and looks like `L`. -/
def interRo (T : Ty) (L : Shape → Prop) : Ty :=
  ⟨fun v => v ∈ T ∧ (v.readonly = true → L v.shape) ∧ (v.readonly = false → ∃ w, w ∈ T ∧ SameUniform v w ∧ L w.shape),
    fun v w hm ⟨h₁, h₂, h₃⟩ => by
      refine ⟨T.closed v w hm h₁, fun hr => ?_, fun hr => ?_⟩
      · have hv : v.readonly = true := hm.1.trans hr
        rw [hm.shape hv]; exact h₂ hv
      · obtain ⟨u, hu, hs, hl⟩ := h₃ (hm.1.trans hr)
        exact ⟨u, hu, ⟨hm.1.symm.trans hs.1, hm.basic.symm.trans hs.2⟩, hl⟩⟩

end Ty

end TN
