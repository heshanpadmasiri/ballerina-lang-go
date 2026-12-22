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
import DefiniteAssignment.Basic

/-!
# Ballerina constructs, F and G

`C` is the type of Ballerina constructs: one constructor for each production of the expression, action and
statement grammar of the language specification. It is defined recursively, as the grammar is, so it contains
every Ballerina function body.

`F c s` is the set of variables definitely assigned at the end of `c` when `s` is definitely assigned before it.
`G c x` is the possible sets of variables that have a value at the end of `c` when `x` is the set that has a
value before it. Both are defined by recursion on `c`, one equation per construct.
-/

namespace DA

open VSet

/-- Where the target of a call, a function reference or a `new` is defined. -/
inductive Defined where
  /-- In the module that contains the construct. -/
  | here
  /-- In a module that this module imports. -/
  | imported
  deriving Repr, DecidableEq

/-- The three ways to build a record value, by where its type is defined and whether a field default runs. -/
inductive RecordCons where
  /-- A record type of an imported module. Its defaults can read no variable of this module. -/
  | imported
  /-- A record type of this module, leaving out fields that have a default, so the defaults run. -/
  | hereWithDefaults
  /-- A record type of this module, with every field given, so no default runs. -/
  | hereAllGiven
  deriving Repr, DecidableEq

/-- Productions that leave the set unchanged, because nothing in them assigns. -/
inductive Unchanged where
  /-- `literal`. -/
  | literal
  /-- `transactional-expr`. -/
  | transactionalExpr
  /-- `xmlns-decl-stmt`. -/
  | xmlnsDeclStmt
  /-- `client-decl-stmt`. -/
  | clientDeclStmt
  /-- A `variable-reference-expr` that names a function, defined where `t` says. -/
  | functionReference (t : Defined)
  deriving Repr

/-- Productions whose body runs later or on another strand, so the body changes nothing where they appear. -/
inductive Deferred where
  /-- `explicit-anonymous-function-expr`. -/
  | explicitAnonymousFunctionExpr
  /-- `infer-anonymous-function-expr`. -/
  | inferAnonymousFunctionExpr
  /-- `method-defn`, `remote-method-defn` and `resource-method-defn` in an `object-constructor-expr`. -/
  | methodDefn
  /-- `named-worker-decl`. -/
  | namedWorkerDecl
  /-- A `query-expr` whose `query-construct-type` is `stream`: its clauses run when the stream is read. -/
  | streamQueryExpr
  deriving Repr

/-- Productions with the rule of their one part. -/
inductive Wrapper where
  /-- `( expression )` and `( action-or-expr )`. -/
  | parenthesized
  /-- `action-stmt`. -/
  | actionStmt
  /-- `call-stmt`. -/
  | callStmt
  /-- `checking-stmt`. -/
  | checkingStmt
  /-- `do-stmt`. -/
  | doStmt
  /-- `lock-stmt`. -/
  | lockStmt
  /-- `transaction-stmt`. -/
  | transactionStmt
  /-- `fork-stmt`, whose part is its `named-worker-decl`s. -/
  | forkStmt
  /-- `query-expr`, `query-action-or-expr` and `query-action`, whose part is the clauses. -/
  | queryExpr
  /-- `do-clause`. -/
  | doClause
  deriving Repr

/-- Productions that evaluate their parts in order and then perform an operation that can panic. -/
inductive Operation where
  /-- `string-template-expr`. -/
  | stringTemplateExpr
  /-- `xml-template-expr`. -/
  | xmlTemplateExpr
  /-- `tagged-data-template-expr`. -/
  | taggedDataTemplateExpr
  /-- `raw-template-expr`. -/
  | rawTemplateExpr
  /-- `list-constructor-expr`. -/
  | listConstructorExpr
  /-- `table-constructor-expr`. -/
  | tableConstructorExpr
  /-- `mapping-constructor-expr` that builds a map. -/
  | mappingConstructorExpr
  /-- `mapping-constructor-expr` that builds a record value. Its parts are the fields it gives and, when `k` is
  `hereWithDefaults`, the default expressions of the fields it leaves out, which run when the value is built. -/
  | recordConstructorExpr (k : RecordCons)
  /-- `object-constructor-expr`: its field initializers, then its method definitions. -/
  | objectConstructorExpr
  /-- `new-expr`, explicit and implicit, of a class defined where `t` says. -/
  | newExpr (t : Defined)
  /-- `field-access-expr` that is not a field of `self`. `self.x` is a `variableReferenceExpr` of kind
  `field`. -/
  | fieldAccessExpr
  /-- `optional-field-access-expr`. -/
  | optionalFieldAccessExpr
  /-- `xml-attribute-access-expr`: required and optional. -/
  | xmlAttributeAccessExpr
  /-- `annot-access-expr`. -/
  | annotAccessExpr
  /-- `member-access-expr`. -/
  | memberAccessExpr
  /-- `function-call-expr` of a function defined where `t` says. -/
  | functionCallExpr (t : Defined)
  /-- `method-call-expr` of a method defined where `t` says. -/
  | methodCallExpr (t : Defined)
  /-- A `field-access-expr` that names a method, giving a function value: a method defined where `t` says. -/
  | methodReference (t : Defined)
  /-- `error-constructor-expr`. -/
  | errorConstructorExpr
  /-- `type-cast-expr` and `type-cast-action-or-expr`. -/
  | typeCastExpr
  /-- `typeof-expr`. -/
  | typeofExpr
  /-- `unary-numeric-expr`. -/
  | unaryNumericExpr
  /-- `unary-logical-expr`. -/
  | unaryLogicalExpr
  /-- `multiplicative-expr`. -/
  | multiplicativeExpr
  /-- `additive-expr`. -/
  | additiveExpr
  /-- `shift-expr`. -/
  | shiftExpr
  /-- `range-expr`. -/
  | rangeExpr
  /-- `relational-expr`. -/
  | relationalExpr
  /-- `is-expr`. -/
  | isExpr
  /-- `equality-expr`. -/
  | equalityExpr
  /-- `binary-bitwise-expr`: and, xor and or. -/
  | binaryBitwiseExpr
  /-- `checking-expr` and `checking-action-or-expr` with `checkpanic`. -/
  | checkpanicExpr
  /-- `xml-filter-expr`. -/
  | xmlFilterExpr
  /-- `xml-step-expr`. -/
  | xmlStepExpr
  /-- `start-action`, of a function or method defined where `t` says. -/
  | startAction (t : Defined)
  /-- `wait-action`: single, multiple and alternate. -/
  | waitAction
  /-- `send-action`: synchronous and asynchronous. -/
  | sendAction
  /-- `receive-action`: single and multiple. -/
  | receiveAction
  /-- `flush-action`. -/
  | flushAction
  /-- `client-remote-method-call-action`, of a method defined where `t` says. -/
  | clientRemoteMethodCallAction (t : Defined)
  /-- `client-resource-access-action`, of a resource method defined where `t` says. -/
  | clientResourceAccessAction (t : Defined)
  /-- `commit-action`. -/
  | commitAction
  /-- `rollback-stmt`. -/
  | rollbackStmt
  /-- `assignment-stmt` and `compound-assignment-stmt` whose `lvexpr` is a `member-access-lvexpr`, or a
  `field-access-lvexpr` that is not a field of `self`. They assign to no variable. -/
  | memberAssignmentStmt
  /-- `order-by-clause`. -/
  | orderByClause
  /-- `limit-clause`. -/
  | limitClause
  /-- `select-clause` and `select-action-clause`, with the `on-conflict-clause`. -/
  | selectClause
  /-- A `collect` clause, which the compiler accepts but the specification does not have. -/
  | collectClause
  deriving Repr

/-- The four kinds of variable reference, by where the variable is declared. -/
inductive VarKind where
  /-- A local variable, declared by a construct that encloses the reference: `x`. -/
  | local
  /-- A variable of this module, declared at module level: `x`. -/
  | module
  /-- A field of the object the method runs on: `self.x`. -/
  | field
  /-- A variable of another module: `m:x`. -/
  | external
  deriving Repr, DecidableEq

/-- A Ballerina construct. `V` is the type of variables. -/
inductive C (V : Type) : Type where
  /-- An empty list, an empty `statement-block`, or an optional part that is absent. -/
  | none
  /-- `first` and then `rest`: a `statement*`, an `arg-list`, or any other list of parts in the grammar. -/
  | sequence (first rest : C V)
  /-- A production that leaves the set unchanged. -/
  | unchanged (p : Unchanged)
  /-- A read of the variable `v`, of kind `k`: a `variable-reference-expr` for a local variable, a module
  variable or a variable of another module, and a `field-access-expr` `self.x` for a field. A module variable,
  a field and a variable of another module are declared outside the function body: they have a value before
  the body runs, so they are in the set that `F` and `G` start from. The rule is the same for every kind. -/
  | variableReferenceExpr (k : VarKind) (v : V)
  /-- A production whose body runs later or on another strand. `vs` is its parameters, which have a value in
  the body. -/
  | deferred (p : Deferred) (vs : List V) (body : C V)
  /-- A production with the rule of its one part. -/
  | wrapper (p : Wrapper) (part : C V)
  /-- A production that evaluates its parts in order and then performs an operation that can panic. -/
  | operation (p : Operation) (parts : C V)
  /-- `let-expr` with one `let-var-decl`, which declares `vs`. Several declarations nest. -/
  | letExpr (vs : List V) (value body : C V)
  /-- `logical-expr`: `a && b` and `a || b`. -/
  | logicalExpr (a b : C V)
  /-- `nil-conditional-expr`: `a ?: b`. -/
  | nilConditionalExpr (a b : C V)
  /-- `ternary-conditional-expr`: `c ? a : b`. -/
  | ternaryConditionalExpr (c a b : C V)
  /-- `checking-expr` and `checking-action-or-expr` with `check`. -/
  | checkExpr (e : C V)
  /-- `trap-expr` and `trap-action-or-expr`. -/
  | trapExpr (e : C V)
  /-- `from-clause` and `from-action-clause`, declaring `vs`. `rest` is the clauses that follow. -/
  | fromClause (vs : List V) (e rest : C V)
  /-- `where-clause`. -/
  | whereClause (e rest : C V)
  /-- `let-clause` and `let-action-clause` with one declaration, which declares `vs`. -/
  | letClause (vs : List V) (e rest : C V)
  /-- `join-clause`: `join vs in e on l equals r`. -/
  | joinClause (vs : List V) (e l r rest : C V)
  /-- A `group by` clause, declaring `vs` for its keys. The compiler accepts it; the specification does not
  have it. -/
  | groupByClause (vs : List V) (keys rest : C V)
  /-- `local-init-var-decl-stmt`, declaring the variables `vs` of its binding pattern. `rest` is the statements
  that follow it in its block, which are the scope of `vs`. -/
  | localInitVarDeclStmt (vs : List V) (e rest : C V)
  /-- `local-no-init-var-decl-stmt`, declaring `v`. `rest` is the statements that follow it in its block. -/
  | localNoInitVarDeclStmt (v : V) (rest : C V)
  /-- `assignment-stmt` whose `lvexpr` is the variable `v` of kind `k`: `x = e`, or `self.x = e` for a field. -/
  | assignmentStmt (k : VarKind) (v : V) (e : C V)
  /-- `compound-assignment-stmt` whose `lvexpr` is the variable `v` of kind `k`. It reads `v` and then assigns
  it. -/
  | compoundAssignmentStmt (k : VarKind) (v : V) (e : C V)
  /-- `destructuring-assignment-stmt`, assigning to the variables `vs` of its binding pattern. -/
  | destructuringAssignmentStmt (vs : List V) (e : C V)
  /-- `if-else-stmt`. `k` is what the static type of `e` says about it. A missing `else` is `none`, and
  `else if` is an `ifElseStmt` as the else block. -/
  | ifElseStmt (k : Cond) (e thenBlock elseBlock : C V)
  /-- `match-stmt`. -/
  | matchStmt (e clauses : C V)
  /-- `match-clause` whose patterns declare `vs`. A missing `match-guard` is `none`. `rest` is the clauses that
  follow. -/
  | matchClause (vs : List V) (guard body rest : C V)
  /-- `foreach-stmt`, declaring `vs`. -/
  | foreachStmt (vs : List V) (e body : C V)
  /-- `while-stmt`. `k` is what the static type of `e` says about it. -/
  | whileStmt (k : Cond) (e body : C V)
  /-- `break-stmt`. -/
  | breakStmt
  /-- `continue-stmt`. -/
  | continueStmt
  /-- `panic-stmt`. -/
  | panicStmt (e : C V)
  /-- `return-stmt`. A `return` with no expression has `none`. -/
  | returnStmt (e : C V)
  /-- `fail-stmt`. -/
  | failStmt (e : C V)
  /-- `retry-stmt`. `args` is the arguments of its `retry-spec`. -/
  | retryStmt (args body : C V)
  /-- `retry-transaction-stmt`. -/
  | retryTransactionStmt (args body : C V)
  /-- `stmt-with-on-fail`: a statement with an `on-fail-clause` that declares `vs` for the error. -/
  | stmtWithOnFail (stmt : C V) (vs : List V) (handler : C V)

variable {V : Type}

/-- The static rule for every way of leaving `c`. `F` is its value for leaving normally. -/
def Fx : C V → VSet V → Fs V
  | .none, s => .leave .normal s
  | .sequence first rest, s => (Fx first s).bind .normal (Fx rest)
  | .unchanged _, s => .leave .normal s
  | .variableReferenceExpr _ _, s => .read s
  | .deferred _ vs body, s => .later s (.bound vs s (Fx body))
  | .wrapper _ part, s => Fx part s
  | .operation _ parts, s => (Fx parts s).op
  | .letExpr vs value body, s =>
      ((Fx value (s \ ofList vs)).bind .normal fun n => Fx body (n ∪ ofList vs)).restore vs s
  | .logicalExpr a b, s => (Fx a s).bind .normal fun n => (Fx b n).optional n
  | .nilConditionalExpr a b, s => (Fx a s).bind .normal fun n => (Fx b n).optional n
  | .ternaryConditionalExpr c a b, s => (Fx c s).bind .normal fun n => (Fx a n).meet (Fx b n)
  | .checkExpr e, s => (Fx e s).check
  | .trapExpr e, s => (Fx e s).bind .panic (.leave .normal)
  | .fromClause vs e rest, s => (Fx e s).bind .normal fun n => .each vs n (Fx rest)
  | .whereClause e rest, s => (Fx e s).bind .normal fun n => (Fx rest n).optional n
  | .letClause vs e rest, s =>
      ((Fx e (s \ ofList vs)).bind .normal fun n => Fx rest (n ∪ ofList vs)).restore vs s
  | .joinClause vs e l r rest, s =>
      (Fx e s).bind .normal fun n =>
        .each vs n fun m =>
          ((Fx l m).bind .normal (Fx r)).op.bind .normal fun p => (Fx rest p).optional p
  | .groupByClause vs keys rest, s => (Fx keys s).op.bind .normal fun n => .bound vs n (Fx rest)
  | .localInitVarDeclStmt vs e rest, s =>
      ((Fx e (s \ ofList vs)).bind .normal fun n => Fx rest (n ∪ ofList vs)).restore vs s
  | .localNoInitVarDeclStmt v rest, s => (Fx rest (s \ ofList [v])).restore [v] s
  | .assignmentStmt _ v e, s => (Fx e s).bind .normal fun n => .leave .normal (n ∪ ofList [v])
  | .compoundAssignmentStmt _ v e, s =>
      ((Fs.read s).bind .normal (Fx e)).op.bind .normal fun n => .leave .normal (n ∪ ofList [v])
  | .destructuringAssignmentStmt vs e, s => (Fx e s).bind .normal fun n => .leave .normal (n ∪ ofList vs)
  | .ifElseStmt k e thenBlock elseBlock, s =>
      (Fx e s).bind .normal fun n => (Fx thenBlock (k.onTrue n)).meet (Fx elseBlock (k.onFalse n))
  | .matchStmt e clauses, s => (Fx e s).bind .normal (Fx clauses)
  | .matchClause vs guard body rest, s =>
      (Fs.bound vs s fun n => (Fx guard n).bind .normal (Fx body)).meet
        (((Fs.bound vs s (Fx guard)).optional s).bind .normal (Fx rest))
  | .foreachStmt vs e body, s => (Fx e s).bind .normal fun n => .each vs n (Fx body)
  | .whileStmt k e body, s => .loop k (Fx e s) (Fx body (k.onTrue (Fx e s .normal)))
  | .breakStmt, s => .leave .brk s
  | .continueStmt, s => .leave .cont s
  | .panicStmt e, s => (Fx e s).bind .normal (.leave .panic)
  | .returnStmt e, s => (Fx e s).bind .normal (.leave .ret)
  | .failStmt e, s => (Fx e s).bind .normal (.leave .fail)
  | .retryStmt args body, s => (Fx args s).bind .normal (Fx body)
  | .retryTransactionStmt args body, s => (Fx args s).bind .normal (Fx body)
  | .stmtWithOnFail stmt vs handler, s => (Fx stmt s).bind .fail fun f => .bound vs f (Fx handler)

/-- The runtime behaviour for every way of leaving `c`. `G` is its value for leaving normally. -/
def Gx : C V → VSet V → Gs V
  | .none, x => .leave .normal x
  | .sequence first rest, x => (Gx first x).bind .normal (Gx rest)
  | .unchanged _, x => .leave .normal x
  | .variableReferenceExpr _ v, x => .read v x
  | .deferred _ vs body, x => .later x fun x' => .bound vs x' (Gx body)
  | .wrapper _ part, x => Gx part x
  | .operation _ parts, x => (Gx parts x).op
  | .letExpr vs value body, x =>
      ((Gx value (x \ ofList vs)).bind .normal fun y => Gx body (y ∪ ofList vs)).restore vs x
  | .logicalExpr a b, x => (Gx a x).bind .normal fun y => (Gx b y).optional y
  | .nilConditionalExpr a b, x => (Gx a x).bind .normal fun y => (Gx b y).optional y
  | .ternaryConditionalExpr c a b, x => (Gx c x).bind .normal fun y => (Gx a y).join (Gx b y)
  | .checkExpr e, x => (Gx e x).check
  | .trapExpr e, x => (Gx e x).bind .panic (.leave .normal)
  | .fromClause vs e rest, x => (Gx e x).bind .normal fun y => .each vs y (Gx rest)
  | .whereClause e rest, x => (Gx e x).bind .normal fun y => (Gx rest y).optional y
  | .letClause vs e rest, x =>
      ((Gx e (x \ ofList vs)).bind .normal fun y => Gx rest (y ∪ ofList vs)).restore vs x
  | .joinClause vs e l r rest, x =>
      (Gx e x).bind .normal fun y =>
        .each vs y fun m =>
          ((Gx l m).bind .normal (Gx r)).op.bind .normal fun p => (Gx rest p).optional p
  | .groupByClause vs keys rest, x => (Gx keys x).op.bind .normal fun y => .bound vs y (Gx rest)
  | .localInitVarDeclStmt vs e rest, x =>
      ((Gx e (x \ ofList vs)).bind .normal fun y => Gx rest (y ∪ ofList vs)).restore vs x
  | .localNoInitVarDeclStmt v rest, x => (Gx rest (x \ ofList [v])).restore [v] x
  | .assignmentStmt _ v e, x => (Gx e x).bind .normal fun y => .leave .normal (y ∪ ofList [v])
  | .compoundAssignmentStmt _ v e, x =>
      ((Gs.read v x).bind .normal (Gx e)).op.bind .normal fun y => .leave .normal (y ∪ ofList [v])
  | .destructuringAssignmentStmt vs e, x => (Gx e x).bind .normal fun y => .leave .normal (y ∪ ofList vs)
  | .ifElseStmt k e thenBlock elseBlock, x =>
      (Gx e x).bind .normal fun y =>
        ((Gx thenBlock y).guard (k ≠ .ff)).join ((Gx elseBlock y).guard (k ≠ .tt))
  | .matchStmt e clauses, x => (Gx e x).bind .normal (Gx clauses)
  | .matchClause vs guard body rest, x =>
      (Gs.bound vs x fun y => (Gx guard y).bind .normal (Gx body)).join
        (((Gs.bound vs x (Gx guard)).optional x).bind .normal (Gx rest))
  | .foreachStmt vs e body, x => (Gx e x).bind .normal fun y => .each vs y (Gx body)
  | .whileStmt k e body, x => .loop k (Gx e) (Gx body) x
  | .breakStmt, x => .leave .brk x
  | .continueStmt, x => .leave .cont x
  | .panicStmt e, x => (Gx e x).bind .normal (.leave .panic)
  | .returnStmt e, x => (Gx e x).bind .normal (.leave .ret)
  | .failStmt e, x => (Gx e x).bind .normal (.leave .fail)
  | .retryStmt args body, x => (Gx args x).bind .normal (.retry (Gx body))
  | .retryTransactionStmt args body, x => (Gx args x).bind .normal (.retry (Gx body))
  | .stmtWithOnFail stmt vs handler, x => (Gx stmt x).bind .fail fun f => .bound vs f (Gx handler)

/-- **F.** The set of variables definitely assigned at the end of `c`, when the variables in `s` are definitely
assigned before it. It is the universal set when `c` never reaches its end. -/
def F (c : C V) (s : VSet V) : VSet V :=
  Fx c s .normal

/-- **G.** The possible sets of variables that have a value at the end of `c`, when exactly the variables in `x`
have a value before it. `G c x y` says that `y` is one of them. There is none when `c` never reaches its end. -/
def G (c : C V) (x : VSet V) : VSet V → Prop :=
  Gx c x .normal

end DA
