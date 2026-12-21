# Definite assignment: rules and soundness proof

The Ballerina specification requires a local variable to be definitely assigned at each reference, but gives no
rules for deciding it. This directory defines the rules and proves them sound in [Lean 4](https://lean-lang.org).

The proof is by induction on the structure of a construct. It covers every construct that the grammar can build, of
any size and nesting; no program is enumerated or tested.

## What is defined

For a construct `c`:

- `F c s` is the static rule. Given the set `s` of variables that are definitely assigned before `c`, it gives the
  set that is definitely assigned at each way of leaving `c`, and whether every variable reference inside `c` is to
  a definitely assigned variable.
- `G c x` is the runtime behaviour. Given the set `x` of variables that have a value before `c`, it gives every set
  that can have a value at each way of leaving `c`, and whether some execution reads a variable with no value.

The ways of leaving a construct are `normal`, `brk`, `cont`, `fail`, `ret` and `panic`. An exit that no execution
takes has the universal set `U` in `F` and no outcome in `G`. `U` is the identity of intersection, so such an exit
drops out wherever two paths join.

## What is proved

| Theorem | Statement |
|---|---|
| `DA.sound` | If `s ⊆ x`, then at each exit every set in `G c x` contains the set in `F c s`, and if `F c s` accepts `c` then no execution in `G c x` reads a variable with no value. |
| `DA.F_ext` | `F` never drops a variable: `s` is contained in the set at every exit of `F c s`. |
| `DA.Ballerina.sound` | `DA.sound` for every sequence of Ballerina statements. |
| `DA.Ballerina.Func.no_uninitialized_read` | No execution of an accepted function reads a variable with no value. |
| `DA.Ballerina.Func.assigns_on_return` | Variables that `F` reports at both the normal and the return exit of a function body are assigned whenever the function returns. This is the check for module-level variables that `init` must assign. |

The proofs use no `sorry` and only Lean's three standard axioms.

## Files

| File | Contents |
|---|---|
| [Basic.lean](DefiniteAssignment/Basic.lean) | Sets of variables, exits, the results of `F` and `G`, the operations the rules are built from, and a soundness lemma for each operation. |
| [Core.lean](DefiniteAssignment/Core.lean) | The 19 core constructs `C`, and `F` and `G` with one equation per construct. |
| [Sound.lean](DefiniteAssignment/Sound.lean) | `F_ext` and `sound`, by induction on `C`. |
| [Ballerina.lean](DefiniteAssignment/Ballerina.lean) | The Ballerina grammar for expressions, actions and statements, one constructor per production, and the mapping of each production to core constructs. |

## The core rules

`A = F e s` unless stated otherwise, `A.t` is its set at exit `t`, and `A.n` is its set at the normal exit. A row
gives only the exits that differ from `A`.

| Construct | `F` on `s` | `G` on `x` |
|---|---|---|
| `leaf` | normal `s`; every other exit `U` | leaves normally with `x` |
| `ref v` | as `leaf`; accepted only if `v ∈ s` | as `leaf`; a bad read if `v ∉ x` |
| `op e` | panic `A.panic ∩ A.n` | `e`, then leaves normally or panics |
| `seq c₁ c₂` | `B = F c₂ A.n` with `A = F c₁ s`: normal `B.n`; other `t` is `A.t ∩ B.t` | `c₁`, then `c₂` from each normal outcome |
| `alt c₁ c₂` | each `t` is `(F c₁ s).t ∩ (F c₂ s).t` | `c₁` or `c₂` |
| `ite k e c₁ c₂` | `T = F c₁ (onTrue k A.n)`, `E = F c₂ (onFalse k A.n)`: normal `T.n ∩ E.n`; other `t` is `A.t ∩ T.t ∩ E.t` | `e`, then `c₁` unless `k` is `ff`, or `c₂` unless `k` is `tt` |
| `loop k e c` | `B = F c (onTrue k A.n)`: normal `onFalse k A.n ∩ B.brk`; brk `A.brk`; cont `A.cont`; other `t` is `A.t ∩ B.t` | any number of iterations |
| `brk`, `cont` | that exit `s`; every other exit `U` | leaves by that exit with `x` |
| `ret e`, `panic e`, `fail e` | normal `U`; that exit `A.t ∩ A.n` | `e`, then leaves by that exit |
| `check e` | fail `A.fail ∩ A.n` | `e`, then leaves normally or fails |
| `trap e` | normal `A.n ∩ A.panic`; panic `U` | `e`, where a panic becomes a normal exit |
| `onFail c h` | `H = F h A.fail` with `A = F c s`: fail `H.fail`; other `t` is `A.t ∩ H.t` | `c`, then `h` from each failure |
| `retry c` | `F c s` | `c`, where a failure runs `c` again or leaves as a failure |
| `decl vs c` | `A = F c (s \ vs)`: each `t` is `(A.t \ vs) ∪ (s ∩ vs)` | `c` from `x \ vs`, then the same restoring of `vs` |
| `assign vs e` | normal `A.n ∪ vs` | `e`, then leaves normally with `vs` added |
| `closure c` | as `leaf`; accepted only if `F c s` is | as `leaf`; a bad read if `c` has one from some `x' ⊇ x` |

`k` is what the static type of a condition says: `tt` for the singleton type `true`, `ff` for `false`, `any`
otherwise. `onTrue k n` is `U` when `k` is `ff` and `n` otherwise; `onFalse k n` is `U` when `k` is `tt` and `n`
otherwise.

## Ballerina constructs

`Ballerina.lean` follows the grammar of the language specification. Most expression and action productions map to
`op` over their operands in evaluation order. The productions with their own mapping are variable references, `&&`,
`||`, `?:`, `c ? a : b`, `let`, `check`, `trap`, anonymous functions, object constructors and queries, and every
statement. `Ballerina.lean` gives each mapping.

## What the proof assumes

`sound` relates `F` to `G`. That `G` contains every real execution is argued by reading its rules, and rests on:

- The operands of an expression or action are evaluated in the order the mapping lists them, and none is skipped
  except where the mapping says so.
- A condition whose static type is `true` never evaluates to false, and likewise for `false`.
- A variable keeps its value while it is in scope, and a function or worker body still sees every value its
  captured variables had when it was created.
- Each declaration introduces a distinct variable.
- A worker's assignments are not counted for the code that started it, which can only reject more programs.
- A query is modelled as nested loops over its clauses. This is exact when only the last clause can assign to an
  outer variable, as in a query whose clauses hold no nested query action.
- A `break` or `continue` cannot appear in the `do` clause of a query unless it is inside a loop there.

## What is not covered

- Fields of an object in its `init` method, and `final` variables, which need the same method with other sets.
- Default values inside type descriptors, annotations, and the implicit variable a named worker declares.
- That the compiler's analysis in `semantics/internal/cfg` computes `F`.

## Checking the proof

Install Lean with [elan](https://github.com/leanprover/elan); the `lean-toolchain` file selects the version. Then:

```bash
lake build
```

A successful build means every theorem has been checked.
