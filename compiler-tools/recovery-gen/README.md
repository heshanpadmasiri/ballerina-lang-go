# Recovery grammar

When the parser meets a syntax error, the error handler searches for the cheapest way to go on: it follows the rules of the language over the next few tokens and tries to remove, or to insert, a token where they do not fit. The grammar files in [`parser/grammar`](../../parser/grammar) say what those rules are. This tool generates two files from them:

- `parser/recovery_grammar_gen.go`, the code that the error handler calls.
- [`parser/grammar/listing.txt`](../../parser/grammar/listing.txt), which lists for each construct what recovery tries. Look here to see what happens when a certain token is missing, and to review the effect of a grammar change.

After changing a grammar file, run:

```bash
go generate ./parser
```

The directives in `parser/recovery_grammar.go` name one file each. CI runs the generator with `--check`, which fails if the generated files are not up to date.

## How the search uses the grammar

A search is always at one *context*, such as `FUNC_NAME`. These are the constants `PARSER_RULE_CONTEXT_*` in `parser/common`. It also has a *context stack* of the constructs that are open, for example `COMP_UNIT`, `FUNC_DEF`, `PARAM_LIST`. An entry of that stack is a *frame*. A context is one of:

- a token: the search checks whether the next token fits, and if not, removes that token or inserts the missing one,
- a choice: the search tries each alternative and keeps the best,
- neither: the search only goes on to the next context.

At the end of the file, and before a `}` that closes an enclosing block, there is no search. Recovery makes up tokens until the parser can go on.

A rule gives the order of the contexts, and with it the answer to "what comes after this context, under these frames?".

## Declarations

Each ends with `;`. `#` starts a comment.

| Declaration | Meaning |
| --- | --- |
| `token X = KIND ;` | `X` is a token of that kind. Several kinds are separated by `\|`. |
| `token X = keyword KIND ;` | An identifier that is spelled like the keyword is accepted too. |
| `token X = @predicate insert KIND ;` | The Go method `predicate(token)` decides. `insert` names the token that is made up if `X` is missing. It is needed whenever `X` accepts more than one kind. |
| `keywords X Y ;` | Short for `token X = keyword X ;` and `token Y = keyword Y ;`. |
| `complete X = KIND ;` | If there is no search at `X`, a context without a token, a token of that kind is made up. |
| `complete X => Y ;` | If there is no search at the choice `X`, go on at `Y`, which is not one of its alternatives. |
| `under A > B = items ;` | The rules for the frames `A` and, inside it, `B`. `under *` holds for every stack. |
| `frames name = A B ;` | A set of frames. `under name = items ;` holds in each of them. A rule for one of the frames counts before it. |
| `fragment name($a, $b) = items ;` | Items to use in several places. A fragment cannot contain itself. |
| `choices name = a \| b ;` | Alternatives to use in several choices, or in other lists of choices. |
| `extend X = Y \| => Z ;` | The choice `X` has the alternatives that `Y` has under the same frames, and then `Z`. |
| `skip KIND before X ;` | If a token of that kind is next at the choice `X`, remove it and make the choice again, without trying the alternatives. |
| `shared X Y ;` | `error_handler.go` also has rules for these contexts. The grammar only says what comes next, and what is tried, under the frames that it names. Which tokens `X` accepts and what is made up for it holds everywhere. |

`token` and `complete` take several contexts, as in `token X Y = KIND ;`.

If two rules match a stack, the one that names more frames counts. If a context is not shared, the generated code only reads the frames that tell its rules apart, so it also answers for a stack that no rule names.

## Items

| Item | Meaning |
| --- | --- |
| `X Y` | After `X` comes `Y`. |
| `X( a \| b )` | At the choice `X`, try `a`, then `b`. The order matters if both fit equally well. An empty alternative goes on with what follows the choice. |
| `X( a \| ! b )` | If there is no search, take `b` instead of the first alternative. |
| `X{ items }` | `X` is a frame during the items. |
| `push X{ items }` | The same, but the search never is at `X` itself. |
| `X...` | `X` with all that belongs to it. Another rule, or `error_handler.go`, says what that is, and comes back to the item after `X...`. |
| `=> X` | Go on at `X`, which has its own rules. |
| `after X` | Go on with what follows `X` under the frames that are open now. |
| `again` | Leave the innermost frame and start it again, for the next element of a list. |
| `<start X>`, `<end>`, `<switch X>` | Open a frame, leave the innermost one, or replace it. For places where the parser finds out late what it is parsing. |
| `<leave X Y>` | Leave all innermost frames that are `X` or `Y`. |
| `when( KIND: a \| in X: b \| @predicate: c \| else: d )` | Look at the next token or at the innermost frame, or call the Go method `predicate(nextLookahead)`, and do not search. `X` can also name a set of frames. The frames are those after the items before the `when`. |
| `X( when( KIND: a \| else: b ) )` | The next token decides between the lists of choices `a` and `b`. |
| `entry( items )` | The item before does not lead here. The parser asks for recovery here, or a `=> X` in another place leads here. |
| `name`, `name( items )`, `name( a: items, b: items )` | A fragment. A parameter without an argument is empty. |

The generator rejects a grammar if a context does not exist or has no successor, if an item cannot be reached, or if two rules contradict each other. A context without a rule in the grammar must have one in `error_handler.go`; the generator does not check that.
