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

/-- Where the target of a call, a method reference, a `start` or a `new` is defined. -/
inductive Defined where
  /-- In the module that contains the construct. -/
  | here
  /-- In a module that this module imports. -/
  | imported
  /-- Not known: the target of a call through a function value, which is whatever function the value holds. -/
  | unknown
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
  /-- The literal `true`. -/
  | trueLiteral
  /-- The literal `false`. -/
  | falseLiteral
  /-- A `variable-reference-expr` that names a function of this module. -/
  | functionReferenceHere
  /-- A `variable-reference-expr` that names a function of an imported module. -/
  | functionReferenceImported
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
  /-- `mapping-constructor-expr` that builds a value of a record type of an imported module. Its defaults run
  imported code. -/
  | recordImported
  /-- `mapping-constructor-expr` that builds a value of a record type of this module and leaves out fields that
  have a default, so the defaults, code of this module, run. -/
  | recordHereWithDefaults
  /-- `mapping-constructor-expr` that builds a value of a record type of this module with every field given, so no
  default runs. -/
  | recordHereAllGiven
  /-- `object-constructor-expr`: its field initializers are its parts, and building the object runs its `init`
  method, code of this module, since the object's class is defined where the expression is. -/
  | objectConstructorExpr
  /-- `new-expr`, explicit and implicit, of a class of this module. -/
  | newHere
  /-- `new-expr`, explicit and implicit, of a class of an imported module. -/
  | newImported
  /-- `field-access-expr` that is not a field of `self`. `self.x` is a `fieldRef`. -/
  | fieldAccessExpr
  /-- `optional-field-access-expr`. -/
  | optionalFieldAccessExpr
  /-- `xml-attribute-access-expr`: required and optional. -/
  | xmlAttributeAccessExpr
  /-- `annot-access-expr`. -/
  | annotAccessExpr
  /-- `member-access-expr`. -/
  | memberAccessExpr
  /-- `function-call-expr` of a function of this module. -/
  | functionCallHere
  /-- `function-call-expr` of a function of an imported module. -/
  | functionCallImported
  /-- `method-call-expr` of a method of a class of this module. -/
  | methodCallHere
  /-- `method-call-expr` of a method of a class of an imported module. -/
  | methodCallImported
  /-- A `function-call-expr` whose function is a value, such as a variable of a function type: the function it
  runs is not known where it is called. -/
  | functionValueCallExpr
  /-- A `field-access-expr` that names a method of a class of this module, giving a function value. -/
  | methodReferenceHere
  /-- A `field-access-expr` that names a method of a class of an imported module, giving a function value. -/
  | methodReferenceImported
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
  /-- `start-action` of a function or method of this module. -/
  | startHere
  /-- `start-action` of a function or method of an imported module. -/
  | startImported
  /-- `wait-action`: single, multiple and alternate. -/
  | waitAction
  /-- `send-action`: synchronous and asynchronous. -/
  | sendAction
  /-- `receive-action`: single and multiple. -/
  | receiveAction
  /-- `flush-action`. -/
  | flushAction
  /-- `client-remote-method-call-action` of a method of a class of this module. -/
  | clientRemoteMethodCallHere
  /-- `client-remote-method-call-action` of a method of a class of an imported module. -/
  | clientRemoteMethodCallImported
  /-- `client-resource-access-action` of a resource method of a class of this module. -/
  | clientResourceAccessHere
  /-- `client-resource-access-action` of a resource method of a class of an imported module. -/
  | clientResourceAccessImported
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
  /-- A `configurable` module variable of this module. It has its value before the module initializes. -/
  | configurable
  deriving Repr, DecidableEq

/-- Where the code that `p` runs is defined, if it runs any. None does: taking a reference to a function runs
nothing and reads nothing, because a function always has a value. Calling that value later is a function-value
call, `functionValueCallExpr`, which is a construct of its own. -/
def Unchanged.target : Unchanged → Option Defined
  | _ => none

/-- Where the code that `p` runs is defined, if it runs any: the target of a call, a method reference,
a `start`, a `new` or a client action, and the defaults of a record type. -/
def Operation.target : Operation → Option Defined
  | .newHere => some .here
  | .newImported => some .imported
  | .functionCallHere => some .here
  | .functionCallImported => some .imported
  | .functionValueCallExpr => some .unknown
  | .methodCallHere => some .here
  | .methodCallImported => some .imported
  | .methodReferenceHere => some .here
  | .methodReferenceImported => some .imported
  | .startHere => some .here
  | .startImported => some .imported
  | .clientRemoteMethodCallHere => some .here
  | .clientRemoteMethodCallImported => some .imported
  | .clientResourceAccessHere => some .here
  | .clientResourceAccessImported => some .imported
  | .recordImported => some .imported
  | .recordHereWithDefaults => some .here
  | .objectConstructorExpr => some .here
  | _ => none

/-- A Ballerina construct. `V` is the type of variables. -/
inductive C (V : Type) : Type where
  /-- An empty list, an empty `statement-block`, or an optional part that is absent. -/
  | none
  /-- `first` and then `rest`: a `statement*`, an `arg-list`, or any other list of parts in the grammar. -/
  | sequence (first rest : C V)
  /-- A production that leaves the set unchanged. -/
  | unchanged (p : Unchanged)
  /-- `variable-reference-expr` `x` for a local variable `v`, declared by a construct that encloses it. -/
  | localRef (v : V)
  /-- `variable-reference-expr` `x` for a variable `v` of this module. -/
  | moduleRef (v : V)
  /-- `field-access-expr` `self.x` for a field `v` of the object a method runs on. -/
  | fieldRef (v : V)
  /-- `variable-reference-expr` `m:x` for a variable `v` of another module. -/
  | externalRef (v : V)
  /-- `variable-reference-expr` `x` for a `configurable` variable `v` of this module. -/
  | configurableRef (v : V)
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
  /-- `from-clause` over an iterable object of a class of this module: it calls the object's `iterator()`, then
  the iterator's `next()` before each member. -/
  | fromObjectHere (vs : List V) (e rest : C V)
  /-- `from-clause` over an iterable object of a class of an imported module. -/
  | fromObjectImported (vs : List V) (e rest : C V)
  /-- `join-clause` over an iterable object of a class of this module, calling `iterator()` and `next()`. -/
  | joinObjectHere (vs : List V) (e l r rest : C V)
  /-- `join-clause` over an iterable object of a class of an imported module. -/
  | joinObjectImported (vs : List V) (e l r rest : C V)
  /-- A `group by` clause, declaring `vs` for its keys. The compiler accepts it; the specification does not
  have it. -/
  | groupByClause (vs : List V) (keys rest : C V)
  /-- `local-init-var-decl-stmt`, declaring the variables `vs` of its binding pattern. `rest` is the statements
  that follow it in its block, which are the scope of `vs`. -/
  | localInitVarDeclStmt (vs : List V) (e rest : C V)
  /-- `local-no-init-var-decl-stmt`, declaring `v`. `rest` is the statements that follow it in its block. -/
  | localNoInitVarDeclStmt (v : V) (rest : C V)
  /-- `assignment-stmt` `x = e` to a local variable `v`. -/
  | localAssign (v : V) (e : C V)
  /-- `assignment-stmt` `x = e` to a variable `v` of this module. -/
  | moduleAssign (v : V) (e : C V)
  /-- `assignment-stmt` `self.x = e` to a field `v`. -/
  | fieldAssign (v : V) (e : C V)
  /-- `compound-assignment-stmt` `x op= e` to a local variable `v`. It reads `v` and then assigns it. -/
  | localCompound (v : V) (e : C V)
  /-- `compound-assignment-stmt` `x op= e` to a variable `v` of this module. -/
  | moduleCompound (v : V) (e : C V)
  /-- `compound-assignment-stmt` `self.x op= e` to a field `v`. -/
  | fieldCompound (v : V) (e : C V)
  /-- `destructuring-assignment-stmt`, assigning to the variables `vs` of its binding pattern. -/
  | destructuringAssignmentStmt (vs : List V) (e : C V)
  /-- `if-else-stmt`. A missing `else` is `none`, and `else if` is an `ifElseStmt` as the else block. -/
  | ifElseStmt (e thenBlock elseBlock : C V)
  /-- `match-stmt` whose clauses cover every value of `e`, so one of them always runs. The type checker decides
  this, from the clauses without a guard. `clauses` is a list of `matchClause` that ends in `noClause`. -/
  | matchExhaustive (e clauses : C V)
  /-- `match-stmt` whose clauses may leave a value of `e` out, so it can end with no clause run. -/
  | matchNonExhaustive (e clauses : C V)
  /-- `match-clause` whose patterns declare `vs`. A missing `match-guard` is `none`. `rest` is the clauses that
  follow. -/
  | matchClause (vs : List V) (guard body rest : C V)
  /-- The empty list of `match-clause`s, which ends every list of them. It has no clause to run. -/
  | noClause
  /-- `foreach-stmt`, declaring `vs`, over a list, map, table, string, XML value, stream or range. -/
  | foreachStmt (vs : List V) (e body : C V)
  /-- `foreach-stmt` over an object of a class of this module that is iterable: it calls the object's
  `iterator()` method, then the iterator's `next()` method before each iteration. -/
  | foreachObjectHere (vs : List V) (e body : C V)
  /-- `foreach-stmt` over an iterable object of a class of an imported module. -/
  | foreachObjectImported (vs : List V) (e body : C V)
  /-- `while-stmt`. -/
  | whileStmt (e body : C V)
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
  /-- `retry-stmt`. `manager` builds the retry manager of its `retry-spec`, as the `new` of the manager's class
  with the spec's arguments, so it runs that class's `init`. `shouldRetry` is the call of the manager's
  `shouldRetry` method, which runs after each attempt that fails. Each is the construct for where the class is
  defined: `newHere` and `methodCallHere` for a class of this module, the imported ones otherwise. -/
  | retryStmt (manager shouldRetry body : C V)
  /-- `retry-transaction-stmt`, with `manager` and `shouldRetry` as for `retry-stmt`. -/
  | retryTransactionStmt (manager shouldRetry body : C V)
  /-- `stmt-with-on-fail`: a statement with an `on-fail-clause` that declares `vs` for the error. -/
  | stmtWithOnFail (stmt : C V) (vs : List V) (handler : C V)

variable {V : Type}

/-- What the compiler knows about a condition from its static type: the type of the literal `true` is `true`, of
the literal `false` is `false`, and of any other construct `boolean`. `F` and the check of `if` and `while` use it.
-/
def condOf : C V → Cond
  | .unchanged .trueLiteral => .tt
  | .unchanged .falseLiteral => .ff
  | _ => .any

/-- What a condition evaluates to at runtime, read from the construct: the literal `true` always evaluates to true,
the literal `false` to false, and any other construct can evaluate to either. `G` uses it, so which branches `G`
runs is decided by the condition's construct, not by a tag or by the static type. -/
def runCond : C V → Cond
  | .unchanged .trueLiteral => .tt
  | .unchanged .falseLiteral => .ff
  | _ => .any

/-- The static type of a condition agrees with what it evaluates to. -/
theorem condOf_eq_runCond (e : C V) : condOf e = runCond e := by
  cases e <;> try rfl
  all_goals rename_i p; cases p <;> rfl

/-- The static rule for every way of leaving `c`. `F` is its value for leaving normally. -/
def Fx : C V → VSet V → Fs V
  | .none, s => .leave .normal s
  | .sequence first rest, s => (Fx first s).bind .normal (Fx rest)
  | .unchanged p, s =>
      match p.target with
      | some _ => .read s
      | none => .leave .normal s
  | .localRef _, s => .read s
  | .moduleRef _, s => .read s
  | .fieldRef _, s => .read s
  | .externalRef _, s => .read s
  | .configurableRef _, s => .read s
  | .deferred _ vs body, s => .later s (.bound vs s (Fx body))
  | .wrapper _ part, s => Fx part s
  | .operation p parts, s =>
      match p.target with
      | some _ => ((Fx parts s).bind .normal Fs.read).op
      | none => (Fx parts s).op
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
  | .fromObjectHere vs e rest, s => .overObject (Fx e s) vs (Fx rest)
  | .fromObjectImported vs e rest, s => .overObject (Fx e s) vs (Fx rest)
  | .joinObjectHere vs e l r rest, s =>
      .overObject (Fx e s) vs fun m => ((Fx l m).bind .normal (Fx r)).op.bind .normal fun p => (Fx rest p).optional p
  | .joinObjectImported vs e l r rest, s =>
      .overObject (Fx e s) vs fun m => ((Fx l m).bind .normal (Fx r)).op.bind .normal fun p => (Fx rest p).optional p
  | .groupByClause vs keys rest, s => (Fx keys s).op.bind .normal fun n => .bound vs n (Fx rest)
  | .localInitVarDeclStmt vs e rest, s =>
      ((Fx e (s \ ofList vs)).bind .normal fun n => Fx rest (n ∪ ofList vs)).restore vs s
  | .localNoInitVarDeclStmt v rest, s => (Fx rest (s \ ofList [v])).restore [v] s
  | .localAssign v e, s => (Fx e s).bind .normal fun n => .leave .normal (n ∪ ofList [v])
  | .moduleAssign v e, s => (Fx e s).bind .normal fun n => .leave .normal (n ∪ ofList [v])
  | .fieldAssign v e, s => (Fx e s).bind .normal fun n => .leave .normal (n ∪ ofList [v])
  | .localCompound v e, s =>
      ((Fs.read s).bind .normal (Fx e)).op.bind .normal fun n => .leave .normal (n ∪ ofList [v])
  | .moduleCompound v e, s =>
      ((Fs.read s).bind .normal (Fx e)).op.bind .normal fun n => .leave .normal (n ∪ ofList [v])
  | .fieldCompound v e, s =>
      ((Fs.read s).bind .normal (Fx e)).op.bind .normal fun n => .leave .normal (n ∪ ofList [v])
  | .destructuringAssignmentStmt vs e, s => (Fx e s).bind .normal fun n => .leave .normal (n ∪ ofList vs)
  | .ifElseStmt e thenBlock elseBlock, s =>
      (Fx e s).bind .normal fun n =>
        (Fx thenBlock ((condOf e).onTrue n)).meet (Fx elseBlock ((condOf e).onFalse n))
  | .matchExhaustive e clauses, s => (Fx e s).bind .normal (Fx clauses)
  | .matchNonExhaustive e clauses, s => (Fx e s).bind .normal fun n => (Fx clauses n).nonExhaustive n
  | .matchClause vs guard body rest, s =>
      (Fs.bound vs s fun n => (Fx guard n).bind .normal (Fx body)).meet
        (((Fs.bound vs s (Fx guard)).optional s).bind .normal (Fx rest))
  | .noClause, _ => fun _ => univ
  | .foreachStmt vs e body, s => (Fx e s).bind .normal fun n => .each vs n (Fx body)
  | .foreachObjectHere vs e body, s => .overObject (Fx e s) vs (Fx body)
  | .foreachObjectImported vs e body, s => .overObject (Fx e s) vs (Fx body)
  | .whileStmt e body, s => .loop (condOf e) (Fx e s) (Fx body ((condOf e).onTrue (Fx e s .normal)))
  | .breakStmt, s => .leave .brk s
  | .continueStmt, s => .leave .cont s
  | .panicStmt e, s => (Fx e s).bind .normal (.leave .panic)
  | .returnStmt e, s => (Fx e s).bind .normal (.leave .ret)
  | .failStmt e, s => (Fx e s).bind .normal (.leave .fail)
  | .retryStmt m q body, s =>
      (Fx m s).bind .normal fun n => (Fx body n).bind .fail fun f => (Fx q f).bind .normal (.leave .fail)
  | .retryTransactionStmt m q body, s =>
      (Fx m s).bind .normal fun n => (Fx body n).bind .fail fun f => (Fx q f).bind .normal (.leave .fail)
  | .stmtWithOnFail stmt vs handler, s => (Fx stmt s).bind .fail fun f => .bound vs f (Fx handler)

/-- **What code may read, by the kinds of the variables.** `κ` gives the kind of each variable, from its
declaration. Code of this module may read this module's variables, the fields of its objects and other modules'
variables; code of an imported module only variables of other modules, since imports have no cycles; a function
value may hold either. -/
def rdOf (κ : V → VarKind) : Defined → VSet V
  | .here => fun v => κ v ≠ .local
  | .imported => fun v => κ v = .external
  | .unknown => fun v => κ v ≠ .local

/-- The runtime behaviour for every way of leaving `c`. `G` is its value for leaving normally. `κ` is the
declaration table: it gives every variable its kind, and so `rdOf κ t`, the variables that code defined where `t`
says may read. A call, a method reference, a `start`, a `new`, a client action or a record built with the defaults
of this module may read any one of them. -/
def Gx (κ : V → VarKind) : C V → VSet V → Gs V
  | .none, x => .leave .normal x
  | .sequence first rest, x => (Gx κ first x).bind .normal (Gx κ rest)
  | .unchanged p, x =>
      match p.target with
      | some t => Gs.readsAny (rdOf κ t) x
      | none => .leave .normal x
  | .localRef v, x => .read v x
  | .moduleRef v, x => .read v x
  | .fieldRef v, x => .read v x
  | .externalRef v, x => .read v x
  | .configurableRef v, x => .read v x
  | .deferred _ vs body, x => .later x fun x' => .bound vs x' (Gx κ body)
  | .wrapper _ part, x => Gx κ part x
  | .operation p parts, x =>
      match p.target with
      | some t => ((Gx κ parts x).bind .normal (Gs.readsAny (rdOf κ t))).op
      | none => (Gx κ parts x).op
  | .letExpr vs value body, x =>
      ((Gx κ value (x \ ofList vs)).bind .normal fun y => Gx κ body (y ∪ ofList vs)).restore vs x
  | .logicalExpr a b, x => (Gx κ a x).bind .normal fun y => (Gx κ b y).optional y
  | .nilConditionalExpr a b, x => (Gx κ a x).bind .normal fun y => (Gx κ b y).optional y
  | .ternaryConditionalExpr c a b, x => (Gx κ c x).bind .normal fun y => (Gx κ a y).join (Gx κ b y)
  | .checkExpr e, x => (Gx κ e x).check
  | .trapExpr e, x => (Gx κ e x).bind .panic (.leave .normal)
  | .fromClause vs e rest, x => (Gx κ e x).bind .normal fun y => .each vs y (Gx κ rest)
  | .whereClause e rest, x => (Gx κ e x).bind .normal fun y => (Gx κ rest y).optional y
  | .letClause vs e rest, x =>
      ((Gx κ e (x \ ofList vs)).bind .normal fun y => Gx κ rest (y ∪ ofList vs)).restore vs x
  | .joinClause vs e l r rest, x =>
      (Gx κ e x).bind .normal fun y =>
        .each vs y fun m =>
          ((Gx κ l m).bind .normal (Gx κ r)).op.bind .normal fun p => (Gx κ rest p).optional p
  | .fromObjectHere vs e rest, x => .overObject (rdOf κ .here) (Gx κ e x) vs (Gx κ rest)
  | .fromObjectImported vs e rest, x => .overObject (rdOf κ .imported) (Gx κ e x) vs (Gx κ rest)
  | .joinObjectHere vs e l r rest, x =>
      .overObject (rdOf κ .here) (Gx κ e x) vs fun m =>
        ((Gx κ l m).bind .normal (Gx κ r)).op.bind .normal fun p => (Gx κ rest p).optional p
  | .joinObjectImported vs e l r rest, x =>
      .overObject (rdOf κ .imported) (Gx κ e x) vs fun m =>
        ((Gx κ l m).bind .normal (Gx κ r)).op.bind .normal fun p => (Gx κ rest p).optional p
  | .groupByClause vs keys rest, x => (Gx κ keys x).op.bind .normal fun y => .bound vs y (Gx κ rest)
  | .localInitVarDeclStmt vs e rest, x =>
      ((Gx κ e (x \ ofList vs)).bind .normal fun y => Gx κ rest (y ∪ ofList vs)).restore vs x
  | .localNoInitVarDeclStmt v rest, x => (Gx κ rest (x \ ofList [v])).restore [v] x
  | .localAssign v e, x => (Gx κ e x).bind .normal fun y => .leave .normal (y ∪ ofList [v])
  | .moduleAssign v e, x => (Gx κ e x).bind .normal fun y => .leave .normal (y ∪ ofList [v])
  | .fieldAssign v e, x => (Gx κ e x).bind .normal fun y => .leave .normal (y ∪ ofList [v])
  | .localCompound v e, x =>
      ((Gs.read v x).bind .normal (Gx κ e)).op.bind .normal fun y => .leave .normal (y ∪ ofList [v])
  | .moduleCompound v e, x =>
      ((Gs.read v x).bind .normal (Gx κ e)).op.bind .normal fun y => .leave .normal (y ∪ ofList [v])
  | .fieldCompound v e, x =>
      ((Gs.read v x).bind .normal (Gx κ e)).op.bind .normal fun y => .leave .normal (y ∪ ofList [v])
  | .destructuringAssignmentStmt vs e, x => (Gx κ e x).bind .normal fun y => .leave .normal (y ∪ ofList vs)
  | .ifElseStmt e thenBlock elseBlock, x =>
      (Gx κ e x).bind .normal fun y =>
        ((Gx κ thenBlock y).guard (runCond e ≠ .ff)).join ((Gx κ elseBlock y).guard (runCond e ≠ .tt))
  | .matchExhaustive e clauses, x => (Gx κ e x).bind .normal (Gx κ clauses)
  | .matchNonExhaustive e clauses, x => (Gx κ e x).bind .normal fun y => (Gx κ clauses y).optional y
  | .matchClause vs guard body rest, x =>
      (Gs.bound vs x fun y => (Gx κ guard y).bind .normal (Gx κ body)).join
        (((Gs.bound vs x (Gx κ guard)).optional x).bind .normal (Gx κ rest))
  | .noClause, _ => fun _ _ => False
  | .foreachStmt vs e body, x => (Gx κ e x).bind .normal fun y => .each vs y (Gx κ body)
  | .foreachObjectHere vs e body, x => .overObject (rdOf κ .here) (Gx κ e x) vs (Gx κ body)
  | .foreachObjectImported vs e body, x => .overObject (rdOf κ .imported) (Gx κ e x) vs (Gx κ body)
  | .whileStmt e body, x => .loop (runCond e) (Gx κ e) (Gx κ body) x
  | .breakStmt, x => .leave .brk x
  | .continueStmt, x => .leave .cont x
  | .panicStmt e, x => (Gx κ e x).bind .normal (.leave .panic)
  | .returnStmt e, x => (Gx κ e x).bind .normal (.leave .ret)
  | .failStmt e, x => (Gx κ e x).bind .normal (.leave .fail)
  | .retryStmt m q body, x =>
      (Gx κ m x).bind .normal (.retry fun y =>
        (Gx κ body y).bind .fail fun f => (Gx κ q f).bind .normal (.leave .fail))
  | .retryTransactionStmt m q body, x =>
      (Gx κ m x).bind .normal (.retry fun y =>
        (Gx κ body y).bind .fail fun f => (Gx κ q f).bind .normal (.leave .fail))
  | .stmtWithOnFail stmt vs handler, x => (Gx κ stmt x).bind .fail fun f => .bound vs f (Gx κ handler)

/-- **F.** The set of variables definitely assigned at the end of `c`, when the variables in `s` are definitely
assigned before it. It is the universal set when `c` never reaches its end. -/
def F (c : C V) (s : VSet V) : VSet V :=
  Fx c s .normal

/-- **G.** The possible sets of variables that have a value at the end of `c`, when exactly the variables in `x`
have a value before it. `G c x y` says that `y` is one of them. There is none when `c` never reaches its end. -/
def G (κ : V → VarKind) (c : C V) (x : VSet V) : VSet V → Prop :=
  Gx κ c x .normal

end DA
