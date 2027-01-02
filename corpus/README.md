# Corpus tests

New language fixtures go in the highest `bal/subset<N>/`, even for features of earlier subsets. Use `<N>-<feature>/` for features and `<N>-bug/` for bug regressions. Existing fixtures may be renamed within their original subset, including promotions from `-fv` to `-v`. `make lint-corpus-names` checks newly added fixtures against the merge base with `origin/main`; set `CORPUS_BASE=<ref>` to compare against another base.

Prefer a corpus test for any behaviour reachable from Ballerina source, and a focused Go test only for what a corpus test cannot exercise.

CI rejects a test that runs exactly the same code as another one. Put variations that only change values or names in one fixture. See [Duplicate corpus tests](../doc/guides/DEVELOPING.md#duplicate-corpus-tests) for how to check.

## Directories

- `bal/`: single-file language tests.
- `project/<name>/`, `workspace/<name>/`: tests that need several files or modules, or several packages.
- `recovery/`: recovery from syntax errors. Each `.txtar` holds the source and its goldens. Tests in `recovery/ast/` stop after AST construction.
- `lib/subset<N>/`: standard-library tests. Their subsets are numbered separately; confirm which one to use with the maintainers.

## Names and markers

Names end in the expected outcome. Numbers in them have no leading zeros (`call2-v.bal`).

- `-v`: runs successfully. `// @output <text>` gives each line of stdout, in printed order.
- `-e`: fails to compile, with `// @error` on a line of each error.
- `-p`: panics, with `// @panic` on the line of the top stack frame. `@output` gives any earlier stdout.
- `-fv`, `-fe`, `-fp`: not supported yet, so must report a `fatal[...]` diagnostic. Mark its line with `@error`, although markers are not checked here.

Text after `@error` and `@panic` is not checked; only the goldens check messages.

## Goldens

Take expectations from the [Ballerina specification](https://ballerina.io/spec/lang/master/), not from regenerated output or jBallerina, and report where jBallerina disagrees with it. Then, from the repository root, run:

```sh
make update-fixture F=<path to fixture>
```

Review the diff, including new files. `-v` and `-p` tests in `bal/` have goldens in `ast/`, `cfg/`, `desugared/`, `bir/` and `integration/`; other tests outside `recovery/` have only an `integration/` golden. When renaming or deleting a test, delete its old goldens.

### Recovery traces

The `trace` section of a `recovery/` test says what the parser decided at each error that went through recovery. It is empty if none did: the lexer and the parser report some errors without recovery. The parser records this only in debug builds, so `go test -tags debug ./parser -run TestRecoveryTraces` compares it. `make update-fixture` updates it with the other goldens.

```
38:19 ";" at CLOSE_PARENTHESIS in BRACED_EXPR_OR_ANON_FUNC_PARAMS < VAR_DECL_STMT < FUNC_BODY_BLOCK < FUNC_DEF
  2 matched: insert CLOSE_PARENTHESIS
  0 matched, 1 removed: remove
  => insert CLOSE_PARENTHESIS
```

- The first line has the token that does not fit, the rule that the parser was at, and up to four of the open constructs, the innermost first. If the parser has just inserted a token there, the line says `after inserted "]"`. The names are those in `parser/grammar`, where `listing.txt` shows what each rule tries. The rules for the content of XML templates are in `parser/xml_error_handler.go`.
- The next lines have what was tried, the best first: how many of the next tokens fit, and how many had to be removed for that. At a choice these are its alternatives, up to the first one that fits well enough. Otherwise they are to insert the missing token or to remove the one that is there. `dead end` means that the search could not follow the path to its end, and `22 others` that this many did equally badly. The search skips documentation, so at documentation all of this is about the tokens after it.
- The last line has the result: `insert`, `remove`, or `keep` if the parser goes on without a change. `for X` means that the alternative `X` won, and `(7 times)` that the parser asked again and got the same answer.

A note at the end says why the result is not simply the best path:

| Note | Meaning |
| --- | --- |
| `not searched` | At any `}` inside a block or another body in braces (not a record type), whatever it closes, and at the end of the file or of an XML template, the parser inserts what is missing without a search. |
| `without inserting X first` | The best path inserts `X` and then removes the token. The parser only removes it. |
| `documentation cannot be here` | The parser removes misplaced documentation. The search skips it, so what was tried would be about later tokens and is left out. |
| `no path found` | No path fits a single token. |
| `too many tries` | The parser keeps asking about the same token, so it is removed. |
| `removing the end of the file does not help` | The parser keeps asking at the end of the file, so tokens that can end a construct are inserted in turn. |
| `search given up: ...` | A path could not go on, for the given reason, and that ended the whole search. The other paths may not have been tried. |

When a change to the parser alters a golden, the trace shows which decision is behind it.
