# Parser check

Shows which inputs a parser change affects. Use it for changes that must not alter the parser's output, and to review the inputs that a bug fix alters.

## Comparing two commits

Run on each commit, with a different output file:

```bash
python3 compiler-tools/parser-check/mutants.py all /tmp/mutants
go test ./parser -run TestSnapshot -snapshot /tmp/before.tsv -extra-inputs /tmp/mutants
```

Then list the inputs that differ:

```bash
python3 compiler-tools/parser-check/compare_snapshots.py /tmp/before.tsv /tmp/after.tsv
```

For each one it names the parts that changed: the syntax tree, the AST or the diagnostics. To see the change itself, write the whole output for one input on both commits, and diff the two files:

```bash
go test ./parser -run TestSnapshot -snapshot /tmp/before.txt -show corpus/bal/subset1/01-boolean/equal1-v.bal
```

For a mutant, pass `-extra-inputs` as well.

The inputs are the sources of `corpus/bal`, `lib`, `corpus/recovery` and `parser/testdata`, except two files over 4 MB. `-extra-inputs` adds the `.bal` files and `.txtar` archives of another directory; leave it out to skip the mutants.

## Mutants

A mutant is a valid corpus file with one token deleted, inserted or replaced, or cut off early. Most have a syntax error. [`mutants.py`](mutants.py) makes them from a fixed commit, so every run gives the same files.

`parser/testdata/mutants.txtar` holds the ones listed in [`sample.txt`](sample.txt), which the parser's benchmarks use. After editing the list, rewrite the archive:

```bash
python3 compiler-tools/parser-check/mutants.py sample
```
