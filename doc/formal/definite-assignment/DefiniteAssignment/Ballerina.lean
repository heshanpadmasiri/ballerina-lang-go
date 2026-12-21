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
import DefiniteAssignment.Sound

/-!
# The Ballerina grammar

The types below follow the productions of the grammar in the Ballerina language specification for expressions,
actions and statements, one constructor per production. They are defined recursively, as the grammar is, so they contain every Ballerina
function body. Parts of a production that cannot affect definite assignment are left out: types, names of
functions and fields, literal values and operators.

Each production is mapped to the core constructs of `Core.lean`. The static rule and the runtime behaviour of a
Ballerina construct are the rule and the behaviour of the core construct it maps to, so the soundness theorem for
the core constructs gives soundness for every Ballerina function body, with no further proof.
-/

namespace DA.Ballerina

open DA VSet

mutual

/-- `expression` and `action`. -/
inductive Expr (V : Type) : Type where
  /-- `literal`, and a reference to a constant, a function or a type. -/
  | literal
  /-- `string-template-expr`, with its interpolated expressions. -/
  | stringTemplate (es : Exprs V)
  /-- `xml-template-expr`. -/
  | xmlTemplate (es : Exprs V)
  /-- `tagged-data-template-expr`. -/
  | taggedDataTemplate (es : Exprs V)
  /-- `raw-template-expr`. -/
  | rawTemplate (es : Exprs V)
  /-- `list-constructor-expr`. -/
  | listConstructor (es : Exprs V)
  /-- `table-constructor-expr`. -/
  | tableConstructor (es : Exprs V)
  /-- `mapping-constructor-expr`, with its value, computed-name and spread expressions. -/
  | mappingConstructor (es : Exprs V)
  /-- `object-constructor-expr`, with its field initializers and its methods. -/
  | objectConstructor (fieldInits : Exprs V) (methods : Funcs V)
  /-- `new-expr`: explicit and implicit. -/
  | new (args : Exprs V)
  /-- `variable-reference-expr`, to a variable that definite assignment tracks. -/
  | variableReference (v : V)
  /-- `field-access-expr`. -/
  | fieldAccess (e : Expr V)
  /-- `optional-field-access-expr`. -/
  | optionalFieldAccess (e : Expr V)
  /-- `xml-attribute-access-expr`: required and optional. -/
  | xmlAttributeAccess (e : Expr V)
  /-- `annot-access-expr`. -/
  | annotAccess (e : Expr V)
  /-- `member-access-expr`. -/
  | memberAccess (e i : Expr V)
  /-- `function-call-expr`. The function is a `literal`, or a `variableReference` if it is held in a variable. -/
  | functionCall (f : Expr V) (args : Exprs V)
  /-- `method-call-expr`. -/
  | methodCall (e : Expr V) (args : Exprs V)
  /-- `error-constructor-expr`. -/
  | errorConstructor (args : Exprs V)
  /-- `explicit-anonymous-function-expr`. -/
  | explicitAnonymousFunction (f : Func V)
  /-- `infer-anonymous-function-expr`. -/
  | inferAnonymousFunction (params : List V) (body : Expr V)
  /-- `let-expr` with one declaration. Several declarations nest. -/
  | letExpr (vs : List V) (value body : Expr V)
  /-- `type-cast-expr` and `type-cast-action-or-expr`. -/
  | typeCast (e : Expr V)
  /-- `typeof-expr`. -/
  | typeof (e : Expr V)
  /-- `unary-numeric-expr`. -/
  | unaryNumeric (e : Expr V)
  /-- `unary-logical-expr`. -/
  | unaryLogical (e : Expr V)
  /-- `multiplicative-expr`. -/
  | multiplicative (a b : Expr V)
  /-- `additive-expr`. -/
  | additive (a b : Expr V)
  /-- `shift-expr`. -/
  | shift (a b : Expr V)
  /-- `range-expr`. -/
  | range (a b : Expr V)
  /-- `relational-expr`. -/
  | relational (a b : Expr V)
  /-- `is-expr`. -/
  | isExpr (e : Expr V)
  /-- `equality-expr`. -/
  | equality (a b : Expr V)
  /-- `binary-bitwise-expr`: and, xor and or. -/
  | binaryBitwise (a b : Expr V)
  /-- `logical-expr`: `a && b` and `a || b`. -/
  | logical (a b : Expr V)
  /-- `ternary-conditional-expr`: `c ? a : b`. -/
  | conditional (c a b : Expr V)
  /-- `nil-conditional-expr`: `a ?: b`. -/
  | nilConditional (a b : Expr V)
  /-- `checking-expr` and `checking-action-or-expr` with `check`. -/
  | check (e : Expr V)
  /-- `checking-expr` and `checking-action-or-expr` with `checkpanic`. -/
  | checkpanic (e : Expr V)
  /-- `trap-expr` and `trap-action-or-expr`. -/
  | trap (e : Expr V)
  /-- `query-expr`, `query-action-or-expr` and `query-action`. `isLazy` is true when the query constructs a
  stream. -/
  | query (isLazy : Bool) (q : Query V)
  /-- `xml-navigate-expr`: `xml-filter-expr` and `xml-step-expr`. -/
  | xmlNavigate (e : Expr V)
  /-- `transactional-expr`. -/
  | transactional
  /-- `start-action`. -/
  | start (e : Expr V)
  /-- `wait-action`: single, multiple and alternate. -/
  | wait (es : Exprs V)
  /-- `send-action`: synchronous and asynchronous. -/
  | send (e : Expr V)
  /-- `receive-action`: single and multiple. -/
  | receive
  /-- `flush-action`. -/
  | flush
  /-- `client-remote-method-call-action`. -/
  | clientRemoteMethodCall (e : Expr V) (args : Exprs V)
  /-- `client-resource-access-action`. -/
  | clientResourceAccess (e : Expr V) (args : Exprs V)
  /-- `commit-action`. -/
  | commit

/-- A list of expressions. -/
inductive Exprs (V : Type) : Type where
  | nil
  | cons (e : Expr V) (rest : Exprs V)

/-- `lvexpr`: the target of an assignment. -/
inductive LExpr (V : Type) : Type where
  /-- `variable-reference-lvexpr`. -/
  | variable (v : V)
  /-- `field-access-lvexpr`. -/
  | field (l : LExpr V)
  /-- `member-access-lvexpr`. -/
  | member (l : LExpr V) (i : Expr V)

/-- A function: its parameters, their default values and its body. An `expr-function-body` is a body that
returns its expression. -/
inductive Func (V : Type) : Type where
  | mk (params : List V) (defaults : Exprs V) (body : Block V)

/-- A list of functions. -/
inductive Funcs (V : Type) : Type where
  | nil
  | cons (f : Func V) (rest : Funcs V)

/-- The clauses of a query, from the current one to the last. -/
inductive Query (V : Type) : Type where
  /-- `from-clause` and `from-action-clause`, binding `vs` to each member of `e`. -/
  | fromClause (vs : List V) (e : Expr V) (rest : Query V)
  /-- `where-clause`. -/
  | whereClause (e : Expr V) (rest : Query V)
  /-- `let-clause` and `let-action-clause` with one declaration. -/
  | letClause (vs : List V) (e : Expr V) (rest : Query V)
  /-- `join-clause`: `join vs in e on l equals r`. -/
  | joinClause (vs : List V) (e l r : Expr V) (rest : Query V)
  /-- `limit-clause`. -/
  | limitClause (e : Expr V) (rest : Query V)
  /-- `order-by-clause`. -/
  | orderByClause (keys : Exprs V) (rest : Query V)
  /-- A `group by` clause, binding `vs` to its grouping keys. The specification does not have this clause; the
  compiler accepts it. -/
  | groupByClause (vs : List V) (keys : Exprs V) (rest : Query V)
  /-- `select-clause` and `select-action-clause`, with the `on-conflict-clause`, which is a `literal` when
  absent. -/
  | selectClause (e onConflict : Expr V)
  /-- A `collect` clause. The specification does not have this clause; the compiler accepts it. -/
  | collectClause (e : Expr V)
  /-- `do-clause` of a `query-action`. -/
  | doClause (body : Block V)

/-- `statement`. -/
inductive Stmt (V : Type) : Type where
  /-- `action-stmt` and `call-stmt`. -/
  | actionOrCall (e : Expr V)
  /-- `checking-stmt`, where `e` is a `check` or a `checkpanic`. -/
  | checkingStmt (e : Expr V)
  /-- `local-init-var-decl-stmt`, declaring the variables `vs` of its binding pattern. -/
  | localInitVarDecl (vs : List V) (e : Expr V)
  /-- `local-no-init-var-decl-stmt`. -/
  | localNoInitVarDecl (v : V)
  /-- `xmlns-decl-stmt`. -/
  | xmlnsDecl
  /-- `client-decl-stmt`. -/
  | clientDecl
  /-- `assignment-stmt`. -/
  | assignment (l : LExpr V) (e : Expr V)
  /-- `compound-assignment-stmt`. -/
  | compoundAssignment (l : LExpr V) (e : Expr V)
  /-- `destructuring-assignment-stmt`, assigning to the variables `vs` of its binding pattern. -/
  | destructuringAssignment (vs : List V) (e : Expr V)
  /-- `if-else-stmt`. A missing `else` is an empty block, and `else if` is a block holding one `ifElse`. -/
  | ifElse (k : Cond) (e : Expr V) (thenBlock elseBlock : Block V)
  /-- `match-stmt`. -/
  | matchStmt (e : Expr V) (clauses : Clauses V)
  /-- `foreach-stmt`, binding `vs` to each member of `e`. -/
  | foreach (vs : List V) (e : Expr V) (body : Block V)
  /-- `while-stmt`. -/
  | whileStmt (k : Cond) (e : Expr V) (body : Block V)
  /-- `break-stmt`. -/
  | breakStmt
  /-- `continue-stmt`. -/
  | continueStmt
  /-- `fork-stmt`. Its block holds the `namedWorkerDecl`s. -/
  | fork (workers : Block V)
  /-- `named-worker-decl`, in a `fork-stmt` or a `block-function-body`. -/
  | namedWorkerDecl (body : Block V)
  /-- `panic-stmt`. -/
  | panicStmt (e : Expr V)
  /-- `return-stmt`. A `return` with no expression returns a `literal`. -/
  | returnStmt (e : Expr V)
  /-- `fail-stmt`. -/
  | failStmt (e : Expr V)
  /-- `retry-stmt`. -/
  | retry (args : Exprs V) (body : Block V)
  /-- `transaction-stmt`. -/
  | transaction (body : Block V)
  /-- `retry-transaction-stmt`. -/
  | retryTransaction (args : Exprs V) (body : Block V)
  /-- `rollback-stmt`. A `rollback` with no expression has a `literal`. -/
  | rollback (e : Expr V)
  /-- `do-stmt`. -/
  | doStmt (body : Block V)
  /-- `lock-stmt`. -/
  | lock (body : Block V)
  /-- `stmt-with-on-fail`: a `do`, `match`, `foreach`, `while` or `lock` statement with an `on-fail-clause`, which
  binds `vs` to the error. -/
  | onFail (s : Stmt V) (vs : List V) (handler : Block V)

/-- `statement-block`: a sequence of statements. -/
inductive Block (V : Type) : Type where
  | nil
  | cons (s : Stmt V) (rest : Block V)

/-- The `match-clause`s of a `match-stmt`, from the current one to the last. -/
inductive Clauses (V : Type) : Type where
  | nil
  /-- A clause whose patterns bind `vs`. A missing `match-guard` is a `literal`. -/
  | cons (vs : List V) (guard : Expr V) (body : Block V) (rest : Clauses V)

end

variable {V : Type}

/-- Declares `vs`, gives each of them a value, and runs `c` in their scope. This is how a parameter, a `foreach`
variable, a pattern variable or an `on fail` variable is bound. -/
def bound (vs : List V) (c : C V) : C V :=
  .decl vs (.seq (.assign vs .leaf) c)

/-- Runs `c` once for each member of a collection, with `vs` bound to the member. Asking the collection for its
next member can panic, and fails if the collection is a stream that ends with an error. -/
def each (vs : List V) (c : C V) : C V :=
  .loop .any (.check (.op .leaf)) (bound vs c)

/-- Runs `c` or skips it. -/
def optional (c : C V) : C V :=
  .alt c .leaf

mutual

/-- The core construct for an expression or action. -/
def Expr.core : Expr V → C V
  | .literal => .leaf
  | .stringTemplate es => .op es.core
  | .xmlTemplate es => .op es.core
  | .taggedDataTemplate es => .op es.core
  | .rawTemplate es => .op es.core
  | .listConstructor es => .op es.core
  | .tableConstructor es => .op es.core
  | .mappingConstructor es => .op es.core
  | .objectConstructor fieldInits methods => .op (.seq fieldInits.core methods.core)
  | .new args => .op args.core
  | .variableReference v => .ref v
  | .fieldAccess e => .op e.core
  | .optionalFieldAccess e => .op e.core
  | .xmlAttributeAccess e => .op e.core
  | .annotAccess e => .op e.core
  | .memberAccess e i => .op (.seq e.core i.core)
  | .functionCall f args => .op (.seq f.core args.core)
  | .methodCall e args => .op (.seq e.core args.core)
  | .errorConstructor args => .op args.core
  | .explicitAnonymousFunction f => .closure f.core
  | .inferAnonymousFunction params body => .closure (bound params (.ret body.core))
  | .letExpr vs value body => .decl vs (.seq (.assign vs value.core) body.core)
  | .typeCast e => .op e.core
  | .typeof e => .op e.core
  | .unaryNumeric e => .op e.core
  | .unaryLogical e => .op e.core
  | .multiplicative a b => .op (.seq a.core b.core)
  | .additive a b => .op (.seq a.core b.core)
  | .shift a b => .op (.seq a.core b.core)
  | .range a b => .op (.seq a.core b.core)
  | .relational a b => .op (.seq a.core b.core)
  | .isExpr e => .op e.core
  | .equality a b => .op (.seq a.core b.core)
  | .binaryBitwise a b => .op (.seq a.core b.core)
  | .logical a b => .seq a.core (optional b.core)
  | .conditional c a b => .ite .any c.core a.core b.core
  | .nilConditional a b => .seq a.core (optional b.core)
  | .check e => .check e.core
  | .checkpanic e => .op e.core
  | .trap e => .trap e.core
  | .query isLazy q => if isLazy then .closure q.core else q.core
  | .xmlNavigate e => .op e.core
  | .transactional => .leaf
  | .start e => .op e.core
  | .wait es => .op es.core
  | .send e => .op e.core
  | .receive => .op .leaf
  | .flush => .op .leaf
  | .clientRemoteMethodCall e args => .op (.seq e.core args.core)
  | .clientResourceAccess e args => .op (.seq e.core args.core)
  | .commit => .op .leaf

/-- Evaluates the expressions in order. -/
def Exprs.core : Exprs V → C V
  | .nil => .leaf
  | .cons e rest => .seq e.core rest.core

/-- The core construct that evaluates an `lvexpr` to the value it holds. -/
def LExpr.core : LExpr V → C V
  | .variable v => .ref v
  | .field l => .op l.core
  | .member l i => .op (.seq l.core i.core)

/-- The core construct for a function body, with its parameters bound. -/
def Func.core : Func V → C V
  | .mk params defaults body => bound params (.seq defaults.core body.core)

/-- Creates each of the functions. -/
def Funcs.core : Funcs V → C V
  | .nil => .leaf
  | .cons f rest => .seq (.closure f.core) rest.core

/-- The core construct for the clauses of a query. -/
def Query.core : Query V → C V
  | .fromClause vs e rest => .seq e.core (each vs rest.core)
  | .whereClause e rest => .seq e.core (optional rest.core)
  | .letClause vs e rest => .decl vs (.seq (.assign vs e.core) rest.core)
  | .joinClause vs e l r rest =>
      .seq e.core (each vs (.seq (.op (.seq l.core r.core)) (optional rest.core)))
  | .limitClause e rest => .seq (.op e.core) rest.core
  | .orderByClause keys rest => .seq (.op keys.core) rest.core
  | .groupByClause vs keys rest => .seq (.op keys.core) (bound vs rest.core)
  | .selectClause e onConflict => .op (.seq e.core onConflict.core)
  | .collectClause e => .op e.core
  | .doClause body => body.core

/-- The core construct for statement `s` followed by `rest`, the remaining statements of its block. `rest` is
passed in because it is the scope of a variable that `s` declares. -/
def Stmt.core : Stmt V → C V → C V
  | .actionOrCall e, rest => .seq e.core rest
  | .checkingStmt e, rest => .seq e.core rest
  | .localInitVarDecl vs e, rest => .decl vs (.seq (.assign vs e.core) rest)
  | .localNoInitVarDecl v, rest => .decl [v] rest
  | .xmlnsDecl, rest => rest
  | .clientDecl, rest => rest
  | .assignment l e, rest =>
      match l with
      | .variable v => .seq (.assign [v] e.core) rest
      | .field l' => .seq (.op (.seq l'.core e.core)) rest
      | .member l' i => .seq (.op (.seq (.seq l'.core i.core) e.core)) rest
  | .compoundAssignment l e, rest =>
      match l with
      | .variable v => .seq (.assign [v] (.op (.seq (.ref v) e.core))) rest
      | .field l' => .seq (.op (.seq (.op l'.core) e.core)) rest
      | .member l' i => .seq (.op (.seq (.op (.seq l'.core i.core)) e.core)) rest
  | .destructuringAssignment vs e, rest => .seq (.assign vs e.core) rest
  | .ifElse k e thenBlock elseBlock, rest => .seq (.ite k e.core thenBlock.core elseBlock.core) rest
  | .matchStmt e clauses, rest => .seq (.seq e.core clauses.core) rest
  | .foreach vs e body, rest => .seq (.seq e.core (each vs body.core)) rest
  | .whileStmt k e body, rest => .seq (.loop k e.core body.core) rest
  | .breakStmt, rest => .seq .brk rest
  | .continueStmt, rest => .seq .cont rest
  | .fork workers, rest => .seq workers.core rest
  | .namedWorkerDecl body, rest => .seq (.closure body.core) rest
  | .panicStmt e, rest => .seq (.panic e.core) rest
  | .returnStmt e, rest => .seq (.ret e.core) rest
  | .failStmt e, rest => .seq (.fail e.core) rest
  | .retry args body, rest => .seq (.seq args.core (.retry body.core)) rest
  | .transaction body, rest => .seq body.core rest
  | .retryTransaction args body, rest => .seq (.seq args.core (.retry body.core)) rest
  | .rollback e, rest => .seq (.op e.core) rest
  | .doStmt body, rest => .seq body.core rest
  | .lock body, rest => .seq body.core rest
  | .onFail s vs handler, rest => .seq (.onFail (s.core .leaf) (bound vs handler.core)) rest

/-- The core construct for a sequence of statements. -/
def Block.core : Block V → C V
  | .nil => .leaf
  | .cons s rest => s.core rest.core

/-- The core construct for match clauses. Either the clause matches and its guard holds, so its body runs; or
the guard is evaluated or not, and the remaining clauses are tried. -/
def Clauses.core : Clauses V → C V
  | .nil => .leaf
  | .cons vs guard body rest =>
      .alt (bound vs (.seq guard.core body.core)) (.seq (optional (bound vs guard.core)) rest.core)

end

/-- **Soundness for Ballerina.** For every sequence of Ballerina statements, the static result is sound for
everything the statements can do at runtime. -/
theorem sound (b : Block V) {s x : VSet V} (h : s ⊆ x) : Sound (F b.core s) (G b.core x) :=
  DA.sound b.core s x h

/-- A function is accepted when, starting from the variables `s` that are assigned before any call, every
variable reference in its defaults and body is to a definitely assigned variable. -/
def Func.Accepted (f : Func V) (s : VSet V) : Prop :=
  (F f.core s).ok

/-- No execution of an accepted function reads a variable that has no value. -/
theorem Func.no_uninitialized_read (f : Func V) {s x : VSet V} (h : s ⊆ x) (hok : f.Accepted s) :
    ¬ (G f.core x).bad :=
  DA.no_uninitialized_read h hok

/-- If the static rule says the variables `req` are definitely assigned both where a function's body completes
normally and where it returns, every execution that leaves the function either way has assigned them. This is
the check for a module's `init` function and its uninitialized module-level variables. -/
theorem Func.assigns_on_return (f : Func V) {s x y req : VSet V} {e : Exit} (h : s ⊆ x)
    (hn : req ⊆ (F f.core s).out .normal) (hr : req ⊆ (F f.core s).out .ret)
    (he : e = .normal ∨ e = .ret) (hy : (G f.core x).out e y) : req ⊆ y := by
  have hs := DA.definitely_assigned h hy
  cases he with
  | inl he => subst he; exact sub_trans hn hs
  | inr he => subst he; exact sub_trans hr hs

end DA.Ballerina
