#!/usr/bin/env python3
# Copyright (c) 2026, WSO2 LLC. (http://www.wso2.com).
#
# WSO2 LLC. licenses this file to you under the Apache License,
# Version 2.0 (the "License"); you may not use this file except
# in compliance with the License.
# You may obtain a copy of the License at
#
# http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing,
# software distributed under the License is distributed on an
# "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
# KIND, either express or implied.  See the License for the
# specific language governing permissions and limitations
# under the License.
"""Mutation test for the definite assignment proof.

Each mutation makes one rule wrong in a temporary copy of the project and runs `lake build`. The proof is doing
its job only if the build then fails. The unchanged project must build.

A failed build shows that the proof does not go through for the wrong rule. It does not by itself show that the
wrong rule is unsound: `DefiniteAssignment/Mutation.lean` proves that, for the relaxed if-else rule.

Usage: python3 mutation_test.py
"""

import re
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent

# (name, what the wrong rule says, file, text to replace, replacement)
MUTATIONS = [
    (
        "module init: configurables not assigned at the start",
        "module initialization starts without the configurable variables",
        "DefiniteAssignment/Init.lean",
        "def initStart (κ : V → VarKind) : VSet V := fun v => κ v = .external ∨ κ v = .configurable",
        "def initStart (κ : V → VarKind) : VSet V := fun v => κ v = .external",
    ),
    (
        "if-else: either branch",
        "a variable assigned on one branch of if-else counts as assigned",
        "DefiniteAssignment/Constructs.lean",
        "(Fx thenBlock ((condOf e).onTrue n)).meet (Fx elseBlock ((condOf e).onFalse n))",
        "fun x => Fx thenBlock ((condOf e).onTrue n) x ∪ Fx elseBlock ((condOf e).onFalse n) x",
    ),
    (
        "condition: the check trusts a type the construct does not have",
        "the check takes a literal other than `true` to be always true, as a tag could",
        "DefiniteAssignment/Constructs.lean",
        "def condOf : C V → Cond\n  | .unchanged .trueLiteral => .tt",
        "def condOf : C V → Cond\n  | .unchanged .literal => .tt\n  | .unchanged .trueLiteral => .tt",
    ),
    (
        "condition: G skips a branch the construct can take",
        "at runtime, a literal other than `true` never takes the else branch",
        "DefiniteAssignment/Constructs.lean",
        "def runCond : C V → Cond\n  | .unchanged .trueLiteral => .tt",
        "def runCond : C V → Cond\n  | .unchanged .literal => .tt\n  | .unchanged .trueLiteral => .tt",
    ),
    (
        "declaration: counts as assigning",
        "a declaration without an initializer gives the variable a value",
        "DefiniteAssignment/Constructs.lean",
        "| .localNoInitVarDeclStmt v rest, s => (Fx rest (s \\ ofList [v])).restore [v] s",
        "| .localNoInitVarDeclStmt v rest, s => (Fx rest (s ∪ ofList [v])).restore [v] s",
    ),
    (
        "declaration: runtime keeps the old value",
        "at runtime a declaration without an initializer leaves the value the variable had, as on the next iteration of a loop",
        "DefiniteAssignment/Constructs.lean",
        "| .localNoInitVarDeclStmt v rest, x => (Gx κ rest (x \\ ofList [v])).restore [v] x",
        "| .localNoInitVarDeclStmt v rest, x => (Gx κ rest x).restore [v] x",
    ),
    (
        "exhaustive match: any clause",
        "a variable assigned in one clause of an exhaustive match counts as assigned",
        "DefiniteAssignment/Constructs.lean",
        """      (Fs.bound vs s fun n => (Fx guard n).bind .normal (Fx body)).meet
        (((Fs.bound vs s (Fx guard)).optional s).bind .normal (Fx rest))""",
        """      fun e => (Fs.bound vs s fun n => (Fx guard n).bind .normal (Fx body)) e ∪
        (((Fs.bound vs s (Fx guard)).optional s).bind .normal (Fx rest)) e""",
    ),
    (
        "exhaustive match: keeps the path where no clause matches",
        "after an exhaustive match, F has only what was assigned before the clauses, as the one rule for every match did",
        "DefiniteAssignment/Constructs.lean",
        "  | .noClause, _ => fun _ => univ",
        "  | .noClause, s => .leave .normal s",
    ),
    (
        "exhaustive match: runtime drops a clause",
        "at runtime only the first clause of a match can run",
        "DefiniteAssignment/Constructs.lean",
        "        (((Gs.bound vs x (Gx κ guard)).optional x).bind .normal (Gx κ rest))",
        "        (((Gs.bound vs x (Gx κ guard)).optional x).bind .normal fun _ _ _ => False)",
    ),
    (
        "non-exhaustive match: counts the clause bodies",
        "F of a non-exhaustive match is that of an exhaustive one",
        "DefiniteAssignment/Constructs.lean",
        "| .matchNonExhaustive e clauses, s => (Fx e s).bind .normal fun n => (Fx clauses n).nonExhaustive n",
        "| .matchNonExhaustive e clauses, s => (Fx e s).bind .normal (Fx clauses)",
    ),
    (
        "non-exhaustive match: runtime always runs a clause",
        "at runtime a non-exhaustive match never ends with no clause run",
        "DefiniteAssignment/Constructs.lean",
        "| .matchNonExhaustive e clauses, x => (Gx κ e x).bind .normal fun y => (Gx κ clauses y).optional y",
        "| .matchNonExhaustive e clauses, x => (Gx κ e x).bind .normal (Gx κ clauses)",
    ),
    (
        "non-exhaustive match: drops the clauses' other exits",
        "a return, panic, fail, break or continue in a clause of a non-exhaustive match is ignored",
        "DefiniteAssignment/Basic.lean",
        """def nonExhaustive (n : VSet V) (A : Fs V) : Fs V :=
  fun e =>
    match e with
    | .normal => n
    | e => A e""",
        """def nonExhaustive (n : VSet V) (_ : Fs V) : Fs V :=
  .leave .normal n""",
    ),
    (
        "exhaustive match: clauses not checked",
        "a reference in a clause of an exhaustive match is accepted wherever it appears",
        "DefiniteAssignment/References.lean",
        "| .matchExhaustive e clauses, s => Checked rd e s ∧ Checked rd clauses (F e s)",
        "| .matchExhaustive e _, s => Checked rd e s",
    ),
    (
        "non-exhaustive match: clauses not checked",
        "a reference in a clause of a non-exhaustive match is accepted wherever it appears",
        "DefiniteAssignment/References.lean",
        "| .matchNonExhaustive e clauses, s => Checked rd e s ∧ Checked rd clauses (F e s)",
        "| .matchNonExhaustive e _, s => Checked rd e s",
    ),
    (
        "while: ignores break",
        "after `while true`, every variable counts as assigned, whatever the breaks did",
        "DefiniteAssignment/Basic.lean",
        "      | .tt => B .brk",
        "      | .tt => univ",
    ),
    (
        "foreach: body always runs",
        "variables assigned in a foreach body count as assigned after the loop",
        "DefiniteAssignment/Constructs.lean",
        "| .foreachStmt vs e body, s => (Fx e s).bind .normal fun n => .each vs n (Fx body)",
        "| .foreachStmt vs e body, s => (Fx e s).bind .normal fun n => .bound vs n (Fx body)",
    ),
    (
        "trap: ignores the panic",
        "after `trap e`, everything e assigns before its end counts as assigned",
        "DefiniteAssignment/Constructs.lean",
        "| .trapExpr e, s => (Fx e s).bind .panic (.leave .normal)",
        "| .trapExpr e, s => Fx e s",
    ),
    (
        "scope exit: keeps the variable",
        "a variable assigned in a block still counts as assigned after its scope ends",
        "DefiniteAssignment/Basic.lean",
        "fun e => (A e \\ ofList vs) ∪ (s ∩ ofList vs)",
        "fun e => A e ∪ s",
    ),
    (
        "reference: not checked",
        "a local variable reference is accepted wherever it appears",
        "DefiniteAssignment/References.lean",
        "| .localRef v, s => v ∈ s",
        "| .localRef _, _ => True",
    ),
    (
        "compound assignment: read not checked",
        "`v += e` is accepted when v is not assigned",
        "DefiniteAssignment/References.lean",
        "| .localCompound v e, s => v ∈ s ∧ Checked rd e s",
        "| .localCompound _ e, s => True ∧ Checked rd e s",
    ),
    (
        "module reference: not checked",
        "a reference to a module variable is accepted wherever it appears",
        "DefiniteAssignment/References.lean",
        "| .moduleRef v, s => v ∈ s",
        "| .moduleRef _, _ => True",
    ),
    (
        "field reference: not checked",
        "a reference to a field of self is accepted wherever it appears",
        "DefiniteAssignment/References.lean",
        "| .fieldRef v, s => v ∈ s",
        "| .fieldRef _, _ => True",
    ),
    (
        "external reference: not checked",
        "a reference to another module's variable is accepted wherever it appears",
        "DefiniteAssignment/References.lean",
        "| .externalRef v, s => v ∈ s",
        "| .externalRef _, _ => True",
    ),
    (
        "configurable reference: not checked",
        "a reference to a configurable variable is accepted wherever it appears",
        "DefiniteAssignment/References.lean",
        "  | .configurableRef v, s => v ∈ s",
        "  | .configurableRef v, s => True",
    ),
    (
        "module compound assignment: read not checked",
        "`x += e` to a module variable is accepted when x is not assigned",
        "DefiniteAssignment/References.lean",
        "| .moduleCompound v e, s => v ∈ s ∧ Checked rd e s",
        "| .moduleCompound _ e, s => True ∧ Checked rd e s",
    ),
    (
        "retry: shouldRetry not checked",
        "the call of the retry manager's `shouldRetry` after a failed attempt is not checked",
        "DefiniteAssignment/References.lean",
        "  | .retryStmt m q body, s => Checked rd m s ∧ Checked rd body (F m s) ∧ Checked rd q (Fx body (F m s) .fail)",
        "  | .retryStmt m q body, s => Checked rd m s ∧ Checked rd body (F m s)",
    ),
    (
        "foreach over an object: methods read nothing",
        "at runtime `foreach` over an object of this module calls no `iterator()` or `next()`",
        "DefiniteAssignment/Constructs.lean",
        "  | .foreachObjectHere vs e body, x => .overObject (rdOf κ .here) (Gx κ e x) vs (Gx κ body)",
        "  | .foreachObjectHere vs e body, x => .overObject (fun _ => False) (Gx κ e x) vs (Gx κ body)",
    ),
    (
        "foreach over an object: method reads not checked",
        "the check of `foreach` over an object of this module ignores what `iterator()` and `next()` read",
        "DefiniteAssignment/References.lean",
        "      Checked rd e s ∧ rd .here ⊆ F e s ∧ Checked rd body ((F e s \\ ofList vs) ∪ ofList vs)",
        "      Checked rd e s ∧ True ∧ Checked rd body ((F e s \\ ofList vs) ∪ ofList vs)",
    ),
    (
        "from over an object: methods read nothing",
        "at runtime a `from` clause over an object of this module calls no `iterator()` or `next()`",
        "DefiniteAssignment/Constructs.lean",
        "  | .fromObjectHere vs e rest, x => .overObject (rdOf κ .here) (Gx κ e x) vs (Gx κ rest)",
        "  | .fromObjectHere vs e rest, x => .overObject (fun _ => False) (Gx κ e x) vs (Gx κ rest)",
    ),
    (
        "join over an object: method reads not checked",
        "the check of a `join` clause over an object of this module ignores what `iterator()` and `next()` read",
        "DefiniteAssignment/References.lean",
        """  | .joinObjectHere vs e l r rest, s =>
      Checked rd e s ∧ rd .here ⊆ F e s ∧""",
        """  | .joinObjectHere vs e l r rest, s =>
      Checked rd e s ∧ True ∧""",
    ),
    (
        "call: what it may read not checked",
        "a call, reference, start, new or record with defaults is accepted whatever its code may read",
        "DefiniteAssignment/References.lean",
        "  | .operation p parts, s => Checked rd parts s ∧ ∀ t, p.target = some t → rd t ⊆ F parts s",
        "  | .operation p parts, s => Checked rd parts s",
    ),
    (
        "call: reads nothing at runtime",
        "at runtime a call, reference, start, new or record with defaults reads no variable",
        "DefiniteAssignment/Constructs.lean",
        "      | some t => ((Gx κ parts x).bind .normal (Gs.readsAny (rdOf κ t))).op",
        "      | some t => (Gx κ parts x).op",
    ),
    (
        "call: code of this module reads nothing",
        "the declaration table gives code of this module no variable to read, as a free `rd` could",
        "DefiniteAssignment/Constructs.lean",
        "  | .here => fun v => κ v ≠ .local",
        "  | .here => fun _ => False",
    ),
    (
        "init: initializers count as assigned",
        "a module variable with an initializer counts as assigned from the start, and only init is checked",
        "DefiniteAssignment/Init.lean",
        """  Checked rd u.toC (initStart κ) ∧ moduleVars κ ⊆ F u.toC (initStart κ) ∧
    moduleVars κ ⊆ Fx u.toC (initStart κ) .ret""",
        """  Checked rd u.body (initStart κ ∪ ofList u.initialized) ∧
    moduleVars κ ⊆ F u.body (initStart κ ∪ ofList u.initialized) ∧
    moduleVars κ ⊆ Fx u.body (initStart κ ∪ ofList u.initialized) .ret""",
    ),
    (
        "init: module variables in the starting set",
        "initialization starts with the module variables assigned, as a function body does",
        "DefiniteAssignment/Init.lean",
        "def initStart (κ : V → VarKind) : VSet V := fun v => κ v = .external",
        "def initStart (κ : V → VarKind) : VSet V := fun v => κ v ≠ .local",
    ),
    (
        "init: return not checked",
        "a variable need not be assigned when init returns early",
        "DefiniteAssignment/Init.lean",
        """  Checked rd u.toC (initStart κ) ∧ moduleVars κ ⊆ F u.toC (initStart κ) ∧
    moduleVars κ ⊆ Fx u.toC (initStart κ) .ret""",
        """  Checked rd u.toC (initStart κ) ∧ moduleVars κ ⊆ F u.toC (initStart κ) ∧
    True""",
    ),
    (
        "init: only declared variables must be assigned",
        "init must assign the variables that a declaration lists, not every variable of the module",
        "DefiniteAssignment/Init.lean",
        """  Checked rd u.toC (initStart κ) ∧ moduleVars κ ⊆ F u.toC (initStart κ) ∧
    moduleVars κ ⊆ Fx u.toC (initStart κ) .ret""",
        """  Checked rd u.toC (initStart κ) ∧ ofList u.vars ⊆ F u.toC (initStart κ) ∧
    ofList u.vars ⊆ Fx u.toC (initStart κ) .ret""",
    ),
    (
        "record: defaults run no code",
        "building a record of this module with its defaults runs no code of this module",
        "DefiniteAssignment/Constructs.lean",
        "  | .recordHereWithDefaults => some .here",
        "  | .recordHereWithDefaults => none",
    ),
    (
        "imports-only: rule dropped",
        "the imports-only rule without its restriction: only the check that takes this module's code to read nothing",
        "DefiniteAssignment/Init.lean",
        "  ImportsOnly u.toC ∧ CheckedInitWith (noHere (rdOf κ)) κ u",
        "  True ∧ CheckedInitWith (noHere (rdOf κ)) κ u",
    ),
    (
        "imports-only: code of this module allowed",
        "a call, new or record with defaults of this module may run during initialization",
        "DefiniteAssignment/Init.lean",
        "  | .operation p parts => p.target ≠ some .here ∧ p.target ≠ some .unknown ∧ ImportsOnly parts",
        "  | .operation p parts => True ∧ p.target ≠ some .unknown ∧ ImportsOnly parts",
    ),
    (
        "imports-only: function-value calls allowed",
        "init may call through a function value",
        "DefiniteAssignment/Init.lean",
        "  | .operation p parts => p.target ≠ some .here ∧ p.target ≠ some .unknown ∧ ImportsOnly parts",
        "  | .operation p parts => p.target ≠ some .here ∧ True ∧ ImportsOnly parts",
    ),
    (
        "imports-only: initializers not checked",
        "with only imported code, the initializers need not be checked",
        "DefiniteAssignment/Init.lean",
        "  ImportsOnly u.toC ∧ CheckedInitWith (noHere (rdOf κ)) κ u",
        "  ImportsOnly u.toC ∧ WeakCheckedInit κ u",
    ),
    (
        "retry: the manager runs no code",
        "building a `retry` manager and calling its `shouldRetry` run nothing, as before they were constructs",
        "DefiniteAssignment/Constructs.lean",
        """  | .retryStmt m q body, x =>
      (Gx κ m x).bind .normal (.retry fun y =>
        (Gx κ body y).bind .fail fun f => (Gx κ q f).bind .normal (.leave .fail))""",
        """  | .retryStmt m q body, x =>
      (Gs.leave .normal x).bind .normal (.retry fun y =>
        (Gx κ body y).bind .fail fun f => (Gs.leave .normal f).bind .normal (.leave .fail))""",
    ),
    (
        "imports-only: retry manager not covered",
        "the imports-only rule looks only at the body of a `retry`",
        "DefiniteAssignment/Init.lean",
        "  | .retryStmt m q body => ImportsOnly m ∧ ImportsOnly q ∧ ImportsOnly body",
        "  | .retryStmt m q body => ImportsOnly body",
    ),
    (
        "record default: restriction dropped",
        "a record field's default may call code of this module, checked as if that code read nothing",
        "DefiniteAssignment/Defaults.lean",
        "  ImportsOnly e ∧ Checked (noHere (rdOf κ)) e (s \\ ofList ms)",
        "  True ∧ Checked (noHere (rdOf κ)) e (s \\ ofList ms)",
    ),
    (
        "class init: starts with the fields assigned",
        "class init starts from the set a method starts from, with every field",
        "DefiniteAssignment/Class.lean",
        "def fieldStart (κ : V → VarKind) : VSet V := fun v => κ v ≠ .local ∧ κ v ≠ .field",
        "def fieldStart (κ : V → VarKind) : VSet V := fun v => κ v ≠ .local",
    ),
    (
        "class init: return not checked",
        "a field need not be assigned when `init` returns early",
        "DefiniteAssignment/Class.lean",
        """  Checked rd u.toC (fieldStart κ) ∧ fieldVars κ ⊆ F u.toC (fieldStart κ) ∧
    fieldVars κ ⊆ Fx u.toC (fieldStart κ) .ret""",
        """  Checked rd u.toC (fieldStart κ) ∧ fieldVars κ ⊆ F u.toC (fieldStart κ) ∧
    True""",
    ),
    (
        "class init: initializers see init's parameters",
        "the parameters of `init` are bound before the field initializers run",
        "DefiniteAssignment/Class.lean",
        "def ClassUnit.toC (u : ClassUnit V) : C V := runFields u.fields u.initCall",
        "def ClassUnit.toC (u : ClassUnit V) : C V := .localInitVarDeclStmt u.params .none (runFields u.fields u.body)",
    ),
    (
        "class two stages: initializer assumes every initialized field",
        "stage one lets a field initializer assume every field that has an initializer",
        "DefiniteAssignment/Class.lean",
        "  fun v => v ∈ fieldStart κ ∨ (v ∈ ofList u.initialized ∧ ReadsDirect v e)",
        "  fun v => v ∈ fieldStart κ ∨ v ∈ ofList u.initialized",
    ),
    (
        "class two stages: order ignores direct reads",
        "any order of the field initializers counts as valid",
        "DefiniteAssignment/Class.lean",
        "      (∀ e, d.init = some e → ∀ w, ReadsDirect w e → w ∈ u.initialized → w ∈ done) ∧\n        RespectsC u",
        "      True ∧\n        RespectsC u",
    ),
    (
        "class imports-only: rule dropped",
        "class init may call this module's code, checked as if that code read nothing",
        "DefiniteAssignment/Class.lean",
        "  ImportsOnly u.toC ∧ CheckedClassWith (noHere (rdOf κ)) κ u",
        "  True ∧ CheckedClassWith (noHere (rdOf κ)) κ u",
    ),
    (
        "object constructor: runs no code",
        "an `object-constructor-expr` runs no code of this module, as before",
        "DefiniteAssignment/Constructs.lean",
        "  | .objectConstructorExpr => some .here\n",
        "",
    ),
    (
        "imports-only: foreach over an object of this module allowed",
        "the imports-only rule lets `foreach` iterate over an object of a class of this module",
        "DefiniteAssignment/Init.lean",
        "  | .foreachObjectHere _ _ _ => False",
        "  | .foreachObjectHere _ e body => ImportsOnly e ∧ ImportsOnly body",
    ),
    (
        "imports-only: from and join over an object of this module allowed",
        "the imports-only rule lets a query iterate over an object of a class of this module",
        "DefiniteAssignment/Init.lean",
        """  | .fromObjectHere _ _ _ => False
  | .fromObjectImported _ e rest => ImportsOnly e ∧ ImportsOnly rest
  | .joinObjectHere _ _ _ _ _ => False""",
        """  | .fromObjectHere _ e rest => ImportsOnly e ∧ ImportsOnly rest
  | .fromObjectImported _ e rest => ImportsOnly e ∧ ImportsOnly rest
  | .joinObjectHere _ e l r rest => ImportsOnly e ∧ ImportsOnly l ∧ ImportsOnly r ∧ ImportsOnly rest""",
    ),
    (
        "parameter default: later parameters",
        "a parameter default is checked with every parameter assigned",
        "DefiniteAssignment/Defaults.lean",
        "  Checked (rdOf κ) (paramsRun ps body) (s \\ ofList (ps.map (·.v)))",
        "  Checked (rdOf κ) (paramsRun ps body) (s ∪ ofList (ps.map (·.v)))",
    ),
    (
        "two stages: initializer assumes every initialized variable",
        "an initializer may read any variable that has an initializer, not only those it reads directly",
        "DefiniteAssignment/Init.lean",
        "  fun v => v ∈ initStart κ ∨ (v ∈ u.initialized ∧ ReadsDirect v e)",
        "  fun v => v ∈ initStart κ ∨ v ∈ u.initialized",
    ),
    (
        "two stages: order ignores direct reads",
        "the initializers may run in any order, whatever they read directly",
        "DefiniteAssignment/Init.lean",
        "      (∀ e, d.init = some e → ∀ w, ReadsDirect w e → w ∈ u.initialized → w ∈ done) ∧",
        "      True ∧",
    ),
    (
        "two stages: return from init not checked",
        "a module variable need not be assigned when init returns early",
        "DefiniteAssignment/Init.lean",
        """    Checked (rdOf κ) u.body (stage2Set κ u) ∧ moduleVars κ ⊆ F u.body (stage2Set κ u) ∧
    moduleVars κ ⊆ Fx u.body (stage2Set κ u) .ret""",
        """    Checked (rdOf κ) u.body (stage2Set κ u) ∧ moduleVars κ ⊆ F u.body (stage2Set κ u) ∧
    True""",
    ),
]


def build(project: Path) -> tuple[bool, str]:
    result = subprocess.run(["lake", "build"], cwd=project, capture_output=True, text=True, check=False)
    return result.returncode == 0, result.stdout + result.stderr


def failing_theorems(output: str) -> str:
    """The theorems whose proofs no longer check, in the order Lean reports them."""
    names = []
    for match in re.finditer(r"error: \S*?(DefiniteAssignment/\w+\.lean):(\d+):\d+:", output):
        path, line = match.group(1), int(match.group(2))
        lines = (ROOT / path).read_text(encoding="utf-8").splitlines()
        for text in reversed(lines[:line]):
            found = re.match(r"theorem (\S+)", text)
            if found:
                if found.group(1) not in names:
                    names.append(found.group(1))
                break
    return ", ".join(names) if names else "the build"


def main() -> int:
    ok, output = build(ROOT)
    if not ok:
        print("The unchanged project does not build:")
        print(output)
        return 1
    print("unchanged project: builds")
    failed = False
    for name, meaning, path, old, new in MUTATIONS:
        with tempfile.TemporaryDirectory() as tmp:
            project = Path(tmp) / "project"
            shutil.copytree(ROOT, project, symlinks=True)
            target = project / path
            source = target.read_text(encoding="utf-8")
            if source.count(old) != 1:
                print(f"{name}: the text to mutate was not found exactly once in {path}")
                failed = True
                continue
            target.write_text(source.replace(old, new), encoding="utf-8")
            ok, output = build(project)
        if ok:
            print(f"{name}: NOT CAUGHT, the build still passes with: {meaning}")
            failed = True
        else:
            print(f"{name}: rejected, fails in {failing_theorems(output)}")
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
