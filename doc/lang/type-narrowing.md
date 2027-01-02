# Conditional type narrowing rules

The language specification narrows the type of a local variable or parameter by the conditions that hold where it is
used ([Conditional variable type narrowing](https://ballerina.io/spec/lang/master/#conditional_variable_type_narrowing),
and [match](https://ballerina.io/spec/lang/master/#match-stmt)). Its rules do not cover every construct. This document
gives the rules that nutcracker enforces, and marks each one that is not in the specification.

The rules are defined and proved sound in Lean 4 in
[doc/proof/type-narrowing](../proof/type-narrowing/README.md). Each section names the Lean definitions that it restates.
Where this document and the Lean source disagree, the Lean source is right.

## 1. What is defined

At each point in the code, a variable `x` has a **narrowed type**. Every time execution reaches the point, the value of
`x` belongs to that type. A reference to `x` has the narrowed type as its static type.

For each expression `E` and statement `S` the rules give the narrowed type of `x`

- before each part of it,
- after `E` is true, and after `E` is false. For an `E` that is not boolean these are the same,
- after `S` completes normally,
- where a `break`, a `continue`, a failure or a panic leaves it.

A rule that does not mention a variable leaves its narrowed type as it is. At a point that execution does not reach,
every variable has type `never`. Where two paths meet, a variable has the union of its types on the two paths.

Whether a statement is reachable is not part of narrowing. The reachability analysis runs after it, uses the static types
that it gives, and reports the "unreachable code" errors. Narrowing needs only what the specification uses in its own
rules: if a statement cannot complete normally, such as `return`, it adds nothing where paths meet. For a reference inside
code that is not reached, the compiler keeps the last type of the variable instead of `never`. No value is there, so any
type is sound.

The rules use these letters: `D` is the declared type of `x`, or the type inferred for it when it is declared with `var`.
`Tx` is the narrowed type of `x` before the construct. `E1`, `E2` are the parts of an expression, `B`, `B1`, `B2`
blocks, and `T` a type.

Lean: `FE`, `FS` in [Rules.lean](../proof/type-narrowing/TypeNarrowing/Rules.lean); `Env`, `Env.join`, `Env.unreached`.

## 2. Operations on types

`T & S`, `T | S` and `T - S` are intersection, union and difference. A type here is the set of values that belong to it. A
mutable value belongs to a type only if it still does after any mutation that it allows. So `(int|string)[] - int[]` is
`(int|string)[]` without the lists whose inherent type allows only `int`. It is not the lists that hold a string now.

The specification takes a type to be a set of shapes, and uses the read-only difference, `T −ro S`. With sets of shapes a
value of type `[int|string]` belongs to `[int]|[string]`. In nutcracker it does not, so the plain difference is sound. `T -
S` above is never larger than `T −ro S`.

`T &ro S` is the read-only intersection of the specification. It is used for `match`, where a mutable value can match a
pattern without belonging to its type.

Lean: `Ty.inter`, `Ty.union`, `Ty.diff`, `Ty.interRo` in
[Values.lean](../proof/type-narrowing/TypeNarrowing/Values.lean).

## 3. Expressions

### `x is T`

- After it is true, `x` has type `Tx & T`. After it is false, `x` has type `Tx - T`.
- Its static type is `true` if `Tx - T` is empty, `false` if `Tx & T` is empty, and otherwise `boolean`. *Not in the
  specification, see [#1029](https://github.com/ballerina-platform/ballerina-spec/issues/1029).*

`E !is T` is `!(E is T)`.

### `x == E1`, `E1 == x`

If the static type of `E1` is a singleton type `T1` of a simple value or a string:

- After it is true, `x` has type `Tx & T1`. After it is false, `x` has type `Tx - T1`.

The specification does not have this for a string. `x == E1` narrows nothing if `T1` is the type of a list or a mapping
constant, since `==` is also true for a mutable value, which does not belong to `T1`. `E1 != E2` is `!(E1 == E2)`. `===`
narrows nothing.

### `!E1`

- After it is true, a variable has its type after `E1` is false. After it is false, its type after `E1` is true.

### `E1 && E2`

- Before `E2`, a variable has its type after `E1` is true.
- After it is true, its type after `E2` is true.
- After it is false, the union of its type after `E1` is false and its type after `E2` is false.

### `E1 || E2`

- Before `E2`, a variable has its type after `E1` is false.
- After it is true, the union of its type after `E1` is true and its type after `E2` is true.
- After it is false, its type after `E2` is false.

The specification writes the type after `E2` as an intersection with the type after `E1`. Here `E2` starts from the type
after `E1`, which gives the same type.

### `E1 ? E2 : E3`

- Before `E2`, a variable has its type after `E1` is true. Before `E3`, its type after `E1` is false.
- After it is true, the union of its types after `E2` is true and after `E3` is true. The same for false. *The
  specification narrows nothing after it.*

### `E1 ?: E2`

- Before `E2`, a variable has its type after `E1`.
- After it is true, the union of its types after `E1` is true and after `E2` is true. The same for false. *The
  specification narrows nothing after it.*

### `(E1)`

- The same as `E1`. *Not in the specification.* `(x) is T` does not narrow `x`.

### `check E1`, `trap E1`

- A failure leaves `check E1` with the types after `E1`.
- After `trap E1`, a variable has the union of its type after `E1` and its type where a panic leaves `E1`.

### Any other expression

- Its parts are evaluated in order, each from the types after the one before. It narrows nothing.

### The static type of an expression

- If `true` does not belong to the static type of `E`, the code that runs when `E` is true is not reached. If the static
  type of `E` is `true`, the code that runs when it is false is not reached.
- If the static type of `E` is `never`, `E` does not complete normally. *Not in the specification for these two, see
  [#1029](https://github.com/ballerina-platform/ballerina-spec/issues/1029).*

Lean: `FE`, `EOut.of`, `Ty.whenEqual`, `Ty.whenNotEqual`, `Ty.IsSingleton`, `Ty.results`, `Env.narrow`.

## 4. Assignment and capture

### `x = E`, `T x = E`, `T x`

- After it, `x` has type `D`. The narrowing of `x` ends, whatever the type of `E`.

In `x op= E`, the type of `x` as an operand is `D`, as the specification says for the left side of an assignment.

### `x[E1] = E2`, `x.f = E2`

- `E2` is evaluated first, and then the expressions on the left. So if a function in `E2` captures a variable that is assigned
  somewhere, the variable is not narrowed on the left. This does not assign `x`, so the narrowing of `x` goes on.
- If a function on the left captures such a variable, the compiler does not narrow the variable in `E2` either.
- On the left, `x` has its narrowed type. *The specification gives it its declared type.*

### A function that runs later

An anonymous function, a method of an object constructor, a named worker and a default can run at any time after the point
where they are made. If such a function captures `x`, and `x` is assigned anywhere after its declaration:

- After that point, `x` is not narrowed, and conditions do not narrow it. In the function, `x` starts with type `D`.

If `x` is never assigned after its declaration, capture does not change its narrowed type, and in the function `x` has the
narrowed type that it has where the function is made. An assignment to a `final` variable that is declared with no
initializer does not count.

*The specification says only that narrowing ends where it is possible that `x` has been assigned. This is close to the rule proposed in
[#1043](https://github.com/ballerina-platform/ballerina-spec/issues/1043): a capture counts as an assignment, unless the
variable is `final` or could have been. Here a variable that is not `final`, and is declared without an initializer and then
assigned once, counts as assigned.*

Mutation is not assignment. A closure can mutate the list or mapping that `x` holds, but a mutable value belongs to a type
only if it still does after every mutation that it allows, so this cannot take it out of the narrowed type of `x`. The
member types of `x` are not narrowed: `x[0] is int` narrows nothing.

Lean: `Env.assign`, `Env.declare`, `Env.capture`, `Env.later`, `Env.typeOf`.

## 5. Statements

### `{ S1 ... Sn }`, `do B`, `lock B`, `transaction B`

- Before each statement, a variable has its type after the one before. After the block, its type after `Sn`. *The
  specification gives `Tx` after `lock B` and `transaction B`.*

### `if E B1 else B2`

- Before `B1`, a variable has its type after `E` is true. Before `B2`, its type after `E` is false.
- After it, the union of its types after `B1` and after `B2`. A missing `else` is an empty block.

### `while E B`

- Before `E`, a variable has type `Tx`, or `D` if a function in the loop captures it and it is assigned somewhere.
- Before `B`, a variable has its type after `E` is true.
- After it, the union of its type after `E` is false and its type at each `break`. *The specification gives `Tx`, see
  [#1019](https://github.com/ballerina-platform/ballerina-spec/issues/1019).*

### `foreach T y in E B`

- Before `B`, a variable has its type after `E`, or `D` if a function in the loop captures it and it is assigned somewhere.
- After it, the union of that type and its type at each `break`. *The specification gives `Tx`.*

### Assignment in a loop

**Compile-time error.** It is an error if `x` is narrowed where the loop starts, and can have been assigned in the loop
where its block completes normally or at a `continue`. Otherwise the type of a reference in the loop would depend on
an assignment that comes after it.

```ballerina
int? x = f();
if x is int {
    while c {
        _ = x + 1;
        x = ();         // error: the next iteration reads x
    }
}
```

### `match E { ... }`

For a clause, `P` is the shapes that its patterns match, and `N` the shapes that the patterns of the unguarded clauses
before it match. A clause is unguarded if it has no guard, or if the static type of its guard is `true`.

- If `E` is `x`, then in the guard and the block of the clause, `x` has type `Tx &ro (P - N)`.
- Before the block, a variable has its type after the guard is true. Before the next clause, the union of
  its type before this one, if there is a value of the static type of `E` that `P` and `N` do not match, and its type after
  the guard is false. *The second part is not in the specification, see
  [nutcracker#163](https://github.com/ballerina-nutcracker/ballerina/issues/163).*
- If no value of the static type of `E` has a shape in `P - N`, the clause is not reached.
- After it, the union of its types after each block, and its type after the last clause did not match. If the patterns of the
  unguarded clauses match every value of the static type of `E`, the last one is not reached. *The specification gives
  `Tx`, see [#1012](https://github.com/ballerina-platform/ballerina-spec/issues/1012).*

### `break`, `continue`, `return E`, `panic E`, `fail E`

- The code after it is not reached.

### `S on fail T y B`

- Before `B`, a variable has the union of its types where a failure leaves `S`.
- After it, the union of its types after `S` and after `B`. *Not in the specification.*

### `retry B`

- Before `B`, a variable has type `Tx`, or `D` if a function in `B` captures it and it is assigned somewhere.
- After it, its type after `B`. *The specification gives `Tx`.*
- It is an error if `x` is narrowed where `B` starts, and can have been assigned where a failure leaves `B`, since `B` then
  runs again. *Not in the specification.*

Lean: `FS`, `FClauses`, `Env.clauseStart`, `Env.loopStart`, `GoesRound`.

## 6. Query expressions and query actions

A `from` clause is a loop over the clauses after it, and the rules for `foreach` apply, with the compile-time error for an
assignment in the `do` block of a query action. A `break` or `continue` in the `do` block leaves the query. A query that
constructs a stream runs later, so the rule for a function that runs later applies to its clauses (section 4).

- After `where E`, a variable has its type after `E` is true, in the clauses that run for each frame.
- The expression of `limit`, the expression after `in` of a `join`, and the expression after its `equals` are evaluated
  whether or not a frame reaches the clause. In them a variable has its type before the query. The compiler evaluates the first
  `from` before them, so a function there that captures `x` ends its narrowing in them too.
- `collect` also runs when there is no frame. In it, a variable of the function has its type after the loops. A variable
  that the query binds is a sequence of values that came through all the clauses, so its members have the type that it has
  after them.
- `order by` and `group by` start a second loop over the frames, since they take all the frames before the first one goes
  on. The types stay as they are. After `group by`, a variable that the query binds and that is not a grouping key is a
  sequence of values of the type that it had. It is an error if `x` is narrowed there and can have been assigned in the `do` block.

*The specification says that the types after `where` apply "within all following clauses".*

Lean: the README gives the statement for each clause.
