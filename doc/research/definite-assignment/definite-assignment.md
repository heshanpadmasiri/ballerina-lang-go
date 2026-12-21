# Definite assignment: definition, rules and proof

This document defines what definite assignment means for Ballerina, states the rules the stage 8 analysis has to
enforce, and proves that a program the analysis accepts never reads a variable that has no value. It covers local
variables, module variables and object fields.

## Summary

- **Definition.** The property is stated on executions: a run *goes wrong* when it reads a variable that holds no
  value. The definition says what each construct does when it runs. It contains no clause such as "assigned in both
  branches".
- **Rules.** The analysis accepts a program when it finds a set of variables for every program point that satisfies
  seven local rules ([section 4](#4-rules)). No rule mentions a language construct.
- **Theorem.** If the rules hold, no run goes wrong ([section 5](#5-theorem-and-proof)). The proof covers loops,
  closures that are called later, workers that run concurrently, functions called while a module is initializing, and
  objects that are still being initialized.
- **Algorithm.** One forward pass over the control graph produces the sets. [Section 6](#6-the-algorithm) proves that
  whatever this pass accepts satisfies the rules, so the theorem is about the algorithm and not about a separate
  rule book.
- **Current analyzer.** For local variables it enforces the rules, apart from shortcuts that are harmless today.
  For module variables and object fields it does not: nine programs in
  [`counterexamples/`](counterexamples) are accepted today and read a variable that has no value. Four of them crash
  the interpreter with a Go panic ([section 8](#8-the-current-analyzer-against-the-rules)).
- **What is not proved.** That the control graphs in [section 3](#3-definition) describe what Ballerina programs do.
  Ballerina has no formal semantics, so that part is a table to review against the specification, one row per
  construct. That the Go code implements section 6 is also a matter of review and tests.

## 1. How others do it

| Work | What it contains | Proof |
| --- | --- | --- |
| Java Language Specification, chapter 16 | Rules of the form "V is definitely assigned after S iff …" for every statement and expression | None. The chapter states rules only |
| Nipkow and Klein, *Concrete Semantics* §10.1 (Isabelle `HOL-IMP`, `Def_Init*.thy`) | A language with assignment, sequence, `if`, `while`. Five rules `D A c A'`: "from set `A`, command `c` yields set `A'`" | Machine-checked. The soundness proof is about 25 lines |
| Schirmer, Java definite assignment (Isabelle `HOL-Bali`, `DefiniteAssignment*.thy`) | The Java rules for a large Java subset, with separate sets for normal completion and for each `break` target | Machine-checked. 4,362 lines of proof |

The Isabelle sources were read for this document. `docs.oracle.com` is not reachable from the session that wrote it,
so the statement about the Java specification rests on the Isabelle sources, which formalise that chapter, and on
memory.

Four things carry over.

1. **The definition lives in the execution semantics.** Both proofs use a semantics in which the state records which
   variables hold a value, and reading one that does not is an error state. In that semantics `if` has two rules,
   one per branch, and a run uses exactly one of them. Intersection appears only in the analysis. This separation is
   what keeps the theorem from being a restatement of the rules.
2. **The proof is one invariant.** "The set the analysis computed is a subset of the variables that really hold a
   value", shown by induction on the execution.
3. **One fact does the work for loops: a variable that holds a value keeps holding one.** It is lemma `D_incr` in
   the first proof and `dom_locals_eval_mono` in the second.
4. **Neither proves a control-flow-graph algorithm, and neither covers closures or initialization order.** Their
   analysis is a recursive function over the syntax, so the rules and the algorithm are the same thing. Ours is a
   pass over a graph, which is why section 6 exists. Closures, module initialization and object initialization are
   where our analyzer is wrong today, and no published proof was found to copy for them.

## 2. Shape of the argument

The starting point is the proposed framing: every variable that can be referenced is in exactly one of two sets, and
a statement or expression is an operation on those sets that also yields the set of variables it references.

- **`U`**: declared, no value yet (the proposal's `v_init`).
- **`A`**: assigned (the proposal's `v_assigned`).

That framing is kept, with one restriction that removes the circularity problem.

**Only atomic actions are operations on `(U, A)`.** Four of them touch the sets: declare, assign, reference, and
"declare and assign at once". An `if`, a `while` or a `match` is not an operation on the sets. Its definition is which atomic
actions can follow which, written as a small graph. The definition of `if c {s} else {t}` is: after `c`, exactly one
of `s` and `t` runs. That is two edges and no set.

The rules in section 4 then constrain a set per program point along every edge. They do not mention `if` either.
"Assigned after an `if`/`else` only when assigned after both branches" is a consequence of an edge rule applied to
the two edges that enter the point after the statement ([section 6.3](#63-what-the-rules-amount-to-per-construct)).
It is neither a definition nor a rule.

| Layer | Content | Kind of evidence |
| --- | --- | --- |
| Definition (section 3) | What each construct does at run time, as atomic actions and edges | Review against the specification. Cannot be proved |
| Rules (section 4) | Seven constraints on a set per program point | Chosen |
| Theorem (section 5) | Rules ⇒ no run reads an unassigned variable | Proved here |
| Algorithm (section 6) | One pass accepts ⇒ rules hold | Proved here |
| Go code | Implements section 6 | Review and tests |

The proof is not vacuous: it cannot be carried out for the current analyzer at exactly the places where the current
analyzer accepts wrong programs (section 8).

## 3. Definition

### 3.1 Variables, instances and the two sets

A **variable** is one of:

- a local variable or parameter of a body;
- a module variable;
- a field of the object under construction, written `self.f`.

An **instance** is the storage that one execution of a declaration creates. A local declared in a loop body gets a new
instance on every iteration. A closure keeps the instances that existed when it was created: "the captured reference
will refer to the same storage as the original reference" (specification, anonymous function expressions). A module
variable has one instance per program run. A field has one instance per object.

The state of a run contains the set **`Asg`** of instances that have been assigned. An **activation** is one execution
of a body. It has an environment `ρ` that maps each variable in scope to an instance. For an activation:

    A = { x | ρ(x) ∈ Asg }        U = { x | ρ(x) ∉ Asg }

Every variable in scope is in exactly one of the two.

### 3.2 Atomic actions

| Action | Meaning | `U` after | `A` after | Referenced |
| --- | --- | --- | --- | --- |
| `decl x` | `x` gets a new instance without a value | `U ∪ {x}` | `A − {x}` | |
| `asg x` | a value is stored in `x` | `U − {x}` | `A ∪ {x}` | |
| `bind x` | `decl x` then `asg x` in one step: parameters, loop variables, variables bound by a pattern or a query clause | `U − {x}` | `A ∪ {x}` | |
| `ref x` | the value of `x` is read | `U` | `A` | `{x}` |
| `get f` | field `f` of an object the activation holds is read, other than as a tracked `self.f` (section 4) | `U` | `A` | that field |
| `mk β` | a closure with body `β` is created, or a worker with body `β` is started. It receives a copy of `ρ` | `U` | `A` | |
| `use n` | a module-level entity `n` is mentioned: a function is called or taken as a value, a class is instantiated, a type with default values is used | `U` | `A` | |
| `esc` | `self` is used other than as the base of `self.f` | `U` | `A` | |
| `τ` | anything else | `U` | `A` | |

**The property.** A run **goes wrong** when it reads an instance that is not in `Asg`: it performs `ref x` while
`x ∈ U`, or `get f` on a field instance that is not assigned. A program has the definite assignment property when
none of its runs goes wrong.

**Fact M (monotonicity).** No action removes an instance from `Asg`. `decl x` makes `x` point at a new instance; the
old instance stays assigned. So for an activation whose `ρ(x)` does not change, `x` only ever moves from `U` to `A`.
This also holds when the store is performed by a different activation: a closure, a worker or a called function.

### 3.3 Bodies

A **body** is a unit that is executed as one activation.

| Body | Starts with |
| --- | --- |
| Function, method or resource method body | `bind` of each parameter |
| Anonymous function body, named worker body | the environment copied at `mk`, then `bind` of each parameter |
| Deferred expression: parameter default, record field default | the environment copied at `mk` when it is created inside a body; the earlier parameters bound |
| **Module-init body** of module `M`: the module variable initializers `g = e` and the construction of each declared service, in the order the generated code runs them, followed by the body of `init` | nothing assigned |
| **Object-init body** of class `C`: the field initializers `self.f = e` in order, followed by the body of the `init` method | `bind` of each parameter of `init`; no field assigned |

A body has an entry point and three exits: `ret` (normal return), `err` (return of an error, or a failed `check` with
no handler) and `panic`. A body together with the bodies it creates through `mk`, and theirs, is a **family**.

### 3.4 Control graph of statements

Each statement contributes points and edges. `p –a→ q` means: from point `p`, action `a` can be performed, and
control is then at `q`. `in` is the point before the statement and `out` the point after it. `⟦e⟧` stands for the
edges of expression `e` (section 3.5). `brk` and `cont` are the exit and head of the innermost enclosing loop.
`fail` is the handler entry of the innermost enclosing `on fail` in the same body, or `err` when there is none.

| Statement | Specification | Edges |
| --- | --- | --- |
| `T x = e;` | 7.11 | `in –decl x→ · ⟦T⟧ ⟦e⟧ · –asg x→ out` |
| `T x;` | 7.11 | `in –decl x→ · ⟦T⟧ out` |
| `x = e;` | 7.15.2 | `in ⟦e⟧ · –asg x→ out` |
| `_ = e;` | 7.15.4 | `in ⟦e⟧ out` |
| `L.f = e;` `L[k] = e;` | 7.15.1 | `in ⟦L⟧ ⟦k⟧ ⟦e⟧ out`. The variable at the root of `L` is read, not assigned. Exception: `self.f = e;` in an object-init family is `in ⟦e⟧ · –asg self.f→ out` |
| `x op= e;` | 7.15.3 | `in –ref x→ · ⟦e⟧ · –asg x→ out` |
| `e;` | 7.16–7.18 | `in ⟦e⟧ out`. No edge reaches `out` when `e` is `check` or `checkpanic` applied to an operand whose static type is a subtype of `error` |
| `{ s₁ … sₙ }`, `lock { … }` | 7.4.2, 7.23 | the statements in sequence |
| `if e B₁ else B₂` | 7.19 | `in ⟦e⟧ c`; `c ⟦B₁⟧ out`; `c ⟦B₂⟧ out` (`c –τ→ out` without `else`). The edge into `B₁` is absent when the static type of `e` is `false`, the edge into `B₂` or to `out` when it is `true` |
| `while e B` | 7.22.2 | `in –τ→ h`; `h ⟦e⟧ c`; `c ⟦B⟧ b`; `b –τ→ h`; `c –τ→ out`. The same two edges are absent for a constant condition. Inside `B`: `brk = out`, `cont = h` |
| `foreach T v in e B` | 7.22.1 | `in ⟦e⟧ h`; `h –bind v→ · ⟦B⟧ b`; `b –τ→ h`; `h –τ→ out`. Inside `B`: `brk = out`, `cont = h` |
| `break;` | 7.22.4 | `in –τ→ brk`. No edge to `out` |
| `continue;` | 7.22.3 | `in –τ→ cont`. No edge to `out` |
| `return e;` | 7.27 | `in ⟦e⟧ ·`, then `–τ→ ret` when the static type of `e` is not a subtype of `error`, and `–τ→ err` when it intersects `error` |
| `panic e;` | 7.26 | `in ⟦e⟧ · –τ→ panic` |
| end of a block function body; body `=> e` | 7.3, 7.3.3 | `–τ→ ret`; `in ⟦e⟧ ·` then as `return e;` |
| `match e { P₁ if g₁ => B₁ … }` | 7.21 | `in ⟦e⟧ m`; for each clause `k`: `m ⟦g₁⟧ … ⟦gₖ⟧ · ⟦Bₖ⟧ out`, with `bind` of the variables of `Pₖ` before `gₖ`; when the match is not exhaustive: `m ⟦g₁⟧ … ⟦gₙ⟧ out` |
| `do B on fail T v H` (also `on fail` on a loop) | 7.20, 7.24.2 | `in ⟦B⟧ out` with `fail = f` inside `B`; `f –bind v→ · ⟦H⟧ out` |
| `fail e;` | 7.24.1 | `in ⟦e⟧ · –τ→ fail`. No edge to `out` |
| `worker w { … }` | 7.3.2 | `in –mk w→ out` |

`do`/`on fail` and `fail` are in the table because the AST has nodes for them (`BLangDo`, `BLangOnFailClause`). The
compiler rejects them today before the analysis runs.

### 3.5 Expressions

**Claim E.** Evaluating an expression or action of any kind performs only the following.

- `ref x` for variable references that occur in it, and `get f` for field accesses.
- `bind y` for variables the expression declares itself and that are in scope only inside it: the variables of query
  `from`, `join`, `let` and `group by` clauses.
- `mk β` for each anonymous function in it, and for each deferred expression in a type descriptor it evaluates.
- `use n`, `esc`, `τ`.
- It can leave the body through `panic`, or through `fail` at a `check`.

It never performs `asg x` or `decl x` for a variable declared outside itself. Its sub-expressions can be skipped
(`&&`, `||`, `?:`, `?.`), repeated (query clauses) or abandoned (`trap`, a panic), in any order.

Assignment is a statement in Ballerina. This is why the "assigned when true / assigned when false" pairs that the
Java rules need for conditions are not needed here.

So `⟦e⟧` between `p` and `q` is: any sequence of the actions above, over points of its own, ending at `q` or at an
exit. Section 5 uses only this much, which is why the order of evaluation inside an expression does not have to be
modelled.

One construct breaks Claim E and has to be expanded as a loop when it is supported: the `do` clause of a query
action (`BLangDoClause`), whose block contains statements. Its edges are those of `foreach`.

### 3.6 Runs

A **run** is a sequence of steps. In one step, one activation follows one edge from its current point and performs
the action of that edge. In addition:

- After a `mk β` step, an activation of `β` can start at any later time, any number of times, with the environment
  copied at that step. This covers calling a closure, starting a worker and evaluating a default value.
- An activation of a function or method body can start at any time, subject to the two restrictions below.
- Steps of different activations interleave in any order.

This allows more runs than a real scheduler and a real call structure do. A property of all these runs holds for
all real runs.

**Module window.** Module initialization of `M` (specification 8.2) is one activation of the module-init body of `M`,
started after every module that `M` imports has finished its own. The **window** of `M` lasts from that start until
the activation reaches `ret`. Let `Bodies(n)` be the bodies an entity `n` consists of: for a function, its body, its
parameter defaults and every body nested in them; for a class or service, its field initializers, `init` and every
method; for a type definition, its default values.

> **Assumption W.** Before the window of `M` ends, an activation of a body of `M` outside the module-init family
> starts only if the body is in `Bodies(n)` for an entity `n` that an already executed `use n` step mentioned, or is
> reachable from such an `n` through mentions. Code of other modules that refers to a module variable of `M` does
> not run before the window of `M` ends.

The second sentence follows from the import order: a module that can name `M`'s variables imports `M`, so it is
initialized later, and nothing can call into it earlier.

**Object window.** Evaluating `new C(…)` or an object constructor creates an object with one unassigned instance per
field and starts an activation of the object-init body with `self` bound to the object. The creator receives the
object only when that activation reaches `ret`.

> **Assumption O.** Until the object-init activation performs an `esc` step or reaches `ret`, the object is held only
> by that activation and by activations of its family.

## 4. Rules

A **labelling** gives every point `p` of every body a set `S(p)` of variables: the ones the analysis claims are in
`A` whenever control is at `p`. A point is **live** when it can be reached from the entry of its body along edges.

Which variables a body **tracks**:

- its local variables and parameters, always;
- the module variables of `M`, when the body is in the module-init family of `M`;
- the fields `self.f` of `C`, when the body is in the object-init family of `C`.

`post` is the effect of an action on a set: `post(asg x, S) = post(bind x, S) = S ∪ {x}`, `post(decl x, S) = S − {x}`,
and `post(a, S) = S` for every other action. For an entity `n` of module `M`:

    Need(n) = the module variables of M that a body in Bodies(n) references
              ∪ Need(n′) for every entity n′ of M that a body in Bodies(n) mentions

(the least sets that satisfy this; recursion is allowed).

| Rule | Applies to | Requirement |
| --- | --- | --- |
| **R1 entry** | every body | `S(entry) = ∅`, except for a body `β` created at an edge `p –mk β→ q`: `S_β(entry) ⊆ S(p)` |
| **R2 edge** | every edge `p –a→ q`, `p` live | `S(q) ⊆ post(a, S(p))` |
| **R3 reference** | every edge `p –ref x→ q`, `p` live, `x` tracked by the body | `x ∈ S(p)` |
| **R4 mention** | every edge `p –use n→ q` in a module-init family of `M`, `n` an entity of `M`, `p` live | `Need(n) ⊆ S(p)` |
| **R5 module ready** | every edge into `ret` of a module-init body of `M` | every module variable of `M` is in `S` at its source |
| **R6 escape** | every edge `p –esc→ q` in an object-init family of `C`, `p` live | every field of `C` is in `S(p)` |
| **R7 object ready** | every edge into `ret` of an object-init body of `C` | every field of `C` is in `S` at its source |

For an expression `e` between `p` and `q`, Claim E reduces R2 and R3 to: every variable referenced in `e`, other
than those `e` binds itself, is in `S(p)`; a body created inside `e` may additionally assume the variables `e` has
bound at that place; and `S(q) ⊆ S(p)`.

A program is **accepted** when a labelling exists that satisfies R1–R7.

R6 and R7 are the specification's rule for `init` methods (6.8.1.5): it is an error to access a field that is
potentially uninitialized, and, while any field is potentially uninitialized, to return nil or to use `self` other
than to access or modify a field. R4 and R5 have no counterpart in the specification, which says only that a module
variable without an initializer "must be definitely assigned at each point that the variable is referenced" (8.7).

## 5. Theorem and proof

> **Theorem.** Assume the graphs of section 3.4, Claim E, Assumption W and Assumption O describe the program's
> executions. If a labelling satisfies R1–R7, no run goes wrong.

**Proof.** By induction on the number of steps, the following hold after every step.

- **I1.** For every activation, at point `p` with environment `ρ`: every `x ∈ S(p)` has `ρ(x) ∈ Asg`.
- **I2.** For every body `β` created so far by a `mk β` step with copied environment `ρ`: every `x ∈ S_β(entry)` has
  `ρ(x) ∈ Asg`.
- **I3.** For every module `M`: if its window has ended, every module variable of `M` is in `Asg`. Until then,
  `Need(n) ⊆ Asg` for every entity `n` of `M` that an executed step has mentioned, and for every entity `n` that has
  a body with an activation.
- **I4.** For every object: either every field instance is in `Asg` (the object is *complete*), or the object is
  held only by its object-init activation and activations of that family (it is *confined*).

At the start there is no activation, no closure and no object, so all four hold. Take a step by an activation of body
`b` at point `p` with environment `ρ`, along `p –a→ q`. The point `p` is live, since the activation got there along
edges from the entry.

*Everything the step does not touch.* The environments of other activations and of existing closures do not change,
and by Fact M `Asg` only grows. So I1 and I2 continue to hold for them, and so do the `⊆ Asg` statements of I3 and
the completeness of objects in I4.

*I1 for the stepping activation.*

- `a = asg x` or `bind x`: by R2, `S(q) ⊆ S(p) ∪ {x}`. Variables of `S(p)` are assigned by the induction hypothesis,
  and `x` has just been assigned.
- `a = decl x`: by R2, `S(q) ⊆ S(p) − {x}`. Only `ρ(x)` changed.
- any other action: by R2, `S(q) ⊆ S(p)`, and `ρ` is unchanged.

*I2.* If `a = mk β`, the new closure has environment `ρ`. By R1, `S_β(entry) ⊆ S(p)`, and by I1 those variables are
assigned.

*New activations.* An activation of a created body `β` starts with the environment stored at `mk β`; I2 gives I1 at
its entry. Every other body has `S(entry) = ∅` by R1, so I1 holds trivially.

*The step does not go wrong.* There are three ways to read an instance.

1. `a = ref x` and `x` is tracked by `b`. By R3, `x ∈ S(p)`, so by I1 `ρ(x) ∈ Asg`. This covers every local
   variable in every body, module variables in a module-init family, and `self.f` in an object-init family.
2. `a = ref x`, `x` is a module variable of `M`, and `b` is not in the module-init family of `M`. If the window of
   `M` has ended, I3 says `x` is assigned. Otherwise `b` is a body of `M`, because by Assumption W no body of another
   module reads `x` yet. So `b` belongs to `Bodies(n)` for an entity `n` with an activation, `x ∈ Need(n)` by the
   definition of `Need`, and `Need(n) ⊆ Asg` by I3.
3. `a = get f` on an object `o` that the activation holds. If `o` is complete, the field is assigned. If `o` is
   confined, the activation is in the object-init family of `o` by I4. Inside that family the only expression that
   yields `o` is `self`, a read of `self.f` there is a tracked `ref` and not a `get`, and any other use of `self` is
   an `esc` step. So an `esc` step came first, and the I4 case below shows that `o` was complete from then on: a
   contradiction.

*I3.*

- The step is `use n` in the module-init family of `M`, window open: R4 gives `Need(n) ⊆ S(p)`, and I1 gives
  `S(p) ⊆ Asg`.
- The step is `use n′` in a body of another entity `n` of `M`, window open: `Need(n′) ⊆ Need(n)` by the definition
  of `Need`, and `Need(n) ⊆ Asg` by the induction hypothesis.
- A body of entity `n` starts while the window is open: by Assumption W, `n` was mentioned or is reachable through
  mentions from a mentioned entity `n₀`. `Need(n) ⊆ Need(n₀) ⊆ Asg`.
- The module-init activation reaches `ret`: by R5 and I1 every module variable of `M` is assigned. The window ends.

*I4.*

- A new object is confined by Assumption O.
- `a = esc` in the object-init family of `C`: by R6 and I1 every field is assigned. The object is complete from
  here on, so it does not matter who holds it.
- The object-init activation reaches `ret`: by R7 and I1 every field is assigned, and the creator receives a
  complete object.
- The object-init activation reaches `err` or `panic`: the creator receives nothing. Closures created during `init`
  that captured `self` remain; their reads of `self.f` are tracked and covered by case 1, and any other use of `self`
  in them is an `esc` step under R6.
- A method body other than `init` starts on an object: the caller holds the object. Either it is complete, or the
  caller is in the object-init family and the call is an `esc` step, which makes it complete. ∎

**Where each ingredient is used.**

| Situation | What carries the proof |
| --- | --- |
| Loop: the body runs any number of times | R2 on the edge back to the loop head |
| `break`, `continue`, `return`, `check`, `panic` | They are edges; R2 treats them like any other |
| A variable declared in a loop body is declared again | `decl x` gives a new instance; `post` removes `x` |
| A closure is called later, or more than once | I2 and Fact M |
| A worker runs while its function continues | Fact M: steps of other activations only add to `Asg` |
| A closure assigns a captured variable | Nothing is claimed for the creator. Its `S` does not change at `mk` or at a call |
| A function called during module initialization reads a module variable | R4 and I3 |
| A library function calls back a function of the module during initialization | Passing the function is a mention: R4 |
| `init` reads a field, passes `self` on, or calls a method | R3 for `self.f`, R6 |

## 6. The algorithm

### 6.1 Graph and pass

The builder emits the graph of sections 3.4 and 3.5 for each body; a basic block is a chain of points. The pass is:

    S(entry) = the entry set (R1);   entry is live
    for q in topological order of the graph without its back edges:
        P = { (p, a) | p –a→ q is a forward edge and p is live }
        q is live iff P is not empty
        S(q) = the intersection of post(a, S(p)) over P
    at live points: report an error where R3, R4, R5, R6 or R7 fails
    at each live edge p –mk β→ q: run the pass on β with entry set S(p)
    assert, for each back edge u –a→ h with u live: S(h) ⊆ post(a, S(u))

A back edge is an edge that a depth-first search from the entry finds leading to a point still on its stack. Every
point that can be reached from the entry can be reached without back edges, so "live" in the pass and "live" in
section 4 agree.

`Need` is computed once per module, as a least fixed point over the mention relation, before the module-init family
is analysed.

### 6.2 What the pass guarantees

> **Lemma A (soundness of the pass).** If the pass reports no error and the assertion holds, the labelling it
> computed satisfies R1–R7.

*Proof.* R1 holds by the choice of entry sets. For a forward edge `p –a→ q` with `p` live, `S(q)` is an intersection
that has `post(a, S(p))` as one of its terms, so R2 holds. For back edges R2 is the assertion. R3–R7 are checked. ∎

With the theorem of section 5: **a program the pass accepts has no run that goes wrong.**

> **Lemma B (the assertion never fails).** Assume
> (H1) every back edge `u → h` carries `τ`, and every path from the entry to `u` passes through `h`;
> (Sc) on no forward path does an `asg x` or `bind x` edge come before a `decl x` edge.
> Then `S(h) ⊆ S(u)` for every back edge `u → h` with `u` live.

H1 holds for the graphs of section 3.4: the only edges that lead to an earlier point are `b –τ→ h` and `continue`,
both from inside a loop to its head, and a loop body is entered only through its head. Sc is lexical scoping: a
variable has one declaration, every assignment to it is inside its scope and therefore later in the source, and
forward edges lead to later source positions or out of enclosing constructs.

*Proof.* Let `L` be the set of live points `q` such that every path from the entry to `q` passes through `h`. Then
`h ∈ L` and, by H1, `u ∈ L`. Claim: `S(q) ⊇ S(h)` for all `q ∈ L`, by induction on the topological order. For `q = h`
there is nothing to show. Otherwise `S(q)` is the intersection of `post(a, S(p))` over forward edges `p –a→ q` with
`p` live. Each such `p` is in `L`, since a path to `p` that avoids `h` would extend to a path to `q` that avoids `h`.
So `S(p) ⊇ S(h)` by induction. It remains to see that `post(a, ·)` removes nothing that is in `S(h)`. Suppose
`a = decl x` and `x ∈ S(h)`. The graph contains a declaration of `x`, so `x` did not come from the entry set, and
every forward path from the entry to `h` contains `asg x` or `bind x`. There is a forward path from `h` to `p`: `p`
is live, so some forward path leads from the entry to `p`, and it passes through `h`. Joining the two gives a
forward path on which an assignment of `x` comes before `decl x`, which contradicts Sc. Hence `S(q) ⊇ S(h)`. Apply
the claim to `q = u`. ∎

Soundness does not depend on Lemma B. If a future change to the builder breaks H1 or Sc, the assertion fails and the
compiler reports an internal error; it does not accept a wrong program. The assertion is one subset test on two bit
sets per loop.

> **Lemma C (nothing is lost).** If any labelling satisfies R1–R7, the pass reports no error.

*Proof.* Let `S′` be such a labelling. By induction on the topological order, `S′(q) ⊆ S(q)` at every live point:
R1 gives it at entries (for a created body, by induction on nesting), and R2 for `S′` gives
`S′(q) ⊆ post(a, S′(p)) ⊆ post(a, S(p))` for each forward edge, hence `S′(q)` is inside the intersection. R3–R7
only require variables to be *in* sets, so they hold for the larger `S`. ∎

With Lemma B for the assertion, the pass accepts exactly the programs for which a labelling exists.

### 6.3 What the rules amount to per construct

These are consequences of R2 and the graphs. They are not additional rules.

| Construct | Largest set R2 allows at `out` |
| --- | --- |
| `if e B₁ else B₂` | the set at the end of `B₁` ∩ the set at the end of `B₂`. A branch whose end is not live contributes nothing |
| `if e B₁` | the set at the end of `B₁` ∩ the set after the condition |
| `while e B` | the set after the condition ∩ the sets at each `break`. With a condition of type `true`: the sets at the `break`s only. What the body assigns does not count, because the body may not run |
| `foreach` | the set after the collection expression ∩ the sets at each `break` |
| `match` | the intersection of the sets at the end of each clause, and of the set after the matched expression unless the match is exhaustive |
| `return`, `panic`, `break`, `continue`, `fail` | `out` is not live |
| handler of `on fail` | the intersection of the sets at every `check` and `fail` in the guarded block |
| after `mk β`, after a call | the set before it |

## 7. What is assumed

The theorem is conditional on these. They are the part to review.

| | Assumption | How to check it |
| --- | --- | --- |
| G | Each row of section 3.4 has an edge for every way control can move in that statement, and the listed actions are the ones performed | Read each row against the cited specification section |
| G′ | An edge that is left out because of a static type (`true` or `false` condition, `check` on an `error`, exhaustive `match`) is never taken | Type soundness; the exhaustiveness computation |
| E | Claim E for every expression kind | Section 9 lists every kind |
| W | Assumption W, and: the order of initializers in the module-init body the analysis uses is the order the generated code runs | The analysis and the desugarer must use one computation of the order. Today the order is computed only in `desugar/desugar.go` |
| O | Assumption O | The object reference is produced by `new` only when `init` returns |
| N | External (native) function bodies read no variable and call no function of the module except through values passed to them | Review of native code conventions |
| | The Go code implements section 6 | Review, corpus tests, and the assertion of section 6.1 |

## 8. The current analyzer against the rules

Code references are to [`semantics/internal/cfg`](../../../semantics/internal/cfg). Outputs were produced with the
`bal` built from this commit.

### Local variables

No accepted program that goes wrong was found. Four differences from section 6 remain.

| | Section 6 | Today | Consequence |
| --- | --- | --- | --- |
| 1 | A predecessor is left out of the intersection when it is not live | `entryState` (`init_state.go`) leaves it out when its `tracked` set is empty. A live path on which nothing has been declared yet has an empty set | The computed sets violate R2 at some merges. The extra variables are out of scope there, so no verdict is wrong. Nothing in the analysis checks that |
| 2 | `post(decl x, S) = S − {x}` | `markTracked` leaves `init` unchanged | Correct only because of Sc |
| 3 | Back edges are asserted | Back edges are ignored | Correct only because of Lemma B |
| 4 | A statement kind without a row in section 3.4 is an internal error | `analyzeStatement` (`control_flow_analyzer.go`) puts an unknown statement into the current block as one node, and the reference walk marks every declaration nested in it as assigned | `BLangDo` takes this path. It is unreachable today only because an earlier stage rejects `do` |

### Module variables

Every function other than `init` starts with all module variables assigned (`moduleScopeState`), and initializers of
module variables are not analysed as a body. R3 inside initializers, R4 and the initializer order are not enforced.

| Program | Missing rule | Accepted, and prints |
| --- | --- | --- |
| [`m1_initializer_reads_unassigned.bal`](counterexamples/m1_initializer_reads_unassigned.bal) | R3 in an initializer | `1` (expected a compile error; `h` was computed from an unassigned `g`) |
| [`m2_function_called_from_init.bal`](counterexamples/m2_function_called_from_init.bal) | R4 | `0` |
| [`m3_initializer_order_through_function.bal`](counterexamples/m3_initializer_order_through_function.bal) | R4; the order follows direct references only | `0` (`b` has the initializer `2`) |
| [`m4_callback_from_library.bal`](counterexamples/m4_callback_from_library.bal) | R4 | `[1,2]` (`g` is assigned `10`) |
| [`m5_default_parameter.bal`](counterexamples/m5_default_parameter.bal) | R4 | `0` |
| [`m6_object_read_during_init.bal`](counterexamples/m6_object_read_during_init.bal) | R4 | Go panic: `interface conversion: values.BalValue is nil, not *values.Object` |

`m1` and `m2` are the known issues [#1636](https://github.com/ballerina-nutcracker/ballerina/issues/1636) and
[#1637](https://github.com/ballerina-nutcracker/ballerina/issues/1637). `m3` shows that the problem is not limited
to variables declared without an initializer.

### Object fields

The analyzer checks R7 only. Reads of `self.f` in `init` are not tracked (R3) and uses of `self` are not checked (R6).

| Program | Missing rule | Accepted, and |
| --- | --- | --- |
| [`o1_field_read_before_assignment.bal`](counterexamples/o1_field_read_before_assignment.bal) | R3 for `self.f` | Go panic: `values.BalValue is nil, not string` |
| [`o2_self_escapes_from_init.bal`](counterexamples/o2_self_escapes_from_init.bal) | R6 | Go panic, same message |
| [`o3_method_called_from_init.bal`](counterexamples/o3_method_called_from_init.bal) | R6 | Go panic, same message |

### Stricter than the rules

R5 and R7 constrain edges into `ret` only. The analyzer also constrains edges into `err`: it exempts a panic but
not `return error(…)`. [`p1_error_return_from_init.bal`](counterexamples/p1_error_return_from_init.bal) is rejected
although no object with an unassigned field can result, and the specification names only "returns nil".

## 9. Coverage of AST nodes

Every node type in [`ast`](../../../ast), with the row that defines it. A node type added later needs a row here
before the analysis may accept it.

**Statements** (`statements.go`): `BLangVariableDef`, `BLangAssignment`, `BLangCompoundAssignment`,
`BLangExpressionStmt`, `BLangBlockStmt`, `BLangLock`, `BLangIf`, `BLangWhile`, `BLangForeach`, `BLangBreak`,
`BLangContinue`, `BLangReturn`, `BLangPanic`, `BLangMatchStatement`, `BLangDo`. Each has a row in section 3.4.

**Expressions and actions** (`expressions.go`), all under Claim E:

| Group | Node types | Actions |
| --- | --- | --- |
| References | `BLangVarRef`, `BLangConstRef` | `ref x` for a variable; `use n` for a function; `esc` for a bare `self`; `τ` for a constant |
| Literals and type values | `BLangLiteral`, `BLangNumericLiteral`, `BLangTypedescExpr`, `BLangInferredTypedescDefault`, `BLangDefaultArg` | `τ`; `use n` for a named type or a callee's default |
| Operators | `BLangBinaryExpr`, `BLangUnaryExpr`, `BLangTernaryExpr`, `BLangNilConditionalExpr`, `BLangTypeTestExpr`, `BLangTypeConversionExpr`, `BLangGroupExpr` | operands only; some may be skipped |
| Access | `BLangFieldBaseAccess`, `BLangIndexBasedAccess`, `BLangAnnotAccessExpr`, `BLangXMLFilterExpression`, `BLangXMLStepExpression`, `BLangXMLStepStart`, `BLangXMLStepFilterExtend`, `BLangXMLStepIndexExtend`, `BLangXMLStepMethodCallExtend`, `BLangAtomicNamePattern` | operands; a field access is `get f`, except `self.f` in an object-init family, which is `ref self.f` |
| Constructors | `BLangListConstructorExpr`, `BLangMappingConstructorExpr`, `BLangMappingKey`, `BLangMappingKeyValueField`, `BLangMappingSpreadField`, `BLangErrorConstructorExpr`, `BLangNewExpression`, `BLangNamedArgsExpression`, `BLangTemplateExpr`, `BLangXMLTemplateExpr`, `BLangXMLSequenceLiteral`, `BLangXMLElementLiteral`, `BLangXMLAttribute`, `BLangXMLPILiteral`, `BLangXMLCommentLiteral`, `BLangXMLTextLiteral` | operands; `use n` for the class or type constructed |
| Calls and actions | `BLangInvocation`, `BLangRemoteMethodCallAction`, `BLangClientResourceAccessAction`, `BLangResourceAccessSegment`, `BLangStartAction`, `BLangSingleWaitAction`, `BLangAlternateWaitAction`, `BLangMultipleWaitAction`, `BLangWorkerReceive`, `BLangAlternateWorkerReceive`, `BLangCommitExpr` | operands; `use n` for a named callee; a method call on `self` is `esc` |
| Abrupt completion | `BLangCheckedExpr`, `BLangCheckPanickedExpr`, `BLangTrapExpr` | operand; an edge to `fail` or `panic`; `trap` resumes after its operand |
| Functions | `BLangLambdaFunction`, `BLangArrowFunction` | `mk β`, and `mk` for each parameter default |
| Queries | `BLangQueryExpr` with `BLangFromClause`, `BLangJoinClause`, `BLangLetClause`, `BLangOnClause`, `BLangWhereClause`, `BLangGroupByClause`, `BLangGroupingKey`, `BLangOrderByClause`, `BLangOrderKey`, `BLangLimitClause`, `BLangSelectClause`, `BLangCollectClause`, `BLangOnConflictClause`, `BLangInputClause` | operands, repeated; `bind` of the clause's variables |
| Query action | `BLangDoClause`, `BLangOnFailClause` | not under Claim E: a loop over a block (section 3.5), and the handler row of section 3.4 |
| Documentation | `BLangMarkdown…`, `BLangMarkDown…` | not executed |

**Patterns** (`binding_patterns.go`, `match_patterns.go`): `BLangCaptureBindingPattern` is `bind x`;
`BLangWildCardBindingPattern`, `BLangConstPattern` and `BLangWildCardMatchPattern` bind nothing;
`BLangSimpleBindingPattern`, `BLangErrorBindingPattern`, `BLangErrorMessageBindingPattern`,
`BLangErrorCauseBindingPattern`, `BLangErrorFieldBindingPatterns`, `BLangNamedArgBindingPattern` and
`BLangRestBindingPattern` are `bind` of each variable they capture; `BLangMatchClause` is part of the `match` row.

**Declarations** (`ast.go`): `BLangFunction`, `BLangResourceMethod`, `BLangBlockFunctionBody`,
`BLangExprFunctionBody` (`in ⟦e⟧ ret`) and `BLangNamedWorkerDeclaration` are bodies (section 3.3);
`BLangExternFunctionBody` is assumption N; `BLangClassDefinition` and `BLangService` give an object-init body and an
entity; `BLangVariable` is a parameter (`bind`), a module variable (a step of the module-init body) or a field (a
step of the object-init body); `BLangTypeDefinition`, `BLangAnnotation` and `BLangAnnotationAttachment` contribute
deferred expressions to their entity; `BLangImportPackage`, `BLangXMLNS`, `BLangIdentifier`, `BLangCompilationUnit`
and `BLangPackage` perform no action.

**Recovery nodes** (`bad_nodes.go`): present only after a syntax error, in which case the pipeline stops before
stage 8.

## 10. Executable check of the rules

[`model.py`](model.py) is a check of sections 4–6 that does not depend on reading the proof. It generates random
programs with declarations, assignments, references, `if`, `while`, `break`, `continue`, `return`, closures and
calls of closures; builds the graphs of section 3.4; runs the pass of section 6.1; and executes each program 60
times at random with the instance semantics of section 3.1.

    python3 doc/research/definite-assignment/model.py 20000 1

| Variant | Accepted | Accepted with a run that goes wrong | Back-edge assertion failures |
| --- | --- | --- | --- |
| The rules as stated | 7,546 | 0 | 0 |
| `post(decl x, S) = S` (difference 2 of section 8) | 7,546 | 0 | 0 |
| Broken: merge by union | 7,713 | 124 | |
| Broken: a closure body assumes every variable is assigned | 8,130 | 143 | |
| Broken: references are not checked | 20,000 | 11,049 | |

Of the 12,454 programs the rules reject, 11,049 have a run that goes wrong among the 60 tried. The model does not
cover module or object initialization.

## 11. Decisions and order of work

| Decision | Options | Recommendation |
| --- | --- | --- |
| Rule for the module window | R4 as stated; a flow-sensitive `Need` (variables a function reads before assigning them itself); run-time checks | R4 as stated. It is the only one proved here. It rejects a helper that assigns a module variable and then reads it, when `init` calls that helper before the variable is assigned |
| Initializer order | Keep computing it in the desugarer; compute it in the analysis from `Need` and hand it to the desugarer | The second. `m3` shows the current order is not a sound one, and assumption W needs one source |
| Exits through `err` | Constrain them as today; follow the specification | Follow the specification (R5, R7) |
| Shape of the pass | Keep the graph pass with the assertion; rewrite as a recursive function over the AST, as the Java compiler does | Keep the graph pass. Lemmas A–C are proved for it, and reachability uses the same graph |
| `final` variables assigned at most once | Not covered here | The same graph serves: a second labelling for "definitely in `U`". It needs its own rules and proof, and loops need more than one pass |

Order of work:

1. Local variables: liveness instead of the empty-set test at merges, removal at `decl`, the back-edge assertion,
   an internal error for a statement kind without a row. No verdict changes are expected.
2. Object fields: track `self.f` in `init`, add R6, restrict R7 to `ret`.
3. Module variables: build the module-init body from the initializers and `init`, compute `Need`, add R4, restrict
   R5 to `ret`, and derive the initializer order from the same data.
4. Corpus tests from `counterexamples/`, and removal of the two restrictions noted in `doc/lang/subset11.md`.
