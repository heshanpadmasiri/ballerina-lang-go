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

"""Reads the recovery grammar (parser/grammar/*.recovery). README.md describes the format."""

import re
from dataclasses import dataclass


class GrammarError(Exception):
    pass


# The items of a rule. `at` is the place in the grammar file, for messages.


@dataclass(frozen=True)
class Position:
    """X: a context that the handler visits"""

    ctx: str
    at: str


@dataclass(frozen=True)
class Elsewhere:
    """X...: X with everything that belongs to it, which other rules define"""

    ctx: str
    at: str


@dataclass(frozen=True)
class Choice:
    """X( a | b ): at X the handler tries a, then b"""

    ctx: str
    alternatives: tuple
    completion: int | None  # the alternative marked with !
    at: str


@dataclass(frozen=True)
class Frame:
    """X{ body }: X is on the context stack during the body"""

    ctx: str
    body: tuple
    pushed: bool  # push X{ body }: X itself is not visited
    at: str


@dataclass(frozen=True)
class Call:
    """name, name( a ) or name( x: a, y: b ): a fragment, pasted here"""

    name: str
    arguments: tuple  # of (name of the parameter or None, sequence)
    at: str


@dataclass(frozen=True)
class Parameter:
    """$name: the argument of the fragment"""

    name: str
    at: str


@dataclass(frozen=True)
class StackOp:
    """<start X>, <end>, <switch X> or <leave X Y>"""

    op: str
    ctx: str | tuple | None
    at: str


@dataclass(frozen=True)
class Jump:
    """=> X"""

    ctx: str
    at: str


@dataclass(frozen=True)
class After:
    """after X: what follows X under the frames that are open now"""

    ctx: str
    at: str


@dataclass(frozen=True)
class Again:
    """again: leave the innermost frame and visit its context again"""

    at: str


@dataclass(frozen=True)
class Entry:
    """entry( a ): the item before does not lead here, but the parser or a jump does"""

    body: tuple
    at: str


@dataclass(frozen=True)
class When:
    """when( T: a | @predicate: b | in X: c | else: d ): decided without a search"""

    branches: tuple  # of (condition, sequence)
    at: str


# The condition of a branch of When. An empty Condition is "else".


@dataclass(frozen=True)
class Condition:
    kinds: tuple = ()
    predicate: str | None = None
    frames: tuple = ()  # one of them is the innermost, or is in one of these sets of frames


@dataclass(frozen=True)
class Token:
    kinds: tuple
    keyword: bool  # an identifier spelled like the keyword is accepted too
    predicate: str | None
    insert: str


@dataclass(frozen=True)
class Fragment:
    parameters: tuple
    body: tuple


@dataclass(frozen=True)
class Rule:
    frames: tuple  # the frames, or sets of frames, that the rule starts under, the innermost last
    body: tuple
    at: str


LEXEME = re.compile(
    r"""
    (?P<space>\s+|\#[^\n]*)
  | (?P<symbol>=>|\.\.\.|[(){}|:,;=<>!*])
  | (?P<parameter>\$[a-z][a-z0-9-]*)
  | (?P<predicate>@[A-Za-z][A-Za-z0-9]*)
  | (?P<upper>[A-Z][A-Z0-9_]*)
  | (?P<lower>[a-z][a-z0-9-]*)
""",
    re.X,
)


class Grammar:
    """The declarations of all grammar files."""

    def __init__(self):
        self.tokens = {}  # context -> Token
        self.completions = {}  # context without a token -> token kind made up at the end of the input
        self.completion_jumps = {}  # choice -> context visited at the end of the input
        self.fragments = {}
        self.choices = {}  # name -> (alternatives, index of the one marked with !)
        self.extensions = {}  # choice -> (the choice that it extends, more alternatives)
        self.skips = {}  # choice -> kind of a token that is removed in front of it
        self.frame_sets = {}  # name -> contexts
        self.rules = []
        self.shared = set()

    def read(self, name, source):
        _Reader(self, name, source).read()


class _Reader:
    def __init__(self, grammar, name, source):
        self.grammar = grammar
        self.name = name
        self.lexemes = []  # (kind, text, line)
        self.next_index = 0
        position, line = 0, 1
        while position < len(source):
            match = LEXEME.match(source, position)
            if not match:
                raise GrammarError(f"{name}:{line}: unexpected {source[position]!r}")
            if match.lastgroup != "space":
                self.lexemes.append((match.lastgroup, match.group(), line))
            line += match.group().count("\n")
            position = match.end()
        self.lexemes.append(("end", "end of file", line))

    def peek(self):
        return self.lexemes[self.next_index][1]

    def peek_kind(self):
        return self.lexemes[self.next_index][0]

    def take(self, expected_kind=None):
        kind, text, _ = self.lexemes[self.next_index]
        if expected_kind and kind != expected_kind:
            raise self.error(f"expected {'a context' if expected_kind == 'upper' else 'a name'}, found {text!r}")
        self.next_index += 1
        return text

    def take_if(self, text):
        if self.peek() != text:
            return False
        self.next_index += 1
        return True

    def expect(self, text):
        if not self.take_if(text):
            raise self.error(f"expected {text!r}, found {self.peek()!r}")

    def at(self):
        return f"{self.name}:{self.lexemes[self.next_index][2]}"

    def error(self, message):
        return GrammarError(f"{self.at()}: {message}")

    def read(self):
        declarations = {
            "token": self.read_token,
            "keywords": self.read_keywords,
            "complete": self.read_completion,
            "skip": self.read_skip,
            "fragment": self.read_fragment,
            "choices": self.read_choices,
            "extend": self.read_extension,
            "frames": self.read_frame_set,
            "under": self.read_rule,
            "shared": self.read_shared,
        }
        while self.peek_kind() != "end":
            if self.peek() not in declarations:
                raise self.error(f"expected a declaration, found {self.peek()!r}")
            declarations[self.take()]()
            self.expect(";")

    def define(self, table, name, value):
        named = (self.grammar.fragments, self.grammar.choices, self.grammar.frame_sets, table)
        if any(name in names for names in named):
            raise self.error(f"{name} is declared twice")
        table[name] = value

    def take_contexts(self):
        contexts = [self.take("upper")]
        while self.peek_kind() == "upper":
            contexts.append(self.take())
        return contexts

    def read_keywords(self):
        for ctx in self.take_contexts():
            self.define(self.grammar.tokens, ctx, Token((ctx,), True, None, ctx))

    def read_token(self):
        contexts = self.take_contexts()
        self.expect("=")
        keyword = self.take_if("keyword")
        kinds, predicate = [], None
        if self.peek_kind() == "predicate" and not keyword:
            predicate = self.take()[1:]
        else:
            kinds.append(self.take("upper"))
            while self.take_if("|"):
                kinds.append(self.take("upper"))
        if self.take_if("insert"):
            insert = self.take("upper")
        elif len(kinds) == 1:
            insert = kinds[0]
        else:
            raise self.error(f"say with `insert` which token is made up for {contexts[0]}")
        for ctx in contexts:
            self.define(self.grammar.tokens, ctx, Token(tuple(kinds), keyword, predicate, insert))

    def read_completion(self):
        contexts = self.take_contexts()
        table = self.grammar.completion_jumps
        if not self.take_if("=>"):
            self.expect("=")
            table = self.grammar.completions
        value = self.take("upper")
        for ctx in contexts:
            self.define(table, ctx, value)

    def read_skip(self):
        kind = self.take("upper")
        if self.take("lower") != "before":
            raise self.error("expected `before`")
        for ctx in self.take_contexts():
            self.define(self.grammar.skips, ctx, kind)

    def read_fragment(self):
        name = self.take("lower")
        parameters = []
        if self.take_if("("):
            while not self.take_if(")"):
                parameters.append(self.take("parameter")[1:])
                self.take_if(",")
        self.expect("=")
        self.define(self.grammar.fragments, name, Fragment(tuple(parameters), self.read_sequence()))

    def read_choices(self):
        name = self.take("lower")
        self.expect("=")
        self.define(self.grammar.choices, name, self.read_alternatives())

    def read_extension(self):
        ctx = self.take("upper")
        self.expect("=")
        extended = self.take("upper")
        self.expect("|")
        alternatives, completion = self.read_alternatives()
        if completion is not None:
            raise self.error(f"{ctx} ends like {extended}, say `complete {ctx} => X` for another end")
        self.define(self.grammar.extensions, ctx, (extended, alternatives))

    def read_frame_set(self):
        name = self.take("lower")
        self.expect("=")
        self.define(self.grammar.frame_sets, name, tuple(self.take_contexts()))

    def take_frame(self):
        """a context or the name of a set of them"""
        return self.take() if self.peek_kind() == "lower" else self.take("upper")

    def read_rule(self):
        at = self.at()
        frames = []
        if not self.take_if("*"):
            frames.append(self.take_frame())
            while self.take_if(">"):
                frames.append(self.take_frame())
        self.expect("=")
        self.grammar.rules.append(Rule(tuple(frames), self.read_sequence(), at))

    def read_shared(self):
        self.grammar.shared.update(self.take_contexts())

    def read_alternatives(self):
        alternatives, completion = [], None
        while True:
            if self.take_if("!"):
                if completion is not None:
                    raise self.error("two alternatives are marked with !")
                completion = len(alternatives)
            alternatives.append(self.read_sequence())
            if not self.take_if("|"):
                return tuple(alternatives), completion

    def read_sequence(self):
        items = []
        while self.peek() not in ("|", ")", "}", ",", ";") and self.peek_kind() != "end":
            items.append(self.read_item())
        return tuple(items)

    def read_item(self):
        at = self.at()
        kind = self.peek_kind()
        if kind == "upper":
            return self.read_context(at)
        if kind == "parameter":
            return Parameter(self.take()[1:], at)
        if self.take_if("=>"):
            return Jump(self.take("upper"), at)
        if self.take_if("<"):
            op = self.take("lower")
            if op not in ("start", "end", "switch", "leave"):
                raise self.error(f"unknown stack operation {op!r}")
            ctx = None if op == "end" else self.take("upper")
            if op == "leave":
                others = []
                while self.peek_kind() == "upper":
                    others.append(self.take())
                ctx = (ctx, *others)
            self.expect(">")
            return StackOp(op, ctx, at)
        name = self.take("lower")
        if name == "push":
            return Frame(self.take("upper"), self.read_group("{", "}"), True, at)
        if name == "entry":
            return Entry(self.read_group("(", ")"), at)
        if name == "after":
            return After(self.take("upper"), at)
        if name == "again":
            return Again(at)
        if name == "when":
            return When(self.read_branches(), at)
        arguments = []
        if self.take_if("("):
            arguments.append(self.read_argument())
            while self.take_if(","):
                arguments.append(self.read_argument())
            self.expect(")")
        return Call(name, tuple(arguments), at)

    def read_argument(self):
        name = None
        if self.lexemes[self.next_index + 1][1] == ":":
            name = self.take("lower")
            self.expect(":")
        return name, self.read_sequence()

    def read_context(self, at):
        ctx = self.take("upper")
        if self.take_if("..."):
            return Elsewhere(ctx, at)
        if self.peek() == "{":
            return Frame(ctx, self.read_group("{", "}"), False, at)
        if self.take_if("("):
            alternatives, completion = self.read_alternatives()
            self.expect(")")
            return Choice(ctx, alternatives, completion, at)
        return Position(ctx, at)

    def read_group(self, start, end):
        self.expect(start)
        body = self.read_sequence()
        self.expect(end)
        return body

    def read_branches(self):
        self.expect("(")
        branches = []
        while True:
            if self.take_if("else"):
                condition = Condition()
            elif self.peek_kind() == "predicate":
                condition = Condition(predicate=self.take()[1:])
            else:
                is_frame = self.take_if("in")
                take_name = self.take_frame if is_frame else lambda: self.take("upper")
                names = [take_name()]
                while self.take_if(","):
                    names.append(take_name())
                condition = Condition(frames=tuple(names)) if is_frame else Condition(kinds=tuple(names))
            self.expect(":")
            branches.append((condition, self.read_sequence()))
            if not self.take_if("|"):
                break
        self.expect(")")
        if [c == Condition() for c, _ in branches] != [False] * (len(branches) - 1) + [True]:
            raise self.error("the last branch of `when` must be `else`")
        return tuple(branches)
