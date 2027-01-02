#!/usr/bin/env python3
"""Unit tests for file_fuzz_issues.py."""
from __future__ import annotations

import io
import unittest

import file_fuzz_issues

LOG = """=== RUN   TestFuzzFrontend
=== PAUSE TestFuzzFrontend
=== CONT  TestFuzzFrontend
seed: 11
bucket: internal:unsupported node kind X
INTERNAL_ERROR: FATAL [(1:2,3)] unsupported node kind X
seed: 11
bucket: internal:unclassified node kind X
INTERNAL_ERROR: FATAL [(1:2,3)] unclassified node kind X
program of seed 11:

public function main() {
    x[[1]] = 1;
}

seed: 12
bucket: panic:semtypes.a < semtypes.b
panic: boom

goroutine 1 [running]:
semtypes.a()
program of seed 12:

public function main() {
}

checked the programs from seed 10 on
whole grammar: 2 programs, 50% failure
implemented constructs only: 2 programs, 50% failure
--- FAIL: TestFuzzFrontend (1.00s)
    fuzz_test.go:1: 3 distinct failures, each written above with its seed and program
FAIL
"""


class FakeGitHub:
    def __init__(self, open_titles=()):
        self.titles = set(open_titles)
        self.created = []

    def open_issue_titles(self):
        return set(self.titles)

    def create_issue(self, title, body):
        self.created.append((title, body))


class ParseTest(unittest.TestCase):
    def test_reads_each_failure_with_its_program(self):
        run = file_fuzz_issues.parse(LOG)
        self.assertTrue(run.finished)
        self.assertEqual(
            [(failure.seed, failure.bucket) for failure in run.failures],
            [
                ("11", "internal:unsupported node kind X"),
                ("11", "internal:unclassified node kind X"),
                ("12", "panic:semtypes.a < semtypes.b"),
            ],
        )
        program = "public function main() {\n    x[[1]] = 1;\n}"
        self.assertEqual(run.failures[0].program, program)
        self.assertEqual(run.failures[1].program, program)
        self.assertEqual(
            run.failures[0].detail, "INTERNAL_ERROR: FATAL [(1:2,3)] unsupported node kind X"
        )
        self.assertEqual(
            run.failures[2].detail, "panic: boom\n\ngoroutine 1 [running]:\nsemtypes.a()"
        )
        self.assertEqual(run.failures[2].program, "public function main() {\n}")

    def test_reads_the_closing_lines(self):
        self.assertEqual(
            file_fuzz_issues.parse(LOG).stages,
            [
                "whole grammar: 2 programs, 50% failure",
                "implemented constructs only: 2 programs, 50% failure",
            ],
        )

    def test_a_run_that_was_cut_short_is_not_finished(self):
        run = file_fuzz_issues.parse(LOG[: LOG.index("checked the programs")])
        self.assertFalse(run.finished)
        self.assertEqual(len(run.failures), 3)


class RunTest(unittest.TestCase):
    def test_reports_each_bucket_without_an_open_issue(self):
        github = FakeGitHub(open_titles={"Frontend fuzzer: panic:semtypes.a < semtypes.b"})
        out = io.StringIO()
        self.assertEqual(file_fuzz_issues.run(github, LOG, "abc", False, out), 0)
        self.assertEqual(
            [title for title, _ in github.created],
            [
                "Frontend fuzzer: internal:unsupported node kind X",
                "Frontend fuzzer: internal:unclassified node kind X",
            ],
        )
        body = github.created[0][1]
        self.assertIn("make fuzz SEED=11", body)
        self.assertIn("x[[1]] = 1;", body)
        self.assertIn("`abc`", body)
        self.assertIn("Already reported: Frontend fuzzer: panic:semtypes.a", out.getvalue())
        self.assertIn("whole grammar: 2 programs", out.getvalue())

    def test_dry_run_creates_nothing(self):
        github = FakeGitHub()
        out = io.StringIO()
        self.assertEqual(file_fuzz_issues.run(github, LOG, "abc", True, out), 0)
        self.assertEqual(github.created, [])
        self.assertIn("Frontend fuzzer: internal:unsupported node kind X", out.getvalue())

    def test_the_same_bucket_twice_is_reported_once(self):
        github = FakeGitHub()
        log = LOG.replace("internal:unclassified node kind X", "internal:unsupported node kind X")
        file_fuzz_issues.run(github, log, "abc", False, io.StringIO())
        self.assertEqual(len(github.created), 2)

    def test_fails_when_the_run_did_not_finish(self):
        github = FakeGitHub()
        log = LOG[: LOG.index("checked the programs")]
        self.assertEqual(file_fuzz_issues.run(github, log, "abc", False, io.StringIO()), 1)
        self.assertEqual(len(github.created), 3)

    def test_long_titles_are_cut(self):
        self.assertEqual(len(file_fuzz_issues.issue_title("x" * 1000)), 256)


if __name__ == "__main__":
    unittest.main()
