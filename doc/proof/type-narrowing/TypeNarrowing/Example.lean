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
# Shared definitions of the examples
-/

namespace TN.Ex

open St

/-- The variables of the examples. -/
inductive Var where
  | x
  | y
  deriving DecidableEq

/-- The values of the examples: one value of each of three basic types. -/
inductive Val where
  | int
  | str
  | bool
  deriving DecidableEq

/-- The type `int`. -/
def isInt : Ty Val := fun v => v = .int

theorem int_isInt : isInt .int := rfl

theorem str_not_isInt : ¬ isInt .str := by simp [isInt]

/-- Values with no members. -/
def W : World Val where
  kind v := match v with | .int => 0 | .str => 1 | .bool => 2
  simple _ := True
  cell _ _ := .absent
  built _ _ := fun _ => False
  immut _ := True
  immut_cell := by simp [Cell.writable]
  accepts _ := fun _ => False
  eqv v c := v = c
  eqv_refl _ := rfl
  eqv_kind _ _ h := by rw [h]
  eqv_immut _ _ h _ _ := h

/-- Every type of these values can be written. -/
@[simp] theorem written (U : Ty Val) : W.Written U := fun _ _ hU h => (h.2.1 trivial) ▸ hU

/-- The test on them is membership. -/
@[simp] theorem isT_W (v : Val) (U : Ty Val) : W.isT v U ↔ U v := W.isT_iff (written U) v

/-- Every variable is declared `int|string|boolean`, and none is stable. -/
def κ : Decl Var Val where
  W := W
  D _ _ := True
  fin _ := False
  reassigned _ := True
  orig v := v
  self := .y
  finalField _ := False
  isolated := False
  rodiff T U v := T v ∧ ¬ U v
  rodiff_has _ _ _ h₁ h₂ := ⟨h₁, h₂⟩
  rodiff_sub _ _ _ h := h.1

/-- No captured variable. -/
def noCaps : Var → Prop := fun _ => False

/-- The store where every variable has the value `v`, before any closure exists. -/
def st (v : Val) : RS Var Val := ⟨fun _ => some v, fun _ => False⟩

/-- Only `x` is captured. -/
def capX : Var → Prop := fun v => v = .x

/-- Unfolds the rules on a concrete program. -/
macro "rules" : tactic =>
  `(tactic| simp [Checked, Nx, abr, normal, valueN, valAt, join, eff, le, Decl.stable, setD, narrowT, narrowF, narrowEq, addCaps, clearAsg, withAsg, loopOk,
      bodyStart, start, upd, bot, Exit.abrupt, Exit.ofBool, isInt, noCaps, capX])

end TN.Ex
