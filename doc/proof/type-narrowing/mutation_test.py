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

"""Makes each rule wrong in turn, in a temporary copy of the project, and expects the build to fail."""

import os
import re
import shutil
import subprocess
import sys
import tempfile
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

ROOT = Path(__file__).resolve().parent
BASIC = "TypeNarrowing/Basic.lean"
CONSTRUCTS = "TypeNarrowing/Constructs.lean"
DERIVED = "TypeNarrowing/Derived.lean"
MEMBER = "TypeNarrowing/Member.lean"
XML = "TypeNarrowing/Xml.lean"

LOOP_DONE = (
    "      withAsg S.asg (Nx κ e (clearAsg (addCaps caps S)) .ff ⊔\n"
    "        Nx κ b (Nx κ e (clearAsg (addCaps caps S)) .tt) .brk ⊔\n"
    "        Nx κ b (Nx κ e (clearAsg (addCaps caps S)) .tt) .done)"
)
LOOP_LEAVES = (
    "      withAsg S.asg (Nx κ e (clearAsg (addCaps caps S)) t ⊔\n"
    "        Nx κ b (Nx κ e (clearAsg (addCaps caps S)) .tt) t)"
)
JOIN = "⟨fun x v => S.nar x v ∨ T.nar x v, fun x => S.cap x ∨ T.cap x, fun x => S.asg x ∨ T.asg x⟩"

# (name, file, text to replace, replacement). Every occurrence is replaced, so a state that the static rules
# and the check both compute stays the same in both.
MUTATIONS = [
    ("true outcome of a type test narrows to the complement", CONSTRUCTS,
     "| .tt => narrowT x U S", "| .tt => narrowF κ x U S"),
    ("false outcome of a type test narrows to the tested type", CONSTRUCTS,
     "| .ff => narrowF κ x U S", "| .ff => narrowT x U S"),
    ("false outcome of a type test takes the difference the wrong way round", BASIC,
     "upd S.nar x (κ.rodiff (S.nar x) U)", "upd S.nar x (κ.rodiff U (S.nar x))"),
    ("negation does not swap the outcomes", CONSTRUCTS,
     "    | .tt => Nx κ a S .ff\n    | .ff => Nx κ a S .tt\n", "    | .tt => Nx κ a S .tt\n    | .ff => Nx κ a S .ff\n"),
    ("false outcome of && ignores a false left operand", CONSTRUCTS,
     "    | t => Nx κ a S t ⊔ Nx κ b (Nx κ a S .tt) t", "    | t => Nx κ b (Nx κ a S .tt) t"),
    ("false outcome of && ignores a false right operand", CONSTRUCTS,
     "    | t => Nx κ a S t ⊔ Nx κ b (Nx κ a S .tt) t", "    | t => Nx κ a S t"),
    ("right operand of && starts from the false outcome of the left", CONSTRUCTS,
     "Nx κ b (Nx κ a S .tt)", "Nx κ b (Nx κ a S .ff)"),
    ("true outcome of || ignores a true left operand", CONSTRUCTS,
     "    | t => Nx κ a S t ⊔ Nx κ b (Nx κ a S .ff) t", "    | t => Nx κ b (Nx κ a S .ff) t"),
    ("right operand of || starts from the true outcome of the left", CONSTRUCTS,
     "Nx κ b (Nx κ a S .ff)", "Nx κ b (Nx κ a S .tt)"),
    ("if-else takes only the then branch", CONSTRUCTS,
     "(Nx κ a (Nx κ c S .tt) t ⊔ Nx κ b (Nx κ c S .ff) t)", "(Nx κ a (Nx κ c S .tt) t ⊔ bot)"),
    ("if-else takes only the else branch", CONSTRUCTS,
     "(Nx κ a (Nx κ c S .tt) t ⊔ Nx κ b (Nx κ c S .ff) t)", "(bot ⊔ Nx κ b (Nx κ c S .ff) t)"),
    ("else branch starts from the true outcome", CONSTRUCTS,
     "Nx κ b (Nx κ c S .ff)", "Nx κ b (Nx κ c S .tt)"),
    ("if-else drops the exits of its condition", CONSTRUCTS,
     "abr (Nx κ c S) t ⊔ (Nx κ a", "(Nx κ a"),
    ("second part of a sequence starts from the true outcome only", CONSTRUCTS,
     "normal (Nx κ a S)", "Nx κ a S .tt"),
    ("a value keeps only the true outcome of its operand", CONSTRUCTS,
     "def valueN (A : Exit → St V Val) : St V Val := A .tt ⊔ A .ff",
     "def valueN (A : Exit → St V Val) : St V Val := A .tt"),
    ("a known condition drops the outcome it has", CONSTRUCTS,
     "if t = .ofBool (!b) then bot", "if t = .ofBool b then bot"),
    ("an assignment keeps the narrowed type", CONSTRUCTS,
     "setD κ x (valueN (Nx κ e S))", "valueN (Nx κ e S)"),
    ("an assignment resets another variable", BASIC,
     "{ S with nar := upd S.nar x (κ.D x), asg",
     "{ S with nar := fun y => if y = x then S.nar x else κ.D y, asg"),
    ("an assignment is not recorded as a possible assignment", BASIC,
     "asg := fun y => S.asg y ∨ y = x }", "asg := S.asg }"),
    ("after a loop only the false condition counts, not break", CONSTRUCTS,
     LOOP_DONE, "      withAsg S.asg (Nx κ e (clearAsg (addCaps caps S)) .ff ⊔\n"
     "        Nx κ b (Nx κ e (clearAsg (addCaps caps S)) .tt) .done)"),
    ("after a loop only break counts, not the false condition", CONSTRUCTS,
     LOOP_DONE, "      withAsg S.asg (Nx κ b (Nx κ e (clearAsg (addCaps caps S)) .tt) .brk ⊔\n"
     "        Nx κ b (Nx κ e (clearAsg (addCaps caps S)) .tt) .done)"),
    ("a loop drops the exits of its body", CONSTRUCTS,
     LOOP_LEAVES, "      withAsg S.asg (Nx κ e (clearAsg (addCaps caps S)) t)"),
    ("no loop rule at the end of a loop body", CONSTRUCTS,
     "loopOk κ (clearAsg (addCaps caps S)) (Nx κ b (Nx κ e (clearAsg (addCaps caps S)) .tt) .done)", "True"),
    ("no loop rule at continue", CONSTRUCTS,
     "loopOk κ (clearAsg (addCaps caps S)) (Nx κ b (Nx κ e (clearAsg (addCaps caps S)) .tt) .cont)", "True"),
    ("the loop rule allows an assignment to a variable narrowed outside the loop", BASIC,
     "(∀ x, E.cap x → S.cap x) ∧ ∀ x, E.asg x → ∀ v, κ.D x v → S.eff κ x v", "(∀ x, E.cap x → S.cap x) ∧ True"),
    ("the loop rule allows a closure created in the loop that is not known at its top", BASIC,
     "(∀ x, E.cap x → S.cap x) ∧ ∀ x, E.asg x", "True ∧ ∀ x, E.asg x"),
    ("return drops the state", CONSTRUCTS,
     "(if t = .ret then normal (Nx κ e S) else bot)", "bot"),
    ("creating a closure captures nothing", CONSTRUCTS,
     "valAt (addCaps caps S) t", "valAt S t"),
    ("a captured variable keeps its narrowed type", BASIC,
     "fun v => S.nar x v ∨ (S.cap x ∧ ¬ κ.stable x ∧ κ.D x v)", "fun v => S.nar x v"),
    ("a closure body starts from the state where the closure is created", CONSTRUCTS,
     "Checked κ body (bodyStart κ L S)", "Checked κ body S"),
    ("a closure body keeps the narrowed type of a variable that is not stable", BASIC,
     "(κ.stable x ∧ ¬ L x ∧ S.eff κ x v)", "(¬ L x ∧ S.eff κ x v)"),
    ("a closure body keeps the narrowed type of a variable it declares", BASIC,
     "(κ.stable x ∧ ¬ L x ∧ S.eff κ x v)", "(κ.stable x ∧ S.eff κ x v)"),
    ("a failed check drops the state", CONSTRUCTS,
     "| .fail => Nx κ e S .fail ⊔ valueN (Nx κ e S)", "| .fail => Nx κ e S .fail"),
    ("an on fail clause starts from the state before the statement", CONSTRUCTS,
     "(Nx κ b S .fail)", "S"),
    ("on fail drops the exits of its clause", CONSTRUCTS,
     "(if t = .fail then bot else Nx κ b S t) ⊔ Nx κ h (Nx κ b S .fail) t", "(if t = .fail then bot else Nx κ b S t)"),
    ("a reference is not checked", CONSTRUCTS,
     "| .ref x T, S => ∀ v, S.eff κ x v → T v", "| .ref _ _, _ => True"),
    ("where paths merge only the first counts", BASIC,
     JOIN, JOIN.replace("S.nar x v ∨ T.nar x v", "S.nar x v")),
    ("where paths merge the captures of the second are lost", BASIC,
     JOIN, JOIN.replace("S.cap x ∨ T.cap x", "S.cap x")),
    ("where paths merge the assignments of the second are lost", BASIC,
     JOIN, JOIN.replace("S.asg x ∨ T.asg x", "S.asg x")),
    # The rules that had the reported bugs. The number is the upstream issue.
    ("1044, 1299, 1214: a type test looks at the type an immutable member was constructed with", BASIC,
     "∀ v', W.Within v' v → U v'",
     "∀ v', W.kind v' = W.kind v → (W.simple v → v' = v) → (∀ k, Cell.within (W.cell v' k) "
     "(match W.cell v k with | .ro _ => .rw (W.built v k) | c => c)) → U v'"),
    ("1575: an operand is read after the later operands", CONSTRUCTS,
     "((κ.stable x ∧ ¬ Declares b x) ∨ Inert b) ∧ Checked κ b S", "True ∧ Checked κ b S"),
    ("1393: a constant pattern narrows a mutable value to the constant", BASIC,
     "(v = c ∨ (¬ κ.W.immut v ∧ κ.W.kind v = κ.W.kind c))", "v = c"),
    ("1785: a call of a function that returns never completes", CONSTRUCTS,
     "| .callNever e, S, t => abr (Nx κ e S) t ⊔ (if t = .panic then", "| .callNever e, S, t => abr (Nx κ e S) t ⊔ "
     "(if t = .tt ∨ t = .ff ∨ t = .panic then"),
    ("1916: only parameters and final variables are stable", BASIC,
     "Prop := κ.fin x ∨ ¬ κ.reassigned x", "Prop := κ.fin x"),
    ("2160: limit and collect are checked from the true outcome of where", DERIVED,
     ".seq coll (.seq (.whileStmt caps .other (.seq (.declare r .other) (.ifElse w row .continueStmt))) fin)",
     ".seq coll (.whileStmt caps .other (.seq (.declare r .other) (.ifElse w (.seq row fin) .continueStmt)))"),
    ("1770: an excluded atom is avoided at the first member only", MEMBER,
     "fun c => ∃ i, cellProj (without P N i) Ns k c", "cellProj (without P N 0) Ns k"),
    ("2062: the difference of two members ignores that they are mutable", MEMBER,
     "fun c => P i c ∧ ¬ N i c", "fun c => P i c ∧ ∀ w, c.holds w → ¬ ∃ d, N i d ∧ d.holds w"),
    ("2098, 1493: a member type ignores the excluded atoms", MEMBER,
     "fun c => ∃ i, cellProj (without P N i) Ns k c", "cellProj P Ns k"),
    ("1682: a key that excludes names reaches no declared field and no rest type", MEMBER,
     "  | except ns => names.filter (fun n => !ns.contains n)", "  | except _ => []"),
    ("1682: a key that excludes names does not reach the rest type", MEMBER, "  | except _ => true", "  | except _ => false"),
    ("2100: a write looks at the positive atoms only", MEMBER,
     "∀ c, c.writable → ¬ cellProj p.pos p.neg k c", "∀ c, c.writable → ¬ p.pos k c"),
    ("2141: an empty path restricts the parameters", MEMBER,
     "p ∈ ps → (∃ f, p.has f) → ∃ A", "p ∈ ps → ∃ A"),
    ("2106: a narrowed symbol of self is not self", BASIC, "Prop := κ.orig y = κ.self", "Prop := y = κ.self"),
    ("1894: an annotation value is checked with the declared types", CONSTRUCTS,
     "  | .annot e, S => Checked κ e S", "  | .annot e, S => Checked κ e { S with nar := κ.D }"),
    ("a list that can grow is within a list of a fixed length", BASIC,
     "  | opt T, opt T' => ∀ v, T v → T' v", "  | opt T, opt T' => ∀ v, T v → T' v\n  | opt T, rw T' => ∀ v, T v → T' v"),
    ("a member that must be there may be missing", MEMBER,
     "  | .opt _ => False", "  | .opt I => mutable = true ∧ ∀ w, I w → T w"),
    ("a read that gives nil for a missing member does not need nil in its type", CONSTRUCTS,
     "∧ ((∃ v k, S.eff κ x v ∧ K k ∧ (κ.W.cell v k).missing) → T d)", "∧ True"),
    ("a declaration keeps the narrowed type", CONSTRUCTS,
     "| .declare x e, S, t => abr (Nx κ e S) t ⊔ (if t = .done then setD κ x (valueN (Nx κ e S)) else bot)",
     "| .declare x e, S, t => abr (Nx κ e S) t ⊔ (if t = .done then valueN (Nx κ e S) else bot)"),
    ("an operand is read late although a later operand declares it again", CONSTRUCTS,
     "((κ.stable x ∧ ¬ Declares b x) ∨ Inert b)", "(κ.stable x ∨ Inert b)"),
    ("trap drops what ran before the panic", CONSTRUCTS,
     "    | .tt | .ff => valueN (Nx κ e S) ⊔ Nx κ e S .panic", "    | .tt | .ff => valueN (Nx κ e S)"),
    ("a single XML item counts as a sequence", XML, "2 ≤ l.length ∧ NoTextPair text l", "1 ≤ l.length ∧ NoTextPair text l"),
]


def build(directory: Path) -> tuple[bool, str]:
    """Returns whether the project builds, and the first declaration that fails."""
    result = subprocess.run(["lake", "build"], cwd=directory, capture_output=True, text=True)
    if result.returncode == 0:
        return True, ""
    error = re.search(r"error: (\S+\.lean):(\d+):", result.stdout + result.stderr)
    if error is None:
        return False, "?"
    lines = Path(directory, error.group(1)).read_text(encoding="utf-8").splitlines()
    for line in reversed(lines[: int(error.group(2))]):
        declaration = re.match(r"(?:@\[\w+\] )?(?:theorem|def) (\S+)", line)
        if declaration:
            return False, declaration.group(1)
    return False, "?"


def run(base: Path, mutation: tuple[str, str, str, str]) -> bool:
    """Builds a copy of base with the mutation and returns whether the build rejects it."""
    name, file, old, new = mutation
    with tempfile.TemporaryDirectory() as tmp:
        work = Path(tmp) / "proof"
        shutil.copytree(base, work)
        path = work / file
        original = path.read_text(encoding="utf-8")
        if old not in original:
            print(f"NOT FOUND  {name}", flush=True)
            return False
        path.write_text(original.replace(old, new), encoding="utf-8")
        builds, failed = build(work)
    print(f"ACCEPTED   {name}" if builds else f"rejected   {name} (fails at {failed})", flush=True)
    return not builds


def main() -> int:
    with tempfile.TemporaryDirectory() as tmp:
        base = Path(tmp) / "proof"
        shutil.copytree(ROOT, base, ignore=shutil.ignore_patterns(".lake"))
        if not build(base)[0]:
            print("the unchanged project does not build")
            return 1
        with ThreadPoolExecutor(max_workers=os.cpu_count()) as pool:
            rejected = sum(pool.map(lambda mutation: run(base, mutation), MUTATIONS))
    print(f"{rejected} of {len(MUTATIONS)} wrong rules rejected")
    return 0 if rejected == len(MUTATIONS) else 1


if __name__ == "__main__":
    sys.exit(main())
