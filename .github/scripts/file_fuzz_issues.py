#!/usr/bin/env python3
"""Open an issue for each failure in the output of `make fuzz`.

The frontend fuzzer writes every failure with its bucket, which names the cause,
and the seed and program that showed it. Failures are not compared with each
other or with the issues that exist: each one gets an issue.
"""
from __future__ import annotations

import argparse
import os
import re
import subprocess
import sys
import time
from dataclasses import dataclass
from typing import Protocol, TextIO

TITLE_PREFIX = "Frontend fuzzer: "
# GitHub rejects a longer title.
MAX_TITLE = 256
# Keep the body within the 65536 characters GitHub accepts.
MAX_DETAIL = 20000
MAX_PROGRAM = 20000

SEED_RE = re.compile(r"seed: (\d+)")
BUCKET_RE = re.compile(r"bucket: (.+)")
PROGRAM_RE = re.compile(r"program of seed (\d+):")
REDUCED_RE = re.compile(r"reduced program of seed (\d+):")
# The line a run ends with unless a worker process broke.
FINISHED_PREFIX = "checked the programs from seed "
# A closing line, which gives the stages one kind of program stopped at.
STAGES_RE = re.compile(r"[a-z ]+: \d+ programs.*")


@dataclass
class Failure:
    seed: str
    bucket: str
    detail: str = ""
    reduced: str = ""
    program: str = ""


@dataclass
class Run:
    failures: list[Failure]
    stages: list[str]
    finished: bool


def parse(log: str) -> Run:
    """Read the failures and the closing lines from the fuzzer's output."""
    failures: list[Failure] = []
    stages: list[str] = []
    finished = False
    seed: str | None = None
    current: Failure | None = None
    reduced_of: list[Failure] = []
    program_of: list[Failure] = []
    for line in log.splitlines():
        if finished:
            if STAGES_RE.fullmatch(line):
                stages.append(line)
            continue
        if line.startswith(FINISHED_PREFIX):
            finished = True
        elif match := SEED_RE.fullmatch(line):
            seed, current, reduced_of, program_of = match[1], None, [], []
        elif seed is not None and current is None and (match := BUCKET_RE.fullmatch(line)):
            current = Failure(seed, match[1])
            failures.append(current)
        elif match := REDUCED_RE.fullmatch(line):
            reduced_of = [failure for failure in failures if failure.seed == match[1]]
            seed, current = None, None
        elif match := PROGRAM_RE.fullmatch(line):
            program_of = [failure for failure in failures if failure.seed == match[1]]
            seed, current, reduced_of = None, None, []
        elif reduced_of:
            for failure in reduced_of:
                failure.reduced += line + "\n"
        elif current is not None:
            current.detail += line + "\n"
        else:
            for failure in program_of:
                failure.program += line + "\n"
    for failure in failures:
        failure.detail = failure.detail.strip("\n")
        failure.reduced = failure.reduced.strip("\n")
        failure.program = failure.program.strip("\n")
    return Run(failures, stages, finished)


def issue_title(bucket: str) -> str:
    return (TITLE_PREFIX + bucket)[:MAX_TITLE]


def cut(text: str, limit: int) -> str:
    return text if len(text) <= limit else text[:limit] + "\n..."


def issue_body(failure: Failure, sha: str) -> str:
    detail = cut(failure.detail, MAX_DETAIL)
    program = cut(failure.program, MAX_PROGRAM)
    reduced = []
    if failure.reduced:
        reduced = ["Reduced program:", "", "```ballerina", cut(failure.reduced, MAX_PROGRAM), "```", ""]
    return "\n".join(
        [
            f"The frontend fuzzer found this failure on `{sha}`.",
            "",
            f"Bucket: `{failure.bucket}`",
            f"Seed: `{failure.seed}`",
            "",
            "To reproduce:",
            "",
            "```bash",
            f"make fuzz SEED={failure.seed}",
            "```",
            "",
            *reduced,
            "Program:",
            "",
            "```ballerina",
            program,
            "```",
            "",
            "Failure:",
            "",
            "```",
            detail,
            "```",
            "",
        ]
    )


class GitHub(Protocol):
    def create_issue(self, title: str, body: str) -> None: ...


class GhCli:
    """GitHub access through the `gh` CLI."""

    def __init__(self, repo: str) -> None:
        self.repo = repo

    def _gh(self, args: list[str], stdin: str | None = None) -> str:
        return subprocess.run(
            ["gh", *args], input=stdin, capture_output=True, text=True, check=True
        ).stdout

    def create_issue(self, title: str, body: str) -> None:
        # GitHub asks for at least a second between requests that create content.
        time.sleep(1)
        self._gh(
            ["issue", "create", "--repo", self.repo, "--title", title, "--body-file", "-"],
            stdin=body,
        )


def run(github: GitHub, log: str, sha: str, dry_run: bool, out: TextIO) -> int:
    parsed = parse(log)
    for stage in parsed.stages:
        out.write(f"{stage}\n\n")
    for failure in parsed.failures:
        title = issue_title(failure.bucket)
        body = issue_body(failure, sha)
        if dry_run:
            # The bodies of a night are more than a step summary holds.
            out.write(f"{title}\n\n")
            print(f"{title}\n\n{body}", file=sys.stderr)
        else:
            github.create_issue(title, body)
            out.write(f"Reported: {title}\n\n")
    if not parsed.finished:
        print("the fuzz run did not finish", file=sys.stderr)
        return 1
    return 0


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("log", help="file with the output of `make fuzz`")
    parser.add_argument(
        "--dry-run", action="store_true", help="print the issues instead of creating them"
    )
    args = parser.parse_args(argv)
    with open(args.log, encoding="utf-8", errors="replace") as file:
        log = file.read()
    try:
        return run(
            GhCli(os.environ["GITHUB_REPOSITORY"]),
            log,
            os.environ.get("GITHUB_SHA", "unknown"),
            args.dry_run,
            sys.stdout,
        )
    except subprocess.CalledProcessError as error:
        print(error, file=sys.stderr)
        if error.stderr:
            print(error.stderr.rstrip(), file=sys.stderr)
        return error.returncode


if __name__ == "__main__":
    sys.exit(main())
