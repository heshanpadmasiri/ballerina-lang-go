# Definite assignment: F, G and the soundness proof

The Ballerina specification requires a local variable to be definitely assigned at each reference, but gives no
rules for deciding it. This directory defines the rules for every Ballerina construct and proves them sound in
[Lean 4](https://lean-lang.org).

## Definitions

For a Ballerina construct `c`:

- `F c s` is the set of variables definitely assigned at the end of `c`, when the variables in `s` are definitely
  assigned before it.
- `G c x` is the possible sets of variables that have a value at the end of `c` at runtime, when exactly the
  variables in `x` have a value before it.

`C` is the type of constructs. It has one constructor for each production of the expression, action and statement
grammar in the language specification, and it is defined recursively, as the grammar is. `F` and `G` are defined
by recursion on `C`, one equation per construct.

A construct that never reaches its end, such as `break` or `return`, has the universal set as `F` and no set in
`G`. To give the rule for a loop, an `on fail` clause or a `trap`, the same two questions are also answered at
each `break`, `continue`, `fail`, `return` and panic that leaves a construct. In Lean these are `Fx` and `Gx`, and
`F` and `G` are their values at the end of the construct.

## Theorem

```lean
theorem F_sound (c : C V) (s x : VSet V) (h : s ⊆ x) :
    ∀ y, G c x y → ∀ v, v ∈ F c s → v ∈ y
```

For every construct `c`, any variable in the result of `F` is in all the sets of `G`. The proof is by induction on
`c`, so it holds for every construct the grammar can build. It uses no `sorry` and only Lean's three standard
axioms.

`Sound.lean` also proves that the rules agree with these forms:

| Theorem | Statement |
|---|---|
| `F_while` | `F: while s = F: cond s` |
| `F_ifElse` | `F: if-else s = F: cond s \| (F: if-true (F: cond s) & F: if-false (F: cond s))` |
| `F_foreach` | `F: foreach s = F: collection s` |
| `F_sequence` | `F: (a then b) s = F: b (F: a s)` |
| `F_assignment` | `F: (v = e) s = F: e s \| {v}` |
| `F_break`, `G_break` | `F: break s` is the universal set, and `G: break x` has no set |
| `G_sequence` | `G: (a then b) x` is the sets of `G: b y` for each `y` in `G: a x` |
| `G_ifElse` | `G: if-else x` is the sets of `G: if-true y` and `G: if-false y` for each `y` in `G: cond x` |
| `G_while_zero`, `G_while_next` | `G: while x` has the sets for every number of iterations |

## Files

| File | Contents |
|---|---|
| [Basic.lean](DefiniteAssignment/Basic.lean) | Sets of variables, and the operations the rules are written with, each proved sound once. |
| [Constructs.lean](DefiniteAssignment/Constructs.lean) | The constructs `C`, and `F` and `G`. |
| [Sound.lean](DefiniteAssignment/Sound.lean) | `F_sound` and the theorems above. |

## Constructs with a shared rule

Most productions use one of four shared rules.

| Rule | `F` and `G` | Productions |
|---|---|---|
| Unchanged | `F c s = s`, `G c x = [x]` | literals, variable references, `transactional`, `xmlns` and `client` declarations |
| Deferred | `F c s = s`, `G c x = [x]` | anonymous functions, method definitions, named workers, stream queries: the body runs later |
| Wrapper | `F c s = F part s`, `G c x = G part x` | parenthesized expressions, action, call and checking statements, `do`, `lock`, `transaction`, `fork`, a query and its `do` clause |
| Operation | `F c s = F parts s`, `G c x = G parts x`, and it can panic after its parts | every other expression and action that only evaluates its parts in order |

Every other construct has its own equation in `Constructs.lean`.

## Limits

- `F_sound` relates `F` to `G`. That `G` describes what a Ballerina program really does is argued by reading its
  equations; Lean has no model of the Ballerina runtime to check it against.
- The rule for a reference, that the variable must be in the set where the reference appears, is not part of `F`
  or `G`.
- Object fields in an `init` method and `final` variables are not covered.
- It is not proved that the compiler's analysis in `semantics/internal/cfg` computes `F`.

## Checking the proof

Install Lean with [elan](https://github.com/leanprover/elan); the `lean-toolchain` file selects the version. Then:

```bash
lake build
```

A successful build means every theorem has been checked.
