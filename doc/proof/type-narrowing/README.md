# Conditional type narrowing: the rules and the soundness proof

The Ballerina specification narrows the type of a variable after a type test, an equality test and their
combinations ([section 7.12](https://ballerina.io/spec/lang/master/#conditional_variable_type_narrowing)). This directory states those
rules, extends them where the specification has no rule, and proves the result sound in
[Lean 4](https://lean-lang.org): at every program point, every value a variable can hold at runtime belongs to the
type narrowing gives it there. It also proves the rules exact where an earlier version of the compiler was not: a
member, an argument or an assignment the rules reject has a run that goes wrong.

[doc/lang/type-narrowing.md](../../lang/type-narrowing.md) states the rules construct by construct, with examples.

The proof is self-contained. It assumes nothing about definite assignment: a variable with no value yet satisfies
the claim trivially, and a read of such a variable has no run in the model.

## The specification and the rules here

The base rules are the specification's. Where it has no rule the rules here extend it, and each extension is
covered by the same theorem.

| Rule | Specification | Here |
|---|---|---|
| `x is T`, true | `Tx ∩ T` | The same (`narrowT`) |
| `x is T`, false | The read-only difference `Tx −ro T` | `narrowF`, with the difference a parameter that has the two facts the specification gives for `−ro`: it has every value of `Tx` outside `T`, and it is a subtype of `Tx`. The plain difference, which the compiler uses, has both as well |
| `x == c`, `x != c`, constant pattern | The read-only intersection `T &ro L` with the singleton type of `c` | The same (`narrowEq`): `c` itself, or a mutable value of its basic type. The false outcome takes out `c` |
| `!`, `&&`, `\|\|`, any other expression | 7.12 | The same |
| `if-else`, `?:`, statement block | Each branch from the outcome of the condition, then the union of the branches that complete normally | The same |
| Assignment | A narrowing ends where the variable may have been assigned | `setD`, and `narrowing_lasts`: without a possible assignment, no rule widens a type |
| Loop | An assignment to a variable narrowed outside a loop must not reach the end of the body or a `continue` | The same (`loopOk`) |
| After a loop | The type before the loop | The union of the false outcome of the condition, the `break` paths and the end of the body, as the compiler computes it. For a variable not assigned in the loop this is at least as narrow as the type before the loop (`narrowing_lasts`) |
| Condition of a singleton boolean type | No rule | **Extension**: `known`, the other outcome is unreachable |
| Call, closure | No rule beyond "may have been assigned" | **Extension**: a captured variable that is not stable has its declared type from where the closure is created, and in the closure body. A variable the program assigns only in its initializer is stable, like a parameter and a `final` variable |
| Call of a function that returns `never` | It does not complete, so the type after it is `never` | The same (`callNever`) |
| `check`, `on fail` | No rule beyond "may have been assigned" | **Extension**: the clause starts from the union of the states at the points that can fail |
| `match` | The clause narrows the matched variable to `T &ro L` (7.21.2) | The same for a constant pattern. The wildcard is a type test with `any` |
| `where` clause of a query | Narrows the following clauses | It narrows what is evaluated for each row that passed it. What is evaluated once, after `collect` and `limit`, has the types from before the query for the variables declared outside it (`queryStmt`) |

## Definitions

| | Definition |
|---|---|
| Type | A set of values, `Ty Val := Val → Prop`. `Val` is a parameter of the proof |
| Values `κ.W` | A `World`: the basic type of each value, its members, and which values are equal, immutable or accepted by a function. A member is a `Cell`: absent, immutable with a fixed value (`ro w`), mutable with an inherent type (`rw T`), or mutable and possibly missing (`opt T`): a list member past the fixed ones, a map member, an optional field |
| `W.Within v' v` | `v'` is in the inherent type of `v`. An immutable member counts by its value and not by the type it was constructed with |
| `W.Written U` | `U` can be written as a type descriptor: with a value it has everything in the inherent type of that value |
| Declarations `κ` | The declared type `κ.D x` of each variable, the stable variables `κ.stable` (parameters, `final` variables and variables with no assignment but their initializer), the variable `κ.orig y` that the symbol `y` stands for, and the read-only difference `κ.rodiff` |
| Runtime state `RS` | A store `σ`, which gives each variable its value if it has one, and the set `K` of variables that a closure created so far refers to |
| Static state `St` | The narrowed type `nar x` of each variable, the set `cap` of variables that a closure created on some path to this point may refer to, and the set `asg` of variables that may have been assigned since the start of the function or of the innermost enclosing loop |
| `S.eff κ x` | The type a reference to `x` has: `nar x`, widened to the declared type when `x` is captured and not stable |
| `Agree κ s S` | `K ⊆ cap`, and for each `x`: its value is in `S.eff κ x`, or it has no value and `S.eff κ x` has every value of `κ.D x` |

`Run κ c s t s'` is the runtime rule set: a run of the construct `c` from the state `s` can leave by the exit `t` in
the state `s'`. The exits are `tt` and `ff` for an expression, which as a condition evaluated to true or false,
`done` for a statement, `brk`, `cont`, `ret`, `fail`, `panic`, and `wrong`: a variable reference read a value
outside its static type.

`Nx κ c S t` is the static rule set: the static state at the exit `t` of `c` when `S` is the static state before
it. `Checked κ c S` is what the compiler has to enforce.

## What the model takes from the language

These are built into `Run`, one rule each, and are the facts the proof rests on.

- `x is U` is true exactly when the inherent type of the value of `x` is a subtype of `U` (`World.isT`). That this
  decides membership in `U` is a theorem, `isT_iff`, and holds because `U` is written in the program.
- `x == c` compares the members the value has at that time. Equal immutable values are the same value. A mutable value
  can equal `c` and differ from it later.
- A read of a mutable member gives any value of its inherent type. Only a mutable member can be written.
- A member that need not be there (`opt T`) can be missing at any time, and can hold any value of `T` at any time. So
  the length of a list that can grow, and the keys a map has, are not part of an inherent type. A list that can grow
  is not within a list type of a fixed length, whatever its length is at the time of the test.
- A read of a missing member panics (`member`: a list index, a required field) or gives nil (`memberOpt`: `m[k]` on a
  map, `x?.f`).
- A declaration makes a new variable each time it runs, so the body of a loop can declare a stable variable in every
  iteration. An assignment cannot store to a stable variable that has a value.
- `trap e` turns a panic in `e` into a value. What `e` did before the panic stays done.
- A sequence of two or more XML items is a value of its own, and is not a single item of any kind. Text items next to
  each other merge, so there is no such sequence of text alone (`Xml.lean`).
- Operands are evaluated in source order, and an operator gets the values its operands had when they were evaluated.
- Narrowing gives a variable a new symbol, and every rule that is not about types applies to the variable the symbol
  stands for.
- The value of an annotation in a function body is type checked where it is written and is not evaluated there.
- An assignment to `x` stores a value of `κ.D x`.
- A call runs code that is not known. It can assign any captured variable that is not stable, with a value of its
  declared type, and changes no other variable. A call of a function that returns `never` does not complete.
- An expression whose static type is a boolean singleton evaluates to that value (`known`).

## Runtime rules

| Construct | Runs |
|---|---|
| `ref x T` | Completes when the value of `x` is in `T`, the static type of the reference. Otherwise leaves by `wrong` |
| `isTest x U` | `tt` when the inherent type of the value of `x` is a subtype of `U`, `ff` otherwise |
| `eqTest x c` | `tt` when the value of `x` equals `c`. `ff` when it does not, and for a mutable value also when it does |
| `member x K T` | Reads a member of `x` at a key in `K`. Leaves by `wrong` when its value is not in `T`, and panics when the member is missing |
| `memberOpt x K T d` | The same, but a missing member gives `d`. Leaves by `wrong` when `d` is not in `T` |
| `write x k` | Completes when the member `k` is mutable (`rw` or `opt`), and can panic |
| `args x A` | Passes the function `x` an argument of `A`. Leaves by `wrong` when the function does not accept it |
| `operand x T b` | Reads `x` at the type `T`, then evaluates `b`, and uses the value read |
| `lateOperand x T b` | The same operation without a copy of `x`. Leaves by `wrong` when `b` changed `x` |
| `fieldWrite y k locked` | Leaves by `wrong` when `y` stands for `self` and the field is `final`, or the object is isolated and there is no lock |
| `annot e` | Completes and does not evaluate `e` |
| `lit b`, `known b e` | The outcome `b` only |
| `other`, `value e` | Either outcome. `value e` evaluates `e` first and can panic |
| `not`, `and`, `or`, `ifElse` | Short-circuit evaluation |
| `seq a b` | `a`, then `b` when `a` completed |
| `assign x e` | `e`, then any value of `κ.D x` is stored in `x`. For a stable `x` only while it has no value |
| `declare x e` | `e`, then any value of `κ.D x` is stored in `x`, whatever `x` held |
| `trap e` | The outcome of `e`. A panic in `e` becomes either outcome, in the state the panic left |
| `whileStmt caps e b` | No iteration, or one iteration and then the loop again |
| `call e` | `e`, then any change to captured variables that are not stable. Can panic |
| `callNever e` | `e`, then a panic. It never completes |
| `lambda caps L body` | Adds `caps` to `K`. The body does not run here |
| `check e` | The outcome of `e`, or `fail` |
| `onFail b h` | `b`, and `h` from the state of a `fail` that leaves `b` |

## Static rules

`⊔` is the union of two static states, and `bot` the state of a point no run reaches.

| Construct | `Nx` |
|---|---|
| `isTest x U` | `tt`: `nar x ∩ U`. `ff`: `nar x −ro U` |
| `eqTest x c` | `tt`: the values of `nar x` that are `c` or are mutable and of its basic type. `ff`: `nar x −ro c` |
| `member`, `memberOpt`, `write`, `args`, `fieldWrite`, `annot` | The state before it |
| `operand x T b`, `lateOperand x T b` | The state after `b` |
| `not a` | The outcomes of `a` swapped |
| `and a b` | `tt`: the true outcome of `b` from the true outcome of `a`. `ff`: the false outcome of `a` `⊔` the false outcome of `b` |
| `or a b` | Dual |
| `known b e` | `bot` for the outcome that is not `b` |
| `ifElse c a b` | `a` from the true outcome of `c` `⊔` `b` from the false outcome |
| `assign x e`, `declare x e` | After `e`, with `nar x := κ.D x` and `x` added to `asg` |
| `trap e` | `tt`, `ff`: the state after `e` `⊔` the `panic` exit of `e`. `panic`: `bot` |
| `whileStmt caps e b` | With `S₀ := addCaps caps S` and `asg` empty: the false outcome of `e` from `S₀` `⊔` the `brk` exit of `b` `⊔` the `done` exit of `b`, with the `asg` of `S` added back |
| `lambda caps L body` | `addCaps caps S` |
| `call e` | The state after `e`. Captured variables already have their declared type in `eff` |
| `callNever e` | `bot` |
| `check e` | `fail`: the state after `e` |
| `onFail b h` | The exits of `b` but `fail` `⊔` the exits of `h` from the `fail` exit of `b` |

`Checked` requires:

- at `ref x T`: `S.eff κ x ⊆ T`;
- at `isTest x U`: `U` is `Written`;
- at `member x K T`: every member a value of `S.eff κ x` can have at a key in `K` is in `T`;
- at `memberOpt x K T d`: the same, and `d` is in `T` when some value of `S.eff κ x` can lack a member at a key in
  `K`;
- at `write x k`: some value of `S.eff κ x` has a mutable member `k`;
- at `args x A`: every function of `S.eff κ x` accepts every value of `A`;
- at `operand x T b`: `S.eff κ x ⊆ T`. At `lateOperand x T b` also that `x` is stable and `b` does not declare it, or `b` is `Inert`, which means
  that it has only operators on variables and literals. The compiler generates the copy when neither holds;
- at `fieldWrite y k locked`, when `y` stands for `self`: the field is not `final`, and there is a lock if the class
  is isolated;
- at `annot e`: `e` is checked from `S`;
- at a loop (`loopOk`): in the static states at the end of the body and at each `continue`, every variable in
  `asg` has its declared type as `S₀.eff`, so it was not narrowed outside the loop or is captured and not
  stable, and every variable in `cap` is in
  the `cap` of `S₀`;
- at `lambda caps L body`: the body is checked from `bodyStart κ L S`, where a stable variable of an enclosing
  function keeps its type and every other variable has its declared type.

`foreach`, `match` and a query are built from these constructs in `Derived.lean`. The variable of a `foreach` and of a
`from` clause is declared again for each member. A match clause is
`ifElse (and p g) b rest`, with `p` its pattern, `g` its guard, `b` its body and `rest` the following clauses.
When the matched expression is the variable `x`, a constant pattern is `eqTest x c` and the wildcard is `isTest x any`.
Otherwise the pattern is `other` and narrows nothing. A query is a loop over the rows whose body skips a row that fails
`where`, followed by what is evaluated once.

## Member types

The type checker does not have the set of values of a type. It has a union of paths, each with a positive atom and a
list of excluded atoms, and a difference adds to that list. `Member.lean` defines how member types, immutable members,
the fields a key can name and the parameters of a function are read from the paths, and proves that they are the ones
the rules ask for.

| Theorem | What it proves |
|---|---|
| `cellProj_exact`, `memProj_exact` | The member type at a key has every member a value of the type can have there, and nothing else. The difference is taken between cells, mutability included |
| `mutable_diff_holds`, `immutable_diff_holds` | Taking a cell type out of a mutable member leaves all it can hold. Taking it out of an immutable one leaves the plain difference |
| `cellProj_same` | Members no atom tells apart have the same projection, so samples stand for all |
| `memberImmutable_exact` | A member counts as immutable when no value of the type can take a write to it. A path with no values does not count |
| `memMissing_exact` | A read can find no member exactly when the projection of some path has a cell that can be missing |
| `mutable_diff_subtype` | Excluding types from a list or mapping type whose members are all mutable leaves nothing or, as far as any written type can tell, everything. So a failed test removes no member type and no length from it |
| `Xml.path_inhabited_exact` | An XML sequence path has a value exactly when its item kinds are not text alone and no excluded set has all of them |
| `key_coverage_exact` | The declared fields and the rest type found for a key type, also one that excludes names, are those the key can reach |
| `params_exact` | The arguments a call may pass are those every function of the type accepts |

## Theorems

```lean
theorem N_sound (S : St V Val) (ha : Agree κ s S) (hd : InD κ s.σ) (hc : Checked κ c S)
    (h : Run κ c s t s') : Agree κ s' (Nx κ c S t)

theorem no_ill_typed_read (S : St V Val) (ha : Agree κ s S) (hd : InD κ s.σ) (hc : Checked κ c S) :
    ¬ Run κ c s .wrong s'

theorem narrowing_lasts (h : (Nx κ c S t).nar x v) (hx : ¬ (Nx κ c S t).asg x) : S.nar x v

theorem closure_body_safe (ha : Agree κ s₀ S) (hd : InD κ s₁.σ)
    (hst : ∀ x v, κ.stable x → ¬ L x → s₀.σ x = some v → s₁.σ x = some v) (hK : ∀ x, s₁.K x → ¬ L x)
    (hc : Checked κ body (bodyStart κ L S)) : ¬ Run κ body s₁ .wrong s'
```

- `N_sound`: after any run of a checked construct, the store agrees with the static state the rules give for the
  exit the run took.
- `no_ill_typed_read`: no run of a checked construct reads a value outside the static type of a reference.
- `narrowing_lasts`: a variable that has not possibly been assigned in a construct is at least as narrow after it
  as before. The loop rule rests on this: a variable the loop rule allows is either not assigned in the body, and
  so as narrow at the end of the body as at the top, or not narrowed at the top.
- `closure_body_safe`: a closure body is safe whenever it runs later, from any state in which the stable variables
  of the enclosing functions still have their values. `Run.keeps_stable` proves that a run keeps those it does not declare again.

`Exact.lean` has the other direction, for the rules whose compiler version was too strict or too loose:

| Theorem | What it proves |
|---|---|
| `ref_exact`, `member_exact`, `memberOpt_exact`, `args_exact`, `fieldWrite_exact` | The construct is accepted exactly when no run from a state that agrees with the static state goes wrong |
| `write_can_succeed`, `write_exact` | An assignment to a member is accepted exactly when some run completes it |
| `isTest_tt_exact`, `isTest_ff_exact` | With the plain difference, the type after a test has only values the variable can have there |
| `callNever_unreachable` | The point after a call that returns `never` is unreachable |
| `never_reassigned_keeps_narrowing`, `call_exact` | A closure and a call leave a variable that nothing reassigns as narrow as it was |
| `annot_exact` | An annotation value is checked with the types of the place where it is written |
| `member_can_panic` | A list read past the end panics and does not go wrong |
| `trap_callNever_completes`, `trap_keeps_panic_state` | `trap` of a call that returns `never` completes, in the state of the panic |
| `assign_stable_once`, `declare_again` | A stable variable that has a value takes no assignment, and a declaration of it runs again |

`sound` proves the first two together by induction on the run, so they hold for every construct. For a function
body the starting state is `start κ`, where every variable has its declared type (`agree_start`). The proofs use no
`sorry` and only Lean's three standard axioms.

## Examples

| Theorem | What it proves |
|---|---|
| `loop_reads_wrong`, `loop_not_checked` | `if x is int { while c { int y = x; x = foo(); if x is int { return; } } }` reads a string as an `int` on the second iteration, and the check rejects it. |
| `loop_passes_without_loop_rule` | Without the loop rule, every other requirement holds for that program. |
| `loop_renarrow_not_checked` | With `if x !is int { return; }` instead, no run reads `x` outside `int`, but the check still rejects it: the loop rule is about assignments, not types. |
| `loop_break_checked`, `loop_break_safe` | `while c { int y = x; if c { x = foo(); break; } }` is accepted: the assignment does not reach the end of the body. |
| `loop_break_then_ref_not_checked` | After that loop `x` has its declared type again. |
| `capture_reads_wrong`, `capture_not_checked` | After a closure that assigns `x` is created and a call is made, a reference to `x` as an `int` reads a string. The check rejects it. |
| `before_capture_checked` | A reference before the closure is created keeps the narrowed type. |
| `final_capture_checked` | With `x` final, the closure body and the code after a call read `x` at its narrowed type. |
| `mutable_capture_not_checked`, `body_reads_wrong` | With `x` not final, a closure body that reads `x` at its narrowed type is rejected, and has a run that reads a string. |
| `onFail_reads_wrong`, `onFail_not_checked` | `do { x = foo(); check f(); } on fail { int y = x; }` reads a string as an `int`, and the check rejects it. |
| `onFail_first_checked` | With the `check` before the assignment, the check accepts it. |
| `known_checked`, `known_safe` | The else branch of a condition known to be true is checked from the unreachable state, and no run reaches it. |
| `unknown_reads_wrong`, `unknown_not_checked` | With a condition that is not known, the same branch runs. Classifying it as known would be unsound. |
| `query_row_narrowed`, `query_fin_not_narrowed` | The expressions of a query evaluated per row are checked with the `where` narrowing, and the one evaluated once is checked without it. |
| `match_const_narrowed` | A clause with a constant pattern is checked with the matched variable narrowed to the constant or a mutable value of its basic type. |
| `match_body_narrowed`, `match_guard_narrowed`, `match_rest_narrowed` | For a pattern that matches exactly the values of its type, the guard and body of the clause are checked with the matched variable narrowed to that type, and the following clauses with that type taken out. |
| `match_body_not_narrowed` | For any other pattern, the body is checked from the state before the clauses. |
| `narrowF_le` | The state before a clause is wider than the false outcome of its pattern. After a clause with a guard the compiler uses that state for the pattern, joined with the false outcome of the guard as the rules do, so what it starts the following clauses from is wider than what the rules give. |

## Reported programs

[Issues.lean](TypeNarrowing/Issues.lean) has one theorem or more for each program that an earlier version of the
compiler or the interpreter handled wrongly, named after the issue: 1044, 1214, 1299, 1393, 1493, 1575, 1682, 1770,
1785, 1894, 1916, 2062, 2098, 2100, 2106, 2141 and 2160. The mutation test puts the wrong rule of each back.

## Errors found in the model

[Found.lean](TypeNarrowing/Found.lean) has the errors a later search found in the runtime rules themselves, each with
a program that shows the difference.

| Error in the model | Now | Theorems |
|---|---|---|
| A mutable member was always there, so a list had its length for good. A failed test against `[]` or `[int]` then took that length out of `int[]`, and the compiler did the same: `x[0]` was accepted after a push made the length right | `opt` cells. The plain difference on such a list is not sound for lengths (`length_difference_unsound`), and the compiler keeps the type | `length_reads_wrong`, `length_not_checked`, `length_not_narrowed` |
| A read of a missing member always panicked | `memberOpt` gives nil, and nil has to be in the type | `map_read_gives_nil`, `map_read_int_not_checked`, `map_read_optional_checked` |
| A declaration was an assignment, and a stable variable takes one assignment. A loop body that declares a variable had no second iteration, so the theorems said nothing about it | `declare` | `second_assignment_has_no_run`, `second_declaration_runs`, `foreach_not_checked` |
| No `trap`. A panic ended every run | `trap`, which continues from the state of the panic | `trap_reads_wrong`, `trap_not_checked` |
| XML was not modelled. The compiler treated every type of sequences of two or more items as empty, so `x !is xml:Element` left `xml<never>` although `x` could be two elements | [Xml.lean](TypeNarrowing/Xml.lean) | `sequences_remain`, `mixed_remain`, `text_only_empty` |

## Mutation test

`mutation_test.py` makes one rule wrong in a temporary copy of the project and runs the build. It covers 61 wrong
rules, 15 of them the rules behind the reported programs and 7 the errors above, in the type test, equality, members, calls, `!`, `&&`,
`||`, `if-else`, sequences, known conditions, assignment, loops, `return`, closures, queries, `check`, `on fail`,
references and the merge of two paths, and the build rejects all of them. It prints the theorem that fails. A
failed build shows that the proof does not go through for the wrong rule; it is weaker evidence than the
counterexamples above.

```bash
python3 mutation_test.py
```

## Files

| File | Contents |
|---|---|
| [Basic.lean](TypeNarrowing/Basic.lean) | Types, exits, stores, static states and `Agree`. |
| [Constructs.lean](TypeNarrowing/Constructs.lean) | The constructs `C`, `Run`, `Nx` and `Checked`. |
| [Sound.lean](TypeNarrowing/Sound.lean) | `Nx_frame`, `sound`, `N_sound`, `no_ill_typed_read` and `closure_body_safe`. |
| [Exact.lean](TypeNarrowing/Exact.lean) | The rules reject nothing that cannot go wrong. |
| [Member.lean](TypeNarrowing/Member.lean) | Member types, immutable members, keys and parameters, as read from the representation of a type. |
| [Derived.lean](TypeNarrowing/Derived.lean) | `foreach`, `match` and queries. |
| [Issues.lean](TypeNarrowing/Issues.lean) | The reported programs. |
| [Found.lean](TypeNarrowing/Found.lean) | The errors found in the runtime rules. |
| [Xml.lean](TypeNarrowing/Xml.lean) | When a type of XML sequences has a value. |
| [Example.lean](TypeNarrowing/Example.lean) | The variables and values of the examples. |
| [Loop.lean](TypeNarrowing/Loop.lean) | The loop rule. |
| [Capture.lean](TypeNarrowing/Capture.lean) | Closures. |
| [Failure.lean](TypeNarrowing/Failure.lean) | `on fail` and known conditions. |

## Limits

- The theorems relate `Nx` and `Checked` to `Run`. That `Run` describes what a Ballerina program does is argued
  by reading its rules; Lean has no model of the Ballerina runtime or of semtypes.
- It is not proved that the compiler's type resolver computes `Nx` or enforces `Checked`. The resolver was
  compared with the rules by reading it, and changed where it differed: the loop rule missed an assignment
  followed by another narrowing (`loop_not_checked`), and the body of an expression-bodied function was not
  checked against the return type, so a closure could return a captured variable at its narrowed type
  (`mutable_capture_not_checked`). A loop's `on fail` clause was resolved from the state at loop entry
  (`onFail_not_checked`); it now starts from the points that can fail, but `on fail` is rejected before type
  resolution, so no test reaches that code yet. The effects of a match guard that was false, such as a closure
  it creates, did not reach the following clauses; they now do.
- Code that cannot run is treated differently. Here the outcome a known condition cannot have is `bot`, where
  every type is `never`. The compiler marks that outcome as unreachable but keeps the types from before the
  condition for the code in it, and drops what that code does when paths merge. So for code no run reaches, the
  compiler rejects some references these rules accept, and accepts a closure or a loop assignment these rules
  count. No run is affected.
- `==` between a variable and a structured constant narrows here as a constant pattern does. The compiler narrows by
  `==` only for a constant of a simple type, which is wider and sound.
- The difference used for the false outcome of a test is a parameter with two stated facts. The compiler uses
  the plain difference, which has both.
- A call that returns `never` makes the point after it unreachable here. The compiler does this for an expression
  statement, and otherwise keeps the wider types. It rejects a write to an immutable field and not one to a member of an
  immutable list, which panics.
- `Member.lean` states the algorithms on mathematical sets. The Go versions sample the indices of a list, treat names
  of one character apart from longer ones, and stop early. `TestNarrowedListMemberTypes` and
  `TestNarrowedMappingMemberTypes` in `semtypes` compare them with a count of the values, on random types.
- Exactness is proved for the constructs in the table above and not for every construct. The rule for loops, for
  example, rejects programs in which nothing goes wrong (`loop_renarrow_not_checked`). So does the rule for a captured
  variable: once a statement assigns it, a closure that only reads it ends its narrowing too.
- A closure body is not run by `call`. Its effect on the variables of the enclosing function is the rule of
  `call`, and its own reads are covered by `closure_body_safe`. That a body assigns no variable of an enclosing
  function outside `caps` is taken from symbol resolution.
- The store has one entry per declaration. A declaration that runs again replaces the entry, which is right for
  the code that follows it. A closure of an earlier iteration keeps the variable it captured, which the store no
  longer has, so the static rules treat a closure created in a loop as capturing the variable for the whole loop.
  The compiler does not: each iteration has its own variable, which a closure of an earlier iteration cannot assign.
  `closure_body_safe` asks that the stable variables keep their values until the body runs. For a variable declared
  again in between, read this as the variable the closure captured, which does keep its value.
- `Xml.lean` is about which XML types have values. XML values are not in `World`, so no `Run` rule reads an XML item.
- Equality is a relation of `World` with two stated facts. That `0.0 == -0.0` and that decimals of different
  precision are equal fits, because such values are in the same singleton types.
- A query is modelled as a loop over the rows with one `where`, followed by an expression evaluated once. Joins,
  `group by` and `order by` are not modelled, nor is the use of the query's own variables after `collect`. Those keep
  the `where` narrowing, because their values come from the rows that passed.
- Not modelled: workers and `fork`, `lock`, `retry`, transactions, and narrowing of anything
  but a local variable or parameter.

## Checking the proof

Install Lean with [elan](https://github.com/leanprover/elan); the `lean-toolchain` file selects the version. Then:

```bash
lake build
```

A successful build means every theorem has been checked.
