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

"""Compiles the recovery grammar into tables: what follows each context, and what each choice tries,
under which frames of the context stack."""

from collections import defaultdict
from dataclasses import dataclass, replace
from itertools import product

from grammar import (
    After,
    Again,
    Call,
    Choice,
    Condition,
    Elsewhere,
    Entry,
    Frame,
    GrammarError,
    Jump,
    Parameter,
    Position,
    StackOp,
    When,
)

# A transition is a Go or a Test. Both first carry out their stack operations: ("start", X), ("end", None),
# ("switch", X) or ("leave", (X, Y)).


@dataclass(frozen=True)
class Go:
    ops: tuple
    ctx: str | None  # None: the rule does not say what follows
    after: bool = False  # go on with what follows ctx, not at ctx itself


@dataclass(frozen=True)
class Test:
    branches: tuple  # of (Condition, transition), the last one is "else"
    ops: tuple = ()


@dataclass(frozen=True)
class Alternatives:
    contexts: tuple


@dataclass(frozen=True)
class AlternativesTest:
    """alternatives that depend on the next token"""

    branches: tuple  # of (Condition, Alternatives), the last one is "else"


def _prepend(ops, transition):
    return replace(transition, ops=tuple(ops) + transition.ops)


def _test(branches):
    """a Test without the branches that an earlier branch makes impossible"""
    result, tested = [], set()
    for condition, branch in branches:
        result.append((condition, _drop_tested(branch, tested)))
        tested |= set(condition.kinds)
    return Test(tuple(result))


def _drop_tested(transition, tested):
    """the transition if the next token is of none of the tested kinds"""
    if isinstance(transition, Go):
        return transition
    branches = [b for b in transition.branches if not (b[0].kinds and set(b[0].kinds) <= tested)]
    branches = [(condition, _drop_tested(branch, tested)) for condition, branch in branches]
    if len(branches) == 1:
        return _prepend(transition.ops, branches[0][1])
    return Test(tuple(branches), transition.ops)


# Stands for the unknown frame that a rule starts under. `under X` knows that frame, but not the one below.
ANY_FRAME = "*"
# Stands for the unknown frame below that one, or for any frame that the rule has not opened.
OUTER_FRAME = "?"


@dataclass(frozen=True)
class _Scope:
    """what the names in a fragment stand for"""

    arguments: dict  # parameter -> (items, their scope)
    fragments: tuple = ()  # the fragments that are being pasted, the innermost last


class Tables:
    """rows maps a context to {frames: what happens there}. The frames are the top of the context stack, the
    innermost last. If several match, the longest one counts.

    Each method that compiles an item gets the function `rest`. It compiles what comes after the item, for the
    frames that are open there, and returns the transition to it. The method returns the transition into the item.
    """

    def __init__(self, grammar, contexts=None):
        """contexts are the names that exist in parser/common, None to allow every name"""
        self.grammar = grammar
        self.rows = defaultdict(dict)
        self.completion = {}  # choice -> context visited at the end of the input
        self.targets = []  # (context, frames, place) of each jump
        self.pushed = set()  # contexts that only are frames
        self.used = set()  # names of fragments, lists of choices and sets of frames
        self.contexts = {}  # context -> a place where it occurs
        self.set_uses = {}  # (context, frames) -> how many of the frames the row names by a set
        self.root = (ANY_FRAME,)
        for rule in grammar.rules:
            self.from_set = [index for index, name in enumerate(rule.frames, 1) if name in grammar.frame_sets]
            for frames in product(*(self._frame_names(name, rule.at) for name in rule.frames)):
                self.root = (ANY_FRAME, *frames)
                self._sequence(rule.body, self.root, _Scope({}), lambda _: Go((), None))
        for ctx, (extended, more) in grammar.extensions.items():
            self._extend(ctx, extended, more)
        self._check(contexts)

    def is_choice(self, ctx):
        return any(isinstance(row, (Alternatives, AlternativesTest)) for row in self.rows[ctx].values())

    def _frame_names(self, name, at):
        """the contexts that the name of a frame, or of a set of frames, stands for"""
        if name in self.grammar.frame_sets:
            self.used.add(name)
            contexts = self.grammar.frame_sets[name]
        elif name.isupper():
            contexts = (name,)
        else:
            raise GrammarError(f"{at}: unknown set of frames {name}")
        for ctx in contexts:
            self.contexts.setdefault(ctx, at)
        return contexts

    def _extend(self, ctx, extended, more):
        if extended not in self.rows or not self.is_choice(extended) or ctx in self.rows:
            raise GrammarError(f"`extend {ctx}` needs a choice, and {ctx} cannot have rules of its own")
        added = []
        for items in more:
            if len(items) != 1 or not isinstance(items[0], Jump):
                raise GrammarError(f"extend {ctx}: write each alternative as `=> X`")
            self.contexts.setdefault(items[0].ctx, items[0].at)
            self.targets += [(items[0].ctx, (ANY_FRAME, *frames), items[0].at) for frames in self.rows[extended]]
            added.append(items[0].ctx)
        self.contexts.setdefault(ctx, f"extend {ctx}")
        self.completion[ctx] = self.grammar.completion_jumps.get(ctx, self.completion[extended])

        def with_more(row):
            if isinstance(row, Alternatives):
                return Alternatives((*row.contexts, *added))
            return AlternativesTest(tuple((condition, with_more(branch)) for condition, branch in row.branches))

        for frames, row in self.rows[extended].items():
            self.rows[ctx][frames] = with_more(row)

    def _check(self, contexts):
        for ctx in sorted(self.rows):
            if self.is_choice(ctx) and any(isinstance(row, (Go, Test)) for row in self.rows[ctx].values()):
                raise GrammarError(f"{ctx} is a choice in one rule and not in another")
            if self.is_choice(ctx) and ctx in self.grammar.tokens:
                raise GrammarError(f"{ctx} is a choice and has a token")
        for ctx in (*self.grammar.tokens, *self.grammar.completions, *self.grammar.skips):
            if ctx not in self.rows:
                raise GrammarError(f"{ctx} is declared, but no rule uses it")
        for ctx in self.grammar.completions:
            if ctx in self.grammar.tokens:
                raise GrammarError(f"{ctx} has a token, which already says what is made up")
        for ctx in self.grammar.skips:
            if not self.is_choice(ctx):
                raise GrammarError(f"`skip ... before {ctx}` is only for a choice")
        for ctx, target in self.grammar.completion_jumps.items():
            if ctx not in self.rows or not self.is_choice(ctx):
                raise GrammarError(f"`complete {ctx} =>` is only for a choice")
            self.contexts.setdefault(target, f"complete {ctx}")
        for name in (*self.grammar.fragments, *self.grammar.choices, *self.grammar.frame_sets):
            if name not in self.used:
                raise GrammarError(f"{name} is never used")
        problems = [self._target_problem(ctx, frames, at) for ctx, frames, at in self.targets]
        if any(problems):
            raise GrammarError("\n".join(dict.fromkeys(problem for problem in problems if problem)))
        if contexts is not None:
            for ctx, at in self.contexts.items():
                if ctx not in contexts:
                    raise GrammarError(f"{at}: there is no context {ctx}")

    def check_complete(self, named, not_searched):
        """named are the contexts that the parser names, and not_searched those at which it never asks for recovery"""
        for ctx in (*(ctx for ctx, _, _ in self.targets), *self.grammar.completion_jumps.values()):
            if ctx not in self.rows:
                raise GrammarError(f"{self.contexts[ctx]}: there is no rule for {ctx}")
        for ctx in sorted(named):
            if ctx not in self.rows and ctx not in not_searched:
                raise GrammarError(f"the parser names {ctx}, which has no rule")
        for ctx in sorted(not_searched):
            if ctx in self.rows or ctx not in named:
                raise GrammarError(f"{ctx} should not be in the list of contexts without a rule")

    def _target_problem(self, ctx, frames, at):
        """why the search cannot go to ctx under these frames, None if it can"""
        if ctx not in self.rows:
            if ctx in self.pushed:
                return f"{at}: {ctx} is only pushed, the search cannot go there"
            return None  # check_complete reports it
        known = _known(frames)
        if not any(
            all(a == b for a, b in zip(reversed(known), reversed(row))) for row in self.rows[ctx]
        ):
            return f"{at}: no rule for {ctx} under {' > '.join(known)}"
        return None

    def _sequence(self, items, frames, scope, rest):
        if not items:
            return rest(frames)
        reached = {}

        def next_items(end):
            if end not in reached:
                reached[end] = self._sequence(items[1:], end, scope, rest)
            return reached[end]

        into = self._item(items[0], frames, scope, next_items)
        if not reached:
            # Only the parser gets behind an item that always goes on elsewhere.
            for index, item in enumerate(items[1:], 1):
                if not isinstance(item, Entry):
                    raise GrammarError(f"{item.at}: nothing leads here")
                self._sequence(items[index:], frames, scope, rest)
                break
        return into

    def _item(self, item, frames, scope, rest):
        if isinstance(item, Position):
            self._add_row(item, frames, rest(frames))
            return Go((), item.ctx)
        if isinstance(item, Elsewhere):
            after = rest(frames)
            if not isinstance(after, Go) or after.ops or after.ctx is None or after.after:
                raise GrammarError(f"{item.at}: {item.ctx}... must be followed by a context")
            return self._go(item, frames)
        if isinstance(item, Choice):
            return self._choice(item, frames, scope, rest)
        if isinstance(item, Frame):
            return self._frame(item, frames, scope, rest)
        if isinstance(item, StackOp):
            return self._stack_op(item, frames, rest)
        if isinstance(item, Jump):
            return self._go(item, frames)
        if isinstance(item, After):
            return replace(self._go(item, frames), after=True)
        if isinstance(item, Again):
            if len(frames) <= len(self.root):
                raise GrammarError(f"{item.at}: no frame of this rule is open")
            self.targets.append((frames[-1], frames[:-1], item.at))
            return Go((("end", None),), frames[-1])
        if isinstance(item, Entry):
            self._sequence(item.body, frames, scope, rest)
            return rest(frames)
        if isinstance(item, When):
            tested = set()
            item = self._with_frame_names(item)
            for condition, _ in item.branches:
                if len(frames) > 1 and condition.frames:
                    raise GrammarError(f"{item.at}: the innermost frame is {frames[-1]} here")
                for name in (*condition.kinds, *condition.frames):
                    if name in tested:
                        raise GrammarError(f"{item.at}: `when` tests {name} twice")
                    tested.add(name)
            branches = [(c, self._branch(item, c, body, frames, scope, rest)) for c, body in item.branches]
            return _test(branches)
        if self._is_choices(item):
            raise GrammarError(f"{item.at}: {item.name} is a list of choices, use it as an alternative")
        body, body_scope = self._body(item, scope)
        return self._sequence(body, frames, body_scope, rest)

    def _with_frame_names(self, when):
        def expand(condition):
            names = (self._frame_names(name, when.at) for name in condition.frames)
            return replace(condition, frames=tuple(ctx for contexts in names for ctx in contexts))

        return replace(when, branches=tuple((expand(condition), body) for condition, body in when.branches))

    def _is_choices(self, item):
        return isinstance(item, Call) and item.name in self.grammar.choices

    def _body(self, item, scope):
        """the items that a call or a parameter stands for, and their scope"""
        if isinstance(item, Parameter):
            if item.name not in scope.arguments:
                raise GrammarError(f"{item.at}: unknown parameter ${item.name}")
            return scope.arguments[item.name]
        fragment = self.grammar.fragments.get(item.name)
        if fragment is None:
            raise GrammarError(f"{item.at}: unknown fragment {item.name}")
        if item.name in scope.fragments:
            raise GrammarError(f"{item.at}: {item.name} contains itself, use `X...` for a construct inside itself")
        self.used.add(item.name)
        arguments = {name: ((), scope) for name in fragment.parameters}
        given = set()
        for name, value in item.arguments:
            if name is None and len(item.arguments) == len(fragment.parameters) == 1:
                name = fragment.parameters[0]
            if name not in arguments or name in given:
                raise GrammarError(
                    f"{item.at}: {item.name} takes ({', '.join(fragment.parameters)}), name each argument once"
                )
            given.add(name)
            arguments[name] = (value, scope)
        return fragment.body, _Scope(arguments, (*scope.fragments, item.name))

    def _go(self, item, frames):
        self.contexts.setdefault(item.ctx, item.at)
        self.targets.append((item.ctx, frames, item.at))
        return Go((), item.ctx)

    def _stack_op(self, item, frames, rest):
        is_known = len(frames) > 1
        if item.op == "leave":
            for ctx in item.ctx:
                self.contexts.setdefault(ctx, item.at)
            return _prepend([(item.op, item.ctx)], rest((OUTER_FRAME,)))
        if item.op != "end":
            self.contexts.setdefault(item.ctx, item.at)
        if item.op != "start":
            frames = frames[:-1] if is_known else (OUTER_FRAME,)
        if item.op != "end":
            frames = (*frames, item.ctx)
        return _prepend([(item.op, item.ctx)], rest(frames))

    def _branch(self, item, condition, body, frames, scope, rest):
        if len(condition.frames) != 1:
            return self._sequence(body, frames, scope, rest)
        # The condition says which frame the unknown one is.
        known = (OUTER_FRAME, *condition.frames)
        return self._sequence(body, known, scope, lambda end: rest(frames if end == known else end))

    def _frame(self, item, frames, scope, rest):
        def leave(end):
            if len(end) <= len(frames) or end[: len(frames)] != frames:
                raise GrammarError(f"{item.at}: {item.ctx} is left before its items end")
            return _prepend([("end", None)] * (len(end) - len(frames)), rest(frames))

        self.contexts.setdefault(item.ctx, item.at)
        into = _prepend([("start", item.ctx)], self._sequence(item.body, (*frames, item.ctx), scope, leave))
        if item.pushed:
            self.pushed.add(item.ctx)
            return into
        self._add_row(item, frames, into)
        return Go((), item.ctx)

    def _alternatives(self, item, lists=()):
        """(items, is marked with !) for each alternative, with the lists of choices pasted in"""
        alternatives, completion = (item.alternatives, item.completion)
        result = []
        for index, items in enumerate(alternatives):
            marked = index == completion
            if len(items) != 1 or not self._is_choices(items[0]):
                result.append((items, marked, bool(lists)))
                continue
            name = items[0].name
            if marked:
                raise GrammarError(f"{items[0].at}: mark an alternative in {name}, not the list")
            if name in lists:
                raise GrammarError(f"{items[0].at}: {name} contains itself")
            self.used.add(name)
            listed, mark = self.grammar.choices[name]
            result += self._alternatives(Choice(item.ctx, listed, mark, items[0].at), (*lists, name))
        if sum(marked for _, marked, _ in result) > 1:
            raise GrammarError(f"{item.at}: two alternatives of {item.ctx} are marked with !")
        return result

    def _choice(self, item, frames, scope, rest):
        test = item.alternatives[0][0] if len(item.alternatives) == 1 and item.alternatives[0] else None
        if isinstance(test, When):
            branches = []
            for condition, body in test.branches:
                if condition.frames or condition.predicate or len(body) != 1 or not self._is_choices(body[0]):
                    raise GrammarError(f"{test.at}: at a choice, `when` tests the next token and has lists of choices")
                branches.append((condition, self._alternatives_row(replace(item, alternatives=(body,)), frames, scope, rest)))
            self._add(item, frames, AlternativesTest(tuple(branches)))
        else:
            self._add(item, frames, self._alternatives_row(item, frames, scope, rest))
        return Go((), item.ctx)

    def _alternatives_row(self, item, frames, scope, rest):
        contexts, completion = [], None
        for items, marked, is_listed in self._alternatives(item):
            into = self._sequence(items, frames, _Scope({}, scope.fragments) if is_listed else scope, rest)
            if not isinstance(into, Go) or into.ops or into.ctx is None or into.after:
                raise GrammarError(f"{item.at}: each alternative of {item.ctx} must start with a context")
            contexts.append(into.ctx)
            if marked:
                completion = into.ctx
        completion = self.grammar.completion_jumps.get(item.ctx, completion or contexts[0])
        if self.completion.setdefault(item.ctx, completion) != completion:
            raise GrammarError(
                f"{item.at}: {item.ctx} takes {completion} at the end of the input here and "
                f"{self.completion[item.ctx]} elsewhere"
            )
        return Alternatives(tuple(contexts))

    def _add_row(self, item, frames, transition):
        if None in _ends(transition):
            raise GrammarError(f"{item.at}: nothing follows {item.ctx} under {' > '.join(frames)}")
        self._add(item, frames, transition)

    def _add(self, item, frames, row):
        self.contexts.setdefault(item.ctx, item.at)
        key = item.ctx, _known(frames)
        set_uses = sum(frames[: index + 1] == self.root[: index + 1] for index in self.from_set)
        if set_uses != self.set_uses.setdefault(key, set_uses):
            # A rule that names the frame itself counts before one that names a set of frames.
            if set_uses > self.set_uses[key]:
                return
            self.set_uses[key] = set_uses
            self.rows[item.ctx][_known(frames)] = row
        elif self.rows[item.ctx].setdefault(_known(frames), row) != row:
            raise GrammarError(
                f"{item.at}: another rule says something else about {item.ctx} under {' > '.join(frames)}"
            )


def _known(frames):
    return frames[1:]  # the first one is unknown


def _ends(transition):
    if isinstance(transition, Go):
        yield transition.ctx
    else:
        for _, branch in transition.branches:
            yield from _ends(branch)


@dataclass(frozen=True)
class FrameSwitch:
    """A decision on the frame `depth` below the top of the stack: one branch per group of frames, and what
    happens for the other frames (None: the grammar does not say)."""

    depth: int
    branches: tuple  # of (contexts, decision)
    default: object


def decide(rows):
    """Turns the rows of a context into a decision that reads no more of the stack than needed."""
    return _decide(tuple(rows.items()), 0)


def _decide(rows, depth):
    if len({row for _, row in rows}) == 1:
        return rows[0][1]
    groups = defaultdict(list)
    for frames, row in rows:
        if len(frames) > depth:
            groups[frames[-1 - depth]].append((frames, row))
    # Rows with fewer frames also apply below this one, unless a longer one matches.
    default = max(((f, r) for f, r in rows if len(f) <= depth), key=lambda item: len(item[0]), default=None)
    branches = defaultdict(list)
    for ctx, group in groups.items():
        candidates = tuple(group) + ((default,) if default else ())
        branches[_decide(candidates, depth + 1)].append(ctx)
    default_row = default[1] if default else None
    branches.pop(default_row, None)
    if not branches:
        return default_row
    ordered = sorted(((tuple(sorted(contexts)), decision) for decision, contexts in branches.items()), key=lambda b: b[0])
    return FrameSwitch(depth, tuple(ordered), default_row)
