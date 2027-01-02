import unittest

import recovery_gen
from grammar import Condition, Grammar, GrammarError, Token
from tables import Alternatives, AlternativesTest, FrameSwitch, Go, Tables, Test, decide


def compile_grammar(source):
    grammar = Grammar()
    grammar.read("test.recovery", source)
    return Tables(grammar)


class RulesTest(unittest.TestCase):
    def rows(self, source, ctx):
        return dict(compile_grammar(source).rows[ctx])

    def assert_rejected(self, message, source):
        with self.assertRaisesRegex(GrammarError, message):
            compile_grammar(source)

    def test_frame_ends_after_its_items(self):
        rows = self.rows("under A = F{ X Y } => Z ;", "Y")
        self.assertEqual(rows, {("A", "F"): Go((("end", None),), "Z")})

    def test_frame_context_starts_the_frame(self):
        source = "under A = F{ X } => Z ; under B = push G{ X } => Z ;"
        self.assertEqual(self.rows(source, "F"), {("A",): Go((("start", "F"),), "X")})
        self.assertEqual(self.rows(source, "G"), {})

    def test_empty_alternative_goes_on_after_the_choice(self):
        source = "under A = C( X | ) Y => Z ;"
        self.assertEqual(self.rows(source, "C"), {("A",): Alternatives(("X", "Y"))})
        self.assertEqual(self.rows(source, "X"), {("A",): Go((), "Y")})

    def test_choices_are_spliced_into_a_choice(self):
        tables = compile_grammar("choices more = => X | ! => Y ; under A = C( Z | more ) => W ;")
        self.assertEqual(tables.rows["C"], {("A",): Alternatives(("Z", "X", "Y"))})
        self.assertEqual(tables.completion["C"], "Y")

    def test_again_restarts_the_frame(self):
        rows = self.rows("under A = F{ C( X again | Y ) } => Z ;", "X")
        self.assertEqual(rows, {("A", "F"): Go((("end", None),), "F")})

    def test_stack_operations_change_the_frame_of_what_follows(self):
        rows = self.rows("under * = F{ X <switch G> Y <end> <start H> W => Z } ;", "W")
        self.assertEqual(rows, {("H",): Go((), "Z")})

    def test_frames_below_an_unknown_one_are_unknown(self):
        rows = self.rows("under * = F{ X <end> <end> => Z } ; under * = V <end> <start G> W => Z ;", "W")
        self.assertEqual(rows, {("G",): Go((), "Z")})
        rows = self.rows("under * = F{ X <end> <end> => Z } ;", "X")
        self.assertEqual(rows, {("F",): Go((("end", None), ("end", None)), "Z")})

    def test_when_tests_the_next_token(self):
        rows = self.rows("under A = X when( K, L: Y | @p: <end> => V | else: ) W => Z ;", "X")
        expected = Test(
            (
                (Condition(kinds=("K", "L")), Go((), "Y")),
                (Condition(predicate="p"), Go((("end", None),), "V")),
                (Condition(), Go((), "W")),
            )
        )
        self.assertEqual(rows, {("A",): expected})

    def test_elsewhere_comes_back_to_the_next_item(self):
        tables = compile_grammar("under A = X T... Y => Z ;")
        self.assertEqual(tables.rows["X"], {("A",): Go((), "T")})
        self.assertNotIn("T", tables.rows)

    def test_fragment_arguments_keep_their_own_parameters(self):
        source = """
            fragment inner($x) = I $x ;
            fragment outer($x) = inner( x: O $x ) ;
            under A = outer( X ) => Z ;"""
        self.assertEqual(self.rows(source, "O"), {("A",): Go((), "X")})

    def test_what_follows_is_compiled_for_each_stack(self):
        tables = compile_grammar("under A = F{ C( X <switch G> | Y ) V } => Z ;")
        self.assertEqual(tables.rows["X"], {("A", "F"): Go((("switch", "G"),), "V")})
        self.assertEqual(tables.rows["V"], {frames: Go((("end", None),), "Z") for frames in (("A", "F"), ("A", "G"))})

    def test_when_can_end_a_frame(self):
        rows = self.rows("under A = G{ F{ X } when( K: <end> <start H> | else: ) Y } => Z ;", "Y")
        self.assertEqual(rows, {frames: Go((("end", None),), "Z") for frames in (("A", "G"), ("A", "H"))})

    def test_when_looks_at_the_stack_after_the_operations(self):
        rows = self.rows("under A = F{ X } when( @p: => Y | else: => Z ) ;", "X")
        branches = ((Condition(predicate="p"), Go((), "Y")), (Condition(), Go((), "Z")))
        self.assertEqual(rows, {("A", "F"): Test(branches, (("end", None),))})

    def test_a_token_is_not_tested_again(self):
        rows = self.rows("under A = X when( K: => Y | else: <end> when( K: => V | else: => Z ) ) ;", "X")
        branches = ((Condition(kinds=("K",)), Go((), "Y")), (Condition(), Go((("end", None),), "Z")))
        self.assertEqual(rows, {("A",): Test(branches)})

    def test_leave_goes_on_under_an_unknown_frame(self):
        rows = self.rows("under A = F{ X <leave F G> when( in B: Y => Z | else: after X ) } ;", "X")
        branches = ((Condition(frames=("B",)), Go((), "Y")), (Condition(), Go((), "X", after=True)))
        self.assertEqual(rows, {("A", "F"): Test(branches, (("leave", ("F", "G")),))})
        rows = self.rows("under A = F{ X <leave F G> when( in B: Y => Z | else: after X ) } ;", "Y")
        self.assertEqual(rows, {("B",): Go((), "Z")})

    def test_lists_of_choices_can_contain_lists(self):
        tables = compile_grammar("choices n = => X | => Y ; choices m = n | => V ; under A = C( Z | m ) => W ;")
        self.assertEqual(tables.rows["C"], {("A",): Alternatives(("Z", "X", "Y", "V"))})

    def test_a_rule_holds_in_each_frame_of_a_set(self):
        source = "frames some = F G ; under some = X => Y ;"
        self.assertEqual(self.rows(source, "X"), {("F",): Go((), "Y"), ("G",): Go((), "Y")})
        source += "under G = X => Z ;"
        self.assertEqual(self.rows(source, "X"), {("F",): Go((), "Y"), ("G",): Go((), "Z")})
        rows = self.rows("frames some = F G ; under * = X when( in some: => Y | else: => Z ) ;", "X")
        branches = ((Condition(frames=("F", "G")), Go((), "Y")), (Condition(), Go((), "Z")))
        self.assertEqual(rows, {(): Test(branches)})

    def test_an_extension_has_the_frames_of_the_other_choice(self):
        source = "under A = C( => X | ! => Y ) ; under B = C( => X | ! => Y | => V ) ; extend D = C | => Z ;"
        tables = compile_grammar(source)
        self.assertEqual(
            tables.rows["D"], {("A",): Alternatives(("X", "Y", "Z")), ("B",): Alternatives(("X", "Y", "V", "Z"))}
        )
        self.assertEqual(tables.completion["D"], "Y")
        self.assertEqual(compile_grammar(source + "complete D => X ;").completion["D"], "X")

    def test_the_next_token_decides_between_lists_of_choices(self):
        tables = compile_grammar(
            """
            choices some = ! => X | => Y ;
            choices others = ! => X | => Z ;
            under A = C( when( K: some | else: others ) ) ;"""
        )
        branches = ((Condition(kinds=("K",)), Alternatives(("X", "Y"))), (Condition(), Alternatives(("X", "Z"))))
        self.assertEqual(tables.rows["C"], {("A",): AlternativesTest(branches)})

    def test_declarations_take_several_contexts(self):
        grammar = Grammar()
        grammar.read("t", "keywords K L ; token X Y = M ; complete C D = N ; skip O before C D ;")
        self.assertEqual(grammar.tokens["K"], Token(("K",), True, None, "K"))
        self.assertEqual(grammar.tokens["L"], Token(("L",), True, None, "L"))
        self.assertEqual(grammar.tokens["X"], grammar.tokens["Y"])
        self.assertEqual(grammar.completions, {"C": "N", "D": "N"})
        self.assertEqual(grammar.skips, {"C": "O", "D": "O"})

    def test_rejected_sets_and_extensions(self):
        self.assert_rejected("unknown set of frames some", "under some = X => Y ;")
        self.assert_rejected("some is never used", "frames some = F ;")
        self.assert_rejected("needs a choice", "under A = X => Y ; extend D = X | => Z ;")
        self.assert_rejected("needs a choice", "under A = C( => X | => Y ) ; under A = D => X ; extend D = C | => Z ;")
        self.assert_rejected("write each alternative as", "under A = C( => X | => Y ) ; extend D = C | Z => V ;")
        self.assert_rejected("no rule for Z under A", "under A = C( => X | => Y ) ; under B = Z => X ; extend D = C | => Z ;")
        self.assert_rejected("D ends like C", "under A = C( => X | => Y ) ; extend D = C | ! => X ;")
        self.assert_rejected("expected `before`", "skip K after X ;")
        self.assert_rejected("only for a choice", "skip K before X ; under A = X => Y ;")
        self.assert_rejected("has lists of choices", "choices m = => X ; under A = C( when( in B: m | else: m ) ) ;")

    def test_rejected_grammars(self):
        self.assert_rejected("something else about X", "under A = X => Y ; under A = X => Z ;")
        self.assert_rejected("nothing follows X", "under A = X ;")
        self.assert_rejected("must start with a context", "under A = C( <end> X => Y ) ;")
        self.assert_rejected("takes Y at the end", "under A = C( ! X | Y ) => Z ; under B = C( X | ! Y ) => Z ;")
        self.assert_rejected("unknown fragment nothing", "under A = nothing ;")
        self.assert_rejected("no rule uses it", "token X = K ;")
        self.assert_rejected("say with `insert`", "token X = K | L ;")
        self.assert_rejected("must be `else`", "under A = X when( K: => Y ) ;")
        self.assert_rejected("must be `else`", "under A = X when( else: => Y | K: => Y | else: => Z ) ;")
        self.assert_rejected("expected a context", "token X = keyword @p insert K ;")
        self.assert_rejected("already says what is made up", "token X = K ; complete X = L ; under A = X => Y ;")
        self.assert_rejected("only for a choice", "complete X => Y ; under A = X => Y ;")
        self.assert_rejected("f is never used", "fragment f = nothing ;")
        self.assert_rejected("declared twice", "fragment f = X ; choices f = => X ;")

    def test_rejected_paths(self):
        self.assert_rejected("no rule for Y under A", "under A = X => Y ; under B = F{ Y } => Z ;")
        self.assert_rejected("G is only pushed", "under A = push G{ X again } ;")
        self.assert_rejected("no frame of this rule", "under * = X again ;")
        self.assert_rejected("F is left before its items end", "under A = F{ X <end> } Y => Z ;")
        self.assert_rejected("F is left before its items end", "under * = F{ X <end> when( in B: <start G> Y | else: => V ) } => Z ;")
        self.assert_rejected("innermost frame is F", "under A = F{ X when( in B: V => Z | else: => Y ) } ;")
        self.assert_rejected("tests K twice", "under A = X when( K: => Y | K: => Z | else: => Z ) ;")
        self.assert_rejected("nothing leads here", "under A = X => Y V => Z ;")

    def test_rejected_fragments_and_choices(self):
        self.assert_rejected("f contains itself", "fragment f = X f ; under A = f ;")
        self.assert_rejected("f contains itself", "fragment f = C( c ) ; choices c = f | => Y ; under A = f => Z ;")
        self.assert_rejected("m contains itself", "choices m = => X | m ; under A = C( m ) => Z ;")
        self.assert_rejected("name each argument once", "fragment f($a) = X $a ; under A = f( a: Y, a: Z ) => Z ;")
        self.assert_rejected("mark an alternative in m", "choices m = => X | => Y ; under A = C( Z | ! m ) => W ;")
        self.assert_rejected("two alternatives", "choices m = => X | ! => Y ; under A = C( ! Z | m ) => W ;")

    def test_contexts_must_exist(self):
        grammar = Grammar()
        grammar.read("t", "under A = X => TYPO ;")
        with self.assertRaisesRegex(GrammarError, "t:1: there is no context TYPO"):
            Tables(grammar, {"A", "X"})


    def test_every_context_needs_a_rule(self):
        tables = compile_grammar("under * = F{ X } => Y ; under * = Y => F ;")
        tables.check_complete({"X", "V"}, {"V"})
        with self.assertRaisesRegex(GrammarError, "the parser names V, which has no rule"):
            tables.check_complete({"V"}, set())
        for named, not_searched in (({"X"}, {"X"}), (set(), {"V"})):
            with self.assertRaisesRegex(GrammarError, "should not be in the list"):
                tables.check_complete(named, not_searched)
        for source in ("under A = X => Z ;", "under * = C( => X | X => C ) ; extend D = C | => Z ;"):
            with self.assertRaisesRegex(GrammarError, "test.recovery:1: there is no rule for Z"):
                compile_grammar(source).check_complete(set(), set())


class DecisionTest(unittest.TestCase):
    def test_reads_only_the_frames_that_matter(self):
        rows = {("A", "F"): Go((), "X"), ("B", "F"): Go((), "X"), ("G",): Go((), "Y")}
        decision = decide(rows)
        self.assertEqual(decision, FrameSwitch(0, ((("F",), Go((), "X")), (("G",), Go((), "Y"))), None))

    def test_longest_match_counts(self):
        rows = {(): Go((), "X"), ("F",): Go((), "Y"), ("A", "F"): Go((), "Z")}
        inner = FrameSwitch(1, ((("A",), Go((), "Z")),), Go((), "Y"))
        self.assertEqual(decide(rows), FrameSwitch(0, ((("F",), inner),), Go((), "X")))


class ListingTest(unittest.TestCase):
    def test_lists_what_is_tried_under_each_frame(self):
        tables = compile_grammar(
            """
            token NAME = NAME_TOKEN ;
            under A = F{ NAME C( X | Y ) } => Z ;
            under B = F{ NAME C( X | Y ) } => W ;"""
        )
        text = recovery_gen.listing(tables)
        self.assertIn("While parsing F\n  C (without a search: takes X)\n      tries X, Y\n  NAME: NAME_TOKEN\n", text)
        self.assertIn("  X\n      then Z (end)\n          in A\n      then W (end)\n          in B\n", text)

    def test_says_where_a_longer_rule_holds(self):
        text = recovery_gen.listing(compile_grammar("under * = X => Y ; under A > F = X => Z ;"))
        self.assertIn("While parsing F\n  X\n      then Z\n          in A\n", text)


if __name__ == "__main__":
    unittest.main()
