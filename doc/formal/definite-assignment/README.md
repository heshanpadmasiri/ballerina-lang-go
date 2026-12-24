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
| `configurableRef v` | `x` | A `configurable` variable of this module. It has its value before the module initializes, so it is in every starting set, the start of module initialization included. Its default is not checked as an initializer. |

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
a function always has a value. Calling that value later is a function-value call. So the imports-only rule allows
a function reference, and `viaFnRef_checked` shows that `int b; function () g = f; function init() { b = 1; }`
passes. A method reference still has a target and is modelled as code that may read `rd t`.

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
`join_reads_unassigned` show the read. In module init, `viaFromObject_reads_unassigned` shows such a read before
`init` assigns `b`, and the imports-only rule rejects `from` and `join` over an object of this module
(`viaFromObject_not_importsOnly`, `viaJoinObject_not_importsOnly`). Before this change both passed it.

In module init, `viaObject_reads_unassigned` and `viaIter_reads_unassigned` show that an object constructor whose
`init` reads `b`, and `foreach` over an object of this module whose `iterator()` reads `b`, each have a run that
reads `b` before `init` assigns it; the imports-only rule rejects both. Before this change both modules passed the
imports-only rule, because `G` ran no code for either.

## Retry

`retry<T>(args) { body }` builds its retry manager first, as `new T(args)`, which runs the `init` of `T`. After each
attempt that fails it calls the manager's `shouldRetry`, and then runs the body again or fails. Both are
constructs of their own in `retryStmt manager shouldRetry body`, so they are calls with a target like any other:
`newHere` and `methodCallHere` when `T` is a class of this module, the imported ones otherwise. The check checks
`shouldRetry` from the set where an attempt fails.

In module init, `viaRetry_reads_unassigned` shows that `int b; int a = 1; function init() { retry<R> () { b = 1; } }`,
with `R` a class of this module, has a run that reads `b` while `R` is built, and `viaRetry_not_importsOnly` shows
the imports-only rule rejects it. With `R` imported, `viaRetryImported_importsOnly` accepts it. Before this change
`retry` had no construct for its manager, and the imports-only rule accepted the first module.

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

## Match

A `match` is one of two constructs, by whether its clauses cover every value of the matched expression:
`matchExhaustive e clauses` or `matchNonExhaustive e clauses`. For clauses `P₁ => { b₁ } ... Pₙ => { bₙ }` that
have no guard and declare no variable:

```
F (matchExhaustive e clauses) s     =  F b₁ (F e s) ∩ ... ∩ F bₙ (F e s)
F (matchNonExhaustive e clauses) s  =  F e s

G (matchExhaustive e clauses) x     =  the sets of G b₁ y, ..., G bₙ y           for each y in G e x
G (matchNonExhaustive e clauses) x  =  the sets of G b₁ y, ..., G bₙ y, and y    for each y in G e x
```

The `y` in the last line is the run where no clause matches. A `return`, `panic`, `fail`, `break` or `continue` in a
clause leaves both constructs with the clause's set, as it leaves an `if-else`. In the clause list, `matchClause` is
one clause and the clauses after it, and `noClause` is the empty list: `F` is the universal set and `G` has no set,
the intersection and the union of nothing. A clause with a guard contributes the guard then the body, and the
clauses after it can still run.

| Theorem | What it proves |
|---|---|
| `F_exhaustive_bodies`, `G_exhaustive_bodies` | The equations of `matchExhaustive` above. |
| `F_matchNonExhaustive`, `G_nonExhaustive_bodies` | The equations of `matchNonExhaustive` above. `F_matchNonExhaustive` holds for every clause list. |
| `F_matchClause` | `F` of a clause list, with guards and declared variables, is the first clause's set intersected with `F` of the rest, both from the same set. |
| `exhaustive_checked` | `int x; match e { P₁ => { x = 1; } P₂ => { x = 1; } } use(x);` passes when the match is exhaustive. |
| `nonExhaustive_x` | With the rule for a non-exhaustive match, `x` is not in the set after it. |
| `nonExhaustive_reads_unassigned`, `nonExhaustive_not_checked` | With a non-exhaustive match, the program has a run that reads `x` with no value, and the check rejects it. |
| `exhaustiveRule_unsound` | The rule for an exhaustive match is unsound for a non-exhaustive one. |
| `guarded_reads_unassigned`, `guarded_not_checked` | `P₁ if g => { }` before those two clauses has a run that reads `x` with no value, and the check rejects it. |
| `viaMatch_checked` | In module init, a match whose clauses assign the module variable, with a `_` clause that panics, passes. The corpus test `init-panic-match-module-var-v.bal` has this shape. |

Before this change there was one construct, and its clause list ended in an empty list that passed on the set before
the clauses. So `F` always had the path where no clause matches, and the check rejected the first program and the
module, both of which are safe.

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
| `F_matchExhaustive`, `G_matchExhaustive` | `F: match s = F: clauses (F: e s)`, and `G` likewise, for an exhaustive match |
| `F_matchNonExhaustive`, `G_matchNonExhaustive` | `F: match s = F: e s`, and `G: match x` is the sets of `G: clauses y` and `y` for each `y` in `G: e x`, for a non-exhaustive match |
| `G_while_zero`, `G_while_next` | `G: while x` has the sets for every number of iterations |

## Module initialization

`Init.lean` covers module initialization: the module's variable initializers, in the order of the declarations,
followed by its `init` function. Class initialization is in `Class.lean`, below.

`F` and `G` are those above. The module runs as a construct: each initializer as an assignment of its variable,
then the `init` body. The difference from a function body is the starting set, `initStart κ`: only the variables
of other modules and this module's configurable variables, by the declaration table, so no other variable of this
module has a value at the start, whether or not a declaration lists it. `configurable_checked` accepts
`int a = c;` with `c` configurable; `configurable_rejected_by_old_start` shows that the start set without
configurables rejects it. `init` must assign every variable of the module, `moduleVars κ`, on every path, and code
of this module may run only where every one has a value.

| Theorem | Statement |
|---|---|
| `init_no_unassigned_read` | If the module passes `CheckedInit`, no execution of its initializers and `init` reads a variable that has no value. |
| `init_assigns_all` | When `init` completes or returns, every module variable has a value. |
| `kindMiss_not_checked` | `int a = c;` is rejected when `c` is a module variable, though no declaration lists it: the kinds decide the starting set. |
| `body_safe_after_init` | A function body checked with the module variables in its starting set reads no variable that has no value after initialization. |
| `checked_of_importsOnly` | Where no code of this module runs or is referred to, the check that takes such code to read nothing is the real check. |
| `importsOnly_sound` | The imports-only rule gives no unassigned read and every module variable assigned, for every declaration table. Its proof uses the rule, through `checked_of_importsOnly`. |
| `ignoring_here_unsound` | A check that takes code of this module to read nothing accepts `int a = f();` and `R a = {};`, and each has a run that reads `b` with no value. |
| `weakInit_unsound` | The weak rule, which counts every variable with an initializer as assigned, accepts a module that reads `b` with no value. |

The imports-only rule: no call, method call, method reference, `start`, `new` or client action has a
target in this module, no call goes through a function value, and a record is of an imported type or gives every
field. Under it, the module passes the
check that takes code of this module to read nothing.

| Module | Weak rule | Ignoring this module's code | Real check | Imports-only | At runtime |
|---|---|---|---|---|---|
| `int b; int a = b; function init() { b = 1; }` | accepts | | rejects | rejects | reads `b` with no value |
| `int b; int a = f(); function init() { b = 1; }`, `f` of this module | accepts | accepts | rejects | rejects | a run of `f` reads `b` |
| `int b; type R record {\| int x = b; \|}; R a = {}; function init() { b = 1; }` | | accepts | rejects | rejects | a run of the default reads `b` |
| `int b; R a = {x: 1}; function init() { b = 1; }` | | | accepts | accepts | |
| `int b; int a = m:f(); function init() { b = 1; }`, `m:f` imported | | | accepts | accepts | |
| `int b; int a = m:pick()(); function init() { b = 1; }`, a call through a function value | | accepts | rejects | rejects | a run of the value's function reads `b` |

## Two stages and the order of the initializers

The initializers run in an order the compiler picks: any order in which each comes after every initialized
variable that its expression reads directly, outside a body that runs later (`ValidOrder`). An order always
exists, since a cycle is rejected before this analysis. `twoStage_sound` holds for every valid order.

`TwoStage` checks module initialization in two stages. Stage one checks each initializer from the variables of
other modules and the initialized variables it reads directly. Stage two checks `init` as a function body that
starts from the variables of other modules and the module variables that have an initializer, and requires every
module variable to be assigned when `init` completes or returns.

| Theorem | Statement |
|---|---|
| `writtenOrder_unsound` | The check in written order accepts `int a = 1; var g = function () { return a; };`, and in the valid order with `g` first a run reads `a` with no value. |
| `twoStage_sound` | Under `TwoStage`, for every valid order, no unassigned read, and every module variable assigned at the end. |
| `orderMod_not_twoStage` | `TwoStage` rejects that module. |
| `asLocals_checked` | Declaring the variables without an initializer as locals of `init` gives the same check of reads. |
| `asLocals_drops` | But a local leaves its scope when `init` ends, so `F` at init's exits never has it: that each is assigned there has to be required of the body itself. |

## Class initialization

`Class.lean` covers building an object: the field initializers, as `self.x = e`, then the call of `init`, which
binds its parameters for its body. The field initializers run before `init` is called, so they start from
`fieldStart`: every variable that is neither local nor a field, with no parameter of `init` and no field. `init`
must assign every field, `fieldVars κ`, where it completes or returns. Code of this module may read fields, so the
imports-only rule for class init forbids calls, method calls (`self.m()` among them), method references, `new`,
`start`, client actions and records with defaults that target this module, and calls through a function value.

A field initializer may read other fields, so the initializers may run in any order that puts each one after the
fields it reads directly. The two-stage rule, `TwoStageClass`, checks each initializer from `fieldStart` plus the
initialized fields it reads directly, and the call of `init` from `fieldStart` plus every initialized field.
`twoStageClass_sound` proves it for every such order.

| Theorem | What it proves |
|---|---|
| `paramRead_reads_unassigned`, `paramRead_not_checked`, `paramRead_not_twoStage` | `int x = p;` with `p` a parameter of `init` reads `p` with no value, and both checks reject it. Before this change the check started the initializers with the parameters of `init` and accepted it. |
| `classWrittenOrder_unsound` | `int x = 1; function () f = function () { _ = self.x; };` passes the check in written order, but initializing `f` first is also valid and reads `self.x` with no value. |
| `orderClass_not_twoStage` | The two-stage rule rejects it. |
| `twoStageClass_sound` | The two-stage rule gives no unassigned read and every field assigned, for every valid order. |
| `readFirst_passes_from_method_start` | `self.y = self.x; self.x = 1;` passes when `init` is checked from a method's starting set, which has every field. |
| `readFirst_reads_unassigned`, `readFirst_not_checked` | It reads `self.x` with no value, and the check from `fieldStart` rejects it. |
| `callsMethod_passes_ignoring_here` | `self.x = 1; self.m(); self.y = 1;` passes the check that takes this module's code to read nothing. |
| `callsMethod_reads_unassigned`, `callsMethod_not_importsOnly` | `self.m()` has a run that reads `self.y` with no value, and the imports-only rule rejects it. |
| `callsImported_importsOnly` | With a method of an imported object instead, the rule accepts it. |
| `importsOnlyClass_sound` | The imports-only rule gives no unassigned read and every field assigned. Its proof uses the rule. |
| `method_safe_after_init` | A method body checked from a method's starting set is safe after `init`. |

## Parameter defaults

`Defaults.lean` checks a function's parameter defaults with its body. The parameters run in order: one without a
default is assigned by the caller, and one with a default is assigned by the caller or by the default, as the two
branches of an `if-else`. So a default can read the parameters before it and not those after it
(`later_not_checked`). `fn_no_unassigned_read` proves that no call reads an unassigned variable. The file also
states a rule for record field defaults, `RecordDefaultOk`, as a proposal only: the default calls only what
imported modules define, and passes the check that takes code of this module to read nothing. `recordDefault_safe`
proves it safe and uses the restriction; `recordDefault_needs_importsOnly` shows that without it the default `f()`,
with `f` of this module, passes that check and reads a module variable with no value.

## Files

| File | Contents |
|---|---|
| [Basic.lean](DefiniteAssignment/Basic.lean) | Sets of variables, and the operations the rules are written with, each proved sound once. |
| [Constructs.lean](DefiniteAssignment/Constructs.lean) | The constructs `C`, and `F` and `G`. |
| [Sound.lean](DefiniteAssignment/Sound.lean) | `F_sound` and the theorems above. |
| [References.lean](DefiniteAssignment/References.lean) | `Checked`, `ReadsUnassigned` and `no_unassigned_read`. |
| [Match.lean](DefiniteAssignment/Match.lean) | Examples for the two match constructs, and the exhaustive rule on a non-exhaustive match, proved unsound. |
| [Mutation.lean](DefiniteAssignment/Mutation.lean) | The relaxed `if-else` rule, proved unsound. |
| [Init.lean](DefiniteAssignment/Init.lean) | Module initialization, the imports-only rule, and the weak rule and the check that ignores this module's code, proved unsound. |
| [Defaults.lean](DefiniteAssignment/Defaults.lean) | Parameter defaults, run in order with the body. |
| [Class.lean](DefiniteAssignment/Class.lean) | Class initialization and its imports-only rule. |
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

`mutation_test.py` makes one rule wrong in a temporary copy of the project and runs the build. It covers 58
wrong rules, in `if-else`, conditions, declarations, both match constructs, `while`, `foreach`, `trap`, scope exit, each kind of reference, compound
assignment, calls, module initialization, record defaults, the imports-only rule and parameter defaults, and the
build rejects all of them. Dropping a restriction from the imports-only rule breaks `importsOnly_sound` or
`checked_of_importsOnly` itself. A failed build shows that the proof does not go through for the
wrong rule; it is weaker evidence than the counterexample in `Mutation.lean`.

```bash
python3 mutation_test.py
```

## Limits

- The theorems relate `F` and the check to `G`. That `G` describes what a Ballerina program really does is argued
  by reading its equations; Lean has no model of the Ballerina runtime to check it against.
- That variables of other modules have a value before a module initializes is taken as given. That a module's
  variables have one before a function body runs follows from `CheckedInit`, by `body_safe_after_init`, and that
  fields have one before a method runs follows from `CheckedClass`, by `method_safe_after_init`. `final` variables
  are treated as ordinary variables. Configurable variables are not modelled yet.
- During module initialization the imports-only rule forbids `new` of a class of this module and an
  `object-constructor-expr`, so no `init` of this module's classes runs then.
- That one clause of a `matchExhaustive` always runs is taken from the type checker, which sets `IsExhaustive` on the
  match statement. Lean has no patterns or types, so it does not check it.
- In `matchNonExhaustive`, the run where no clause matches has the set after the matched expression, whatever guards
  ran before. A guard is an expression, and no expression assigns a variable that is declared outside it.
- The construct used for a reference or a call, and the declaration table, are taken to agree with the program.
- A variable is identified by its declaration, so a local variable is never the same variable as a module
  variable. It is not proved that a reference to a variable in the starting set always passes the check.
- It is not proved that the compiler's analysis in `semantics/internal/cfg` computes `F`.

## Checking the proof

Install Lean with [elan](https://github.com/leanprover/elan); the `lean-toolchain` file selects the version. Then:

```bash
lake build
```

A successful build means every theorem has been checked.
