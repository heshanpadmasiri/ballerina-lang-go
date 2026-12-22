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

## References

A variable reference reads a variable. It assigns nothing, so `F c s = s` and `G c x = [x]`. `G` also records
the read when the variable has no value: that is an unassigned read, and nothing catches it.

There are four kinds of reference, each its own construct, by where the variable is declared. Assignments and
compound assignments are split the same way.

| Construct | Reference | Where its value comes from |
|---|---|---|
| `localRef v` | `x` | Declared by a construct that encloses the reference. The declaration removes it from the set; an initializer or an assignment (`localAssign`) adds it. |
| `moduleRef v` | `x` | A variable of this module. In a function body it is in the starting set; in module initialization it is not. `moduleAssign` assigns it. |
| `fieldRef v` | `self.x` | A field of the object a method runs on, in the starting set of a method. `fieldAssign` assigns it. |
| `externalRef v` | `m:x` | A variable of another module, initialized before this one, so in every starting set. |
| `configurableRef v` | `x` | A `configurable` variable of this module. Its value is supplied before the module initializes, so it is in every starting set; its default is not checked as an initializer. |

A declaration table `κ : V → VarKind` gives the kind of every variable. It decides the starting sets
(`bodyStart`, and `initStart` in module initialization) and what code may read at a call (`rdOf κ`): code of this
module may read every variable that is not local, imported code only other modules' variables.

A read assigns nothing whatever its kind, so `F` and `G` treat the four alike; each has its own equation in the
check, so a wrong rule for one kind can be written and is caught.
A field access on anything other than `self` is not a variable reference: it is an operation on a value.

A function call, a method call, a method reference, a `start`, a `new` and a client action say where
their target is defined: in this module (`here`) or in an imported one (`imported`). A call through a
function value is its own kind, `functionValueCallExpr`, whose target is `unknown`: the function it runs is not
known where it is called. `G` does not run the target's
body. It models the call as code that may read any one variable of `rdOf κ t`, where `t` is where the target is
defined, the same way a read is modelled: for each such variable that has no value, there is a run that reads it.
`G` takes the declaration table `κ`, not a free parameter, so what code may read at runtime is fixed by the
declarations. The check requires every variable of `rdOf κ t` to be in the set where the call runs. For a function
body, `rdOf κ .here` is every variable that is not local and `rdOf κ .imported` is other modules' variables, so the
requirement holds.

A `mapping-constructor-expr` that builds a record is `recordConstructorExpr k`, with three kinds: a record type of
an imported module, a record type of this module that leaves out fields with a default, and a record type of this
module with every field given. The first runs code of an imported module, the second runs code of this module,
the defaults, and both are modelled as a call is. The third runs no code.

A function reference, `functionReferenceHere` or `functionReferenceImported`, runs no code and reads nothing:
a function always has a value. Calling that value later is a function-value call.

`Checked c s` is the rule the compiler enforces: every reference in `c` is at a point where the variable is in the
set `F` gives for that point. It is defined by recursion on `c`. A body that runs later (an anonymous function, a
method, a worker) is checked from the set where it appears, with its parameters added. `v += e` reads `v`, so it
is checked like a reference.

## Declarations

`int v;` takes away any value `v` had: in a loop the declaration runs again on each iteration, while `v` still holds
the previous iteration's value. `redeclared_reads_unassigned` proves that `int v; use(v);` reads `v` with no value
even where `v` had one, and `redeclared_not_checked` that the check rejects it. Before these examples, a `G` that kept
the old value at a declaration passed every theorem once two proof steps were reworded, so nothing tested the rule.

## Objects

An `object-constructor-expr` runs code of this module: its field initializers are its parts, and building the
object runs its `init`, so it is code with target `here`. `foreach` over an iterable object calls the object's
`iterator()` method and then the iterator's `next()` before each iteration. It is a construct of its own for where
the object's class is defined, `foreachObjectHere` or `foreachObjectImported`, and both calls are modelled as code
that may read `rdOf κ t`. `iter_reads_unassigned` shows that `foreach` over an object of this module has a run that
reads a module variable with no value, and `iter_not_checked` that the check rejects it.
`from` and `join` clauses over an iterable object are modelled the same way, as `fromObjectHere`,
`fromObjectImported`, `joinObjectHere` and `joinObjectImported`; `from_reads_unassigned` and
`join_reads_unassigned` show the read.

## Retry

`retry<T>(args) { body }` builds its retry manager first, as `new T(args)`, which runs the `init` of `T`. After each
attempt that fails it calls the manager's `shouldRetry`, and then runs the body again or fails. Both are
constructs of their own in `retryStmt manager shouldRetry body`, so they are calls with a target like any other:
`newHere` and `methodCallHere` when `T` is a class of this module, the imported ones otherwise. The check checks
`shouldRetry` from the set where an attempt fails.

## Conditions

`if` and `while` carry no tag. Which branches `G` runs is read from the condition's construct, by `runCond`: the
literal `true` always evaluates to true, the literal `false` to false, and any other construct can evaluate to
either, so `G` joins both branches. `F` and the check use `condOf`, what the compiler knows from the condition's
static type, and `condOf_eq_runCond` proves the two agree.

| Theorem | What it proves |
|---|---|
| `literal_cond_reads` | `if 1 { } else { use(v); }` has a run that takes the else branch and reads `v` with no value. |
| `literal_cond_not_checked` | So the check rejects it. |
| `true_cond_checked` | `if true { } else { use(v); }` passes: the else branch never runs. |

Before this change `if` carried a tag that both `F` and `G` trusted, so the same condition tagged "always true"
was proved safe while tagged "true or false" it read `v` with no value.

## Theorems

```lean
theorem F_sound (c : C V) (s x : VSet V) (h : s ⊆ x) :
    ∀ y, G κ c x y → ∀ v, v ∈ F c s → v ∈ y

theorem no_unassigned_read (c : C V) (s x : VSet V) (h : s ⊆ x) (hc : Checked (rdOf κ) c s) :
    ¬ ReadsUnassigned κ c x
```

- `F_sound`: for every construct `c` and every declaration table `κ`, any variable in the result of `F` is in all
  the sets of `G`.
- `no_unassigned_read`: if `c` passes the check starting from `s`, and every variable in `s` has a value when `c`
  starts, then no execution of `c` reads a variable that has no value. For a function body, `s` holds its
  parameters, the module variables, the fields of `self` in a method, and the variables of other modules.

`ignoring_calls_unsound` shows that the requirement on calls is needed: the check that takes every call to read
nothing accepts `f()` from a set where a variable that `f` may read has no value, and `G` has a run that reads it.

Before this change `G` and the check shared a free parameter `rd` for what code may read, so `no_unassigned_read`
taken at an `rd` that gives nothing certified `f()` from a set where the module's variable has no value. Now `G`
reads it from the declaration table, and the check must use `rdOf κ` for the theorem to apply.

Both proofs are by induction on `c`, so they hold for every construct the grammar can build. They use no `sorry`
and only Lean's three standard axioms.

`Sound.lean` also proves that the rules agree with these forms:

| Theorem | Statement |
|---|---|
| `F_while` | `F: while s = F: cond s`, for a condition that can be true or false |
| `F_ifElse` | `F: if-else s = F: cond s \| (F: if-true (F: cond s) & F: if-false (F: cond s))`, for such a condition |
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
| [References.lean](DefiniteAssignment/References.lean) | `Checked`, `ReadsUnassigned` and `no_unassigned_read`. |
| [Mutation.lean](DefiniteAssignment/Mutation.lean) | The relaxed `if-else` rule, proved unsound. |
| [mutation_test.py](mutation_test.py) | Makes each rule wrong in turn and expects the build to fail. |

## Constructs with a shared rule

Most productions use one of four shared rules.

| Rule | `F` and `G` | Productions |
|---|---|---|
| Unchanged | `F c s = s`, `G c x = [x]` | literals, `transactional`, `xmlns` and `client` declarations |
| Deferred | `F c s = s`, `G c x = [x]` | anonymous functions, method definitions, named workers, stream queries: the body runs later, from a set that has at least `x` and its parameters |
| Wrapper | `F c s = F part s`, `G c x = G part x` | parenthesized expressions, action, call and checking statements, `do`, `lock`, `transaction`, `fork`, a query and its `do` clause |
| Operation | `F c s = F parts s`, `G c x = G parts x`, and it can panic after its parts | every other expression and action that only evaluates its parts in order |

Every other construct has its own equation in `Constructs.lean`.

## Mutation test

To show the theorems are not empty, a rule is made wrong and the proof must fail.

`Mutation.lean` relaxes the `if-else` rule so that a variable counts as assigned if either branch assigns it, and
proves this about the program `int v; if cond { v = 1; } else { } use(v);`:

| Theorem | Statement |
|---|---|
| `relaxedIfElse_unsound` | There is an execution where the relaxed rule gives a variable that has no value at the end of the `if-else`. |
| `relaxed_says_v_assigned` | The relaxed rule says `v` is assigned after the `if-else`, so it would accept `use(v)`. |
| `program_reads_unassigned` | The program reads `v` when it has no value. |
| `program_not_checked` | The real check rejects the program. |
| `fixedProgram_checked` | With `v = 1` on every path, the real check accepts it. |

`mutation_test.py` makes one rule wrong in a temporary copy of the project and runs the build. It covers twenty-four
wrong rules, in `if-else`, conditions, declarations, `while`, `foreach`, `trap`, scope exit, each kind of reference, compound
assignment and calls, and the build rejects all of them. A failed build shows that the proof does not go through for the
wrong rule; it is weaker evidence than the counterexample in `Mutation.lean`.

```bash
python3 mutation_test.py
```

## Limits

- The theorems relate `F` and the check to `G`. That `G` describes what a Ballerina program really does is argued
  by reading its equations; Lean has no model of the Ballerina runtime to check it against.
- That module variables, object fields and variables of other modules have a value before a function body runs is
  taken as given. The rules for module initialization, for an `init` method assigning fields, and for `final`
  variables are not covered.
- A variable is identified by its declaration, so a local variable is never the same variable as a module
  variable. It is not proved that a reference to a variable in the starting set always passes the check.
- It is not proved that the compiler's analysis in `semantics/internal/cfg` computes `F`.

## Checking the proof

Install Lean with [elan](https://github.com/leanprover/elan); the `lean-toolchain` file selects the version. Then:

```bash
lake build
```

A successful build means every theorem has been checked.
