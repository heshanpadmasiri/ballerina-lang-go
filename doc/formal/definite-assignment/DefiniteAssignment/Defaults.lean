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
import DefiniteAssignment.Init

/-!
# Default expressions

A default expression must never read a variable that has no value. There are two kinds.

A parameter's default runs when a call leaves the parameter out, before the body, and can read the parameters
before it. A function's parameters run as a construct in order: a parameter without a default is assigned by the
caller, and a parameter with one is assigned either by the caller or by its default, which `G` has as the two
branches of an `if-else`. The body follows. The whole is checked like a function body, from the starting set
without the parameters.

A record field's default runs when a value of this module's record type is built without that field, the
construct `recordHereWithDefaults`. That construct is code of this module, so the check requires every variable
that is not local to have a value where it runs, and the imports-only rule bans it in module and class init. So
the default is checked like a function body with no parameters.
-/

namespace DA

open VSet

variable {V : Type} {κ : V → VarKind}

/-- A parameter, with its default if it has one. -/
structure Param (V : Type) where
  /-- The parameter. -/
  v : V
  /-- Its default expression, or `none`. -/
  default : Option (C V)

/-- What a parameter does when the function is called: the caller gives it a value, or its default does. -/
def Param.run : Param V → C V
  | ⟨p, none⟩ => .localAssign p .none
  | ⟨p, some e⟩ => .ifElseStmt .none (.localAssign p .none) (.localAssign p e)

/-- The parameters in order, then `body`. -/
def paramsRun : List (Param V) → C V → C V
  | [], body => body
  | p :: ps, body => .sequence p.run (paramsRun ps body)

/-- **The check for a function with defaults.** The defaults and the body are checked in order from `s`, the set
for the body, without the parameters. -/
def CheckedFn (κ : V → VarKind) (ps : List (Param V)) (body : C V) (s : VSet V) : Prop :=
  Checked (rdOf κ) (paramsRun ps body) (s \ ofList (ps.map (·.v)))

/-- **Parameter defaults read only assigned variables.** If the function passes the check, no call of it, with
or without the defaults, reads a variable that has no value, in a default or in the body. -/
theorem fn_no_unassigned_read (ps : List (Param V)) (body : C V) (s x : VSet V)
    (h : s \ ofList (ps.map (·.v)) ⊆ x) (hc : CheckedFn κ ps body s) :
    ¬ ReadsUnassigned κ (paramsRun ps body) x :=
  no_unassigned_read _ _ x h hc

/-- **The check for a record field's default**: like a function body with no parameters, from every variable
that is not local. -/
def CheckedRecordDefault (κ : V → VarKind) (e : C V) : Prop := Checked (rdOf κ) e (bodyStart κ [])

/-- **A record field's default is safe where every variable that is not local has a value.** -/
theorem recordDefault_safe (e : C V) (x : VSet V) (h : rdOf κ .here ⊆ x) (hc : CheckedRecordDefault κ e) :
    ¬ ReadsUnassigned κ e x :=
  body_no_unassigned_read κ [] e x (fun v hv => h v (hv.elim id (fun h => by cases h))) hc

/-- **And that holds wherever the record is built.** If `R r = {...}` with a default of this module passes the
check from `s`, then in every run of its fields from a state with at least `s`, every variable that is not local
has a value, so the default reads none that has no value. The ban in the imports-only rule keeps the construct out
of module and class init, where that is not so (`RecordExample.bodyCheck_misses_init`). -/
theorem recordDefault_safe_at_build (parts : C V) (s x : VSet V) (hs : s ⊆ x)
    (hc : Checked (rdOf κ) (.operation .recordHereWithDefaults parts) s) (e : C V)
    (he : CheckedRecordDefault κ e) (y : VSet V) (hy : G κ parts x y) : ¬ ReadsUnassigned κ e y :=
  recordDefault_safe e y (fun v hv => F_sound parts s x hs y hy v (hc.2 .here rfl v hv)) he

namespace RecordExample

open InitExample

/-- The default `b` of `type R record {| int x = b; |}` passes the function-body check. -/
theorem default_checked_as_body : CheckedRecordDefault κM (C.moduleRef MV.b) :=
  Or.inl (by simp [κM])

/-- From the start of module init the same default reads `b`, which has no value yet. -/
theorem default_reads_unassigned_in_init : ReadsUnassigned κM (C.moduleRef MV.b) (initStart κM) := by
  refine ⟨initStart κM, ?_⟩
  simp [Gx, Gs.read]
  rintro (h | h) <;> cases h

/-- **Failure first: the function-body check alone misses module init.** The default passes it, yet
`R a = {}; function init() { b = 1; }` builds `R` before `init` assigns `b`, and has a run that reads `b`
with no value. The ban on `recordHereWithDefaults` in init is what rules this out (`viaRecord_not_importsOnly`). -/
theorem bodyCheck_misses_init :
    CheckedRecordDefault κM (C.moduleRef MV.b) ∧
      ReadsUnassigned κM (C.moduleRef MV.b) (initStart κM) ∧
      ReadsUnassigned κM viaRecord.toC empty :=
  ⟨default_checked_as_body, default_reads_unassigned_in_init, viaRecord_reads_unassigned⟩

end RecordExample

namespace DefaultExample

/-- Two parameters. -/
inductive PV where
  | a
  | b
  deriving DecidableEq

/-- No variable. -/
def empty : VSet PV := fun _ => False

/-- `function f(int a, int b = a) {}` -/
def earlier : List (Param PV) := [⟨.a, none⟩, ⟨.b, some (.localRef .a)⟩]

/-- `function f(int b = a, int a = 1) {}`: the default reads a later parameter. -/
def later : List (Param PV) := [⟨.b, some (.localRef .a)⟩, ⟨.a, some (.unchanged .literal)⟩]

/-- A default can read an earlier parameter. -/
theorem earlier_checked (κ : PV → VarKind) : CheckedFn κ earlier .none empty := by
  refine ⟨trivial, ⟨trivial, trivial, ?_⟩, trivial⟩
  exact Or.inr (List.mem_singleton.mpr rfl)

/-- When `b` takes its default, it reads `a` before `a` has a value. -/
theorem later_reads_unassigned (κ : PV → VarKind) : ReadsUnassigned κ (paramsRun later .none) (empty \ ofList (later.map (·.v))) :=
  ⟨_, Or.inl ⟨by decide, Or.inr ⟨_, ⟨rfl, rfl⟩, Or.inr ⟨by decide,
    Or.inl ⟨by decide, ⟨Or.inr ⟨rfl, fun h => h.1⟩, rfl⟩⟩⟩⟩⟩⟩

/-- So the check rejects a default that reads a later parameter. -/
theorem later_not_checked (κ : PV → VarKind) : ¬ CheckedFn κ later .none empty :=
  fun h => fn_no_unassigned_read later .none empty _ (sub_refl _) h (later_reads_unassigned κ)

end DefaultExample

end DA
