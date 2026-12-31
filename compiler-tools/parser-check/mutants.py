# Copyright (c) 2026, WSO2 LLC. (http://www.wso2.com).
#
# WSO2 LLC. licenses this file to you under the Apache License,
# Version 2.0 (the "License"); you may not use this file except
# in compliance with the License.
# You may obtain a copy of the License at
#
# http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

"""Makes single-edit mutants of valid corpus files, as inputs for the parser's error recovery.

Usage:
  python3 compiler-tools/parser-check/mutants.py all <directory>
  python3 compiler-tools/parser-check/mutants.py sample

`all` writes every mutant to its own .bal file. `sample` rewrites parser/testdata/mutants.txtar with
the mutants listed in sample.txt. The sources are read from a fixed commit, so the output does not
depend on the working tree. Each source gives four mutants: one token deleted (del), one inserted
(ins), one replaced by another token of the file (repl), and the file cut off before a token (trunc).
"""

from __future__ import annotations

import argparse
from pathlib import Path
import random
import re
import subprocess

ROOT = Path(__file__).resolve().parents[2]
SAMPLE_LIST = Path(__file__).resolve().parent / "sample.txt"
SAMPLE_ARCHIVE = ROOT / "parser/testdata/mutants.txtar"

# A commit on main. Changing it changes every mutant.
SOURCE_COMMIT = "f93644328113c3c0a95fe219aed50bde43629b13"
SOURCE_DIR = "corpus/bal"
SOURCE_COUNT = 220
MIN_BYTES = 600
MAX_BYTES = 30_000
INSERTED_TOKENS = (")", "}", ";", "(", "{", "foo", "=", ",", "]", "function", "int", "if")

# stale_issue_refs.py reports links to closed issues, and nobody can remove one from a fixed commit.
ISSUE_LINK_RE = re.compile(r"https://github\.com/\S+/issues/([0-9]+)")

SKIPPED_RE = re.compile(r"\s+|//[^\n]*|#[^\n]*")
# A template literal counts as one token, up to its first backtick.
TOKEN_RE = re.compile(
    r"""
    "(?:\\.|[^"\\\n])*"
    | `[^`]*`
    | '?[A-Za-z_][A-Za-z0-9_]*
    | [0-9]+(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?
    | \.\.\. | \.\.< | === | !== | >>> | ->> | => | -> | == | != | <= | >= | && | \|\| | << | >> | \?: | \?\. | \{\| | \|\}
    | .
    """,
    re.VERBOSE,
)


def git(*args: str) -> str:
    result = subprocess.run(["git", *args], cwd=ROOT, capture_output=True, check=True)
    return result.stdout.decode("utf-8")


def source_files() -> list[str]:
    """Returns evenly spaced -v files of SOURCE_DIR whose size is within the limits."""
    paths = []
    for line in git("ls-tree", "-r", "--long", SOURCE_COMMIT, "--", SOURCE_DIR).splitlines():
        attributes, path = line.split("\t")
        size = int(attributes.split()[3])
        if path.endswith("-v.bal") and MIN_BYTES <= size <= MAX_BYTES:
            paths.append(path)
    paths.sort()
    return [paths[i * len(paths) // SOURCE_COUNT] for i in range(SOURCE_COUNT)]


def token_spans(source: str) -> list[tuple[int, int]]:
    spans = []
    position = 0
    while position < len(source):
        if skipped := SKIPPED_RE.match(source, position):
            position = skipped.end()
            continue
        token = TOKEN_RE.match(source, position)
        assert token is not None
        spans.append(token.span())
        position = token.end()
    return spans


def mutate(source: str, seed: str) -> dict[str, str]:
    """Returns the four mutants of source by the kind of edit."""
    spans = token_spans(source)
    rng = random.Random(seed)

    # Only random() is specified to give the same sequence in every Python version.
    def pick(items):
        return items[int(rng.random() * len(items))]

    deleted = pick(spans)
    insert_at, inserted = pick(spans)[0], pick(INSERTED_TOKENS)
    replaced, replacement = pick(spans), pick(spans)
    cut_at = pick(spans[len(spans) // 4 : len(spans) * 3 // 4])[0]
    return {
        "del": source[: deleted[0]] + source[deleted[1] :],
        "ins": source[:insert_at] + inserted + " " + source[insert_at:],
        "repl": source[: replaced[0]] + source[slice(*replacement)] + source[replaced[1] :],
        "trunc": source[:cut_at],
    }


def all_mutants() -> dict[str, str]:
    """Returns every mutant by file name. A name holds the number of its source and the kind of edit."""
    mutants = {}
    for number, path in enumerate(source_files()):
        source = ISSUE_LINK_RE.sub(r"issue \1", git("show", f"{SOURCE_COMMIT}:{path}"))
        for kind, content in mutate(source, path).items():
            mutants[f"{number:03}-{kind}.bal"] = content
    return mutants


def write_all(directory: Path) -> None:
    directory.mkdir(parents=True, exist_ok=True)
    for name, content in all_mutants().items():
        (directory / name).write_text(content, encoding="utf-8", newline="\n")


def write_sample() -> None:
    mutants = all_mutants()
    archive = ["Written by compiler-tools/parser-check/mutants.py; do not edit.\n"]
    for name in SAMPLE_LIST.read_text(encoding="utf-8").splitlines():
        if not name or name.startswith("#"):
            continue
        content = mutants[name]
        # A txtar member always ends in a newline.
        archive.append(f"-- {name} --\n{content}" + ("" if content.endswith("\n") else "\n"))
    SAMPLE_ARCHIVE.write_text("".join(archive), encoding="utf-8", newline="\n")


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    commands = parser.add_subparsers(dest="command", required=True)
    commands.add_parser("all").add_argument("directory", type=Path)
    commands.add_parser("sample")
    args = parser.parse_args()
    if args.command == "all":
        write_all(args.directory)
    else:
        write_sample()


if __name__ == "__main__":
    main()
