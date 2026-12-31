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

"""Compares two snapshots of the parser's output and lists the inputs that differ.

Usage:
  python3 compiler-tools/parser-check/compare_snapshots.py <before> <after>

The snapshots are written by TestSnapshot in parser/snapshot_test.go. For every input that differs it
prints which parts do: the syntax tree, the AST, the diagnostics. Exits with status 1 if any does, or
if an input of <before> is not in <after>. An input that is only in <after> is not a difference.
"""

from __future__ import annotations

import argparse
from collections import Counter
from pathlib import Path
import sys


def read_snapshot(path: Path) -> tuple[list[str], dict[str, list[str]]]:
    """Returns the names of the parts and the digests of each input's parts."""
    header, *rows = (line.split("\t") for line in path.read_text(encoding="utf-8").splitlines())
    snapshot = {row[0]: row[1:] for row in rows}
    if len(snapshot) != len(rows):
        raise SystemExit(f"{path}: two inputs have the same name")
    return header[1:], snapshot


def differing_parts(parts: list[str], before: list[str], after: list[str]) -> list[str]:
    return [part for part, old, new in zip(parts, before, after, strict=True) if old != new]


def compare(before_path: Path, after_path: Path) -> int:
    parts, before = read_snapshot(before_path)
    after_parts, after = read_snapshot(after_path)
    if parts != after_parts:
        raise SystemExit("the snapshots were written by different versions of TestSnapshot")
    counts = Counter()
    status = 0
    for name, digests in before.items():
        if name not in after:
            print(f"missing: {name}")
            status = 1
        elif changed := differing_parts(parts, digests, after[name]):
            print(f"{', '.join(changed)}: {name}")
            counts.update(changed)
            status = 1
    print(f"compared {len(before.keys() & after.keys())} inputs;", end=" ")
    print("changed:", ", ".join(f"{counts[part]} {part}" for part in parts), end="; ")
    print(f"{len(after.keys() - before.keys())} new")
    return status


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("before", type=Path)
    parser.add_argument("after", type=Path)
    args = parser.parse_args()
    return compare(args.before, args.after)


if __name__ == "__main__":
    sys.exit(main())
