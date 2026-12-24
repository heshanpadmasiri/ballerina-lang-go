import DefiniteAssignment
/-! Probe: F and F-bar only, F-bar = exits that leave the function (return, panic).
Three places a break's set can go. Each is tested against the existing runtime model `Gx`. -/
namespace DA
open VSet

abbrev X : Nat := 0   -- int x;
abbrev P : Nat := 1   -- boolean p, assigned before

/-- `int x; while true { if p { break; } x = 1; break; } use(x);` -/
def candidate : C Nat :=
  .localNoInitVarDeclStmt X (.sequence
    (.whileStmt (.unchanged .trueLiteral)
      (.sequence (.ifElseStmt (.localRef P) .breakStmt .none)
        (.sequence (.localAssign X (.unchanged .literal)) (.sequence .breakStmt .none))))
    (.sequence (.localRef X) .none))

/-- `int x; while true { if p { return; } x = 1; break; } use(x);` -/
def heshan : C Nat :=
  .localNoInitVarDeclStmt X (.sequence
    (.whileStmt (.unchanged .trueLiteral)
      (.sequence (.ifElseStmt (.localRef P) (.returnStmt .none) .none)
        (.sequence (.localAssign X (.unchanged .literal)) (.sequence .breakStmt .none))))
    (.sequence (.localRef X) .none))

/-- `int x; while true { if p { continue; } x = 1; break; } use(x);` -/
def contProg : C Nat :=
  .localNoInitVarDeclStmt X (.sequence
    (.whileStmt (.unchanged .trueLiteral)
      (.sequence (.ifElseStmt (.localRef P) .continueStmt .none)
        (.sequence (.localAssign X (.unchanged .literal)) (.sequence .breakStmt .none))))
    (.sequence (.localRef X) .none))

/-- The loop with the variables before it: `x` has no value, `p` has one. -/
def loopOf : C Nat → C Nat
  | .localNoInitVarDeclStmt _ (.sequence w _) => w
  | c => c
def before : VSet Nat := ofList [P] \ ofList [X]

/-! ### Option 1: break completes normally (his walk-through). F(break)(S) = S. -/
def F1 : C Nat → VSet Nat → VSet Nat
  | .none, s => s
  | .sequence a b, s => F1 b (F1 a s)
  | .unchanged _, s => s
  | .localRef _, s => s
  | .localAssign v _, s => s ∪ ofList [v]
  | .ifElseStmt e a b, s => F1 a ((condOf e).onTrue (F1 e s)) ∩ F1 b ((condOf e).onFalse (F1 e s))
  | .whileStmt e c, s => (condOf e).onFalse (F1 e s) ∩ F1 c ((condOf e).onTrue (F1 e s))
  | .breakStmt, s => s
  | .continueStmt, s => s
  | .returnStmt _, _ => univ
  | _, _ => univ

/-! ### Option 2: break is abnormal, with return. F(break) = U, F-bar(break)(S) = S. -/
def F2 : C Nat → VSet Nat → VSet Nat × VSet Nat
  | .none, s => (s, univ)
  | .sequence a b, s => ((F2 b (F2 a s).1).1, (F2 a s).2 ∩ (F2 b (F2 a s).1).2)
  | .unchanged _, s => (s, univ)
  | .localRef _, s => (s, univ)
  | .localAssign v _, s => (s ∪ ofList [v], univ)
  | .ifElseStmt e a b, s =>
      ((F2 a ((condOf e).onTrue s)).1 ∩ (F2 b ((condOf e).onFalse s)).1,
       (F2 a ((condOf e).onTrue s)).2 ∩ (F2 b ((condOf e).onFalse s)).2)
  | .whileStmt e c, s => ((condOf e).onFalse s ∩ (F2 c ((condOf e).onTrue s)).2, (F2 c ((condOf e).onTrue s)).2)
  | .breakStmt, s => (univ, s)
  | .continueStmt, s => (univ, s)
  | .returnStmt _, s => (univ, s)
  | _, _ => (univ, univ)

/-! ### Option 3: break is neither: F(break) = U, F-bar(break) = U. The loop end sees no break. -/
def F3 : C Nat → VSet Nat → VSet Nat
  | .none, s => s
  | .sequence a b, s => F3 b (F3 a s)
  | .unchanged _, s => s
  | .localRef _, s => s
  | .localAssign v _, s => s ∪ ofList [v]
  | .ifElseStmt e a b, s => F3 a ((condOf e).onTrue (F3 e s)) ∩ F3 b ((condOf e).onFalse (F3 e s))
  | .whileStmt e c, s => (condOf e).onFalse (F3 e s)
  | .breakStmt, _ => univ
  | .continueStmt, _ => univ
  | .returnStmt _, _ => univ
  | _, _ => univ

/-! ### Option 4: break and continue never complete normally, like return. F(break)(S) = U, F-bar unchanged.
Same while rule as option 1. -/
def F4 : C Nat → VSet Nat → VSet Nat
  | .none, s => s
  | .sequence a b, s => F4 b (F4 a s)
  | .unchanged _, s => s
  | .localRef _, s => s
  | .localAssign v _, s => s ∪ ofList [v]
  | .ifElseStmt e a b, s => F4 a ((condOf e).onTrue (F4 e s)) ∩ F4 b ((condOf e).onFalse (F4 e s))
  | .whileStmt e c, s => (condOf e).onFalse (F4 e s) ∩ F4 c ((condOf e).onTrue (F4 e s))
  | .breakStmt, _ => univ
  | .continueStmt, _ => univ
  | .returnStmt _, _ => univ
  | _, _ => univ

/-- The runtime model reads `x` with no value in `candidate`: when `p` is true the first break leaves the loop. -/
theorem candidate_reads_unassigned (κ : Nat → VarKind) : ReadsUnassigned κ candidate (ofList [P]) := by
  unfold ReadsUnassigned
  refine ⟨(before \ ofList [X]) ∪ (ofList [P] ∩ ofList [X]), ?_⟩
  show Gs.restore [X] (ofList [P]) (Gx κ (C.sequence (loopOf candidate) _) (ofList [P] \ ofList [X])) .unassignedRead _
  refine ⟨before, ?_, rfl⟩
  show Gs.bind .normal (Gx κ (loopOf candidate) before) _ .unassignedRead before
  refine Or.inr ⟨before, ?_, ?_⟩
  · show Gs.loop (runCond (C.unchanged .trueLiteral)) (Gx κ (.unchanged .trueLiteral)) (Gx κ _) before .normal before
    refine Gs.loop.brk (x₁ := before) (by decide) ⟨rfl, rfl⟩ ?_
    refine Or.inl ⟨by decide, ?_⟩
    refine Or.inr ⟨before, ⟨Or.inl rfl, rfl⟩, ?_⟩
    exact Or.inl ⟨by decide, rfl, rfl⟩
  · refine Or.inl ⟨by decide, Or.inr ⟨rfl, ?_⟩, rfl⟩
    intro h; exact h.2 (List.mem_singleton.mpr rfl)

/-- Option 1 accepts `candidate`: `x` is in F1 at `use(x)`. -/
theorem F1_accepts_candidate : X ∈ F1 (loopOf candidate) before := by
  simp [F1, loopOf, candidate, condOf, Cond.onFalse, Cond.onTrue, univ, before, ofList]
  all_goals simp [Membership.mem, Inter.inter, SDiff.sdiff, Union.union, univ, ofList]
  all_goals first
    | exact Or.inr (List.Mem.head _)
    | (intro h _; cases h; rename_i h; cases h)

/-! The steps of `F1` on the candidate's loop body, each by `rfl`. `S` is `onTrue (F1 true before) = before`. -/
theorem F1_step_if : F1 (.ifElseStmt (.localRef P) .breakStmt .none) before = before ∩ before := rfl
theorem F1_step_assign : F1 (.localAssign X (.unchanged .literal)) (before ∩ before) = (before ∩ before) ∪ ofList [X] := rfl
theorem F1_step_break : F1 (.sequence .breakStmt .none) ((before ∩ before) ∪ ofList [X]) = (before ∩ before) ∪ ofList [X] := rfl
theorem F1_step_loop : F1 (loopOf candidate) before = univ ∩ ((before ∩ before) ∪ ofList [X]) := rfl

/-- Option 1 accepts Heshan's program too. -/
theorem F1_accepts_heshan : X ∈ F1 (loopOf heshan) before := by
  simp [F1, loopOf, heshan, condOf, Cond.onFalse, Cond.onTrue, univ, before, ofList]
  all_goals simp [Membership.mem, Inter.inter, SDiff.sdiff, Union.union, univ, ofList]
  all_goals first
    | exact Or.inr (List.Mem.head _)
    | (intro h _; cases h; rename_i h; cases h)

/-! The steps of `F4` on the candidate's loop body, each by `rfl`. -/
theorem F4_step_if : F4 (.ifElseStmt (.localRef P) .breakStmt .none) before = univ ∩ before := rfl
theorem F4_step_assign : F4 (.localAssign X (.unchanged .literal)) (univ ∩ before) = (univ ∩ before) ∪ ofList [X] := rfl
theorem F4_step_break : F4 (.sequence .breakStmt .none) ((univ ∩ before) ∪ ofList [X]) = univ := rfl
theorem F4_step_loop : F4 (loopOf candidate) before = univ ∩ univ := rfl
theorem F4_step_loop_heshan : F4 (loopOf heshan) before = univ ∩ univ := rfl

/-- Option 4 accepts `candidate`, which `candidate_reads_unassigned` shows is unsafe. -/
theorem F4_accepts_candidate : X ∈ F4 (loopOf candidate) before := ⟨trivial, trivial⟩
/-- Option 4 accepts Heshan's program. -/
theorem F4_accepts_heshan : X ∈ F4 (loopOf heshan) before := ⟨trivial, trivial⟩

/-- Option 3 accepts `candidate`. -/
theorem F3_accepts_candidate : X ∈ F3 (loopOf candidate) before := by
  simp [F3, loopOf, candidate, condOf, Cond.onFalse]; trivial

/-- Option 2 rejects Heshan's program. -/
theorem F2_rejects_heshan : ¬ X ∈ (F2 (loopOf heshan) before).1 := by
  simp [F2, loopOf, heshan, condOf, Cond.onFalse, Cond.onTrue, univ, before, ofList]
  all_goals simp [Membership.mem, Inter.inter, SDiff.sdiff, Union.union, univ, ofList]
  all_goals first
    | exact Or.inr (List.Mem.head _)
    | (intro h _; cases h; rename_i h; cases h)

/-- The current proof rejects `candidate` and accepts Heshan's program. -/
theorem Fx_candidate : ¬ X ∈ F (loopOf candidate) before := by
  simp [F, Fx, loopOf, candidate, Fs.loop, Fs.bind, Fs.meet, Fs.leave, Fs.read, condOf, Cond.onFalse, Cond.onTrue, Unchanged.target, univ, before, ofList]
  all_goals simp [Membership.mem, Inter.inter, SDiff.sdiff, Union.union, univ, ofList]
  all_goals first
    | exact Or.inr (List.Mem.head _)
    | (intro h _; cases h; rename_i h; cases h)
theorem Fx_heshan : X ∈ F (loopOf heshan) before := by
  simp [F, Fx, loopOf, heshan, Fs.loop, Fs.bind, Fs.meet, Fs.leave, Fs.read, condOf, Cond.onFalse, Cond.onTrue, Unchanged.target, univ, before, ofList]
  all_goals simp [Membership.mem, Inter.inter, SDiff.sdiff, Union.union, univ, ofList]
  all_goals first
    | exact Or.inr (List.Mem.head _)
    | (intro h _; cases h; rename_i h; cases h)
/-- Heshan's program never reads a variable with no value: the current check passes it. -/
theorem heshan_safe (κ : Nat → VarKind) : ¬ ReadsUnassigned κ heshan (ofList [P]) := by
  apply no_unassigned_read heshan (ofList [P]) (ofList [P]) (sub_refl _)
  simp [Checked, heshan, F, Fx, Fs.loop, Fs.bind, Fs.meet, Fs.leave, Fs.read, condOf, Cond.onFalse, Cond.onTrue,
    Unchanged.target, Membership.mem, Inter.inter, SDiff.sdiff, Union.union, univ, ofList]
  all_goals first
    | exact Or.inr (List.Mem.head _)
    | exact ⟨⟨List.Mem.head _, fun h => by cases h; rename_i h; cases h⟩, Or.inr (List.Mem.head _)⟩
    | (intro h _; cases h; rename_i h; cases h)

/-- `F` of `while` for a condition that is always true: the body's set at its breaks. -/
theorem F_while_true (e body : C Nat) (s : VSet Nat) (h : condOf e = .tt) :
    F (.whileStmt e body) s = Fx body ((condOf e).onTrue (F e s)) .brk := by
  simp [F, Fx, Fs.loop, h]

/-- `F` of `while` for any other condition: the condition's set. -/
theorem F_while_other (e body : C Nat) (s : VSet Nat) (h : condOf e ≠ .tt) :
    F (.whileStmt e body) s = F e s := by
  cases hk : condOf e
  · simp [F, Fx, Fs.loop, hk]
  · exact absurd hk h
  · simp [F, Fx, Fs.loop, hk]

/-- `contProg` is accepted: a continue goes back to the condition, which is always true. -/
theorem Fx_cont : X ∈ F (loopOf contProg) before := by
  simp [F, Fx, loopOf, contProg, Fs.loop, Fs.bind, Fs.meet, Fs.leave, Fs.read, condOf, Cond.onFalse, Cond.onTrue, Unchanged.target, univ, before, ofList]
  all_goals simp [Membership.mem, Inter.inter, SDiff.sdiff, Union.union, univ, ofList]
  all_goals first
    | exact Or.inr (List.Mem.head _)
    | (intro h _; cases h; rename_i h; cases h)

/-- `contProg` never reads a variable with no value. -/
theorem cont_safe (κ : Nat → VarKind) : ¬ ReadsUnassigned κ contProg (ofList [P]) := by
  apply no_unassigned_read contProg (ofList [P]) (ofList [P]) (sub_refl _)
  simp [Checked, contProg, F, Fx, Fs.loop, Fs.bind, Fs.meet, Fs.leave, Fs.read, condOf, Cond.onFalse, Cond.onTrue,
    Unchanged.target, Membership.mem, Inter.inter, SDiff.sdiff, Union.union, univ, ofList]
  all_goals first
    | exact Or.inr (List.Mem.head _)
    | exact List.Mem.head _
    | exact ⟨⟨List.Mem.head _, fun h => by cases h; rename_i h; cases h⟩, Or.inr (List.Mem.head _)⟩
    | (intro h _; cases h; rename_i h; cases h)

#print axioms Fx_cont
#print axioms cont_safe
#print axioms F_while_other
#print axioms Fx_heshan
#print axioms candidate_reads_unassigned
#print axioms F1_accepts_candidate
#print axioms F2_rejects_heshan
#print axioms heshan_safe
#print axioms F4_accepts_candidate
end DA
