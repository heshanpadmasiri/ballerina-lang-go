# Conditional type narrowing rules

The language specification narrows the type of a variable after a type test
([section 7.12](https://ballerina.io/spec/lang/master/#conditional_variable_type_narrowing)). It leaves open what a
narrowing does after a loop, across a function call, in the body of an anonymous function and in an `on fail`
clause. Nutcracker follows the specification's rules and extends them for those cases. Section 7 lists every place
where the rules here are not the specification's.

The rules are defined and proved sound in Lean 4 in [doc/proof/type-narrowing](../proof/type-narrowing/README.md).
Each rule names the Lean definitions and theorems it restates. Where this document and the Lean source disagree, the
Lean source is right.

## 1. What is defined

Every variable x has a **declared type**. At each point in the code x also has a **narrowed type**, which is a
subtype of its declared type. A reference to x has the narrowed type of x at that point as its static type.

The rules are sound: every time execution reaches a point, the value of x belongs to the narrowed type of x at that
point.

For each kind of expression or statement S, the rules give the narrowed type of x:

- **before** each part of S;
- **after** S, for the code that follows S;
- for an expression of type boolean, **when it is true** and **when it is false**.

```ballerina
function f(int|string x) {
    if x is int {
        int i = x;      // OK: x is int here
    } else {
        string s = x;   // OK: x is string here
    }
    int j = x;          // error: x is int|string again
}
```

Only a local variable or a parameter is narrowed. A module-level variable always has its declared type.

At the start of a function body, every variable has its declared type.

If S never completes normally, as with `return`, the point after S is **unreachable**. An unreachable point takes
no part in a union of points: in `if E B1 else B2` where B2 ends with `return`, the narrowed type after the `if` is
the one after B1.

Lean: `Nx`, `Checked`, `C` in [Constructs.lean](../proof/type-narrowing/TypeNarrowing/Constructs.lean); `St`,
`St.eff`, `Agree`, `bot` in [Basic.lean](../proof/type-narrowing/TypeNarrowing/Basic.lean); `start`, `N_sound`,
`no_ill_typed_read` in [Sound.lean](../proof/type-narrowing/TypeNarrowing/Sound.lean).

The rules use these letters:

- `x` is the variable the rule is about, `Dx` is its declared type, and `Tx` is its narrowed type before the
  construct of the rule.
- `E` is an expression. `E1`, `E2`, … are the smaller expressions inside it.
- `S` is a statement. `S1`, `S2`, … are the statements inside it.
- `B` is a block, `{ … }`.
- `T` is a type. `Tx & T` is the intersection of two types, `Tx - T` their difference and `T1 | T2` their union.

"The narrowed type of x after S is the union of A and B" means the union of the narrowed types of x at the points A
and B, leaving out a point that is unreachable.

### Captured variables

A variable is **stable** if it is a parameter, is declared `final`, or is a local variable whose declaration has an
initializer and that no statement in the program assigns. A stable variable is never assigned once it has a value.

A variable x is **captured** at a point if an anonymous function or a named worker that refers to x may have been
created on some path to that point. Inside a loop, x is also captured if such a function is created anywhere in the
loop, because an earlier iteration may have created it.

- A variable that is captured and not stable has its declared type. No test narrows it.

The function may be called at any time and may assign x, so no narrowing of x can be relied on. This does not depend on
what the function does with x: if any statement assigns x, a function that only reads x captures it too.

Lean: `Decl.stable`, `St.cap`, `St.eff`, `addCaps` in
[Basic.lean](../proof/type-narrowing/TypeNarrowing/Basic.lean); `capture_reads_wrong`, `capture_not_checked`,
`before_capture_checked`, `final_capture_checked` in
[Capture.lean](../proof/type-narrowing/TypeNarrowing/Capture.lean).

```ballerina
function f() {
    int|string x = 1;
    if x is int {
        int a = x;              // OK: nothing refers to x yet
        var g = function () {
            x = "s";
        };
        g();
        int b = x;              // error: x is captured, so it is int|string
    }
}
```

## 2. Expressions

### If E has the form `x is T`

- When E is true, the narrowed type of x is `Tx & T`.
- When E is false, the narrowed type of x is `Tx - T`.
- Any other variable is unchanged.

The test is true if the inherent type of the value is a subtype of T. The inherent type of a mutable member never
changes. An immutable member counts by the value it has and not by the type it was constructed with, so
`readonly & [int|string] a = [1]` is `[int]`. So a value for which the test is false does not belong to T, however the
value is mutated later.

The length of a list that can grow is not part of its inherent type, and neither are the keys a map has. So a false
test of an `int[]` against `[]` or `[int]` says nothing about its length, and narrows nothing:

```ballerina
function f(int[] x) {
    if x is [] {
        return;
    }
    // x is still int[]. It can be empty here: a mutable int[] of length 0 is not a [].
    [int, int...] y = x;    // error
}
```

A sequence of two or more XML items is not an item. So after `x !is xml:Element` fails to exclude it, `x` can still be
`<a/><b/>`:

```ballerina
function g(xml x) {
    if x is xml:Element|xml:Comment|xml:ProcessingInstruction {
        return;
    }
    xml:Text t = x;     // error: x can be a sequence of elements
}
```

`x !is T` is `!(x is T)`.

Lean: `isTest`, `narrowT`, `narrowF`, `Decl.rodiff` in
[Basic.lean](../proof/type-narrowing/TypeNarrowing/Basic.lean) and
[Constructs.lean](../proof/type-narrowing/TypeNarrowing/Constructs.lean).

### If E has the form `x == c` or `x != c`, where c is a constant of a simple type

- `x == c` narrows as `x is T`, where T is the singleton type of c.
- `x != c` is `!(x == c)`.

For a constant of a structured type, `==` narrows nothing.

```ballerina
function f(int? x) {
    if x != () {
        int i = x;      // OK
    }
}
```

Lean: `eqTest`, `narrowEq` in [Constructs.lean](../proof/type-narrowing/TypeNarrowing/Constructs.lean) and
[Basic.lean](../proof/type-narrowing/TypeNarrowing/Basic.lean), which also cover a structured constant.

### If E reads a member of x, as `x[k]`, `x.f` or `x.remove(0)`

- The type of E has every value the member can have in a value of type `Tx`.

When a test was false, `Tx` is a difference. It takes the excluded type out of an immutable member. A mutable member
keeps its type, because its inherent type and not its value is what the test excluded.
- `x[k]` on a map and `x?.f` give nil when the member is missing. Their type has nil if a value of type `Tx` can
  lack the member.

```ballerina
function f(readonly & [boolean] x, int[] y) {
    if x !is [true] {
        false b = x[0];         // OK
    }
    if y !is readonly {
        int i = y.remove(0);    // y still has ints
    }
}
```

In an assignment `x[E1] = E2` the order is E2, E1, x, and in `x[E1] op= E2` it is E1, x, E2. So if an anonymous function in E1 or E2 refers to x, and x is not
stable, x is captured where it is used. The same holds for a variable in E1 and an anonymous function in E2.

An assignment to a field of x is an error if the field is immutable in every value of type `Tx`. An assignment to a
member of a list that is immutable panics instead. A call of x may pass
the arguments that every function of type `Tx` accepts.

Lean: `member`, `memberOpt`, `write`, `args` in [Constructs.lean](../proof/type-narrowing/TypeNarrowing/Constructs.lean);
`memProj_exact`, `memMissing_exact`, `memberImmutable_exact`, `params_exact`, `mutable_diff_subtype` in
[Member.lean](../proof/type-narrowing/TypeNarrowing/Member.lean); `length_not_narrowed` in
[Found.lean](../proof/type-narrowing/TypeNarrowing/Found.lean); [Xml.lean](../proof/type-narrowing/TypeNarrowing/Xml.lean).

### If E has the form `trap E1`

- The narrowed types after E are the union of those after E1 and those at each point of E1 that can panic.

An assignment in E1 that ran before the panic stays done. Only an anonymous function can assign a variable inside an
expression, and a variable it assigns is not narrowed, so today this is the last rule of this section.

Lean: `trap`, `trap_not_checked` in [Constructs.lean](../proof/type-narrowing/TypeNarrowing/Constructs.lean) and
[Found.lean](../proof/type-narrowing/TypeNarrowing/Found.lean).

### If E has the form `!E1`

- When E is true, the narrowed types are those when E1 is false.
- When E is false, the narrowed types are those when E1 is true.

Lean: `not` in [Constructs.lean](../proof/type-narrowing/TypeNarrowing/Constructs.lean).

### If E has the form `E1 && E2`

- The narrowed types before E2 are those when E1 is true.
- When E is true, the narrowed types are those when E2 is true.
- When E is false, the narrowed type of x is the union of the one when E1 is false and the one when E2 is false.

Lean: `and` in [Constructs.lean](../proof/type-narrowing/TypeNarrowing/Constructs.lean).

```ballerina
function f(int|string|() x) {
    if x is int && x > 0 {      // x is int in x > 0
        int i = x;              // OK
    } else {
        string? s = x;          // error: x may be an int that is not positive
    }
}
```

### If E has the form `E1 || E2`

- The narrowed types before E2 are those when E1 is false.
- When E is true, the narrowed type of x is the union of the one when E1 is true and the one when E2 is true.
- When E is false, the narrowed types are those when E2 is false.

Lean: `or` in [Constructs.lean](../proof/type-narrowing/TypeNarrowing/Constructs.lean).

### If the static type of E is the singleton `true` or `false`

- The outcome that E cannot have is unreachable.
- The other outcome follows the rule for the form of E.

Lean: `known`, `lit` in [Constructs.lean](../proof/type-narrowing/TypeNarrowing/Constructs.lean); `known_checked`,
`known_safe`, `unknown_reads_wrong` in [Failure.lean](../proof/type-narrowing/TypeNarrowing/Failure.lean).

```ballerina
function f(int|string x) returns int {
    if x is int {
        return x;
    } else if x is string {
        return x.length();
    }
    // unreachable: x is never here, and `x is string` has the type true above
}
```

### If E has the form `E1 ? E2 : E3`

- The narrowed types before E2 are those when E1 is true, and before E3 those when E1 is false.
- The narrowed type of x after E is the union of the one after E2 and the one after E3.

Lean: `ifElse` in [Constructs.lean](../proof/type-narrowing/TypeNarrowing/Constructs.lean).

### If E is a function or method call

- The operands are evaluated in order, as in the last rule of this section.
- No narrowed type changes. The call can assign only a variable that is captured and not stable, and such a variable
  already has its declared type.
- If the static type of E is `never`, E does not complete. The type resolver uses this for an expression statement: see
  section 3.

Lean: `call`, `callNever` in [Constructs.lean](../proof/type-narrowing/TypeNarrowing/Constructs.lean);
`Run.keeps_stable` in [Sound.lean](../proof/type-narrowing/TypeNarrowing/Sound.lean).

### If E is an anonymous function with body B

- Every variable that B refers to is captured after E.
- Before B, a stable variable of an enclosing function has its narrowed type before E. Every other variable has its
  declared type.
- Nothing that B narrows or assigns changes a narrowed type after E.

B may run at any later time. A stable variable still has the same value then. Any other variable may have been
assigned.

The same rule applies to a named worker. The Lean model has no workers.

Lean: `lambda`, `bodyStart` in [Constructs.lean](../proof/type-narrowing/TypeNarrowing/Constructs.lean) and
[Basic.lean](../proof/type-narrowing/TypeNarrowing/Basic.lean); `closure_body_safe` in
[Sound.lean](../proof/type-narrowing/TypeNarrowing/Sound.lean); `mutable_capture_not_checked`, `body_reads_wrong`
in [Capture.lean](../proof/type-narrowing/TypeNarrowing/Capture.lean).

```ballerina
function f(int|string p) {
    int|string x = 1;
    if p is int && x is int {
        var g = function () returns int => p;   // OK: p is a parameter
        var h = function () returns int => x;   // error: x may be assigned before h runs
    }
}
```

### If E has any other form with operands E1, …, En

- The narrowed types before E1 are those before E, and before Ei those after Ei-1.
- The narrowed types after E are those after En.
- When E is true and when E is false, the narrowed types are those after E. E narrows nothing.
- E uses the value and the narrowed type each operand had when it was evaluated, also if a later operand assigns the
  variable.

Lean: `other`, `value`, `seq`, `operand` in
[Constructs.lean](../proof/type-narrowing/TypeNarrowing/Constructs.lean).

### If E is a query expression

- The narrowed types before the clauses are those after the first collection.
- After `where E1`, what is evaluated for each row has the narrowed types when E1 is true.
- The expressions after `limit` and `collect` are evaluated once, also when no row passed. For them a `where` clause
  narrows only the variables the query declares.
- The narrowed types after E are those before the clauses.

Lean: `queryStmt`, `query_row_narrowed`, `query_fin_not_narrowed` in
[Derived.lean](../proof/type-narrowing/TypeNarrowing/Derived.lean).

### Annotations

The value of an annotation on a local type descriptor, variable or anonymous function is checked with the narrowed types
of the place where it is written. It changes no narrowed type.

Lean: `annot`, `annot_exact` in [Constructs.lean](../proof/type-narrowing/TypeNarrowing/Constructs.lean) and
[Exact.lean](../proof/type-narrowing/TypeNarrowing/Exact.lean).

## 3. Statements

### If S has the form `{ S1 S2 … Sn }`

- The narrowed types before S1 are those before S, and before Si those after Si-1.
- The narrowed types after S are those after Sn.

Lean: `seq`, `skip` in [Constructs.lean](../proof/type-narrowing/TypeNarrowing/Constructs.lean).

### If S has the form `x = E;`

- The narrowed types before E are those before S.
- The narrowed type of x after S is its declared type `Dx`. The type of E is not used.
- Any other variable is as after E.
- x is recorded as **assigned**. The loop rule uses this.

A compound assignment `x op= E` and a destructuring assignment are the same, for every variable they assign.
Destructuring assignment is not supported yet.

Without an assignment, no statement widens a narrowed type: a variable that is not assigned in S and is not captured
in S is at least as narrow after S as before it.

Lean: `assign`, `setD` in [Constructs.lean](../proof/type-narrowing/TypeNarrowing/Constructs.lean) and
[Basic.lean](../proof/type-narrowing/TypeNarrowing/Basic.lean); `narrowing_lasts`, `Nx_frame` in
[Sound.lean](../proof/type-narrowing/TypeNarrowing/Sound.lean).

```ballerina
function f() {
    int|string x = next();
    if x is int {
        x = 2;
        int i = x;      // error: x is int|string after the assignment
    }
}
```

### If S has the form `if E B1 else B2`

- The narrowed types before B1 are those when E is true, and before B2 those when E is false.
- The narrowed type of x after S is the union of the one after B1 and the one after B2.

An `if` without `else` has an empty block as its `else`, and `else if` is a nested `if`.

Lean: `ifElse` in [Constructs.lean](../proof/type-narrowing/TypeNarrowing/Constructs.lean).

```ballerina
function f(int|string x) {
    if x is string {
        return;
    }
    int i = x;          // OK: the first block is unreachable at its end
}
```

### If S has the form `match E { P1 if G1 => B1 … Pn if Gn => Bn }`

The clauses are tried in order. For the clause `Pi if Gi => Bi`:

- If E is a variable x and Pi is a constant c of a simple type: Pi narrows as `x == c`. If Pi is the wildcard `_`, it
  narrows as `x is any`.
- If E is a variable x and Pi is a constant c of a structured type: when Pi matches, the narrowed type of x is the union
  of `Tx & T`, where T is the type of c, and the mutable values of `Tx` of the same basic type. When it does not match,
  it is `Tx - T`.
- If E is not a variable, Pi narrows nothing.
- The narrowed types before Gi are those when Pi matches.
- The narrowed types before Bi are those when Gi is true.
- If the clause has no guard, the narrowed types before the next clause are those when Pi does not match.
- If the clause has a guard, the narrowed types before the next clause are those before this clause, together with
  what the false outcome of Gi captures.
- The narrowed type of x after S is the union of the one after every Bi and, unless the clauses match every value,
  the one before the first clause, together with what the guards capture.

In the last two rules the type resolver is wider than the Lean rule. The Lean rule starts the next clause after a
guard from the union of the false outcome of the pattern and the false outcome of the guard, and the code after a
match that is not exhaustive from the false outcome of the last clause. The type resolver uses the state before
the clause in place of the false outcome of the pattern, and still joins the false outcome of the guard.
`narrowF_le` shows that the state before a clause is wider than the false outcome of its pattern, so the result is
wider than the Lean rule gives.

A constant pattern compares with `==`. A mutable list that has the members of c at that time matches, and can have
others later, so the match says nothing about its type. The type of c is immutable, so the mutable values are not
in `Tx & T`.

Lean: `eqTest`, `matchClauses`, `matchExhaustive`, `matchNonExhaustive`, `match_const_narrowed`,
`match_body_narrowed`, `match_guard_narrowed`, `match_rest_narrowed`, `match_body_not_narrowed`, `narrowF_le` in
[Derived.lean](../proof/type-narrowing/TypeNarrowing/Derived.lean).

```ballerina
function f(1|2|string x) {
    match x {
        1 => {
            1 a = x;            // OK
        }
        _ => {
            2|string b = x;     // OK: 1 is taken out
        }
    }
}
```

### If S has the form `while E B`

- x is captured before E if x is captured before S or an anonymous function in E or B refers to x.
- No variable counts as assigned before E. Otherwise the narrowed types before E are those before S.
- The narrowed types before B are those when E is true.
- The narrowed type of x after S is the union of
  - the one when E is false,
  - the one before every `break` that exits S, and
  - the one after B.
- **Compile-time error.** It is an error if a variable is assigned in B on a path that reaches the end of B or a
  `continue` of S, and the variable was narrowed before S: its narrowed type before E is not its declared type.

The narrowed types before E are those of the first iteration. The error makes them hold on every later iteration
too. A variable that is not assigned on a path back to E is at least as narrow there as it was before E. A variable
that is assigned on such a path was not narrowed before E.

The rule is about the assignment, not about the type at the end of B. Narrowing the variable again after the
assignment does not remove the error.

Lean: `whileStmt`, `loopOk`, `clearAsg`, `withAsg` in
[Constructs.lean](../proof/type-narrowing/TypeNarrowing/Constructs.lean) and
[Basic.lean](../proof/type-narrowing/TypeNarrowing/Basic.lean); `loop_reads_wrong`, `loop_not_checked`,
`loop_passes_without_loop_rule`, `loop_renarrow_not_checked`, `loop_break_checked`, `loop_break_safe`,
`loop_break_then_ref_not_checked` in [Loop.lean](../proof/type-narrowing/TypeNarrowing/Loop.lean).

```ballerina
function f(boolean c) {
    int|string x = next();
    if x is int {
        while c {
            int i = x;      // x is int on the first iteration
            x = next();     // error: x was narrowed outside the loop
            if x is string {
                return;
            }               // x is int again here, and it is still an error
        }
    }
}

function g(boolean c) {
    int|string x = next();
    if x is int {
        while c {
            int i = x;
            x = next();     // OK: this path does not reach the end of the body
            break;
        }
        int j = x;          // error: x is int|string after the loop
    }
}
```

### If S has the form `foreach T P in E B`

- The narrowed types before E are those before S.
- The rest is the rule for `while`, with the state after E in place of the outcomes of the condition: B starts from
  it, and it is one of the points in the union after S.
- P is declared again for each member, so a stable variable in P is stable.

Lean: `foreachStmt`, `foreach_keeps_entry` in [Derived.lean](../proof/type-narrowing/TypeNarrowing/Derived.lean).

### If S has the form `break;`, `continue;`, `return E;`, `panic E;`, `fail E;`

- The narrowed types before E are those before S.
- The point after S is unreachable.
- `fail E;` is a fail point, with the narrowed types after E. See section 4.

The Lean model has no `fail` statement. `fail E;` is `check` of an expression that always fails. `fail` is not
supported yet.

Lean: `breakStmt`, `continueStmt`, `returnStmt`, `panicStmt` in
[Constructs.lean](../proof/type-narrowing/TypeNarrowing/Constructs.lean).

### Any other statement

A local variable declaration `T v = E;` and an expression statement follow the last rule of section 2. The declared
variable has its declared type after the statement. The point after an expression statement `E;` is unreachable if the
static type of E is `never`, as for `checkpanic` of an error.

## 4. Failure: check and on fail

### If E has the form `check E1`

- The narrowed types after E are those after E1.
- E is a **fail point**, with the narrowed types after E1.

Lean: `check` in [Constructs.lean](../proof/type-narrowing/TypeNarrowing/Constructs.lean).

### If S has the form `S1 on fail T P H`

- The narrowed type of x before H is the union of the ones at every fail point of S1 that is not inside a nested
  `on fail` or an anonymous function. If S1 has no fail point, H is unreachable.
- The narrowed type of x after S is the union of the one after S1 and the one after H.

Lean: `onFail` in [Constructs.lean](../proof/type-narrowing/TypeNarrowing/Constructs.lean); `onFail_reads_wrong`,
`onFail_not_checked`, `onFail_first_checked` in
[Failure.lean](../proof/type-narrowing/TypeNarrowing/Failure.lean).

```ballerina
function f() {
    int|string x = next();
    if x is int {
        do {
            x = next();
            check g();
        } on fail {
            int i = x;      // error: x was assigned before the check
        }
    }
}
```

`on fail` is not supported yet: it is rejected before type resolution, so this rule has no test.

## 5. The compile-time errors

The rules give two errors of their own:

- the loop error in section 3;
- a reference to x is typed with the narrowed type of x, so any use that the narrowed type does not allow is the
  usual type error. This includes the body of an anonymous function, checked from the types in section 2.

Lean: `Checked` in [Constructs.lean](../proof/type-narrowing/TypeNarrowing/Constructs.lean).

## 6. What is proved

- After any run of a function body that has no error, the value of every variable belongs to its narrowed type at
  the point the run reached (`N_sound`).
- No reference reads a value outside its static type (`no_ill_typed_read`).
- The body of an anonymous function is safe whenever it is called (`closure_body_safe`).
- A variable that is not assigned in a construct and is not captured in it is at least as narrow after it as
  before (`narrowing_lasts`).

- For references, member reads, member assignments and calls of function values, the rules reject only what can go wrong
  ([Exact.lean](../proof/type-narrowing/TypeNarrowing/Exact.lean)).

The proof does not depend on definite assignment. A variable with no value yet satisfies the claim trivially.

It is not proved that the type resolver implements these rules. It was compared with them by reading it. See the
limits in the [proof README](../proof/type-narrowing/README.md#limits).

## 7. Differences from the specification

| Case | Specification | Here |
|---|---|---|
| `x is T` false | The read-only difference of `Tx` and `T` | The plain difference. It is sound because the test is on the inherent type |
| After a loop | The narrowed type before the loop | The union in the `while` rule. For a variable that is not assigned in the loop, this is at least as narrow |
| Condition of a singleton boolean type | No rule | The other outcome is unreachable |
| Call, anonymous function | A narrowing ends where the variable may have been assigned | The rules for captured variables |
| `on fail` | No rule | The union of the fail points |
| `x == c` with a structured constant | The read-only intersection | No narrowing |
| `where` clause of a query | Narrows the following clauses | Does not narrow a variable from outside the query for `limit` and `collect`, which are evaluated once |
