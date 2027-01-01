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
import TypeNarrowing.Exact
import TypeNarrowing.Member
import TypeNarrowing.Derived

/-!
# Reported programs

Each program here was handled wrongly by an earlier version of the type checker or the interpreter, and each
theorem states what is right for it. The name has the number of the upstream issue. `mutation_test.py` puts the
wrong rule of each issue back and expects the proof to fail.
-/

namespace TN.Issues

open St

/-- The values. In the comments, a list, record or error constructed with a member type of `int|string` is the
interesting case: the type it was built with says less than what the value is. -/
inductive Val where
  | int
  | str
  | nil
  /-- `readonly & [int|string] a = [1]` -/
  | roListInt
  /-- `readonly & [int|string] a = ["s"]` -/
  | roListStr
  /-- A mutable list whose inherent type is `[int]`. -/
  | listInt
  /-- A mutable list whose inherent type is `[string]`. -/
  | listStr
  /-- A mutable list whose inherent type is `[int|string]`. -/
  | listBoth
  /-- `record {| readonly int|string a; int|string b; |} t = {a: 1, b: 2}` -/
  | recInt
  /-- The same record type with a string in the readonly field. -/
  | recStr
  /-- `error("m", code = 1)` at the type `error<record {| int|string code; |}>` -/
  | errInt
  | errStr
  /-- `function (int) returns int` -/
  | fnInt
  /-- `function (string) returns int` -/
  | fnStr
  deriving DecidableEq

def isInt : Ty Val := fun v => v = .int
def isStr : Ty Val := fun v => v = .str
def intStr : Ty Val := fun v => v = .int ∨ v = .str

def kindOf : Val → Nat
  | .int => 0
  | .str => 1
  | .nil => 2
  | .roListInt | .roListStr | .listInt | .listStr | .listBoth => 3
  | .recInt | .recStr => 4
  | .errInt | .errStr => 5
  | .fnInt | .fnStr => 6

def cellOf : Val → Nat → Cell Val
  | .roListInt, 0 | .recInt, 0 | .errInt, 0 => .ro .int
  | .roListStr, 0 | .recStr, 0 | .errStr, 0 => .ro .str
  | .listInt, 0 => .rw isInt
  | .listStr, 0 => .rw isStr
  | .listBoth, 0 => .rw intStr
  | .recInt, 1 | .recStr, 1 => .rw intStr
  | _, _ => .absent

def isMutable : Val → Bool
  | .listInt | .listStr | .listBoth | .recInt | .recStr => true
  | _ => false

def W : World Val where
  kind := kindOf
  simple v := kindOf v ≤ 2 ∨ kindOf v = 6
  cell := cellOf
  built _ k := if k ≤ 1 then intStr else fun _ => False
  immut v := isMutable v = false
  immut_cell v k h := by
    cases v <;> simp [isMutable] at h <;> rcases k with _ | _ | k <;> simp [cellOf, Cell.writable]
  accepts f a := (f = .fnInt ∧ a = .int) ∨ (f = .fnStr ∧ a = .str)
  eqv v c := v = c ∨ (isMutable v = true ∧ kindOf v = kindOf c)
  eqv_refl _ := Or.inl rfl
  eqv_kind v c h := by
    rcases h with h | h
    · rw [h]
    · exact h.2
  eqv_immut v c h hv _ := by
    rcases h with h | h
    · exact h
    · rw [hv] at h; exact absurd h.1 (by simp)

/-- The variables. `xn` is the symbol `self` gets when it is narrowed. -/
inductive Var where
  | x
  /-- The variable of a `from` clause. -/
  | row
  | self
  | selfN
  deriving DecidableEq

/-- The declarations of a program where `x` has the declared type `T`. -/
def decl (T : Ty Val) (reassigned : Prop) : Decl Var Val where
  W := W
  D v := match v with | .x => T | _ => fun _ => True
  fin _ := False
  reassigned _ := reassigned
  orig v := match v with | .selfN => .self | v => v
  self := .self
  finalField k := k = 0
  isolated := True
  rodiff T U v := T v ∧ ¬ U v
  rodiff_has _ _ _ h₁ h₂ := ⟨h₁, h₂⟩
  rodiff_sub _ _ _ h := h.1

def noCaps : Var → Prop := fun _ => False
def capX : Var → Prop := fun v => v = .x

/-- Unfolds the rules on a concrete program. -/
macro "rules" : tactic =>
  `(tactic| simp [Checked, Nx, abr, normal, valueN, valAt, join, eff, Decl.stable, Decl.isSelf, setD, narrowT,
      narrowF, narrowEq, addCaps, clearAsg, withAsg, loopOk, bodyStart, start, upd, bot, Exit.abrupt, Exit.ofBool,
      World.memTy, decl, noCaps, capX])

/-- The types of values with the member `k` in `T`. It is how `[int]`, `record {| readonly int a; … |}` and
`error<record {| int code; |}>` are written. -/
def withMember (kind : Nat) (T : Ty Val) : Ty Val := fun v => kindOf v = kind ∧ cellTy true T (cellOf v 0)

/-- Such a type can be written. -/
theorem withMember_written (n : Nat) (T : Ty Val) : W.Written (withMember n T) := by
  rintro v v' ⟨hk, hc⟩ h
  refine ⟨h.1.trans hk, ?_⟩
  have h0 : Cell.within (cellOf v' 0) (cellOf v 0) := h.2.2 0
  revert hc h0
  cases cellOf v' 0 <;> cases cellOf v 0 <;> simp [Cell.within, cellTy]
  · intro h1 h2; rw [h2]; exact h1
  · intro h1 h2; exact h1 _ h2
  · intro h1 h2 w hw; exact h1 w (h2 w hw)

/-- So can a type of values with no members. -/
theorem simple_written (T : Ty Val) (h : ∀ v, T v → W.simple v) : W.Written T := by
  rintro v v' hv ⟨_, hs, _⟩
  rw [hs (h v hv)]
  exact hv

/-- The type `int` can. -/
theorem isInt_written : W.Written isInt := simple_written _ (by rintro v rfl; exact Or.inl (by simp [kindOf]))

/-! ## The type test looks at immutable members by value -/

/-- `readonly & [int|string] a = [1]; a is [int]` is true. -/
theorem issue1044 : W.isT .roListInt (withMember 3 isInt) :=
  (W.isT_iff (withMember_written _ _) _).2 ⟨rfl, rfl⟩

/-- The same for a readonly field of a mutable record. -/
theorem issue1299 : W.isT .recInt (withMember 4 isInt) :=
  (W.isT_iff (withMember_written _ _) _).2 ⟨rfl, rfl⟩

/-- The same for the detail of an error. -/
theorem issue1214 : W.isT .errInt (withMember 5 isInt) :=
  (W.isT_iff (withMember_written _ _) _).2 ⟨rfl, rfl⟩

/-- For a mutable list the inherent type still decides: `[int|string] a = [1]; a is [int]` is false. -/
theorem mutable_keeps_inherent_type : ¬ W.isT .listBoth (withMember 3 isInt) := by
  rw [W.isT_iff (withMember_written _ _)]
  rintro ⟨_, _, h⟩
  exact absurd (h .str (Or.inr rfl)) (by simp [isInt])

/-! ## Operands -/

/-- `p(x, run(function () returns int { x = "s"; return 1; }))`: a later operand runs a closure that assigns `x`. -/
def operand1575 (late : Bool) : C Var Val :=
  .seq (.isTest .x isInt) (if late then .lateOperand .x intStr (.call (.lambda capX noCaps (.assign .x .other)))
    else .operand .x intStr (.call (.lambda capX noCaps (.assign .x .other))))

/-- With a copy the operation is accepted. -/
theorem issue1575_copied : Checked (decl intStr True) (operand1575 false) (start (decl intStr True)) := by
  refine ⟨isInt_written, ?_, ?_⟩
  · rintro v (h | h)
    · rcases h with (h | h) | h
      · exact h.1
      · exact h.1
      · exact h.elim
    · exact h.2.2
  · simp [Checked]

/-- Generated without a copy it is rejected: a later operand can assign `x`. -/
theorem issue1575_late : ¬ Checked (decl intStr True) (operand1575 true) (start (decl intStr True)) := by
  intro h
  have h' := h.2.2.1
  simp [Decl.stable, decl, Inert] at h'

/-- And it does go wrong: the operator gets the string the later operand stored. -/
theorem issue1575_late_wrong : ∃ s', Run (decl intStr True)
    (.lateOperand .x isInt (.call (.lambda capX noCaps (.assign .x .other)))) ⟨fun _ => some .int, fun _ => False⟩
    .wrong s' := by
  refine ⟨_, Run.lateWrong (v := .int) (v' := .str) true rfl
    (Run.call (σ := upd (fun _ => some .int) .x (some .str)) true true (Run.lambda _ _ _ true _)
      (fun z => ?_) (fun z w hw => ?_)) (by simp) (Or.inl (by simp))⟩
  · by_cases hz : z = .x
    · subst hz; exact Or.inl ⟨Or.inr rfl, by simp [Decl.stable, decl]⟩
    · exact Or.inr (upd_other _ _ hz)
  · by_cases hz : z = .x
    · subst hz; simp at hw; subst hw; exact Or.inr (Or.inr rfl)
    · exact Or.inl (upd_other _ _ hz)

/-! ## A constant pattern -/

/-- The declared type `[int]|readonly & [int|string]|string` of the matched variable. -/
def listOrStr : Ty Val := fun v => kindOf v = 3 ∨ v = .str

/-- `match v { [1] => { … } }`: in the clause `v` is the constant or a mutable list. A string is ruled out, and so is
every other immutable list. -/
theorem issue1393_narrowed (v : Val) :
    (narrowEq (decl listOrStr True) .x .roListInt (start (decl listOrStr True))).nar .x v ↔
      v = .roListInt ∨ (kindOf v = 3 ∧ isMutable v = true) := by
  cases v <;> simp [narrowEq, start, decl, listOrStr, W, kindOf, isMutable]

/-- So reading `v` at the type of the constant is rejected. -/
theorem issue1393_rejected : ¬ Checked (decl listOrStr True)
    (.ifElse (.eqTest .x .roListInt) (.value (.ref .x (fun v => v = .roListInt))) .skip)
    (start (decl listOrStr True)) := by
  intro h
  have h' := h.2.1 .listInt (Or.inl ((issue1393_narrowed _).2 (Or.inr ⟨rfl, rfl⟩)))
  exact absurd h' (by simp)

/-! ## Calls and closures -/

/-- `if x is int { stop(); } string s = x;` with `function stop() returns never`. -/
def prog1785 : C Var Val :=
  .seq (.ifElse (.isTest .x isInt) (.value (.callNever .other)) .skip) (.value (.ref .x isStr))

theorem issue1785 : Checked (decl intStr True) prog1785 (start (decl intStr True)) := by
  refine ⟨⟨isInt_written, ?_, ?_⟩, ?_⟩
  · simp [Checked]
  · simp [Checked]
  · rintro v h
    revert h
    cases v <;> rules <;> simp [intStr, isInt, isStr]

/-- `int|string v = 1; if v is int { var f = function () returns int { return v; }; int i = f(); int j = v; }`. -/
def prog1916 : C Var Val :=
  .ifElse (.isTest .x isInt)
    (.seq (.value (.lambda capX noCaps (.returnStmt (.ref .x isInt))))
      (.seq (.value (.call .other)) (.value (.ref .x isInt))))
    .skip

/-- It is accepted when the program has no other assignment to `v`. -/
theorem issue1916 : Checked (decl intStr False) prog1916 (start (decl intStr False)) := by
  refine ⟨isInt_written, ?_, ?_⟩
  · rules
  · rules

/-- It is rejected when it has one. -/
theorem issue1916_reassigned : ¬ Checked (decl intStr True) prog1916 (start (decl intStr True)) := by
  intro h
  have h' := h.2.1.1 .str (Or.inl (Or.inr ⟨Or.inl (by simp [Decl.stable, decl]), Or.inr rfl⟩))
  exact absurd h' (by simp [isInt])

/-! ## Queries -/

/-- `from int _ in rows where x is int collect x`, with the expression after `collect` read as an `int`. -/
def prog2160 : C Var Val := queryStmt noCaps .row .other (.isTest .x isInt) .skip (.value (.ref .x isInt))

theorem issue2160 : ¬ Checked (decl intStr True) prog2160 (start (decl intStr True)) := by
  intro h
  obtain ⟨R, hle, hR⟩ := query_fin_not_narrowed h
  exact absurd (hR .str (hle.2 .x .str (by rules; simp [intStr]))) (by simp [isInt])

/-- With no rows, it does read a string. -/
theorem issue2160_wrong : ∃ s', Run (decl intStr True) prog2160 ⟨fun _ => some .str, fun _ => False⟩ .wrong s' :=
  ⟨_, Run.seqNext (t₁ := .tt) (Run.other true _) rfl (Run.seqNext (t₁ := .done) (Run.whileFalse (Run.other false _)) rfl
    (Run.valueAbrupt (Run.refWrong (v := .str) rfl (by simp [isInt])) rfl))⟩

/-! ## Members of a narrowed list or record -/

/-- `[T]`, or `T[]` at its first member, mutable or `readonly`. -/
def listAtom (mutable : Bool) (T : Ty Val) : Atom Val := fun _ => cellTy mutable T

/-- `a !is int[]` for `(int|string)[] a` leaves a mutable list that can hold an int: `string s = a.remove(0)` is
rejected. The same holds for a readonly list, where another member can be the string. -/
theorem issue1770 (mutable : Bool) :
    memProj [⟨listAtom mutable intStr, [listAtom mutable isInt]⟩] (fun _ => True) .int := by
  refine ⟨_, List.mem_cons_self .., 0, .ro .int, trivial, (cellProj_exact _ _ _ _).2
    ⟨fun k => if k = 0 then .ro .int else .ro .str, ⟨fun k => ?_, ?_⟩, rfl⟩, rfl⟩
  · by_cases hk : k = 0 <;> simp [listAtom, cellTy, hk, intStr]
  · intro N hN h
    simp at hN
    subst hN
    have h1 := h 1
    simp [listAtom, cellTy, isInt] at h1

/-- `x !is readonly` for `int[] x` leaves the mutable lists, whose members are ints and not `never`. -/
theorem issue2062 : memProj [⟨listAtom true isInt, [listAtom false (fun _ => True)]⟩] (fun _ => True) .int := by
  refine ⟨_, List.mem_cons_self .., 0, .rw isInt, trivial, (cellProj_exact _ _ _ _).2
    ⟨fun _ => .rw isInt, ⟨fun k => ?_, ?_⟩, rfl⟩, rfl⟩
  · simp [listAtom, cellTy]
  · intro N hN h
    simp at hN
    subst hN
    exact absurd (h 0).1 (by simp)

/-- One member, at 0, and the rest left open. -/
def one (T : CellTy Val) : Atom Val := fun k => if k = 0 then T else fun _ => True

/-- `v is [true]` false for `readonly & [boolean] v`: `v[0]` is `false`. Here with `int|string` and `int`. The type of
a field of a readonly record is the same statement. -/
theorem issue2098_1493 (w : Val) :
    memProj [⟨one (cellTy false intStr), [one (cellTy false isInt)]⟩] (fun k => k = 0) w ↔ isStr w := by
  constructor
  · rintro ⟨p, hp, k, c, rfl, hc, hw⟩
    simp at hp
    subst hp
    obtain ⟨f, ⟨hf, hn⟩, rfl⟩ := (cellProj_exact _ _ _ _).1 hc
    have h0 := hf 0
    have hn := hn _ (List.mem_cons_self ..)
    have h1 : ¬ cellTy false isInt (f 0) := fun h => hn (fun j => by
      by_cases hj : j = 0
      · subst hj; simpa [one] using h
      · simp [one, hj])
    simp [one] at h0
    have h2 := (immutable_diff_holds (T := intStr) (m := false) (U := isInt) w).1 ⟨_, ⟨h0, h1⟩, hw⟩
    exact h2.1.resolve_left h2.2
  · intro hw
    refine ⟨_, List.mem_cons_self .., 0, .ro w, rfl, (cellProj_exact _ _ _ _).2
      ⟨fun _ => .ro w, ⟨fun k => ?_, ?_⟩, rfl⟩, rfl⟩
    · by_cases hk : k = 0
      · subst hk; simp [one, cellTy]; exact Or.inr hw
      · simp [one, hk]
    · intro N hN h
      simp at hN
      subst hN
      have h0 := h 0
      simp [one, cellTy, isInt] at h0
      rw [h0] at hw
      exact absurd hw (by simp [isStr])

/-- `x is IntTag` false for `RO|Mut x`: the part of `Mut` is empty, so no member is left that can be written. -/
theorem issue2100 (RO Tag : Ty Val) : memberImmutable
    [⟨fun k => if k = 0 then cellTy true Tag else cellTy true intStr, [one (cellTy true Tag)]⟩,
      ⟨fun _ => cellTy false RO, [one (cellTy true Tag)]⟩] 1 := by
  intro p hp c hw hc
  obtain ⟨f, ⟨hf, hn⟩, hk⟩ := (cellProj_exact _ _ _ _).1 hc
  simp at hp
  rcases hp with rfl | rfl
  · refine hn _ (List.mem_cons_self ..) (fun j => ?_)
    have h := hf j
    by_cases hj : j = 0 <;> simp_all [one]
  · have h := hf 1
    rw [hk] at h
    cases c <;> simp_all [cellTy, Cell.writable]

/-- `key != "a"` for a key of type string: the other declared field is found, and the rest type. -/
theorem issue1682 : (KeySet.except [0]).fields [0, 1] = [1] ∧ (KeySet.except [0]).rest [0, 1] = true := by decide

/-- `f is function (int) returns int` false for `IntFn|StrFn f`: the part of `IntFn` is empty, so `f("abc")` is
accepted. -/
theorem issue2141 (I S R : Ty Val) (a : Val) (ha : S a) :
    params [⟨[⟨I, R⟩], [⟨I, R⟩]⟩, ⟨[⟨S, R⟩], [⟨I, R⟩]⟩] a := by
  intro p hp ⟨f, hf⟩
  simp at hp
  rcases hp with rfl | rfl
  · exact absurd (hf.1 _ (List.mem_cons_self ..)) (hf.2 _ (List.mem_cons_self ..))
  · exact ⟨_, List.mem_cons_self .., ha⟩

/-! ## Symbols and annotations -/

/-- `self.n = 2` in `if self !is Named`, with `n` final, is rejected: the narrowed symbol is still `self`. -/
theorem issue2106_final (S : St Var Val) : ¬ Checked (decl intStr True) (.fieldWrite .selfN 0 true) S := by
  rules

/-- So is a write to a mutable field outside a `lock` in an isolated class. In a `lock` it is accepted. -/
theorem issue2106_lock (S : St Var Val) (l : Bool) :
    Checked (decl intStr True) (.fieldWrite .selfN 1 l) S ↔ l = true := by
  rules

/-- `if k is int { record {| @P {x: k} int b; |} r = …; }`: the annotation value has the narrowed type. -/
theorem issue1894 : Checked (decl (fun v => v = .int ∨ v = .nil) True)
    (.ifElse (.isTest .x isInt) (.value (.annot (.ref .x isInt))) .skip)
    (start (decl (fun v => v = .int ∨ v = .nil) True)) := by
  refine ⟨isInt_written, ?_, trivial⟩
  rules

end TN.Issues
