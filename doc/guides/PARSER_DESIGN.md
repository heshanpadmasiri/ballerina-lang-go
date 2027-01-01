# Parser design

The parser builds a flat concrete syntax tree (package `cst`): one array of 16-byte entries per source file. It replaced the pointer-based tree of the former `st` package, in which every token, minutia and node was a heap object, and the node builder allocated a facade object for each node it visited.

The design rests on three ideas:

1. **Tokens are not objects.** The lexer writes a token to the array of the builder and returns a handle of 8 bytes. Lookahead keeps the handles in a fixed ring inside the token reader. Lexing allocates nothing per token.
2. **The tree is one array.** In a finished tree, the children of a node are next to each other. The array contains no pointers, so the garbage collector never scans it.
3. **A node is an entry from the moment it is created.** The builder writes a token, node or list to its own array at once and returns an 8-byte handle, `build.Ref`. A parent names its children in a child table. At the end, `Finish` copies what the root reaches into the array of the tree.

[A later section](#how-the-parser-reads-ambiguous-code) covers code with more than one reading, and [another one](#recovery-from-syntax-errors) what happens at a syntax error. [The last section](#how-a-node-is-represented) covers how an entry encodes a node, and how a reader goes from a node to its children, text and position.

## Prior art

- **Tokens as values: Go.** The Go scanners never create a token object. [`go/scanner`](https://go.dev/src/go/scanner/scanner.go) returns `(pos, tok, lit)` from `Scan`. The compiler's [`syntax` scanner](https://go.dev/src/cmd/compile/internal/syntax/scanner.go) keeps the current token in fields of the scanner. Both parsers use one token of lookahead and need no buffer. We added a fixed ring because the Ballerina parser peeks ahead by several tokens. Go builds literal text with `string(src[a:b])`, which copies, because its source is a `[]byte`. Our source is a `string`, so token text is a substring and nothing is copied.
- **The post-order array: Carbon.** The Carbon toolchain [stores its parse tree in post-order](https://github.com/carbon-language/carbon-lang/blob/trunk/toolchain/docs/parse.md) in one array. Its parser drives an explicit state stack and appends nodes to the array as it goes. A state records where its subtree starts, and placeholder nodes are overwritten in place when the parser learns what a construct is. Our design differs in three ways:
  - tokens are entries in the same array rather than indices into a separately lexed token buffer;
  - a node records where its children start, so any child slot is reached directly ([Finding a child](#finding-a-child));
  - the parser does not append nodes in their final order, so there is a copy at the end. Carbon has no equivalent of it. It is our deviation, and [Open questions](#open-questions) discusses removing it.

## The path of a file

```mermaid
flowchart LR
    src["source<br/>(one Go string)"] --> lexer
    lexer -- "Ref<br/>(handle of a token)" --> ring["token ring<br/>20 slots"]
    ring -- "Read / Peek" --> parser
    parser -- "children<br/>(handles)" --> builder["build.Builder"]
    builder -- "parent<br/>(handle)" --> parser
    builder -- "Finish" --> unit["cst.Unit<br/>(immutable)"]
    unit -- "cst.Node handles" --> nb["nodebuilder"]
```

Only the builder writes memory that outlives the parse. The lexer, the ring and the parser pass handles around. At `Finish` the builder hands the finished tables to an immutable `Unit`.

Only the parser builds a `Unit`. The builder is package `cst/build`, and a depguard rule in every lint configuration denies that import to every package except the parser and `cst/build` itself. The storage format it writes (`raw.Entry`, its bits and the side tables, collected in `raw.Tables`) is in `cst/internal/raw`, which Go's `internal` rule lets only packages under `cst/` import. `Finish` passes the tables to `cst.NewUnit`, the one constructor of package `cst`; no other package can fill them. Every other package reads a finished `Unit` through package `cst`.

The parser, the storage and the readers each have their own form of a token or node:

| | `build.Ref` | `raw.Entry` (internal) | `cst.Node` |
| --- | --- | --- | --- |
| Size | 8 bytes | 16 bytes | 12 bytes |
| Used by | Lexer, token reader, parser | Nobody directly; it is the storage | Node builder and other readers |
| Lives in | Local variables and the token ring | The entry array of the `Unit` | Local variables |
| Holds | Index of an entry of the builder, plus a copy of that entry's kind and flags | Kind, flags, one payload word `A`, `Start`, `End` | Entry index, plus a copy of the entry's kind, flags and `A` |
| Ends when | `Finish` is called | Never changes | The reader drops it |

## Tokens are not objects

The parser reads tokens through `tokenReader` (`parser/tokenizer.go`):

- `Read()` takes the oldest token parked in the ring, or lexes one directly when the ring is empty.
- `Peek()` and `PeekN(n)` lex ahead and park the tokens in `tokens [20]build.Ref`, an array inside the reader. `PeekN(n)` with an `n` above 20 is an internal error.

A token is an entry of the builder, and the ring holds its handle. Its text and minutiae are offsets into the source, so lexing a token allocates nothing unless the entry array grows. A parked token was lexed in the lexer mode active when it was peeked. The lexer itself switches mode at a template's backticks and interpolations. Where only the parser knows the mode (import declarations, `natural` expression prompts and regexp templates), it switches before peeking at the content. The XML and documentation sub-parsers each have their own `tokenReader`, created the first time the file needs it and reset between uses.

Measured by lexing three corpus inputs (`corpus/bal/subset8/08-nested/bdd1-v.bal`, and `lang-xml-api-v.bal` and `xml-step-expression-v.bal` in `corpus/bal/subset10/10-xml-navigation`) through a `tokenReader` (`PeekN(2)`, then `Read()`, until end of file):

| Input | Tokens | Allocations per token, old lexer | Allocations per token, new lexer |
| --- | --- | --- | --- |
| `bdd1-v.bal` | 1,034 | 4.31 | 0 |
| `lang-xml-api-v.bal` | 2,314 | 3.94 | 0 (1 for the file) |
| `xml-step-expression-v.bal` | 7,415 | 3.69 | 0 (1 for the file) |

The old lexer allocated each token, its leading and trailing minutiae lists, and each minutia. Setting up the builder, lexer and reader costs 6 allocations per file, and cost 4 with the old lexer. The measurement lexes in the default mode only.

## How the parser reads ambiguous code

The parser is a recursive descent parser. Most of the time the next one or two tokens tell what a construct is. In the cases below they do not, and the token that tells can be any number of tokens away. One file has the decision for each case:

| Code | Readings | Decided in |
| --- | --- | --- |
| A statement that starts with a bracket, with a signed literal, or with a name or a literal and then a bracket, `\|` or `&`, such as `T[n] x = v;` and `xs[i] = v;` | Declaration, assignment, destructuring assignment, expression or block | `statement_start.go` |
| `?` after the type of a type test, and `:` after a name in a conditional expression | Optional type, qualified name or conditional expression | `conditional.go` |
| `a /<b> c` | XML step, or division by a type cast | `xml_step.go` |
| A word such as `limit` or `order` in a query | Keyword of a clause, or name | `clause_keywords.go` |

The functions there read the source text ahead of the parser, for example from a bracket to the one that closes it (`source_scan.go`). This makes no tokens, so it allocates nothing and does not fill the ring. A scan that finds no answer, such as one for a bracket that is never closed, leaves the code to the parse functions and to recovery.

The comment at the start of each file has the cases and the rules.

## Recovery from syntax errors

If the next token does not fit, the parse function asks the error handler (`error_handler.go`) what to do. At the end of the file, and before a `}` that closes a block around the construct, it makes up the missing tokens. Elsewhere the handler searches for the cheapest way to go on: it follows the grammar over the next few tokens and tries to remove a token, or to insert one. It answers with one such action, and the parser asks again if that is not enough.

- **The rules are data.** What can follow a context is in `parser/grammar/*.recovery`, and a generator makes the code that the search calls from it. Only the few rules for XML templates are written by hand, in `xml_error_handler.go`. The [README of the generator](../../compiler-tools/recovery-gen/README.md) describes the format, and `parser/grammar/listing.txt` lists what recovery tries for each construct.
- **The search is bounded.** It remembers the results of searches from the same state (`recovery_memo.go`), leaves a path once the best one so far has a score that the path cannot beat, and ends after a fixed number of steps. Then it takes the best way found so far, or removes the next token if there is none.
- **The decisions are recorded.** Each fixture in `corpus/recovery/ast` has a `trace` section with the decisions that led to its tree. The parser records them only in debug builds.

## The arrays of the builder

The builder appends to two arrays. An entry of the builder has 24 bytes: kind, flags, a payload word, the text range and the range with minutiae. The child table has the indexes of the children. `NewBuilder` sizes both from the length of the source, so for most files they do not grow. When the parser calls a `Create*` method with the handles of a node's children, the builder:

1. appends the indexes of the present children to the child table, in slot order;
2. computes the node's range and flags from them;
3. appends the node's entry, with the place of its children in the table, and returns its handle.

An entry is never moved, and a child is not copied into its parent. Two values have no entry until they get a parent: a missing token and an empty list. Their handle says all there is to say, and the parser creates many that it then drops.

A token or node that covers no source byte has the position of the text next to it, so it gets its position with its parent.

### What the garbage collector sees

`raw.Entry` has no pointer fields, so `[]raw.Entry` is allocated in a no-scan span. The collector marks the slice and never reads its contents. A `Unit` holds eight pointer-bearing fields: the file name, the source, the entry array, and the side tables described [below](#where-the-rest-of-a-token-lives). The old tree was one object per node and token, plus a list object and an object per minutia, all reachable through pointers.

The following was measured with the syntax trees of all 1,809 valid `corpus/bal` files kept alive:

| | Old tree | New tree |
| --- | --- | --- |
| Live heap objects | 1,135,975 | 6,870 |
| Live heap | 67.9 MB | 10.9 MB |
| Full `runtime.GC()` (best of 15) | 7.37 ms | 0.23 ms |

Both counts include the test's own objects and the source strings. The old tree has 1,807 files because two of the inputs were added with the flat tree.

### Finish

`Builder.Finish(root)` copies the entries that the root reaches into the array of the `Unit`. It starts with the root and fills the array from its end, which gives the invariants that the readers rely on:

- the root is always the last entry, so `Unit.Root()` is `entries[len-1]`;
- the present children of a node, and the elements of a list, are adjacent;
- nothing in the array is unreachable from the root.

Children come before their parent, except where an edit made two nodes share children: then they may come after one of the two.

It also lays the diagnostics of each entry out as one contiguous run, so reading them returns a sub-slice, and resets the builder. Each table has exactly its length, except that the entry array keeps up to 1/32 of unused room, which is cheaper than a second copy.

The `Unit` is immutable from then on and safe for concurrent readers.

### When the parser changes its mind

The parser was ported from the Java parser, which rewrites nodes it has already built. The builder supports the same operations:

- **Reading back.** Builder getters such as `b.builder.BinaryExpressionLhsExpr(x)` return the handle of the child.
- **Editing a node.** `AddDiagnostic`, `Rekind`, `WithoutDiagnostics` and the like write a changed copy of the entry and return its handle. The old handle still reads the old entry. The copy of a node shares the children of the original.
- **Editing a descendant.** `Replace`, and attaching skipped tokens to a node, put another entry in the place of one descendant. They then recompute the ranges and flags of every entry above it, in place.
- **Using a node twice.** A node that gets a second parent is copied, so that each entry has at most one parent and `Replace` knows which place a handle means.
- **Abandoned work.** When the parser builds a node and then converts it into another, the old entries stay in the array of the builder. `Finish` leaves them behind.

An edit in place changes what an older handle reads. In a build with the `handlecheck` tag each handle also carries the full value that it stood for, and a read that differs ends the process. Run `go test -tags handlecheck ./cst/... ./parser/...` after a change to the edit methods.

## How a node is represented

### The entry

```go
// package cst/internal/raw
type Entry struct {
	Kind  uint16 // a cst.SyntaxKind
	Bits  uint16
	A     uint32
	Start uint32
	End   uint32
}
```

| Class | `A` | `Start`, `End` |
| --- | --- | --- |
| Token | Leading minutiae width in the high 20 bits, trailing width in the low 12 | Text range |
| Node | Index of the first present child | Text range |
| List | Index of the first element | `Start` is the text start; `End` is the element count |

Bits 0–10 of `Bits` depend on the class. For a node they are the child-presence mask: bit *i* is set when slot *i* is present, which covers the 11 slots of the largest node, a service declaration. A token uses bit 0 (missing, inserted by the parser), bit 1 (minutiae width overflow) and bit 2 (has skipped tokens). Bits 11–15 apply to every class:

| Bit | Meaning |
| --- | --- |
| 11 | Covers no source byte, minutiae included (zero-width, such as a missing token or an empty list) |
| 12 | Has diagnostics of its own |
| 13 | It or a descendant, skipped tokens included, has diagnostics |
| 14 | Unused |
| 15 | Set on every stored entry; the zero value is an absent node |

### Offsets, not widths

Every range is an absolute byte offset into the file's source, which a `Unit` holds. A compilation unit is one file, so a 32-bit offset identifies a position completely; `NewBuilder` rejects sources of 4 GiB or more. Line and column are not stored. A diagnostic carries an offset, and the file's line table converts it when the diagnostic is printed.

The old tree stored widths in its internal nodes. Every facade node the node builder created carried a parent pointer, an absolute position, a line range, a text range and a text range with minutiae. Absolute offsets also fixed two position bugs in the old tree. One was after an XML attribute value (`corpus/bal/subset11/11-bug/xml-attr-quote-position-e.bal`). The other was after a construct of 64 KB or more (`large-file-position-e.bal` in the same directory).

The range with minutiae is not stored for nodes. `Unit.TextRangeWithMinutiae(n)` takes it from the first and last tokens of `n` that are not zero-width, using their packed widths. A zero-width node takes its offset from its neighbours when its parent is created. If the parent is zero-width too, both are positioned later, with the parent.

### Where the rest of a token lives

| What | Where it is kept |
| --- | --- |
| Text | Not copied. `Unit.Text` slices the source string. Keywords, punctuation and missing tokens return their kind's fixed text. |
| Whitespace and comments (minutiae) | Not stored as objects. A token entry keeps only the widths of its leading and trailing minutiae; the bytes are the source around the token. `Unit.SourceText(root)` gives a file without syntax errors back byte for byte. After error recovery it can differ, for example because a missing token contributes its kind's fixed text. |
| Very wide minutiae | A width that does not fit its packed field (more than 1,048,575 bytes leading or 4,095 trailing) sets bit 1 and goes into a map created only when the first such token appears. On `corpus/bal` no token needs it. |
| Diagnostics | A table, with a map from entry index to a run of it. Bits 12 and 13 answer "is there anything here?" without reading the map. |
| Skipped tokens | Tokens dropped during error recovery become records in a table, keyed by the token they were attached to. |

So the tree keeps all of its source text, but not the structure of the minutiae. There are no whitespace, newline or comment nodes; a reader that needs comments re-scans the bytes between tokens, as `cst.GenerateJSON` does. This assumes comments are rarely read, which is true of the current pipeline. Documentation comments (`# ...`) are not minutiae: they are parsed into `MARKDOWN_DOCUMENTATION` nodes and stay in the tree.

### The handle

Readers never see an entry. They get a `cst.Node`:

```go
type Node struct {
	id   uint32     // index of the entry in the unit
	a    uint32     // entry field A
	bits uint16     // entry field Bits
	kind SyntaxKind
}
```

A `Node` is opaque and meaningful only together with its `*Unit`. Every read goes through the unit, for example `cst.GetIfElseStatementCondition(u, n)` or `u.Text(token)`. The handle copies the three fields child access needs. Reading several children of one node therefore loads the child entries, not the parent's entry again. The zero `Node` is an absent child (`IsPresent()` is false). Reads never allocate, except `Unit.SourceText`, which builds a string. `cst/read_alloc_test.go` checks the read methods, the iterators and a sample of the generated accessors, which all go through `Unit.child`.

### Finding a child

A generated accessor knows the slot number of its child at compile time:

```go
func (u *Unit) child(n Node, i int) Node {
	bit := uint16(1) << i
	if n.bits&bit == 0 {
		return Node{} // absent: costs no entry
	}
	return u.node(n.a + raw.SlotCount(n.bits&(bit-1))) // bits.OnesCount16
}
```

The present children are adjacent, starting at `a`. Slot *i* is at `a` plus the number of present slots before it. That is one bit test and one population count, and an absent optional child takes no space. Element *i* of a list is entry `a + i`, and its length is the entry's `End`.

### Node builder cost

The node builder reads the flat tree through handles instead of allocating a facade per node. All 1,809 valid `corpus/bal` files, parsed beforehand, median of 5 runs:

| | Old tree | New tree |
| --- | --- | --- |
| Node builder time | 55.7 ms | 15.1 ms |
| Node builder allocations | 584,465 | 288,055 |
| Node builder bytes allocated | 54.7 MB | 24.9 MB |
| Parse time | 84.6 ms | 72.9 ms |
| Parse allocations | 1,780,005 | 150,602 |

The parse rows exclude the cost of creating a compiler context per file. Most of the node builder's gain comes from the allocations it no longer makes. These numbers do not separate any cache effect.

Measured on an Apple M3 Pro with Go 1.27.1. "Old" is the pointer-based tree, on the commit before the flat tree was introduced.

## Open questions

- **Removing the copy in `Finish`.** Carbon's parser appends each node as soon as it is complete, in the final order. We could do the same by writing tokens and nodes in post-order as they complete. The obstacle is the parser's habit of building a node and then rewriting it: `Replace`, and the getters that read nodes back. We have not yet worked out how to restructure those code paths.
