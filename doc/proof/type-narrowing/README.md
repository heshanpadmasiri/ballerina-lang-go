# Conditional type narrowing: F, G and the soundness proof

The specification narrows the type of a variable by the conditions that hold where it is used (in "Conditional variable type narrowing" and "Match statement").
Its rules leave cases open. This directory defines the rules for every Ballerina construct and proves them sound in
[Lean 4](https://lean-lang.org). [doc/lang/type-narrowing.md](../../lang/type-narrowing.md) gives the same rules in
prose.

## Definitions

- **G** is what a program does when it runs. `GE e σ r τ` says that the expression `e`, started when the variables have
  the values `σ`, can end with the outcome `r` and the values `τ`. `GS` is the same for a statement.
- **F** is the rules. `FE e Γ` gives the static type of `e` and the narrowed type of each variable after it, when `Γ` has
  the narrowed types before it. `FS` is the same for a statement.
- An outcome is normal completion (for an expression, with a value), or a jump: `break`, `continue`, `return`, a failure
  or a panic. F gives narrowed types for each of them. For an expression it gives two for normal completion, one for a
  result of `true` and one for any other result.
- **F < G** is `F_sound` and `F_sound_expr`: wherever a run of a checked construct ends, the value of every variable
  belongs to the type that F gives the variable there, and the value of an expression belongs to its static type.
- **The check** is the compile-time errors. The compiler gives each variable reference a type, `T` in `ref x T`. If the
  value read at runtime does not belong to `T`, the run ends with the outcome `wrongType`.

```lean
theorem F_sound {s : Stmt V} {Γ : Env V} {σ τ : State V} {r : SRes} (ha : ∀ x, s.assigns x → A x)
    (hc : CheckS D A s Γ) (hs : Fine D Γ σ) (h : GS D A s σ r τ) :
    (r = .normal ∧ Fine D (FS D A s Γ).normal τ) ∨ ∃ j, r = .jump j ∧ Fine D ((FS D A s Γ).jump j) τ

theorem no_wrong_type {s : Stmt V} {σ τ : State V} (hc : CheckS D s.assigns s (.start D))
    (hd : ∀ x, σ.val x ∈ D x) (hs : ∀ x, ¬ σ.shared x) : ¬ GS D s.assigns s σ .wrongType τ
```

- `D` gives the declared type of each variable, and `A` the variables that the function assigns after their declaration.
- `Fine D Γ σ`: in the state `σ`, the value of each variable belongs to its declared type and to its type in `Γ`, and other
  code can assign only the variables that `Γ` says are captured. It also says that `Γ` is a point that F says is reached.
- `no_wrong_type` is for the body of a function. Its only other hypotheses are that the variables start with values of their
  declared types and that no closure has them yet.

F needs the check, since the rules for a loop hold only if the error for an assignment in a loop is enforced.

| File | What it has |
|---|---|
| [Values.lean](TypeNarrowing/Values.lean) | Shapes, values, mutation, belonging to a type, and `&`, `\|`, `-` on types. |
| [Runtime.lean](TypeNarrowing/Runtime.lean) | The constructs, and G. |
| [Rules.lean](TypeNarrowing/Rules.lean) | F, and the check. |
| [Sound.lean](TypeNarrowing/Sound.lean) | The proof. |
| [Grammar.lean](TypeNarrowing/Grammar.lean) | A constructor for each production of the specification's grammar that has code, and the theorems for all of them. |
| [Shapes.lean](TypeNarrowing/Shapes.lean) | The read-only difference of the specification compared with the difference used here. |
| [Examples.lean](TypeNarrowing/Examples.lean) | Programs that the check accepts, and programs with a run that reads a value of the wrong type. |

Run `lake build` in this directory to check the proofs.

## From the grammar to the constructs

`Expr` and `Stmt` have a constructor for each construct that the rules treat in its own way. [Grammar.lean](TypeNarrowing/Grammar.lean)
has a constructor for each production of the specification's grammar, and `core` writes it with these. `expression_sound`,
`statement_sound` and `declaration_sound` are F < G for all of the grammar, and `operation_identity` says for which
productions F is the identity. The tables below are a summary of `core`:

| Ballerina | Construct |
|---|---|
| A call, a constructor with its field initializers, a template, `e.f`, `e[i]`, `e.@a`, arithmetic, `<`, `...`, a cast, `start`, `wait`, a send, a receive, `flush`, `commit`, `rollback`, `typeof e`, `checkpanic e`, `e === f`, `e !== f` | `operation` on its operands, in the order of evaluation |
| A reference to a module variable, a function, a worker, or a constant that is not simple or a string, `transactional`, a byte array literal | `atom` |
| `e !is T`, `a != b` | `!(e is T)`, `!(a == b)` |
| `x op= e` | `x =` an `operation` on `e` and then `x` |
| `x[i] = e`, `x.f = e`, and an assignment to a module variable | `expr` of an `operation` on `e`, then `i`, then `x`. It mutates a value. |
| `var [x, y] = e`, `[x, y] = e`, and a binding pattern in `foreach`, `from` or `on fail` | A new variable holds the value, then `x` and `y` are declared or assigned in order |
| An anonymous function, a method, a named worker, a `fork`, a default of a parameter or a field, a query that constructs a stream | `closure` |
| `do { s }` | `s` |
| `lock { s }`, `transaction { s }`, `retry transaction { s }` | `transaction` of `s`, or `retry` of that |
| An `else if`, `on fail { h }` without a variable | An `if` in the `else` block, `onFail` with a variable that `h` does not use |
| `final T x;` and then `x = e;` | `declNoInit`, and `decl` where the assignment is |
| `xmlns` | nothing |
| `e.<p>`, `e/<p>` | `operation`. The steps after `e/<p>`, such as `.get(i)`, run once for each item, as the body of a `foreach`. |
| `object { T f = e; function m() { s } }` | The field initializers, the methods as `closure`, and an `operation` for `init`, in an `onFail`, since the value of the expression is the error if an initializer fails |
| An annotation | its expression |

The clauses of a query are nested in the order in which they are written:

| Clause | Construct |
|---|---|
| `from T x in e` and the clauses after it | `foreach x in e { ... }` with `clause = true` |
| `join T y in e on a equals b` and the clauses after it | `e`, and `b` in a loop over it, before the first `from`, since they do not run for each frame that reaches the clause. Then, in the place of the clause, `a` and a loop over the members. In an `outer join` the loop body also runs when no member matches. |
| `where e` and the clauses after it | `if e { ... }` |
| `let T x = e` | `decl` |
| `order by e`, `group by e` and the clauses after it | `e`, then a second loop over the frames, in the place of the clause. All the frames are made before the first one goes on, and each of them has come through the clauses before this one, so the variables that a frame binds keep the types that they have there. After `group by`, such a variable that is not a grouping key is declared again as a sequence of values of that type. |
| `limit e` and the clauses after it | `expr` of an `operation` on `e`, before the first `from`, since it runs before a frame is asked for. Then, in the place of the clause, an `if` of an unknown condition around the clauses after it. There is another around the whole loop, since with `limit 0` the clauses before it do not run. |
| `select e`, `do { s }` | `expr e`, or `s` |
| `on conflict e` | `expr e` in an `if` of an unknown condition |
| `collect e` | `expr e` after the loops. It does not run if a clause completes early with an error. A variable that a frame binds is declared again in it, as a sequence of values of the type that it has after the clauses. |

## Limits

The proof is about the values of local variables and parameters at the references to them. It takes these as given:

- **The types of other values.** `Op.sound` says that the value of an operation belongs to its static type. The values of a
  `foreach` member, an `on fail` variable and a variable of a match pattern belong to the declared type of the variable, and
  the value of a closure or a query belongs to its type. The compiler checks each of these with the static types of the
  parts, for example that the static type of `e` in `return e` is a subtype of the return type. `F_sound_expr` is what
  makes such a comparison of static types right.
- **Definite assignment.** A variable that is declared with no initializer gets any value of its declared type. Definite
  assignment makes sure that it is not read before it is assigned.
- **The target of a `match` is not mutated while the clauses are tried.** The specification restricts the calls in a guard
  for this. `new` in a guard, and another thread, could still mutate a list or a mapping. The rules for reachability
  and exhaustiveness in the specification have the same limit. A simple value or a string is never mutated.
- **The frames of a query.** The second loop of `order by` and `group by` does not give the variables of a frame the values of
  another frame. That their types hold for every frame is the argument in the table above.
- **Types with no value.** If the declared type of a variable is `never`, no state fits the theorems, so they say nothing about
  that function. The specification forbids the type for a variable, but it can be inferred, as in `foreach var v in []`.
- **Scopes.** Each declaration is a variable of its own, and a reference is in the scope of its declaration.
- That the Go code follows the rules. The corpus tests check this.

## Examples

An F that narrows nothing would be sound too. The accepted programs show that F narrows. `T: x` is a reference to `x` where the
compiler needs a `T`.

| Program, with `int\|string x` | Theorem |
|---|---|
| `if x is int { int: x } else { string: x }` | `is_accepted` |
| `if !(x is int) { string: x } else { int: x }` | `negated_accepted` |
| `if x == "s" { string: x }` | `equal_accepted` |
| `if c && x is int { int: x }` | `and_accepted` |
| `if c \|\| x is int { } else { string: x }` | `or_accepted` |
| `match x { _ if x is string => { string: x } _ => { int: x } }` | `match_accepted` |
| `from ... where x is int select int: x` | `where_accepted` |
| `if x is string { return ...; } int: x` | `early_accepted` |
| `if x is string { while true { } } int: x` | `afterLoop_accepted` |
| `if x is string { stop(); } int: x`, where `stop` returns `never` | `afterStop_accepted` |
| `if x is int { f = function () returns int { return x; }; }`, where `x` is never assigned | `readInClosure_accepted` |

The check rejects these programs, since each has a run that reads `"s"` as an `int`:

| Program | Theorem |
|---|---|
| `if x is int { while c { y = x; x = "s"; } }` | `loopAssigns_rejected` |
| `if x is int { f = function () { x = "s"; }; y = x; }`, where other code calls `f` before `y = x` | `captured_rejected` |
| `if x is int { b[x] = run(function () { x = "s"; }); }` | `memberTarget_rejected` |
| `if x is int { retry { y = x; x = "s"; fail e; } }` | `retried_rejected` |
| `y = from ... where x is int collect x;` | `collected_rejected` |

`match_intersection_unsound` shows that `&` in place of `&ro` is wrong for the `match` of a mutable list.

## The difference

The specification narrows with the read-only difference `−ro`, since it takes a type to be a set of shapes, and the
difference of sets of shapes is unsound. Here, as in nutcracker, a type is the set of values that belong to it, and `-` is
the difference of these sets. `roDiff_sound` proves that `−ro` is sound too, and `diff_sub_roDiff` that it never narrows
more than `-`. The two notions of a type differ in subtyping: a list of type `[int|string]` belongs to `[int]|[string]` in
the specification, and not in nutcracker (`union_differs`).
