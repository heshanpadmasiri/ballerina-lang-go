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
        "while: ignores break",
        "after `while true`, every variable counts as assigned, whatever the breaks did",
        "DefiniteAssignment/Basic.lean",
        "| .normal => k.onFalse (A .normal) ∩ B .brk",
        "| .normal => k.onFalse (A .normal)",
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
