import email.message
import ssl
import tempfile
import unittest
import urllib.error
from pathlib import Path
from unittest import mock

import check_doc_links


class CheckDocLinksTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)

    def write(self, name, content):
        path = Path(self.tmp.name) / name
        path.write_text(content, encoding="utf-8")
        return path

    def targets(self, content):
        return [link.target for link in check_doc_links.extract_links(self.write("doc.md", content))]

    def test_link_destination_with_balanced_parentheses(self):
        self.assertEqual(self.targets("[doc](guide(v2).md)\n"), ["guide(v2).md"])

    def test_angle_bracket_link_destination(self):
        self.assertEqual(self.targets("[doc](<my guide.md>)\n"), ["my guide.md"])

    def test_autolink_is_extracted(self):
        self.assertEqual(self.targets("See <https://example.com/a>.\n"), ["https://example.com/a"])

    def test_image_nested_in_link_is_extracted(self):
        self.assertEqual(
            self.targets("[![Build](https://example.com/badge.svg)](https://example.com/ci)\n"),
            ["https://example.com/badge.svg", "https://example.com/ci"],
        )

    def test_links_in_code_are_ignored(self):
        self.assertEqual(self.targets("`[a](x.md)` and `<https://example.com>`\n"), [])

    def test_shorter_fence_does_not_close_longer_fence(self):
        content = "````\n```\n[example](missing.md)\n```\n````\n[real](real.md)\n"
        self.assertEqual(self.targets(content), ["real.md"])

    def test_fence_with_trailing_text_does_not_close_fence(self):
        content = "```\n``` not a close\n[example](missing.md)\n```\n[real](real.md)\n"
        self.assertEqual(self.targets(content), ["real.md"])

    def test_setext_headings_are_anchors(self):
        path = self.write("doc.md", "Overview\n========\n\nDetails here\n---\n")
        self.assertTrue({"overview", "details-here"} <= check_doc_links.markdown_anchors(path))

    def test_repeated_heading_ids_skip_ids_already_used(self):
        anchors = check_doc_links.markdown_text_anchors("# Foo\n# Foo\n# Foo-1\n# Foo\n")
        self.assertEqual(anchors, {"foo", "foo-1", "foo-1-1", "foo-2"})

    def test_html_anchors_accept_either_quote_style(self):
        anchors = check_doc_links.markdown_text_anchors("<a name='api'></a>\n<a id=\"Usage\"></a>\n")
        self.assertEqual(anchors, {"api", "usage"})

    def test_html_anchors_ignore_attributes_ending_in_id(self):
        anchors = check_doc_links.markdown_text_anchors(
            "<a name='api' data-id='tracking'></a>\n<a data-name=\"x\" id=\"Usage\"></a>\n"
        )
        self.assertEqual(anchors, {"api", "usage"})

    def test_html_anchors_allow_whitespace_around_equals(self):
        anchors = check_doc_links.markdown_text_anchors("<a id = \"api\"></a>\n<a name= 'usage'></a>\n")
        self.assertEqual(anchors, {"api", "usage"})

    def test_html_anchors_ignore_attribute_text_inside_quoted_values(self):
        anchors = check_doc_links.markdown_text_anchors(
            "<a title=\" id='fake'\"></a>\n<a title=' name=\"fake\"' id=\"api\"></a>\n"
        )
        self.assertEqual(anchors, {"api"})

    def test_html_anchors_include_both_name_and_id(self):
        anchors = check_doc_links.markdown_text_anchors("<a name=\"api\" href=/x id='usage'></a>\n")
        self.assertEqual(anchors, {"api", "usage"})

    def test_ids_on_any_html_element_are_anchors(self):
        anchors = check_doc_links.markdown_text_anchors(
            "<h2 id=\"Setup\">Title</h2>\n\n<div align='center'\n     id='logo'></div>\n"
        )
        self.assertEqual(anchors, {"setup", "logo"})

    def test_html_element_ids_in_code_and_comments_are_ignored(self):
        anchors = check_doc_links.markdown_text_anchors(
            "Use `<h2 id=\"inline\">` or \\<h2 id=\"escaped\">.\n\n"
            "    <h2 id=\"indented\">\n\n"
            "```\n<h2 id=\"fenced\">\n```\n\n"
            "<!--\n<h2 id=\"comment\">\n-->\n"
        )
        self.assertEqual(anchors, set())

    def test_unquoted_html_anchors_are_recognized(self):
        anchors = check_doc_links.markdown_text_anchors("<h2 id=Setup>Title</h2>\n<a name=api></a>\n")
        self.assertEqual(anchors, {"setup", "api"})

    def test_html_element_ids_in_list_items_and_quotes_are_anchors(self):
        anchors = check_doc_links.markdown_text_anchors(
            "- Install\n  - Linux\n\n    <h4 id=\"nested\">Title</h4>\n\n"
            "10. Run\n\n    <div id=\"ordered\"></div>\n\n"
            "> <h2 id=\"quoted\">Title</h2>\n"
        )
        self.assertEqual(anchors, {"nested", "ordered", "quoted"})

    def test_html_element_ids_in_code_inside_containers_are_ignored(self):
        anchors = check_doc_links.markdown_text_anchors(
            "- Install\n  - Linux:\n    ```html\n    <h2 id=\"nested\">\n    ```\n\n"
            "1. Run\n\n       <h2 id=\"indented\">\n\n"
            "> ```html\n> <h2 id=\"quoted\">\n> ```\n\n"
            "Use `a\nb <h2 id=\"wrapped\">` here.\n"
        )
        self.assertEqual(anchors, set())

    def test_html_anchors_on_a_tag_that_wraps_over_lines(self):
        anchors = check_doc_links.markdown_text_anchors("<a id=\"usage\"\n   name=\"api\"></a>\n")
        self.assertEqual(anchors, {"usage", "api"})

    def test_text_that_is_not_an_html_tag_has_no_anchors(self):
        anchors = check_doc_links.markdown_text_anchors(
            "Write `<a id=code>` or \\<a id=escaped>.\n\n> ```\n> <a id=fenced></a>\n> ```\n\n"
            "Loop while a <b and id=unclosed.\n\nClose a <b\n\nid=split> tag.\n"
        )
        self.assertEqual(anchors, set())

    def test_literal_comment_opener_does_not_hide_later_anchors(self):
        anchors = check_doc_links.markdown_text_anchors(
            "Escape \\<!-- here.\n\n<h2 id=\"a\">A</h2>\n\nOr use <!-- there.\n\n<h2 id=\"b\">B</h2>\n"
        )
        self.assertEqual(anchors, {"a", "b"})

    def test_html_element_ids_in_html_blocks_are_anchors(self):
        anchors = check_doc_links.markdown_text_anchors(
            "<pre>\nfirst\n\n    <b id=\"pre\">second</b>\n</pre>\n\n<span>\n`<b id=\"span\">k</b>`\n</span>\n"
        )
        self.assertEqual(anchors, {"pre", "span"})

    def test_paragraph_line_that_starts_with_a_number_is_not_a_list_item(self):
        anchors = check_doc_links.markdown_text_anchors("The steps are in part\n2. of the guide.\n\n    <h2 id=\"x\">\n")
        self.assertEqual(anchors, set())

    def test_empty_list_item_ends_at_a_blank_line(self):
        anchors = check_doc_links.markdown_text_anchors("-\n\n    <h2 id=\"x\">\n")
        self.assertEqual(anchors, set())

    def test_setext_underline_ends_the_paragraph(self):
        anchors = check_doc_links.markdown_text_anchors("Example\n=======\n    <h2 id=\"x\">Title</h2>\n")
        self.assertEqual(anchors, {"example"})

    def test_raw_text_tags_do_not_hide_later_anchors(self):
        for tag in ("script", "style", "title", "textarea"):
            for text in (f"Set <{tag}> first. <a name=\"x\"></a>\n", f"<div><{tag}>\n<a name=\"x\"></a></div>\n"):
                with self.subTest(text=text):
                    self.assertEqual(check_doc_links.markdown_text_anchors(text), {"x"})

    def test_table_cells_are_scanned_separately(self):
        anchors = check_doc_links.markdown_text_anchors(
            "| Char | Name |\n|---|---|\n| ` | tick |\n| <a name=\"x\"></a>$ | dollar |\n| ` | <a name=\"y\"></a>` |\n"
        )
        self.assertEqual(anchors, {"x", "y"})

    def test_anchor_in_footnote_continuation_is_recognized(self):
        anchors = check_doc_links.markdown_text_anchors("Text[^1]\n\n[^1]: Note.\n\n    <a name=\"x\"></a>More.\n")
        self.assertEqual(anchors, {"x"})

    def test_link_destinations_and_titles_are_not_scanned_for_markup(self):
        for text in (
            "<https://e.com/a`b> <a id=\"x\"></a> the ` key\n",
            "[l](<a`b>) <a id=\"x\"></a> the ` key\n",
            "[l](/u '<b id=\"title\">') <a id=\"x\"></a>\n",
            "<a id=\"x\"></a>\n\n[l]: /u '<b id=\"title\">'\n",
        ):
            with self.subTest(text=text):
                self.assertEqual(check_doc_links.markdown_text_anchors(text), {"x"})

    def test_indented_code_after_an_empty_heading_has_no_anchors(self):
        self.assertEqual(check_doc_links.markdown_text_anchors("#\n    <h2 id=\"x\">Title</h2>\n"), set())

    def test_html_comment_that_spans_html_blocks_hides_anchors(self):
        anchors = check_doc_links.markdown_text_anchors(
            "<div>\n<!--\n<p>one</p>\n\n<p id=\"hidden\">two</p>\n-->\n</div>\n\n<p id=\"shown\">three</p>\n"
        )
        self.assertEqual(anchors, {"shown"})

    def test_ids_of_tags_that_github_shows_as_text_are_ignored(self):
        anchors = check_doc_links.markdown_text_anchors("<iframe id=\"x\"></iframe>\n\nSet <title id=\"y\"> first.\n")
        self.assertEqual(anchors, set())

    def test_text_that_only_looks_like_a_reference_definition_is_scanned(self):
        anchors = check_doc_links.markdown_text_anchors(
            "The notes:\n[usage]: <a name=\"x\"/>\n\n| Key |\n|---|\n| [API]: <a name=\"y\"/> |\n"
        )
        self.assertEqual(anchors, {"x", "y"})

    def test_lazy_line_that_looks_like_a_table_delimiter_continues_the_paragraph(self):
        anchors = check_doc_links.markdown_text_anchors("> Values\n-|\n    <a name=\"x\"></a>\n")
        self.assertEqual(anchors, {"x"})

    def test_table_cells_beyond_the_header_are_ignored(self):
        anchors = check_doc_links.markdown_text_anchors("| A | B |\n|---|---|\n| `a|b` | <b id=\"x\">c</b> |\n")
        self.assertEqual(anchors, set())

    def test_inline_processing_instructions_and_cdata_have_no_anchors(self):
        for text in ("Run <?php echo \"<p id='x'>\" ?> first.\n", "Use <![CDATA[<p id=\"x\">]]> here.\n"):
            with self.subTest(text=text):
                self.assertEqual(check_doc_links.markdown_text_anchors(text), set())

    def test_footnote_can_start_with_a_blank_line(self):
        anchors = check_doc_links.markdown_text_anchors("Text[^1].\n\n[^1]:\n\n    <a name=\"x\"></a>Note.\n")
        self.assertEqual(anchors, {"x"})

    def test_image_descriptions_have_no_anchors(self):
        anchors = check_doc_links.markdown_text_anchors(
            "![<b id=\"x\">k</b>](u.png) ![k <b id=\"y\">][r] <b id=\"z\">\n\n[r]: u.png\n"
        )
        self.assertEqual(anchors, {"z"})

    def test_processing_instructions_and_cdata_end_at_the_first_closing_bracket_in_html(self):
        for text in ("Run <?php echo \"<p><a id='x'></a>\" ?> first.\n", "Use <![CDATA[<p><a id=\"x\"></a>]]> here.\n"):
            with self.subTest(text=text):
                self.assertEqual(check_doc_links.markdown_text_anchors(text), {"x"})

    def test_quoted_anchor_is_found_next_to_malformed_markup(self):
        for text in (
            "<div align=\"center\"\n\nSee <a name=\"x\"></a>here\n",
            "- <?php\n\n<a name=\"x\"></a>\n",
            "Text\n===\n    <a name=\"x\"></a>\n",
            "<iframe title=\"<a id='x'>\"></iframe>\n",
        ):
            with self.subTest(text=text):
                self.assertIn("x", check_doc_links.markdown_text_anchors(text))

    def test_unclosed_processing_instruction_ends_at_the_next_block(self):
        anchors = check_doc_links.markdown_text_anchors("- <?php\n\nSee <b id=\"x\">here</b>\n")
        self.assertEqual(anchors, {"x"})

    def test_cdata_block_ends_at_the_first_closing_bracket_in_html(self):
        anchors = check_doc_links.markdown_text_anchors("<![CDATA[\n<p>raw</p>\n<b id=\"x\"></b>\n]]>\n")
        self.assertEqual(anchors, {"x"})

    def test_brackets_that_make_no_link_or_image_are_scanned(self):
        for text in (
            "![k <b id=\"x\"></b>][undefined]\n",
            "see a](<b id=\"x\">)\n",
            "[a [b](/u) c](<b id=\"x\">)\n",
            "[a <b id=\"x\"></b>](/u '<b id=\"title\">')\n",
        ):
            with self.subTest(text=text):
                self.assertEqual(check_doc_links.markdown_text_anchors(text), {"x"})
        self.assertEqual(check_doc_links.markdown_text_anchors("a](`) <b id=\"x\"></b> the ` key\n"), set())

    def test_tag_inside_a_tag_that_github_shows_as_text_is_an_anchor(self):
        anchors = check_doc_links.markdown_text_anchors("<iframe id=\"y\" title=\"<b id='x'>\"></iframe>\n")
        self.assertEqual(anchors, {"x"})

    def test_backtick_in_a_bare_url_starts_no_code_span(self):
        for url in ("https://e.com/a`b", "www.e.com/a`b"):
            with self.subTest(url=url):
                anchors = check_doc_links.markdown_text_anchors(f"See {url} <b id=\"x\"></b> and the ` key.\n")
                self.assertEqual(anchors, {"x"})

    def test_html_blocks_and_declarations_follow_the_gfm_spec(self):
        for text in (
            "<!todo fix this\n\nUse <b id=\"x\"></b>\n",
            "Write <!important <b id=\"x\"></b>here.\n",
            "Text\n<source src=\"a\">\n`<b id=\"x\">`\n",
        ):
            with self.subTest(text=text):
                self.assertEqual(check_doc_links.markdown_text_anchors(text), {"x"})
        self.assertEqual(check_doc_links.markdown_text_anchors("Text\n<search>\n`<b id=\"x\">`\n"), set())

    def test_footnote_that_nothing_refers_to_has_no_anchors(self):
        anchors = check_doc_links.markdown_text_anchors("[^1]:\n\n    Unused. <b id=\"x\">k</b>\n\n<b id=\"y\">z</b>\n")
        self.assertEqual(anchors, {"y"})

    def test_empty_list_item_ends_at_a_line_of_spaces(self):
        self.assertEqual(check_doc_links.markdown_text_anchors("-\n    \n    <b id=\"x\"></b>Text\n"), set())

    def test_underline_after_reference_definitions_is_text(self):
        self.assertIn("x", check_doc_links.markdown_text_anchors("[l]: /u\n===\n    <b id=\"x\"></b>\n"))

    def test_brackets_in_code_or_nested_in_link_text_are_matched(self):
        for text in (
            "[the `]` key](/u \"<b id='x'>\")\n",
            "![the `]` key <b id=\"x\">k</b>](u.png)\n",
            "![k [a [b]] <b id=\"x\">k</b>](u.png)\n",
            "![the ` key](k.png) <b id=\"x\">k</b> the ` key\n",
        ):
            with self.subTest(text=text):
                self.assertEqual(check_doc_links.markdown_text_anchors(text), set())

    def test_image_reference_labels_are_normalized(self):
        for text in (
            "![k <b id=\"x\">][my\nLogo]\n\n[my  logo]: k.png\n",
            "![k <b id=\"x\">]\n\n[k <b id=\"x\">]: k.png\n",
            "![k <b id=\"x\">][b]\n\n[a]: a.png\n     [b]: b.png\n",
        ):
            with self.subTest(text=text):
                self.assertEqual(check_doc_links.markdown_text_anchors(text), set())

    def test_bare_url_that_is_no_link_is_scanned(self):
        for text in (
            "See [https://e.com](https://e.com)/`<b id=\"x\">T</b>` here.\n",
            "[https://e.com](/u \"<b id='x'>\")\n",
            "See \"www.e.com/`<b id=\"x\">`\" here.\n",
        ):
            with self.subTest(text=text):
                self.assertEqual(check_doc_links.markdown_text_anchors(text), set())
        self.assertEqual(check_doc_links.markdown_text_anchors("_www.e.com/a`b_ <b id=\"x\">k</b> the ` key\n"), {"x"})

    def test_only_real_references_make_a_footnote_used(self):
        note = "\n\n[^1]: Note. <b id=\"x\">k</b>\n[^1]: Repeated. <b id=\"y\">k</b>\n"
        self.assertEqual(check_doc_links.markdown_text_anchors(f"The rule[^1]: read on.{note}"), {"x"})
        for text in ("Write `[^1]` here.", "Write \\[^1] here.", "```\n[^1]\n```"):
            with self.subTest(text=text):
                self.assertEqual(check_doc_links.markdown_text_anchors(text + note), set())

    def test_inline_declaration_needs_whitespace_after_its_name(self):
        self.assertEqual(check_doc_links.markdown_text_anchors("Write <!DOCTYPE<b id=\"x\">html</b>.\n"), {"x"})

    def test_text_that_is_no_inline_comment_hides_no_anchor(self):
        self.assertEqual(check_doc_links.markdown_text_anchors("A <!-- <b id=\"x\">k</b> ---> end.\n"), {"x"})

    def test_unclosed_construct_continues_only_into_an_adjacent_html_block(self):
        anchors = check_doc_links.markdown_text_anchors("<div><?xml version=\"1.0\"\n\n<h2 id=\"x\">T</h2>\n")
        self.assertEqual(anchors, set())
        self.assertEqual(check_doc_links.markdown_text_anchors("- <div id=\"x\"\n"), {"x"})

    def test_dashes_after_reference_definitions_are_text(self):
        self.assertEqual(check_doc_links.markdown_text_anchors("[r]: /u\n--\n    <b id=\"x\"></b>\n"), {"x", "r-u"})

    def test_table_header_can_look_like_a_reference_definition(self):
        anchors = check_doc_links.markdown_text_anchors("[r]: /u\n|---|\n| ` | ` <b id=\"x\">k</b>\n")
        self.assertEqual(anchors, set())

    def test_brackets_around_a_link_still_pair_up(self):
        text = "![see [the [docs](/d)] <b id=\"x\">k</b>](logo.png)\n"
        self.assertEqual(check_doc_links.markdown_text_anchors(text), set())
        self.assertEqual(check_doc_links.markdown_text_anchors("![a [b [c](u) <b id=\"x\">k</b>](v)\n"), {"x"})

    def test_blocks_between_html_blocks_decide_where_an_unclosed_construct_ends(self):
        for between, expected in (("\n\n", set()), ("\n[r]: /u\n\n", set()), ("\n```\ncode\n```\n", {"x"})):
            with self.subTest(between=between):
                text = f"<div><?xml version=\"1.0\"\n{between}<h2 id=\"x\">T</h2>\n"
                self.assertEqual(check_doc_links.markdown_text_anchors(text), expected)

    def test_footnote_ends_at_a_line_of_few_spaces(self):
        anchors = check_doc_links.markdown_text_anchors("Text[^1]\n\n[^1]: Note.\n \n    <b id=\"x\">k</b>\n")
        self.assertEqual(anchors, set())

    def test_bare_url_with_a_scheme_can_follow_punctuation(self):
        for text in ("See \"https://e.com/a`b\" <b id=\"x\">k</b> the ` key\n", "p=https://e.com/a`b <b id=\"x\"></b> `\n"):
            with self.subTest(text=text):
                self.assertEqual(check_doc_links.markdown_text_anchors(text), {"x"})

    def test_link_destination_can_have_nested_parentheses_and_escapes(self):
        for text in ("[a](/u(b(c)) \"<b id=x>\")\n", "[a](</a\\>b> \"<b id=x>\")\n"):
            with self.subTest(text=text):
                self.assertEqual(check_doc_links.markdown_text_anchors(text), set())

    def test_reference_label_can_have_escaped_brackets(self):
        for text in (
            "[int\\[\\]]: /u \"<b id='x'>\"\n",
            "![k <b id=\"x\">][a\\]b]\n\n[a\\]b]: u.png\n",
        ):
            with self.subTest(text=text):
                self.assertEqual(check_doc_links.markdown_text_anchors(text), set())

    def test_unclosed_comment_in_a_footnote_hides_no_other_block(self):
        text = "A[^1]\n\n[^1]: Note\n\n    <!-- draft\n\n<h2 id=\"x\">T</h2>\n"
        self.assertEqual(check_doc_links.markdown_text_anchors(text), {"x"})

    def test_tag_in_an_undefined_footnote_reference_is_text(self):
        for text in ("See [^see <b id=\"x\">k</b>] here.\n", "![^<b id=\"x\">k</b>]\n"):
            with self.subTest(text=text):
                self.assertEqual(check_doc_links.markdown_text_anchors(text), set())

    def test_three_dashes_after_a_reference_definition_are_text(self):
        self.assertIn("x", check_doc_links.markdown_text_anchors("[docs]: /u\n---\n    <b id=\"x\">k</b>\n"))

    def test_repeated_id_attribute_is_ignored(self):
        self.assertEqual(check_doc_links.markdown_text_anchors("<h2 id=\"a\" id=\"b\">T</h2>\n"), {"a"})

    def test_reference_definition_needs_a_destination(self):
        text = "![logo <b id=\"x\">k</b>][note]\n\n[Note]:\n\nText.\n"
        self.assertEqual(check_doc_links.markdown_text_anchors(text), {"x"})

    def test_backslash_before_a_space_does_not_escape_it(self):
        text = "[a](C:\\docs\\ \"<b id='x'>\")\n"
        self.assertEqual(check_doc_links.markdown_text_anchors(text), set())
        text = "![k <b id=\"x\">k</b>][a]\n\n[a]: img\\\n"
        self.assertEqual(check_doc_links.markdown_text_anchors(text), set())
        self.assertEqual(check_doc_links.markdown_text_anchors("[a](C:\\my\\ dir \"<b id=x>\")\n"), {"x"})

    def test_line_with_a_no_break_space_is_not_blank(self):
        for text in ("<div>\n\u00a0\n    <h2 id=\"x\">T</h2>\n</div>\n", "Text\n\u00a0\n    <b id=\"x\">k</b>\n"):
            with self.subTest(text=text):
                self.assertEqual(check_doc_links.markdown_text_anchors(text), {"x"})

    def test_no_break_space_is_no_markdown_whitespace(self):
        for text in (
            "#\u00a0Setup\n    <b id=\"x\">k</b>\n",
            "Text\n===\u00a0\n    <b id=\"x\">k</b>\n",
            "![k <b id=\"x\">k</b>][my\u00a0logo]\n\n[my logo]: u.png\n",
        ):
            with self.subTest(text=text):
                self.assertIn("x", check_doc_links.markdown_text_anchors(text))
        for text in (
            "```\n```\u00a0\n<b id=\"x\">k</b>\n```\n",
            "A | B |\u00a0\n---|---\n` | <h2 id=\"x\">k</h2>`\n",
        ):
            with self.subTest(text=text):
                self.assertNotIn("x", check_doc_links.markdown_text_anchors(text))

    def test_backslash_before_a_bare_url_is_literal(self):
        text = "\\https://e.com/a`b <b id=\"x\">k</b> the ` key\n"
        self.assertEqual(check_doc_links.markdown_text_anchors(text), {"x"})

    def test_setext_underline_is_no_reference_destination(self):
        self.assertIn("x", check_doc_links.markdown_text_anchors("[Setup <b id=\"x\"></b>]:\n===\n"))

    def test_bare_url_needs_a_valid_domain(self):
        for url in ("http://my_host/", "https://my_host.example/", "www.my_site.com/"):
            with self.subTest(url=url):
                self.assertEqual(check_doc_links.markdown_text_anchors(f"Set {url}`<b id=\"x\">T</b>` here.\n"), set())
        anchors = check_doc_links.markdown_text_anchors("https://a_b.example.com/`<b id=\"x\">T</b> the ` key\n")
        self.assertEqual(anchors, {"x"})

    def test_backtick_in_a_processing_instruction_starts_no_code_span(self):
        text = "Run <?php $a->b('`') ?> then write `<b id=\"x\">k</b>` here.\n"
        self.assertEqual(check_doc_links.markdown_text_anchors(text), set())
        text = "Run <?php $a->b('`') ?> <b id=\"x\">k</b> and the ` key.\n"
        self.assertEqual(check_doc_links.markdown_text_anchors(text), {"x"})

    def test_empty_container_between_html_blocks_ends_an_unclosed_construct(self):
        for marker in ("-", ">"):
            with self.subTest(marker=marker):
                text = f"<div><?xml version=\"1.0\"\n\n{marker}\n\n<h2 id=\"x\">T</h2>\n"
                self.assertEqual(check_doc_links.markdown_text_anchors(text), {"x"})

    def test_caret_after_an_image_opener_makes_it_a_link(self):
        self.assertEqual(check_doc_links.markdown_text_anchors("![^<b id=\"x\">k</b>](u.png)\n"), {"x"})

    def test_line_of_four_spaces_is_no_code_block(self):
        text = "<div><?xml version=\"1.0\"\n\n    \n<h2 id=\"x\">T</h2>\n"
        self.assertEqual(check_doc_links.markdown_text_anchors(text), set())

    def test_blank_label_defines_no_reference(self):
        self.assertEqual(check_doc_links.markdown_text_anchors("- [ ]: <h2 id=\"x\">\n"), {"x"})

    def test_footnote_reference_can_have_spaces_around_its_label(self):
        for reference in ("[^1 ]", "[^ 1]"):
            with self.subTest(reference=reference):
                anchors = check_doc_links.markdown_text_anchors(f"See{reference}.\n\n[^1]: <b id=\"x\">k</b>\n")
                self.assertEqual(anchors, {"x"})

    def test_footnote_inside_one_with_the_same_label_wins(self):
        anchors = check_doc_links.markdown_text_anchors(
            "a[^1]\n\n[^1]: Outer <b id=\"y\">k</b>.\n\n    [^1]: Inner <b id=\"x\">k</b>\n"
        )
        self.assertEqual(anchors, {"x"})

    def test_lone_pipe_starts_no_table(self):
        self.assertEqual(check_doc_links.markdown_text_anchors("|\n|---|\n`a\nb <b id=\"x\">`\n"), set())

    def test_lone_pipe_ends_a_table(self):
        self.assertEqual(check_doc_links.markdown_text_anchors("| A |\n|---|\n| x |\n|\n`a\nb <b id=\"x\">`\n"), set())

    def test_footnote_in_a_quote_ends_at_a_line_with_only_the_marker(self):
        anchors = check_doc_links.markdown_text_anchors("> See[^b]\n>\n> [^b]: Details.\n>\n>     <b id=\"x\">k</b>\n")
        self.assertEqual(anchors, set())

    def test_footnote_can_be_deeply_nested(self):
        self.assertEqual(check_doc_links.markdown_text_anchors("> " * 1500 + "[^a]: x\n\n# H\n"), {"h"})

    def test_only_the_first_delimiter_row_of_a_paragraph_can_start_a_table(self):
        text = "Options:\n|---|---|\n| A | B |\n|---|---|\n| `a | <b id=\"x\">k</b>` |\n"
        self.assertEqual(check_doc_links.markdown_text_anchors(text), set())

    def test_task_list_marker_is_no_text(self):
        text = "- [ ] | a | b |\n  |---|---|\n  | x | y | <b id=\"x\"></b> |\n"
        self.assertEqual(check_doc_links.markdown_text_anchors(text), set())
        text = "- [x] [r]: /u\n\n![<b id=\"x\">][r]\n"
        self.assertEqual(check_doc_links.markdown_text_anchors(text), set())

    def test_footnote_reference_label_ends_at_a_line_break(self):
        self.assertEqual(check_doc_links.markdown_text_anchors("See[^1\n].\n\n[^1]: <b id=\"x\">k</b>\n"), set())

    def test_footnote_reference_in_an_undefined_one_is_text(self):
        text = "See [^the rule [^1]].\n\n[^1]: <b id=\"x\">k</b>\n"
        self.assertEqual(check_doc_links.markdown_text_anchors(text), set())

    def test_link_in_an_undefined_footnote_reference_leaves_it_text(self):
        for text in (
            "See [^a [r](u) and [^1]].\n\n[^1]: <b id=x>k</b>\n",
            "See [^a [r](u), [b] and <b id=x>k</b>].\n",
        ):
            with self.subTest(text=text):
                self.assertEqual(check_doc_links.markdown_text_anchors(text), set())

    def test_empty_task_list_item_ends_at_a_blank_line(self):
        self.assertEqual(check_doc_links.markdown_text_anchors("- [ ] \n\n    <b id=\"x\">k</b>\n"), set())

    def test_brackets_with_only_spaces_are_no_link_label(self):
        text = "[see [r][ ] now](/v \"<b id='x'>\")\n\n[r]: /u\n"
        self.assertEqual(check_doc_links.markdown_text_anchors(text), {"x"})
        text = "![k <b id=\"x\">][ ]\n\n[k <b id=\"x\">]: u.png\n"
        self.assertEqual(check_doc_links.markdown_text_anchors(text), set())

    def test_text_that_is_no_email_autolink_is_scanned(self):
        text = "Pass <`x`,`@y> or `<b id=\"x\">k</b>`.\n"
        self.assertEqual(check_doc_links.markdown_text_anchors(text), {"x"})
        text = "Pass <key`@my_host> then <b id=\"x\">k</b> and the ` key\n"
        self.assertEqual(check_doc_links.markdown_text_anchors(text), set())

    def test_reference_definition_directly_above_a_table_is_text(self):
        text = "[r]: u.png\n| A |\n|---|\n\n![<b id=x>][r]\n"
        self.assertEqual(check_doc_links.markdown_text_anchors(text), {"x"})

    def test_thematic_break_after_blank_line_is_not_a_heading(self):
        path = self.write("doc.md", "Text\n\n---\n")
        self.assertEqual(check_doc_links.markdown_anchors(path), set())

    def test_cloudflare_challenge_is_treated_as_reachable(self):
        headers = email.message.Message()
        headers["cf-mitigated"] = "challenge"
        challenge = urllib.error.HTTPError("https://example.com", 403, "Forbidden", headers, None)
        with mock.patch("urllib.request.urlopen", side_effect=challenge):
            self.assertIsNone(check_doc_links.fetch_page("https://example.com").error)

    def test_plain_forbidden_is_an_error(self):
        forbidden = urllib.error.HTTPError("https://example.com", 403, "Forbidden", email.message.Message(), None)
        with mock.patch("urllib.request.urlopen", side_effect=forbidden):
            self.assertEqual(check_doc_links.fetch_page("https://example.com").error, "HTTP 403")

    def test_request_errors_are_reported(self):
        failures = [UnicodeEncodeError("ascii", "é", 0, 1, "ordinal not in range"), ssl.SSLError("bad record")]
        for failure in failures:
            with (
                self.subTest(failure=type(failure).__name__),
                mock.patch("urllib.request.urlopen", side_effect=failure),
                mock.patch("time.sleep"),
            ):
                error = check_doc_links.fetch_page("https://example.com/café").error
                self.assertTrue(error.startswith("request failed"))


    def test_own_repo_links_are_checked_against_the_checkout(self):
        self.write("guide.md", "# Getting started\n")
        Path(self.tmp.name, "docs").mkdir()
        base = "https://github.com/ballerina-nutcracker/ballerina"
        doc = self.write(
            "doc.md",
            f"[a]({base}/blob/main/guide.md#getting-started)\n"
            f"[b]({base}/tree/main/docs)\n"
            f"[c]({base}/blob/main/guide.md?plain=1#L3)\n"
            f"[d]({base}/blob/main/missing.md)\n"
            f"[e]({base}/blob/main/guide.md#no-such-heading)\n"
            f"[f]({base}/blob/main/guide.md#user-content-getting-started)\n",
        )
        links = check_doc_links.extract_links(doc)
        with (
            mock.patch.object(check_doc_links, "REPO_ROOT", Path(self.tmp.name)),
            mock.patch("urllib.request.urlopen") as urlopen,
        ):
            errors = check_doc_links.check_local_links(links) + check_doc_links.check_external_links(links)
        urlopen.assert_not_called()
        self.assertEqual(len(errors), 2)
        self.assertIn("missing.md: file not found", errors[0])
        self.assertIn("no heading or anchor 'no-such-heading'", errors[1])

    def test_own_repo_markdown_extension_fragments_are_checked(self):
        self.write("guide.markdown", "# Getting started\n")
        base = "https://github.com/ballerina-nutcracker/ballerina/blob/main"
        doc = self.write("doc.md", f"[a]({base}/guide.markdown#getting-started)\n[b]({base}/guide.markdown#missing)\n")
        with mock.patch.object(check_doc_links, "REPO_ROOT", Path(self.tmp.name)):
            errors = check_doc_links.check_local_links(check_doc_links.extract_links(doc))
        self.assertEqual(len(errors), 1)
        self.assertIn("no heading or anchor 'missing'", errors[0])

    def test_own_repo_encoded_line_fragment_is_accepted(self):
        url = "https://github.com/ballerina-nutcracker/ballerina/blob/main/guide.md#L1%2DL2"
        self.assertEqual(check_doc_links.local_target(url), "/guide.md")

    def test_own_repo_encoded_user_content_prefix_is_dropped(self):
        self.write("guide.md", '# Overview\n<a name="a%b"></a>\n')
        base = "https://github.com/ballerina-nutcracker/ballerina/blob/main"
        doc = self.write("doc.md", f"[a]({base}/guide.md#%75ser-content-overview)\n[b]({base}/guide.md#user-content-a%25b)\n")
        with mock.patch.object(check_doc_links, "REPO_ROOT", Path(self.tmp.name)):
            self.assertEqual(check_doc_links.check_local_links(check_doc_links.extract_links(doc)), [])

    def test_other_branches_of_own_repo_are_external(self):
        url = "https://github.com/ballerina-nutcracker/ballerina/blob/v0.7.0/README.md"
        self.assertIsNone(check_doc_links.local_target(url))

    def test_github_blob_urls_map_to_raw(self):
        cases = {
            "https://github.com/o/r/blob/master/docs/spec/spec.md": "https://raw.githubusercontent.com/o/r/master/docs/spec/spec.md",
            "https://github.com/o/r/blob/main/a.bal?plain=1": "https://raw.githubusercontent.com/o/r/main/a.bal",
            "https://github.com/o/r/tree/main/docs": None,
            "https://github.com/o/r/issues/1": None,
            "https://example.com/o/r/blob/main/a.md": None,
        }
        for url, raw in cases.items():
            with self.subTest(url=url):
                self.assertEqual(check_doc_links.github_raw_url(url), raw)

    def test_github_markdown_fragment_is_checked_against_raw_headings(self):
        response = fake_response("text/plain; charset=utf-8", b"# Spec\n## 2. Console IO\n")
        with mock.patch("urllib.request.urlopen", return_value=response) as urlopen:
            page = check_doc_links.fetch_page("https://github.com/o/r/blob/master/spec.md")
        self.assertEqual(urlopen.call_args.args[0].full_url, "https://raw.githubusercontent.com/o/r/master/spec.md")
        url = "https://github.com/o/r/blob/master/spec.md"
        self.assertTrue(check_doc_links.fragment_exists(url, "2-console-io", page))
        self.assertTrue(check_doc_links.fragment_exists(url, "L10", page))
        self.assertTrue(check_doc_links.fragment_exists(url, "user-content-2-console-io", page))
        self.assertFalse(check_doc_links.fragment_exists(url, "3-files", page))

    def test_github_raw_markdown_heading_ignores_underscore_emphasis(self):
        url = "https://github.com/o/r/blob/main/guide.md"
        doc = self.write(
            "doc.md",
            f"[overview]({url}#overview)\n"
            f"[details]({url}#details)\n"
            f"[emphasized identifier]({url}#some_name-1)\n"
            f"[identifier]({url}#some_name)\n"
            f"[code]({url}#_literal_)\n"
            f"[escaped]({url}#_escaped_)\n",
        )
        response = fake_response(
            "text/plain; charset=utf-8",
            b"# _Overview_\n## __Details__\n## some_name\n## _some_name_\n## `_literal_`\n## \\_escaped_\n",
        )
        with mock.patch("urllib.request.urlopen", return_value=response):
            self.assertEqual(check_doc_links.check_external_links(check_doc_links.extract_links(doc)), [])

    def test_heading_with_long_underscore_run_is_slugged(self):
        heading = "_private" + "_" * 40 + "x"
        self.assertEqual(check_doc_links.markdown_text_anchors(f"## {heading}\n"), {heading})

    def test_raw_non_markdown_body_is_not_read(self):
        response = fake_response("application/octet-stream", b"\0" * 16)
        with mock.patch("urllib.request.urlopen", return_value=response):
            page = check_doc_links.fetch_page("https://github.com/o/r/blob/main/big.bin")
        response.read.assert_not_called()
        self.assertIsNone(page.error)
        self.assertTrue(check_doc_links.fragment_exists("https://github.com/o/r/blob/main/big.bin", "L3", page))

    def test_raw_not_found_falls_back_to_github(self):
        missing = urllib.error.HTTPError("https://raw.githubusercontent.com", 404, "Not Found", email.message.Message(), None)
        tree = fake_response("text/html", b'<div id="readme"></div>')
        with mock.patch("urllib.request.urlopen", side_effect=[missing, tree]) as urlopen:
            page = check_doc_links.fetch_page("https://github.com/o/r/blob/main/Doc")
        self.assertEqual(
            [call.args[0].full_url for call in urlopen.call_args_list],
            ["https://raw.githubusercontent.com/o/r/main/Doc", "https://github.com/o/r/blob/main/Doc"],
        )
        self.assertIsNone(page.error)
        self.assertIn("readme", page.anchors)

    def test_missing_github_file_is_reported(self):
        missing = urllib.error.HTTPError("https://example.com", 404, "Not Found", email.message.Message(), None)
        with mock.patch("urllib.request.urlopen", side_effect=missing):
            self.assertEqual(check_doc_links.fetch_page("https://github.com/o/r/blob/main/gone.md").error, "HTTP 404")

    def test_server_errors_are_retried_with_backoff(self):
        unavailable = urllib.error.HTTPError("https://example.com", 503, "Unavailable", email.message.Message(), None)
        response = fake_response("text/plain", b"")
        with (
            mock.patch("urllib.request.urlopen", side_effect=[unavailable, unavailable, response]),
            mock.patch("time.sleep") as sleep,
        ):
            self.assertIsNone(check_doc_links.fetch_page("https://example.com").error)
        delays = [call.args[0] for call in sleep.call_args_list]
        self.assertEqual(len(delays), 2)
        self.assertTrue(2 <= delays[0] <= 4 and 4 <= delays[1] <= 8, delays)

    def test_invalid_non_ascii_retry_after_is_ignored(self):
        self.assertIsNone(check_doc_links.retry_after_seconds("²"))

    def test_retry_after_is_honoured(self):
        headers = email.message.Message()
        headers["Retry-After"] = "7"
        limited = urllib.error.HTTPError("https://example.com", 429, "Too Many Requests", headers, None)
        with (
            mock.patch("urllib.request.urlopen", side_effect=[limited, fake_response("text/plain", b"")]),
            mock.patch("time.sleep") as sleep,
        ):
            self.assertIsNone(check_doc_links.fetch_page("https://example.com").error)
        sleep.assert_called_once_with(7.0)

    def test_persistent_server_error_is_reported_after_all_attempts(self):
        unavailable = urllib.error.HTTPError("https://example.com", 503, "Unavailable", email.message.Message(), None)
        with (
            mock.patch("urllib.request.urlopen", side_effect=unavailable) as urlopen,
            mock.patch("time.sleep"),
        ):
            self.assertEqual(check_doc_links.fetch_page("https://example.com").error, "HTTP 503")
        self.assertEqual(urlopen.call_count, check_doc_links.FETCH_ATTEMPTS)

    def test_not_found_is_not_retried(self):
        missing = urllib.error.HTTPError("https://example.com", 404, "Not Found", email.message.Message(), None)
        with mock.patch("urllib.request.urlopen", side_effect=missing) as urlopen, mock.patch("time.sleep"):
            self.assertEqual(check_doc_links.fetch_page("https://example.com").error, "HTTP 404")
        urlopen.assert_called_once()


def fake_response(content_type, body):
    response = mock.MagicMock()
    response.__enter__.return_value = response
    response.headers = {"Content-Type": content_type}
    response.read.return_value = body
    return response


if __name__ == "__main__":
    unittest.main()
