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
import TypeNarrowing.Sound

/-!
# The grammar of the specification

`Expression`, `Pipeline`, `Statement` and `Declaration` have a constructor for each production of the grammar that is, or
contains, code. The comment of a constructor names its production in the specification. `core` writes a production with the
constructs of `Runtime.lean`, which is where F and G are defined. So the definitions and the theorems hold for every
production, and Lean rejects this file if one of them is left out of `core`.

An argument `o : Op` is what the production computes from the values of its operands, and the typing rule of the
specification for it. An argument `T : Ty` is a static type. A variable `t` is one that no source code refers to.
-/

namespace TN

variable {V : Type}

/-! ## Binding patterns and match patterns -/

/-- A `binding-pattern`, with the variables that it declares in order. `t` holds the value that is taken apart, of static
type `T`. Each variable comes with the operation that takes its value out of `t`, however deep it is in the pattern. -/
inductive Binding (V : Type) where
  /-- `capture-binding-pattern` `x`. -/
  | capture (x : V)
  /-- `wildcard-binding-pattern` `_`. -/
  | wildcard (t : V)
  /-- `list-binding-pattern` `[x, ...y]`. -/
  | list (t : V) (T : Ty) (parts : List (Op × V))
  /-- `mapping-binding-pattern` `{f: x, ...y}`. -/
  | mapping (t : V) (T : Ty) (parts : List (Op × V))
  /-- `error-binding-pattern` `error(x, y, f = z)`. -/
  | error (t : V) (T : Ty) (parts : List (Op × V))

/-- The variable that gets the whole value. -/
def Binding.whole : Binding V → V
  | .capture x => x
  | .wildcard t | .list t _ _ | .mapping t _ _ | .error t _ _ => t

/-- The parts of the value, each with the variable for it. -/
def Binding.parts : Binding V → List (Expr V × V)
  | .capture _ | .wildcard _ => []
  | .list t T ps | .mapping t T ps | .error t T ps => ps.map fun p => (.operation p.1 (.cons (.ref t T) .nil), p.2)

/-- `T p = e;` -/
def Binding.decl (p : Binding V) (e : Expr V) : Stmt V :=
  .seq (.decl p.whole e) (p.parts.foldr (fun q s => .seq (.decl q.2 q.1) s) .empty)

/-- `let T p = e in body` -/
def Binding.letIn (p : Binding V) (e body : Expr V) : Expr V :=
  .letIn p.whole e (p.parts.foldr (fun q b => .letIn q.2 q.1 b) body)

/-- A loop that binds `p` to each member of `e`. -/
def Binding.loop (clause : Bool) (p : Binding V) (e : Expr V) (body : Stmt V) : Stmt V :=
  .foreach clause p.whole e (.seq (p.parts.foldr (fun q s => .seq (.decl q.2 q.1) s) .empty) body)

/-- A `match-pattern`, with the shapes that it matches and the variables that it declares. -/
inductive MatchPattern (V : Type) where
  /-- `var binding-pattern`. -/
  | var (P : Shape → Prop) (xs : List V)
  /-- `wildcard-match-pattern` `_`. It matches everything but an error. -/
  | wildcard
  /-- `const-pattern`. -/
  | const (s : Shape)
  /-- `list-match-pattern`. -/
  | list (P : Shape → Prop) (xs : List V)
  /-- `mapping-match-pattern`. -/
  | mapping (P : Shape → Prop) (xs : List V)
  /-- `error-match-pattern`. -/
  | error (P : Shape → Prop) (xs : List V)

def MatchPattern.shapes : MatchPattern V → Shape → Prop
  | .var P _, t | .list P _, t | .mapping P _, t | .error P _, t => P t
  | .wildcard, t => t.basic ≠ .error
  | .const s, t => t = s

def MatchPattern.vars : MatchPattern V → List V
  | .var _ xs | .list _ xs | .mapping _ xs | .error _ xs => xs
  | .wildcard | .const _ => []

/-! ## Expressions, actions and statements -/

mutual
/-- `expression`, `action` and `action-or-expr`. -/
inductive Expression (V : Type) where
  /-- `nil-literal`, `boolean-literal`, `numeric-literal`, `string-literal`. -/
  | literal (u : Value) (h : u.shape.basic.simple = true)
  /-- `byte-array-literal`. -/
  | byteArrayLiteral (T : Ty)
  /-- `string-template-expr`, with its insertions. -/
  | stringTemplate (o : Op) (insertions : Expressions V)
  /-- `xml-template-expr`. -/
  | xmlTemplate (o : Op) (insertions : Expressions V)
  /-- `tagged-data-template-expr`, such as a regular expression. -/
  | taggedDataTemplate (o : Op) (insertions : Expressions V)
  /-- `raw-template-expr`. -/
  | rawTemplate (o : Op) (insertions : Expressions V)
  /-- `list-constructor-expr`. A member can be a `spread`. -/
  | listConstructor (o : Op) (members : Expressions V)
  /-- `mapping-constructor-expr`: the expression of each `specific-field` and `spread-field`, and the two of each
  `computed-name-field`. -/
  | mappingConstructor (o : Op) (fields : Expressions V)
  /-- `table-constructor-expr`. -/
  | tableConstructor (o : Op) (rows : Expressions V)
  /-- `object-constructor-expr`: the `object-field` initializers, and then the `method-defn`, `remote-method-defn` and
  `resource-method-defn`, each of which has `self` as a parameter. `o` makes the object and calls `init`, which panics or
  gives a value. A failure in an initializer is a failure of `init`, so its error is the value of the expression. `t` is the
  error. The `type-descriptor` of a field can have defaults: `withTypeDefaults`. -/
  | objectConstructor (T : Ty) (t : V) (o : Op) (fields : Expressions V) (methods : Functions V)
  /-- `explicit-new-expr`. -/
  | explicitNew (o : Op) (args : Expressions V)
  /-- `implicit-new-expr`. -/
  | implicitNew (o : Op) (args : Expressions V)
  /-- `variable-reference-expr`, to a local variable, a parameter or `self`. `T` is the type that the compiler gives it. An
  `aggregated-variable-reference` `x` is a `spread` of a reference to the list `x`. -/
  | localVariable (x : V) (T : Ty)
  /-- `variable-reference-expr`, to a module variable, a listener, a function, a worker, a type or a class. -/
  | moduleVariable (T : Ty)
  /-- `constant-reference-expr`, to a constant of a simple type or string. -/
  | simpleConstant (u : Value) (h : u.shape.basic.simple = true)
  /-- `constant-reference-expr`, to any other constant. -/
  | structuredConstant (T : Ty)
  /-- `field-access-expr` `e.f`. -/
  | fieldAccess (o : Op) (e : Expression V)
  /-- `optional-field-access-expr` `e?.f`. -/
  | optionalFieldAccess (o : Op) (e : Expression V)
  /-- `xml-attribute-access-expr` `e.a`, `e?.a`. -/
  | xmlAttributeAccess (o : Op) (e : Expression V)
  /-- `annot-access-expr` `e.@a`. -/
  | annotAccess (o : Op) (e : Expression V)
  /-- `member-access-expr` `e[k]`, `e[k1, k2]`. -/
  | memberAccess (o : Op) (e : Expression V) (keys : Expressions V)
  /-- `function-call-expr` `f(args)`, with `positional-arg`, `named-arg`, `rest-arg`. -/
  | functionCall (o : Op) (f : Expression V) (args : Expressions V)
  /-- `method-call-expr` `e.m(args)`. -/
  | methodCall (o : Op) (e : Expression V) (args : Expressions V)
  /-- `error-constructor-expr`. -/
  | errorConstructor (o : Op) (args : Expressions V)
  /-- `explicit-anonymous-function-expr`. `defaults` is the `default-expression` of its parameters. -/
  | explicitAnonymousFunction (t : V) (defaults : Functions V) (T : Ty) (params : List V) (body : Statement V)
  /-- `infer-anonymous-function-expr` `(x) => e`. -/
  | inferAnonymousFunction (T : Ty) (params : List V) (e : Expression V)
  /-- `let-expr`. -/
  | letExpr (decls : LetDecls V) (e : Expression V)
  /-- `typeof-expr`. -/
  | typeofExpr (o : Op) (e : Expression V)
  /-- `unary-numeric-expr` `+e`, `-e`, `~e`. -/
  | unaryNumeric (o : Op) (e : Expression V)
  /-- `unary-logical-expr` `!e`. -/
  | unaryLogical (e : Expression V)
  /-- `multiplicative-expr` `a * b`, `a / b`, `a % b`. -/
  | multiplicative (o : Op) (a b : Expression V)
  /-- `additive-expr` `a + b`, `a - b`. -/
  | additive (o : Op) (a b : Expression V)
  /-- `shift-expr` `a << b`, `a >> b`, `a >>> b`. -/
  | shift (o : Op) (a b : Expression V)
  /-- `binary-bitwise-expr` `a & b`, `a ^ b`, `a | b`. -/
  | binaryBitwise (o : Op) (a b : Expression V)
  /-- `range-expr` `a ... b`, `a ..< b`. -/
  | range (o : Op) (a b : Expression V)
  /-- `relational-expr` `a < b`, `a <= b`, `a > b`, `a >= b`. -/
  | relational (o : Op) (a b : Expression V)
  /-- `is-expr` `e is T`. -/
  | isType (e : Expression V) (T : Ty)
  /-- `is-expr` `e !is T`. -/
  | isNotType (e : Expression V) (T : Ty)
  /-- `equality-expr` `a == b`. -/
  | equal (a b : Expression V)
  /-- `equality-expr` `a != b`. -/
  | notEqual (a b : Expression V)
  /-- `equality-expr` `a === b`, `a !== b`. -/
  | exactEqual (o : Op) (a b : Expression V)
  /-- `logical-and-expr` `a && b`. -/
  | logicalAnd (a b : Expression V)
  /-- `logical-or-expr` `a || b`. -/
  | logicalOr (a b : Expression V)
  /-- `ternary-conditional-expr` `c ? a : b`. -/
  | ternary (c a b : Expression V)
  /-- `nil-conditional-expr` `a ?: b`. -/
  | nilConditional (a b : Expression V)
  /-- `( e )`. -/
  | parenthesized (e : Expression V)
  /-- `type-cast-expr` `<T>e`. -/
  | typeCast (o : Op) (e : Expression V)
  /-- `checking-expr` `check e`. -/
  | check (e : Expression V)
  /-- `checking-expr` `checkpanic e`. -/
  | checkpanic (o : Op) (e : Expression V)
  /-- `trap-expr` `trap e`. -/
  | trap (e : Expression V)
  /-- `query-select-expr` that is evaluated at once. `T` is its static type, with the errors of the clauses. -/
  | querySelect (T : Ty) (p : Pipeline V) (select : Expression V)
  /-- `query-select-expr` with an `on-conflict-clause`. -/
  | querySelectOnConflict (T : Ty) (p : Pipeline V) (select conflict : Expression V)
  /-- `query-select-expr` that constructs a stream. Its clauses run when the stream is read. -/
  | queryStream (T Tnext : Ty) (p : Pipeline V) (select : Expression V)
  /-- `query-collect-expr`. `lists` is the `aggregated variable bindings`: a new variable, of a list type, for each
  variable that the pipeline binds. -/
  | queryCollect (T : Ty) (p : Pipeline V) (lists : List V) (collect : Expression V)
  /-- `xml-filter-expr` `e.<p>`. -/
  | xmlFilter (o : Op) (e : Expression V)
  /-- `xml-step-expr` `e/<p>`, `e/*`, `e/**/<p>`. -/
  | xmlStep (o : Op) (e : Expression V)
  /-- `xml-step-expr` with an `xml-step-extend` `[k]` or `.m(args)`, which is evaluated for each item `t`,
  of type `Titem`. -/
  | xmlStepExtend (T Titem : Ty) (t : V) (step : Expression V) (o : Op) (args : Expressions V)
  /-- `transactional-expr`. -/
  | transactional (T : Ty)
  /-- `start-action`. The operands of the call are evaluated first, and the call runs later. -/
  | startAction (o : Op) (f : Expression V) (args : Expressions V)
  /-- `single-wait-action`. -/
  | singleWait (o : Op) (e : Expression V)
  /-- `multiple-wait-action`. -/
  | multipleWait (o : Op) (es : Expressions V)
  /-- `alternate-wait-action`. -/
  | alternateWait (o : Op) (es : Expressions V)
  /-- `async-send-action` `e -> w`. -/
  | asyncSend (o : Op) (e : Expression V)
  /-- `sync-send-action` `e ->> w`. -/
  | syncSend (o : Op) (e : Expression V)
  /-- `single-receive-action`, `multiple-receive-action`, `alternate-receive-action`. -/
  | receive (o : Op)
  /-- `flush-action`. -/
  | flush (o : Op)
  /-- `client-remote-method-call-action` `e->m(args)`. -/
  | remoteMethodCall (o : Op) (e : Expression V) (args : Expressions V)
  /-- `client-resource-access-action` `e->/a/[k].m(args)`: the expressions in the path, and then the arguments. -/
  | resourceAccess (o : Op) (e : Expression V) (path args : Expressions V)
  /-- `query-action` `p do s`. -/
  | queryAction (T : Ty) (p : Pipeline V) (s : Statement V)
  /-- `commit-action`. -/
  | commit (o : Op)
  /-- `annots` on an expression: the value of each `annotation`. -/
  | annotated (t : V) (annot e : Expression V)
  /-- A `type-descriptor` in an expression, with the default of a record field or of a parameter in it. -/
  | withTypeDefaults (t : V) (defaults : Functions V) (e : Expression V)

/-- Expressions in the order of evaluation. -/
inductive Expressions (V : Type) where
  | nil
  | cons (e : Expression V) (rest : Expressions V)

/-- `let-var-decl` of a `let-expr`. -/
inductive LetDecls (V : Type) where
  | nil
  | cons (p : Binding V) (e : Expression V) (rest : LetDecls V)

/-- Code that runs later: methods, named workers, defaults. `T` is the type of the value made for it, and `defaults` is the
defaults of its parameters. -/
inductive Functions (V : Type) where
  | nil
  | cons (T : Ty) (defaults : Functions V) (params : List V) (body : Statement V) (rest : Functions V)

/-- `query-pipeline`: its clauses in order. -/
inductive Pipeline (V : Type) where
  | nil
  /-- `from-clause`. -/
  | from (p : Binding V) (e : Expression V) (rest : Pipeline V)
  /-- `where-clause`. -/
  | where (e : Expression V) (rest : Pipeline V)
  /-- `let-clause`. One with more than one variable is written as several, as in the specification. -/
  | let (p : Binding V) (e : Expression V) (rest : Pipeline V)
  /-- `join-clause` `join p in e on a equals b`, or `outer join`. `T` is the type of the collection. -/
  | join (p : Binding V) (T : Ty) (e a b : Expression V) (rest : Pipeline V)
  /-- `limit-clause`. -/
  | limit (o : Op) (e : Expression V) (rest : Pipeline V)
  /-- `order-by-clause`. `t` is an entry of the list that it sorts, which is of type `T`. -/
  | orderBy (t : V) (T : Ty) (keys : Expressions V) (rest : Pipeline V)
  /-- `group-by-clause`. A `grouping-key` `var x = e` is written as a `let-clause` before it, as in the specification. `lists`
  is the aggregated variable bindings. -/
  | groupBy (t : V) (T : Ty) (keys : Expressions V) (lists : List V) (rest : Pipeline V)

/-- `statement`. -/
inductive Statement (V : Type) where
  /-- `action-stmt`. -/
  | actionStmt (e : Expression V)
  /-- `local-init-var-decl-stmt`. -/
  | localInitVarDecl (p : Binding V) (e : Expression V)
  /-- `local-no-init-var-decl-stmt`. -/
  | localNoInitVarDecl (x : V)
  /-- `local-no-init-var-decl-stmt` with `final`. The variable is declared where its one assignment is. -/
  | finalNoInitAssignment (x : V) (e : Expression V)
  /-- `xmlns-decl-stmt`. -/
  | xmlnsDecl
  /-- `assignment-stmt` to a `variable-reference-lvexpr`, a local variable. -/
  | assignVariable (x : V) (e : Expression V)
  /-- `assignment-stmt` to a module variable. -/
  | assignModuleVariable (e : Expression V)
  /-- `assignment-stmt` to a `field-access-lvexpr` or a `member-access-lvexpr`. The right side `e` is evaluated first, and
  then `left`, the expressions in the left side. In `v[k]`, `k` is evaluated before `v`. -/
  | assignMember (o : Op) (left : Expressions V) (e : Expression V)
  /-- `compound-assignment-stmt` `x += e` to a local variable. `T` is the type that the compiler gives `x`. -/
  | compoundAssignVariable (o : Op) (x : V) (T : Ty) (e : Expression V)
  /-- `compound-assignment-stmt` to a module variable, a field or a member, in the same order. -/
  | compoundAssignMember (o : Op) (left : Expressions V) (e : Expression V)
  /-- `destructuring-assignment-stmt`. `t` holds the value, and each variable is assigned its part. -/
  | destructuringAssignment (t : V) (T : Ty) (parts : List (Op × V)) (e : Expression V)
  /-- `call-stmt`. -/
  | callStmt (e : Expression V)
  /-- `checking-stmt`. -/
  | checkingStmt (e : Expression V)
  /-- `if-else-stmt`. An `else if` is an `if-else-stmt` in the `else`, and a missing `else` is an empty block. -/
  | ifElse (e : Expression V) (s t : Statement V)
  /-- `do-stmt`. -/
  | doStmt (s : Statement V)
  /-- `match-stmt`. -/
  | matchStmt (e : Expression V) (cs : MatchClauses V)
  /-- `foreach-stmt`. -/
  | foreachStmt (p : Binding V) (e : Expression V) (s : Statement V)
  /-- `while-stmt`. -/
  | whileStmt (e : Expression V) (s : Statement V)
  /-- `lock-stmt`. -/
  | lockStmt (s : Statement V)
  /-- `retry-stmt`. -/
  | retryStmt (args : Expressions V) (s : Statement V)
  /-- `transaction-stmt`. -/
  | transactionStmt (s : Statement V)
  /-- `retry-transaction-stmt`. -/
  | retryTransactionStmt (args : Expressions V) (s : Statement V)
  /-- `continue-stmt`. -/
  | continueStmt
  /-- `break-stmt`. -/
  | breakStmt
  /-- `stmt-with-on-fail`. Without a binding pattern, `p` is a `wildcard`. `T` is the type of the error. -/
  | withOnFail (s : Statement V) (t : V) (T : Ty) (p : Binding V) (h : Statement V)
  /-- `fail-stmt`. -/
  | failStmt (e : Expression V)
  /-- `rollback-stmt`, with its expression if it has one. -/
  | rollbackStmt (o : Op) (e : Expressions V)
  /-- `panic-stmt`. -/
  | panicStmt (e : Expression V)
  /-- `return-stmt`. Without an expression, `e` is the literal `()`. -/
  | returnStmt (e : Expression V)
  /-- `fork-stmt`, and `named-worker-decl` in a `block-function-body`. In a `lock-stmt` it panics. The `on-fail-clause` of
  a worker is a `withOnFail` in its body. -/
  | workers (ws : Functions V)
  /-- `statement-block`, and `block-function-body`. -/
  | block (ss : Statements V)
  /-- `annots` on a declaration. -/
  | annotatedStmt (annot : Expression V) (s : Statement V)
  /-- The `type-descriptor` of a declaration, with the defaults in it. -/
  | withTypeDefaultsStmt (defaults : Functions V) (s : Statement V)

inductive Statements (V : Type) where
  | nil
  | cons (s : Statement V) (rest : Statements V)

/-- `match-clause`, with its `match-pattern-list`. -/
inductive MatchClauses (V : Type) where
  | nil
  | clause (ps : List (MatchPattern V)) (s : Statement V) (rest : MatchClauses V)
  /-- With a `match-guard`. -/
  | guarded (ps : List (MatchPattern V)) (g : Expression V) (s : Statement V) (rest : MatchClauses V)
end

/-! ## In terms of the constructs of `Runtime.lean` -/

def Args.append : Args V → Args V → Args V
  | .nil, b => b
  | .cons e rest, b => .cons e (rest.append b)

/-- New variables, each with some value of its type. -/
def Stmt.declareAll (xs : List V) (s : Stmt V) : Stmt V := xs.foldr (fun x s => .seq (.declNoInit x) s) s

/-- Code that runs or does not run, which no type decides. -/
def Stmt.maybe (s : Stmt V) : Stmt V := .ifElse (.atom .boolean) s .empty

/-- An operation with no operands. It can panic. -/
def Expr.nullary (o : Op) : Expr V := .operation o .nil

def patternShapes (ps : List (MatchPattern V)) (t : Shape) : Prop := ∃ p, p ∈ ps ∧ p.shapes t
/-- Every pattern of a list binds the same variables. -/
def patternVars (ps : List (MatchPattern V)) : List V := (ps.head?.map (·.vars)).getD []

mutual
def Expression.core : Expression V → Expr V
  | .literal u h | .simpleConstant u h => .const u h
  | .localVariable x T => .ref x T
  | .byteArrayLiteral T | .moduleVariable T | .structuredConstant T | .transactional T => .atom T
  | .receive o | .flush o | .commit o => .nullary o
  | .stringTemplate o es | .xmlTemplate o es | .taggedDataTemplate o es | .rawTemplate o es | .listConstructor o es
  | .mappingConstructor o es | .tableConstructor o es | .explicitNew o es | .implicitNew o es | .errorConstructor o es
  | .multipleWait o es | .alternateWait o es => .operation o es.core
  | .fieldAccess o e | .optionalFieldAccess o e | .xmlAttributeAccess o e | .annotAccess o e | .typeofExpr o e
  | .unaryNumeric o e | .typeCast o e | .checkpanic o e | .xmlFilter o e | .xmlStep o e | .singleWait o e
  | .asyncSend o e | .syncSend o e => .operation o (.cons e.core .nil)
  | .multiplicative o a b | .additive o a b | .shift o a b | .binaryBitwise o a b | .range o a b | .relational o a b
  | .exactEqual o a b => .operation o (.cons a.core (.cons b.core .nil))
  | .memberAccess o e es | .functionCall o e es | .methodCall o e es | .startAction o e es
  | .remoteMethodCall o e es => .operation o (.cons e.core es.core)
  | .resourceAccess o e path args => .operation o (.cons e.core (path.core.append args.core))
  | .objectConstructor T t o fields methods =>
    .query T (.onFail (.seq fields.each (.seq methods.core (.expr (.nullary o)))) t .empty)
  | .explicitAnonymousFunction t defaults T params body => defaults.before t (.closure T params body.core)
  | .inferAnonymousFunction T params e => .closure T params (.return e.core)
  | .letExpr decls e => decls.core e.core
  | .unaryLogical e => .not e.core
  | .isType e T => .isType e.core T
  | .isNotType e T => .not (.isType e.core T)
  | .equal a b => .equal a.core b.core
  | .notEqual a b => .not (.equal a.core b.core)
  | .logicalAnd a b => .and a.core b.core
  | .logicalOr a b => .or a.core b.core
  | .ternary c a b => .ternary c.core a.core b.core
  | .nilConditional a b => .elvis a.core b.core
  | .parenthesized e => .paren e.core
  | .check e => .check e.core
  | .trap e => .trap e.core
  | .querySelect T p e => .query T (p.first (p.core (.expr e.core)))
  | .querySelectOnConflict T p e c => .query T (p.first (p.core (.seq (.expr e.core) (.maybe (.expr c.core)))))
  | .queryStream T Tnext p e => .closure T [] (.expr (.query Tnext (p.first (p.core (.expr e.core)))))
  | .queryCollect T p lists e => .query T (.seq (p.first (p.core .empty)) (.declareAll lists (.expr e.core)))
  | .xmlStepExtend T Titem t step o args =>
    .query T (.foreach true t step.core (.expr (.operation o (.cons (.ref t Titem) args.core))))
  | .queryAction T p s => .query T (p.first (p.core s.core))
  | .annotated t a e => .letIn t a.core e.core
  | .withTypeDefaults t defaults e => defaults.before t e.core

def Expressions.core : Expressions V → Args V
  | .nil => .nil
  | .cons e rest => .cons e.core rest.core

def LetDecls.core : LetDecls V → Expr V → Expr V
  | .nil, body => body
  | .cons p e rest, body => p.letIn e.core (rest.core body)

/-- The functions are made, and then `e` is evaluated. -/
def Functions.before (t : V) : Functions V → Expr V → Expr V
  | .nil, e => e
  | .cons T defaults params body rest, e => defaults.before t (.letIn t (.closure T params body.core) (rest.before t e))

/-- The functions are made. -/
def Functions.core : Functions V → Stmt V
  | .nil => .empty
  | .cons T defaults params body rest => .seq defaults.core (.seq (.expr (.closure T params body.core)) rest.core)

/-- What the clauses evaluate before they ask for a frame, and then `s`: `limit e`, and the collection and the right side of a
`join`. A clause does this before it asks the clause before it for a frame, so the last clause is first. After `limit 0`
nothing asks the clauses before it for a frame, so they do not run. -/
def Pipeline.first : Pipeline V → Stmt V → Stmt V
  | .nil, s => s
  | .from _ _ rest, s | .where _ rest, s | .let _ _ rest, s | .orderBy _ _ _ rest, s | .groupBy _ _ _ _ rest, s => rest.first s
  | .join p _ e _ b rest, s => rest.first (.seq (p.loop true e.core (.expr b.core)) s)
  | .limit o e rest, s => rest.first (.seq (.expr (.operation o (.cons e.core .nil))) (.maybe s))

/-- What the clauses do for each frame. `s` is for the frames that come out of the last one. The frames of `order by` and
`group by` go on in a second loop. A `limit` can stop the loops, as the end of a collection can. -/
def Pipeline.core : Pipeline V → Stmt V → Stmt V
  | .nil, s => s
  | .from p e rest, s => p.loop true e.core (rest.core s)
  | .where e rest, s => .ifElse e.core (rest.core s) .empty
  | .let p e rest, s => .seq (p.decl e.core) (rest.core s)
  | .join p T _ a _ rest, s => .seq (.expr a.core) (p.loop true (.atom T) (rest.core s))
  | .limit _ _ rest, s => .maybe (rest.core s)
  | .orderBy t T keys rest, s => .seq keys.each (.foreach true t (.atom T) (rest.core s))
  | .groupBy t T keys lists rest, s => .seq keys.each (.foreach true t (.atom T) (.declareAll lists (rest.core s)))

/-- Each expression is evaluated, in order. -/
def Expressions.each : Expressions V → Stmt V
  | .nil => .empty
  | .cons e rest => .seq (.expr e.core) rest.each

def Statement.core : Statement V → Stmt V
  | .actionStmt e | .callStmt e | .checkingStmt e | .assignModuleVariable e => .expr e.core
  | .localInitVarDecl p e => p.decl e.core
  | .localNoInitVarDecl x => .declNoInit x
  | .finalNoInitAssignment x e => .decl x e.core
  | .xmlnsDecl => .empty
  | .assignVariable x e => .assign x e.core
  | .assignMember o left e | .compoundAssignMember o left e => .expr (.operation o (.cons e.core left.core))
  | .compoundAssignVariable o x T e => .assign x (.operation o (.cons e.core (.cons (.ref x T) .nil)))
  | .destructuringAssignment t T parts e =>
    .seq (.decl t e.core)
      (parts.foldr (fun q s => .seq (.assign q.2 (.operation q.1 (.cons (.ref t T) .nil))) s) .empty)
  | .ifElse e s t => .ifElse e.core s.core t.core
  | .doStmt s => s.core
  | .matchStmt e cs => .match e.core cs.core
  | .foreachStmt p e s => p.loop false e.core s.core
  | .whileStmt e s => .while e.core s.core
  | .lockStmt s | .transactionStmt s => .transaction s.core
  | .retryStmt args s => .retry args.core s.core
  | .retryTransactionStmt args s => .retry args.core (.transaction s.core)
  | .continueStmt => .continue
  | .breakStmt => .break
  | .withOnFail s t T p h => .onFail s.core t (.seq (p.decl (.ref t T)) h.core)
  | .failStmt e => .fail e.core
  | .rollbackStmt o e => .expr (.operation o e.core)
  | .panicStmt e => .panic e.core
  | .returnStmt e => .return e.core
  | .workers ws => .seq (.maybe (.panic (.atom .error))) ws.core
  | .block ss => ss.core
  | .annotatedStmt a s => .seq (.expr a.core) s.core
  | .withTypeDefaultsStmt defaults s => .seq defaults.core s.core

def Statements.core : Statements V → Stmt V
  | .nil => .empty
  | .cons s rest => .seq s.core rest.core

def MatchClauses.core : MatchClauses V → Clauses V
  | .nil => .nil
  | .clause ps s rest => .clause (patternShapes ps) (patternVars ps) s.core rest.core
  | .guarded ps g s rest => .guarded (patternShapes ps) (patternVars ps) g.core s.core rest.core
end

/-! ## Module-level declarations -/

/-- `other-decl`, `import-decl` and `object-member`. No local variable is in scope in the code of one of these, apart from
the parameters of a function and the variables that the code itself declares. `defaults` is the defaults in the type descriptors. -/
inductive Declaration (V : Type) where
  | importDecl
  /-- `listener-decl`. -/
  | listener (defaults : Functions V) (e : Expression V)
  /-- `service-decl`: the expressions after `on`, the `object-field` initializers and the methods. -/
  | service (defaults : Functions V) (on fields : Expressions V) (methods : Functions V)
  /-- `function-defn`, with a `block-function-body` or an `expr-function-body`. -/
  | functionDefn (defaults : Functions V) (body : Statement V)
  /-- `function-defn` with an `external-function-body`. -/
  | externalFunctionDefn (defaults : Functions V)
  /-- `module-type-defn`, with the defaults in the type descriptor. -/
  | typeDefn (defaults : Functions V)
  /-- `module-class-defn`. -/
  | classDefn (defaults : Functions V) (fields : Expressions V) (methods : Functions V)
  /-- `module-init-var-decl`. -/
  | moduleInitVarDecl (defaults : Functions V) (e : Expression V)
  /-- `module-no-init-var-decl`, or a `configurable` variable with `?`. -/
  | moduleNoInitVarDecl (defaults : Functions V)
  /-- `module-const-decl`. -/
  | constDecl (defaults : Functions V) (e : Expression V)
  /-- `module-enum-decl`. -/
  | enumDecl (members : Expressions V)
  /-- `module-xmlns-decl`. -/
  | xmlnsDecl
  /-- `annotation-decl`. -/
  | annotationDecl (defaults : Functions V)
  /-- `annots` in the `metadata` of a declaration. -/
  | annotation (e : Expression V)

def Functions.bodies : Functions V → List (Stmt V)
  | .nil => []
  | .cons _ defaults _ body rest => body.core :: (defaults.bodies ++ rest.bodies)

def Expressions.bodies : Expressions V → List (Stmt V)
  | .nil => []
  | .cons e rest => .expr e.core :: rest.bodies

/-- The pieces of code of a declaration. Each runs on its own. -/
def Declaration.code : Declaration V → List (Stmt V)
  | .importDecl | .xmlnsDecl => []
  | .annotation e => [.expr e.core]
  | .constDecl defaults e | .listener defaults e | .moduleInitVarDecl defaults e => .expr e.core :: defaults.bodies
  | .service defaults on fields methods => defaults.bodies ++ on.bodies ++ fields.bodies ++ methods.bodies
  | .functionDefn defaults body => body.core :: defaults.bodies
  | .moduleNoInitVarDecl defaults | .externalFunctionDefn defaults | .typeDefn defaults | .annotationDecl defaults => defaults.bodies
  | .classDefn defaults fields methods => defaults.bodies ++ fields.bodies ++ methods.bodies
  | .enumDecl members => members.bodies

/-! ## F < G for the grammar -/

variable [DecidableEq V] {D : V → Ty} {A : V → Prop}

/-- **F < G for every expression and action of the grammar.** -/
theorem expression_sound (e : Expression V) {Γ : Env V} {σ τ : State V} {r : ERes} (ha : ∀ x, e.core.assigns x → A x)
    (hc : CheckE D A e.core Γ) (hs : Fine D Γ σ) (h : GE D A e.core σ r τ) :
    (∃ v, r = .val v ∧ v ∈ (FE D A e.core Γ).ty ∧ (v = .ofBool true → Fine D (FE D A e.core Γ).onTrue τ) ∧
      (v ≠ .ofBool true → Fine D (FE D A e.core Γ).onFalse τ)) ∨
    ∃ j, r = .jump j ∧ Fine D ((FE D A e.core Γ).jump j) τ := F_sound_expr ha hc hs h

/-- **F < G for every statement of the grammar.** -/
theorem statement_sound (s : Statement V) {Γ : Env V} {σ τ : State V} {r : SRes} (ha : ∀ x, s.core.assigns x → A x)
    (hc : CheckS D A s.core Γ) (hs : Fine D Γ σ) (h : GS D A s.core σ r τ) :
    (r = .normal ∧ Fine D (FS D A s.core Γ).normal τ) ∨ ∃ j, r = .jump j ∧ Fine D ((FS D A s.core Γ).jump j) τ :=
  F_sound ha hc hs h

/-- **No reference in a declaration has a value outside its type**, if each piece of its code passes the check. -/
theorem declaration_sound (d : Declaration V) (hc : ∀ s ∈ d.code, CheckS D s.assigns s (.start D)) :
    ∀ s ∈ d.code, ∀ σ τ : State V, (∀ x, σ.val x ∈ D x) → (∀ x, ¬ σ.shared x) → ¬ GS D s.assigns s σ .wrongType τ :=
  fun s hs _ _ hd hn => no_wrong_type (hc s hs) hd hn

/-! ## The productions for which F is the identity -/

/-- The productions that evaluate their operands in order and then compute a value from them. -/
def Expression.isOperation : Expression V → Prop
  | .literal .. | .byteArrayLiteral .. | .stringTemplate .. | .xmlTemplate .. | .taggedDataTemplate .. | .rawTemplate ..
  | .listConstructor .. | .mappingConstructor .. | .tableConstructor .. | .explicitNew .. | .implicitNew ..
  | .localVariable .. | .moduleVariable .. | .simpleConstant .. | .structuredConstant .. | .fieldAccess ..
  | .optionalFieldAccess .. | .xmlAttributeAccess .. | .annotAccess .. | .memberAccess .. | .functionCall ..
  | .methodCall .. | .errorConstructor .. | .typeofExpr .. | .unaryNumeric .. | .multiplicative .. | .additive ..
  | .shift .. | .binaryBitwise .. | .range .. | .relational .. | .exactEqual .. | .typeCast .. | .checkpanic ..
  | .xmlFilter .. | .xmlStep .. | .transactional .. | .startAction .. | .singleWait .. | .multipleWait ..
  | .alternateWait .. | .asyncSend .. | .syncSend .. | .receive .. | .flush .. | .remoteMethodCall ..
  | .resourceAccess .. | .commit .. => True
  | _ => False

/-- The operands. -/
def Expr.operands : Expr V → Args V
  | .operation _ args => args
  | _ => .nil

/-- **F is the identity.** After one of these productions, whatever its value, each variable has the type that it has
after the last operand. With no operand, that is the type that it has before the production. -/
theorem operation_identity (e : Expression V) (h : e.isOperation) (Γ : Env V) :
    (FE D A e.core Γ).onTrue.ty = (FArgs D A e.core.operands Γ).after.ty ∧
    (FE D A e.core Γ).onFalse.ty = (FArgs D A e.core.operands Γ).after.ty ∧
    (FE D A e.core Γ).onTrue.captured = (FArgs D A e.core.operands Γ).after.captured ∧
    (FE D A e.core Γ).onFalse.captured = (FArgs D A e.core.operands Γ).after.captured := by
  cases e <;> first | exact ⟨rfl, rfl, rfl, rfl⟩ | exact h.elim | (simp only [Expression.core, FE, Expr.operands, FArgs, EOut.of, Env.onlyIf, and_self])

/-- **G changes no variable**, apart from what other code does: in a run of an expression with no operand, each variable
keeps its value, unless the value is mutated or a closure assigns the variable. -/
theorem atom_keeps {T : Ty} {σ τ : State V} {r : ERes} (h : GE D A (.atom T) σ r τ) : OtherCode D σ τ := h.1

theorem ref_keeps {x : V} {T : Ty} {σ τ : State V} {r : ERes} (h : GE D A (.ref x T) σ r τ) : OtherCode D σ τ := h.1

/-- The same for the operation itself, after its operands. -/
theorem operation_keeps {o : Op} {args : Args V} {σ τ : State V} {v : Value}
    (h : GE D A (.operation o args) σ (.val v) τ) :
    ∃ vs σ₁, GArgs D A args σ (.vals vs) σ₁ ∧ OtherCode D σ₁ τ := by
  rcases h with ⟨_, _, h⟩ | ⟨_, h⟩ | ⟨vs, σ₁, h, ho, _⟩
  · cases h
  · cases h
  · exact ⟨vs, σ₁, h, ho⟩

end TN
