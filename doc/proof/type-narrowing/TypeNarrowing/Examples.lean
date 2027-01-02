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
import TypeNarrowing.Grammar

/-!
# Examples

Programs that the check accepts because F narrows the type of a variable, and programs that read a value of the wrong type. Since
`no_wrong_type` is proved, a program with such a run does not pass the check.
-/

namespace TN.Examples

open Classical

/-- The type `int`. -/
def int : Ty := ⟨fun v => v.shape.basic = .int, fun _ _ hm hv => hm.basic.symm.trans hv⟩
/-- The type `string`. -/
def string : Ty := ⟨fun v => v.shape.basic = .string, fun _ _ hm hv => hm.basic.symm.trans hv⟩

def one : Value := .ofSimple (.int 1) rfl
def s : Value := .ofSimple (.string "s") rfl
/-- An error value. -/
def err : Value := ⟨.error 0, true, fun t => t = .error 0, rfl, fun _ h => by rw [h], fun _ _ h => h, fun _ => rfl⟩

/-- `int|string x; int y; boolean c;`. A name is a variable. -/
def D (x : String) : Ty := if x = "x" then int.union string else if x = "y" then int else .boolean

/-- The literal `"s"`. -/
def litS : Expr String := .const s rfl
/-- `x`, where the program needs an `int`. -/
def xInt : Expr String := .ref "x" int
/-- `x`, with its declared type. -/
def xAny : Expr String := .ref "x" (D "x")
/-- `c`. -/
def c : Expr String := .ref "c" .boolean
/-- A call of a function that returns `never`. -/
def stop : Expr String := .atom .never

/-- The state where `x` holds `v`, `y` is 1 and `c` is `b`. -/
def st (v : Value) (b : Bool) : State String :=
  ⟨fun x => if x = "x" then v else if x = "y" then one else .ofBool b, fun _ => False⟩

/-- A run of the function body `p` that starts with `v` in `x` reads a value outside the type of the reference. -/
def GoesWrong (p : Stmt String) : Prop := ∃ v b τ, v ∈ D "x" ∧ GS D p.assigns p (st v b) .wrongType τ

/-- The function body `p` passes the check. -/
def Accepted (p : Stmt String) : Prop := CheckS D p.assigns p (.start D)

theorem not_accepted {p : Stmt String} (h : GoesWrong p) : ¬ Accepted p := by
  obtain ⟨v, b, τ, hv, h⟩ := h
  refine fun hc => no_wrong_type hc (fun x => ?_) (fun _ => id) h
  show (if x = "x" then v else if x = "y" then one else .ofBool b) ∈ D x
  unfold D
  by_cases h₁ : x = "x"
  · subst h₁; exact hv
  · by_cases h₂ : x = "y"
    · subst h₂; exact rfl
    · rw [if_neg h₁, if_neg h₂, if_neg h₁, if_neg h₂]; exact ⟨b, rfl⟩

/-! ## Programs that the check rejects -/

section rejected

theorem other (σ : State String) : OtherCode D σ σ := ⟨rfl, fun _ => .inl (.refl _)⟩
theorem one_x : one ∈ D "x" := .inl rfl
theorem s_x : s ∈ D "x" := .inr rfl
theorem s_not_int : ¬ s ∈ int := fun h => by cases h

/-- `x is int` is true when `x` holds 1. -/
theorem isInt {A : String → Prop} {b : Bool} :
    GE D A (.isType xAny int) (st one b) (.val (.ofBool true)) (st one b) :=
  .inr (.inr ⟨one, true, ⟨other _, .inl ⟨one_x, rfl⟩⟩, ⟨fun _ => rfl, fun _ => rfl⟩, rfl⟩)

/-- `if x is int { while c { y = x; x = "s"; } }`. The second iteration reads `"s"`
([nutcracker#1635](https://github.com/ballerina-nutcracker/ballerina/issues/1635)). -/
def loopAssigns : Stmt String :=
  .ifElse (.isType xAny int) (.while c (.seq (.assign "y" xInt) (.assign "x" litS))) .empty

theorem loopAssigns_rejected : ¬ Accepted loopAssigns := by
  refine not_accepted ⟨one, true, ((st one true).assign "y" one).assign "x" s, one_x, ?_⟩
  refine .inr (.inr (.inl ⟨_, isInt, ?_⟩))
  have hc : ∀ σ : State String, σ.val "c" = .ofBool true →
      GE D loopAssigns.assigns c σ (.val (.ofBool true)) σ := fun σ h =>
    ⟨other _, .inl ⟨by rw [h]; exact ⟨true, rfl⟩, by rw [h]⟩⟩
  refine .next (σ₂ := ((st one true).assign "y" one).assign "x" s) (hc _ rfl)
    (.inl (.inr ⟨(st one true).assign "y" one, ?_, ?_⟩)) (.bodyWrong (hc _ rfl) ?_)
  · exact .inr (.inr ⟨one, _, ⟨other _, .inl ⟨rfl, rfl⟩⟩, rfl, rfl⟩)
  · exact .inr (.inr ⟨s, _, ⟨other _, rfl⟩, rfl, rfl⟩)
  · exact .inl ⟨.inr (.inl ⟨⟨other _, .inr ⟨s_not_int, rfl⟩⟩, rfl⟩), fun h => by cases h⟩

/-- `if x is int { function () f = function () { x = "s"; }; y = x; }`, where other code calls `f` before `y = x`. -/
def captured : Stmt String :=
  .ifElse (.isType xAny int) (.seq (.expr (.closure .boolean [] (.assign "x" litS))) (.assign "y" xInt)) .empty

theorem captured_rejected : ¬ Accepted captured := by
  let σ : State String := ⟨(st one true).val, fun x => False ∨ x = "x" ∨ False⟩
  let τ : State String := ⟨(st s true).val, σ.shared⟩
  refine not_accepted ⟨one, true, τ, one_x, .inr (.inr (.inl ⟨_, isInt, .inr ⟨σ, ?_, ?_⟩⟩))⟩
  · exact .inr (.inr ⟨.ofBool true, .inl ⟨_, _, ⟨true, rfl⟩, other _, rfl, rfl⟩, rfl⟩)
  · refine .inr (.inl ⟨⟨⟨rfl, fun x => ?_⟩, .inr ⟨s_not_int, rfl⟩⟩, rfl⟩)
    by_cases h : x = "x"
    · subst h; exact .inr ⟨.inr (.inl rfl), s_x⟩
    · exact .inl (by show Mutated (if x = "x" then _ else _) (if x = "x" then _ else _); rw [if_neg h, if_neg h]; exact .refl _)

/-- A call that returns `true`. -/
def callOp : Op := ⟨fun _ w => w = .ofBool true, fun _ => .boolean, fun _ _ _ _ h => ⟨true, h⟩⟩
/-- The store of an assignment to a member. -/
def mutate : Op := ⟨fun _ w => w = .nil, fun _ => .nil, fun _ _ _ _ h => h⟩

/-- `b[x] = run(function () { x = "s"; });` in `if x is int { ... }`. The right side is evaluated first, and the call runs the
function, so the left side reads `"s"`. -/
def memberTarget : Statement String :=
  .ifElse (.isType (.localVariable "x" (D "x")) int)
    (.assignMember mutate (.cons (.localVariable "x" int) (.cons (.moduleVariable .boolean) .nil))
      (.functionCall callOp (.moduleVariable .boolean)
        (.cons (.explicitAnonymousFunction "t" .nil .boolean [] (.assignVariable "x" (.literal s rfl))) .nil)))
    (.block .nil)

theorem memberTarget_wrong : GoesWrong memberTarget.core := by
  let σ : State String := ⟨(st one true).val, fun x => False ∨ x = "x" ∨ False⟩
  let τ : State String := ⟨(st s true).val, σ.shared⟩
  have hm : OtherCode D σ τ := by
    refine ⟨rfl, fun x => ?_⟩
    by_cases h : x = "x"
    · subst h; exact .inr ⟨.inr (.inl rfl), s_x⟩
    · exact .inl (by show Mutated (if x = "x" then _ else _) (if x = "x" then _ else _); rw [if_neg h, if_neg h]; exact .refl _)
  have hb : Value.ofBool true ∈ Ty.boolean := ⟨true, rfl⟩
  refine ⟨one, true, τ, one_x, .inr (.inr (.inl ⟨_, isInt, .inr (.inl ⟨.inr (.inl ⟨?_, rfl⟩), rfl⟩)⟩))⟩
  refine .inr (.inr ⟨.ofBool true, τ, .inr (.inr ⟨[.ofBool true, .ofBool true], σ, .inr (.inr ⟨_, st one true,
    ⟨other _, _, hb, rfl⟩, .inr (.inr ⟨[.ofBool true], ?_, rfl⟩)⟩), hm, .inr ⟨_, rfl, rfl⟩⟩), .inr (.inl ⟨?_, rfl⟩)⟩)
  · exact .inr (.inr ⟨_, σ, .inl ⟨_, _, hb, other _, rfl, rfl⟩, .inr (.inr ⟨[], ⟨rfl, rfl⟩, rfl⟩)⟩)
  · exact .inr (.inl ⟨⟨other _, .inr ⟨s_not_int, rfl⟩⟩, rfl⟩)

theorem memberTarget_rejected : ¬ Accepted memberTarget.core := not_accepted memberTarget_wrong

/-- `if x is int { retry { y = x; x = "s"; fail error(""); } }`. The second attempt reads `"s"`. -/
def retried : Stmt String :=
  .ifElse (.isType xAny int) (.retry .nil (.seq (.assign "y" xInt) (.seq (.assign "x" litS) (.fail (.atom .error))))) .empty

theorem retried_rejected : ¬ Accepted retried := by
  refine not_accepted ⟨one, true, ((st one true).assign "y" one).assign "x" s, one_x, ?_⟩
  have h : GS D retried.assigns (.seq (.assign "y" xInt) (.seq (.assign "x" litS) (.fail (.atom .error)))) (st one true)
      (.jump .fail) (((st one true).assign "y" one).assign "x" s) := ?_
  · refine .inr (.inr (.inl ⟨_, isInt, .inr (.inr ⟨[], _, _, ⟨rfl, rfl⟩, other _, .inr (.again h (other _) (.last ?_))⟩)⟩))
    exact .inl ⟨.inr (.inl ⟨⟨other _, .inr ⟨s_not_int, rfl⟩⟩, rfl⟩), fun h => by cases h⟩
  · refine .inr ⟨(st one true).assign "y" one, .inr (.inr ⟨one, _, ⟨other _, .inl ⟨rfl, rfl⟩⟩, rfl, rfl⟩),
      .inr ⟨((st one true).assign "y" one).assign "x" s, ?_, ?_⟩⟩
    · exact .inr (.inr ⟨s, _, ⟨other _, rfl⟩, rfl, rfl⟩)
    · exact .inr (.inr ⟨err, ⟨other _, err, rfl, rfl⟩, rfl⟩)

/-- `y = from boolean c in l where x is int collect x;`. With no frame, `collect` reads `"s"`
([nutcracker#2160](https://github.com/ballerina-nutcracker/ballerina/issues/2160)). -/
def collected : Stmt String :=
  .assign "y" (.query int (.seq (.foreach true "c" (.atom .boolean) (.ifElse (.isType xAny int) .empty .empty)) (.expr xInt)))

theorem collected_rejected : ¬ Accepted collected := by
  refine not_accepted ⟨s, true, st s true, s_x, .inr (.inl ⟨.inr (.inl ⟨.inr ⟨st s true, ?_, ?_⟩, rfl⟩), rfl⟩)⟩
  · exact .inr (.inr ⟨.ofBool true, _, ⟨other _, _, ⟨true, rfl⟩, rfl⟩, .done (other _)⟩)
  · exact .inr (.inl ⟨⟨other _, .inr ⟨s_not_int, rfl⟩⟩, rfl⟩)

end rejected

/-! ## Programs that the check accepts -/

section accepted

theorem int_string {v : Value} (h₁ : v ∈ int) (h₂ : v ∈ string) : False := by
  have h := Eq.trans (Eq.symm h₁) h₂; cases h

theorem start_x {v : Value} (h : v ∈ (Env.start D).typeOf D "x") : v ∈ D "x" := typeOf_ty h id

/-- A test of `x` against `int` from the start of the body. -/
theorem test {A : String → Prop} :
    CheckE D A (.isType xAny int) (.start D) ∧ (FE D A (.isType xAny int) (.start D)).ty ⊆ .boolean := by
  refine ⟨fun _ => start_x, fun v hv => ?_⟩
  rcases hv with h | h <;> exact ⟨_, h.1⟩

/-- `if x is int { y = x; }`. -/
theorem then_accepted : Accepted (.ifElse (.isType xAny int) (.assign "y" xInt) .empty) := by
  have h : ∀ {A : String → Prop} v, v ∈ (FE D A (.isType xAny int) (.start D)).onTrue.typeOf D "x" → v ∈ int := by
    intro A v h
    exact (typeOf_ty h (by rintro (h | h) <;> exact h.2)).2
  exact ⟨test.1, test.2, ⟨h, fun v hv => h v hv⟩, trivial⟩

/-- `if x is string { return 0; } y = x;`. -/
def early : Stmt String := .seq (.ifElse (.isType xAny string) (.return litS) .empty) (.assign "y" xInt)

/-- `if x is string { stop(); } y = x;`, where `stop` returns `never`
([nutcracker#1785](https://github.com/ballerina-nutcracker/ballerina/issues/1785)). -/
def afterStop : Stmt String := .seq (.ifElse (.isType xAny string) (.expr stop) .empty) (.assign "y" xInt)

/-- `if x is string { while true { } } y = x;`
([nutcracker#1540](https://github.com/ballerina-nutcracker/ballerina/issues/1540)). -/
def afterLoop : Stmt String :=
  .seq (.ifElse (.isType xAny string) (.while (.const (.ofBool true) rfl) .empty) .empty) (.assign "y" xInt)

/-- If the block of `if x is string` does not complete normally, then `x` is an `int` after it. -/
theorem after {A : String → Prop} {b : Stmt String}
    (hb : ¬ (FS D A b (FE D A (.isType xAny string) (.start D)).onTrue).normal.reached)
    (hc : CheckS D A b (FE D A (.isType xAny string) (.start D)).onTrue) :
    CheckS D A (.seq (.ifElse (.isType xAny string) b .empty) (.assign "y" xInt)) (.start D) := by
  have h : ∀ v, v ∈ (FS D A (.ifElse (.isType xAny string) b .empty) (.start D)).normal.typeOf D "x" → v ∈ int := by
    intro v h
    have hcap : ¬ (FS D A (.ifElse (.isType xAny string) b .empty) (.start D)).normal.captured "x" := by
      rintro (h | h)
      · exact hb h.1
      · rcases h.2 with h | h <;> exact h.2
    rcases typeOf_ty h hcap with h | h
    · exact (hb h.1).elim
    · rcases h.2.1 with h' | h'
      · rcases (show v ∈ D "x" from h'.2) with h'' | h''
        · exact h''
        · exact (h.2.2 h'').elim
      · rcases (show v ∈ D "x" from h'.2) with h'' | h''
        · exact h''
        · exact (h.2.2 h'').elim
  refine ⟨⟨fun _ => start_x, fun v hv => ?_, hc, trivial⟩, h, fun v hv => h v hv⟩
  rcases hv with h | h <;> exact ⟨_, h.1⟩

theorem early_accepted : Accepted early := after id trivial

theorem afterStop_accepted : Accepted afterStop := by
  refine after ?_ trivial
  rintro (h | h)
  · exact h.1
  · exact h.1.elim fun _ h => h.1

theorem afterLoop_accepted : Accepted afterLoop := by
  refine after ?_ ⟨trivial, fun v hv => ⟨true, hv⟩, trivial, fun x _ h => ?_, fun x h => h.elim⟩
  · rintro (h | h)
    · exact h.1.elim fun _ h => h.2 h.1
    · exact h
  · rcases h with h | h <;> exact h.2.elim (fun h => h.2.elim) fun h => h.2.elim

/-- `if x is int { var f = function () returns int { return x; }; }`, where `x` is never assigned
([nutcracker#1916](https://github.com/ballerina-nutcracker/ballerina/issues/1916)). -/
def readInClosure : Stmt String :=
  .ifElse (.isType xAny int) (.expr (.closure .boolean [] (.return xInt))) .empty

theorem readInClosure_accepted : Accepted readInClosure := by
  refine ⟨test.1, test.2, fun v h => ?_, trivial⟩
  have h := typeOf_ty h fun h => by rcases h.1 with h | h | h <;> exact h
  exact (typeOf_ty (Γ := (FE D readInClosure.assigns (.isType xAny int) (.start D)).onTrue)
    (show v ∈ Env.typeOf D _ "x" from h) (by rintro (h | h) <;> exact h.2)).2

/-- A reference to `x` where the program needs a `T`. -/
def need (T : Ty) : Stmt String := .expr (.ref "x" T)

/-- `if e { need(S) } else { need(T) }` is accepted if F narrows `x` to `S` and to `T`. -/
theorem if_accepted {e : Expr String} {S T : Ty} (hc : CheckE D (fun _ => False) e (.start D))
    (hb : (FE D (fun _ => False) e (.start D)).ty ⊆ .boolean)
    (hS : (FE D (fun _ => False) e (.start D)).onTrue.typeOf D "x" ⊆ S)
    (hT : (FE D (fun _ => False) e (.start D)).onFalse.typeOf D "x" ⊆ T) :
    CheckS D (fun _ => False) (.ifElse e (need S) (need T)) (.start D) := ⟨hc, hb, hS, hT⟩

/-- No variable is captured where the function assigns none. -/
theorem free {Γ : Env String} (h : ∀ x, ¬ Γ.captured x) {v : Value} (hv : v ∈ Γ.typeOf D "x") : v ∈ Γ.ty "x" :=
  typeOf_ty hv (h "x")

variable {v : Value}

theorem D_x (h : v ∈ D "x") (hn : ¬ v ∈ int) : v ∈ string := h.elim (fun h => (hn h).elim) id

theorem isInt_true (h : v ∈ (FE D (fun _ => False) (.isType xAny int) (.start D)).onTrue.ty "x") : v ∈ int := h.2
theorem isInt_false (h : v ∈ (FE D (fun _ => False) (.isType xAny int) (.start D)).onFalse.ty "x") : v ∈ string := by
  rcases h.1 with h' | h' <;> exact D_x h'.2 h.2

theorem isInt_check : CheckE D (fun _ => False) (.isType xAny int) (.start D) := fun _ => start_x
theorem isInt_free (x : String) : ¬ (FE D (fun _ => False) (.isType xAny int) (.start D)).after.captured x := by
  rintro (⟨_, h | h⟩ | ⟨_, h | h⟩) <;> exact h.2
theorem isInt_boolean : (FE D (fun _ => False) (.isType xAny int) (.start D)).ty ⊆ .boolean := by
  intro v hv; rcases hv with h | h <;> exact ⟨_, h.1⟩

theorem is_accepted : CheckS D (fun _ => False) (.ifElse (.isType xAny int) (need int) (need string)) (.start D) :=
  if_accepted isInt_check isInt_boolean
    (fun _ h => isInt_true (free (by rintro x (h | h) <;> exact h.2) h))
    fun _ h => isInt_false (free (by rintro x (h | h) <;> exact h.2) h)

theorem negated_accepted :
    CheckS D (fun _ => False) (.ifElse (.not (.isType xAny int)) (need string) (need int)) (.start D) :=
  if_accepted ⟨isInt_check, isInt_boolean⟩ (fun v hv => by rcases hv with h | h <;> exact ⟨_, h.1⟩)
    (fun _ h => isInt_false (free (Γ := (FE D (fun _ => False) (.not (.isType xAny int)) (.start D)).onTrue)
      (by rintro x (h | h) <;> exact h.2) h))
    fun _ h => isInt_true (free (Γ := (FE D (fun _ => False) (.not (.isType xAny int)) (.start D)).onFalse)
      (by rintro x (h | h) <;> exact h.2) h)

/-- The type of the literal `"s"` is a singleton. -/
theorem litS_singleton : (Ty.single s rfl).IsSingleton := ⟨s, rfl, fun _ => .rfl⟩

theorem equal_accepted :
    CheckS D (fun _ => False) (.ifElse (.equal xAny litS) (need string) (need (D "x"))) (.start D) := by
  refine if_accepted ⟨fun _ => start_x, trivial, fun x _ => ⟨trivial, ?_⟩⟩ (fun v hv => ?_) (fun v h => ?_) fun v h => ?_
  · rintro (h | h) <;> exact h.2
  · rcases hv with h | h <;> exact ⟨_, h.1⟩
  · have h : v ∈ Ty.whenEqual (.single s rfl) _ := free (by rintro x (⟨_, h | h⟩ | ⟨_, h | h⟩) <;> exact h.2) h
    unfold Ty.whenEqual at h
    rw [if_pos litS_singleton] at h
    rw [show v = s from h.2]; exact rfl
  · have h : v ∈ Ty.whenNotEqual (.single s rfl) _ := free (by rintro x (⟨_, h | h⟩ | ⟨_, h | h⟩) <;> exact h.2) h
    unfold Ty.whenNotEqual at h
    rw [if_pos litS_singleton] at h
    rcases h.1 with ⟨_, ⟨_, h⟩ | ⟨_, h⟩⟩ | ⟨_, ⟨_, h⟩ | ⟨_, h⟩⟩ <;> exact h

/-- Nothing is captured after an expression with no closure. -/
macro "no_capture" : tactic => `(tactic| (intro x; simp [FE, EOut.of, EOut.after, Env.join, Env.onlyIf, Env.narrow,
  Env.start, xAny, c, litS, FClauses, Env.clauseStart, Env.declareAll, Env.loopStart, Env.restart, Env.capture, FS, need,
  Env.declare]))

/-- A reference to `c` is boolean. -/
theorem c_boolean {Γ : Env String} (hc : ∀ x, ¬ Γ.captured x) (ht : Γ.ty = D) : Γ.typeOf D "c" ⊆ .boolean := fun v h => by
  have h := typeOf_ty h (hc "c")
  rw [ht] at h; exact h

theorem results_boolean {p q : Prop} : Ty.results p q ⊆ .boolean := fun v h => by rcases h with h | h <;> exact ⟨_, h.1⟩

theorem and_accepted :
    CheckS D (fun _ => False) (.ifElse (.and c (.isType xAny int)) (need int) (need (D "x"))) (.start D) := by
  refine if_accepted ⟨c_boolean (fun _ => id) rfl, c_boolean (fun _ => id) rfl, fun v h => ?_⟩ (fun v h => ?_)
    (fun v h => (free (by no_capture) h).2) fun v h => ?_
  · exact free (by no_capture) h
  · rcases h with h | h
    · exact results_boolean v h
    · exact results_boolean v h.2
  · rcases free (by no_capture) h with h | ⟨_, h⟩
    · exact h.2
    · rcases h.1 with h | h <;> exact h.2

theorem or_accepted :
    CheckS D (fun _ => False) (.ifElse (.or c (.isType xAny int)) (need (D "x")) (need string)) (.start D) := by
  refine if_accepted ⟨c_boolean (fun _ => id) rfl, c_boolean (fun _ => id) rfl, fun v h => ?_⟩ (fun v h => ?_)
    (fun v h => ?_) fun v h => ?_
  · exact free (by no_capture) h
  · rcases h with h | h
    · exact results_boolean v h
    · exact results_boolean v h.2
  · rcases free (by no_capture) h with h | ⟨_, h⟩
    · exact h.2
    · rcases h.1 with h | h <;> exact h.2
  · have h := free (by no_capture) h
    rcases h.1 with h' | h' <;> exact D_x h'.2 h.2

/-- `match x { _ if x is string => { need(string) } _ => { need(int) } }`. -/
theorem match_accepted :
    CheckS D (fun _ => False)
      (.match xAny (.guarded (fun _ => True) [] (.isType xAny string) (need string)
        (.clause (fun _ => True) [] (need int) .nil))) (.start D) := by
  refine ⟨fun _ => start_x, fun v h => ?_, results_boolean, fun v h => (free (by no_capture) h).2, ?_, fun v h => ?_, trivial⟩
  · have h := free (by no_capture) h
    rcases h.1 with h | h <;> exact h.2
  · rintro x rfl
    refine ⟨fun v h => ?_, by simp [FE, EOut.of, EOut.after, Env.join, Env.onlyIf, Env.narrow, Env.start, xAny,
      Env.clauseStart, Env.declareAll, Env.restart]⟩
    have h := free (by no_capture) h
    rcases h.1 with h | h <;> exact h.2
  · have h := free (by no_capture) h
    rcases h.1 with h | h
    · obtain ⟨_, _, hn, _⟩ := h.1.1; exact (hn trivial).elim
    · rcases h.2.1 with h' | h'
      · rcases h'.2.1 with h'' | h'' <;> exact h''.2.elim id fun hs => (h.2.2 hs).elim
      · rcases h'.2.1 with h'' | h'' <;> exact h''.2.elim id fun hs => (h.2.2 hs).elim

/-- `from boolean c in l where x is int select x`, where the program needs an `int`. -/
theorem where_accepted :
    CheckE D (fun _ => False) (.query .boolean
      (.foreach true "c" (.atom .boolean) (.ifElse (.isType xAny int) (need int) .empty))) (.start D) := by
  refine ⟨trivial, ⟨fun v h => ?_, results_boolean, fun v h => (free (by no_capture) h).2, trivial⟩, ?_, fun h => by cases h⟩
  · rcases free (by no_capture) h with h | h <;> exact h.2
  · exact fun x _ _ v hv => mem_typeOf (.inl ⟨⟨true, rfl⟩, trivial⟩) hv fun _ => .inl ⟨⟨⟨true, rfl⟩, trivial⟩, hv⟩

end accepted

end TN.Examples
