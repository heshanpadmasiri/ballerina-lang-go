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
import DefiniteAssignment.Basic

/-!
# The core constructs and the two rules

`C` is the set of constructs, defined recursively the way a grammar is. `F` is the static rule and `G` the runtime
behaviour, each defined by recursion over `C`, one equation per construct. Expressions and statements are both
constructs: a rule for one works unchanged where the other appears, so the rules need no separate cases for
them. `Ballerina.lean` gives the full Ballerina grammar and maps each of its productions to these constructs.
-/

namespace DA

open VSet

/-- The core constructs. `V` is the type of variables. -/
inductive C (V : Type) : Type where
  /-- Evaluates nothing that matters here: a literal, a reference to a constant or function, an empty block. -/
  | leaf
  /-- A reference to variable `v`, which reads it. -/
  | ref (v : V)
  /-- An operation on the operands `e`: it evaluates them and then either completes normally or panics. -/
  | op (e : C V)
  /-- `c₁` then `c₂`. -/
  | seq (c₁ c₂ : C V)
  /-- Either `c₁` or `c₂`; which one is not known statically. -/
  | alt (c₁ c₂ : C V)
  /-- `if e { c₁ } else { c₂ }`, where `k` is what the type of `e` says about it. -/
  | ite (k : Cond) (e c₁ c₂ : C V)
  /-- `while e { c }`, where `k` is what the type of `e` says about it. -/
  | loop (k : Cond) (e c : C V)
  /-- `break`. -/
  | brk
  /-- `continue`. -/
  | cont
  /-- `return e`. -/
  | ret (e : C V)
  /-- `panic e`. -/
  | panic (e : C V)
  /-- `fail e`. -/
  | fail (e : C V)
  /-- `check e`: evaluates `e` and then either completes normally or fails. -/
  | check (e : C V)
  /-- `trap e`: a panic in `e` becomes a normal completion. -/
  | trap (e : C V)
  /-- `c on fail { h }`: a failure in `c` runs `h`. -/
  | onFail (c h : C V)
  /-- `retry { c }`: a failure in `c` either runs `c` again or leaves the statement as a failure. -/
  | retry (c : C V)
  /-- Declares the variables `vs` with no value; their scope is `c`. -/
  | decl (vs : List V) (c : C V)
  /-- Evaluates `e` and then assigns to every variable in `vs`. -/
  | assign (vs : List V) (e : C V)
  /-- Creates a function or a worker with body `c`. The body runs later or concurrently. -/
  | closure (c : C V)

variable {V : Type}

/-- The static rule. `F c s` is what the compiler concludes about `c` when the variables in `s` are definitely
assigned before it. -/
def F : C V → VSet V → FR V
  | .leaf, s => .leave .normal s
  | .ref v, s => .ref v s
  | .op e, s => (F e s).bind .normal fun n => (FR.leave .normal n).meet (.leave .panic n)
  | .seq c₁ c₂, s => (F c₁ s).bind .normal (F c₂)
  | .alt c₁ c₂, s => (F c₁ s).meet (F c₂ s)
  | .ite k e c₁ c₂, s => (F e s).bind .normal fun n => (F c₁ (k.onTrue n)).meet (F c₂ (k.onFalse n))
  | .loop k e c, s => .loop k (F e s) (F c (k.onTrue ((F e s).out .normal)))
  | .brk, s => .leave .brk s
  | .cont, s => .leave .cont s
  | .ret e, s => (F e s).bind .normal (.leave .ret)
  | .panic e, s => (F e s).bind .normal (.leave .panic)
  | .fail e, s => (F e s).bind .normal (.leave .fail)
  | .check e, s => (F e s).bind .normal fun n => (FR.leave .normal n).meet (.leave .fail n)
  | .trap e, s => (F e s).bind .panic (.leave .normal)
  | .onFail c h, s => (F c s).bind .fail (F h)
  | .retry c, s => F c s
  | .decl vs c, s => (F c (s \ ofList vs)).restore vs s
  | .assign vs e, s => (F e s).bind .normal fun n => .leave .normal (n ∪ ofList vs)
  | .closure c, s => .closure s (F c s)

/-- The runtime behaviour. `G c x` is every way `c` can run when exactly the variables in `x` have a value
before it. -/
def G : C V → VSet V → GR V
  | .leaf, x => .leave .normal x
  | .ref v, x => .ref v x
  | .op e, x => (G e x).bind .normal fun y => (GR.leave .normal y).join (.leave .panic y)
  | .seq c₁ c₂, x => (G c₁ x).bind .normal (G c₂)
  | .alt c₁ c₂, x => (G c₁ x).join (G c₂ x)
  | .ite k e c₁ c₂, x =>
      (G e x).bind .normal fun y => ((G c₁ y).guard (k ≠ .ff)).join ((G c₂ y).guard (k ≠ .tt))
  | .loop k e c, x => .loop k (G e) (G c) x
  | .brk, x => .leave .brk x
  | .cont, x => .leave .cont x
  | .ret e, x => (G e x).bind .normal (.leave .ret)
  | .panic e, x => (G e x).bind .normal (.leave .panic)
  | .fail e, x => (G e x).bind .normal (.leave .fail)
  | .check e, x => (G e x).bind .normal fun y => (GR.leave .normal y).join (.leave .fail y)
  | .trap e, x => (G e x).bind .panic (.leave .normal)
  | .onFail c h, x => (G c x).bind .fail (G h)
  | .retry c, x => .retry (G c) x
  | .decl vs c, x => (G c (x \ ofList vs)).restore vs x
  | .assign vs e, x => (G e x).bind .normal fun y => .leave .normal (y ∪ ofList vs)
  | .closure c, x => .closure (G c) x

end DA
