# goxpathgo

XPath 1.0 in pure Go: the XPath data model, a parser and an evaluator, plus the XSLT 1.0 patterns built on the
same grammar. No cgo; the only dependency is the XML reader of [goxmlgo](https://github.com/polestorm/goxmlgo)
of the same family. Written from the W3C recommendations.

| XPath 1.0 library in pure Go | Same result as the reference¹ | Panics¹ | Evaluation² | Reading the document² | Added to a program³ |
|---|---:|---:|---:|---:|---:|
| **goxpathgo** | 🥇 1486 of 1486 | 🥇 0 | 🥇 268 µs | 🥈 8.00 ms | 🥉 421 kB |
| [lestrrat-go/helium](https://github.com/lestrrat-go/helium) | 🥈 1473 | 🥇 0 | 🥉 1.23 ms | 🥇 4.20 ms | 2252 kB |
| [santhosh-tekuri/xpath](https://github.com/santhosh-tekuri/xpath) | 🥉 1396 | 48 | 5.79 ms | 11.4 ms | 🥈 394 kB |
| [go-nokogiri/nokogiri](https://github.com/go-nokogiri/nokogiri) | 1310 | 🥇 0 | 3.15 ms | 🥉 11.0 ms | 🥇 255 kB |
| [ChrisTrenkamp/goxpath](https://github.com/ChrisTrenkamp/goxpath) | 1156 | 46 | 6.63 ms | 25.5 ms | 1528 kB |
| [antchfx/xpath](https://github.com/antchfx/xpath) | 1146 | 17 | 🥈 965 µs | 12.9 ms | 3245 kB |

Measured 2026-12-07 on an Apple M4, goxpathgo at commit `842f29c`; versions, settings and commands are in
[docs/methodology.md](docs/methodology.md), all results in [docs/results/compare.md](docs/results/compare.md).

¹ 1486 expressions of [testdata/oracle](testdata/oracle) on which the reference is xsltproc (libxml2). **The
corpus was written for this project and goxpathgo was developed against it, so its full score is by
construction**; for the other libraries it is a first encounter, and another corpus would give other numbers.
In 78 more cases xsltproc departs from XPath 1.0; they are counted separately
([results](docs/results/compare.md)). Panics are counted over all 1564 cases.
² Median of 20 runs on a generated document of 5000 items (682 kB). Evaluation is the geometric mean over 16
expressions, the ones goxpathgo was tuned on; every library gave the same result for each.
³ Size of a program that reads a file and evaluates one expression, minus a program that only reads the file.

**Status: not released.**

## Why goxpathgo

- **Built for input that is not trusted.** Every resource has a limit that is on by default and cannot be
  turned off: the nesting of an expression, the steps of an evaluation, the size of a node-set and of a built
  string, the nodes and depth of a document, and the limits of the XML reader (entity expansion included).
  A `context.Context` stops a running evaluation. The package opens no files and no network connections.
- **One data model for the family.** The model is built straight from the token stream of goxmlgo, node by
  node with a `Builder` (the result tree of an XSLT transformation), or from a goxmlgo tree, with a link from
  every node back to the tree.
- **The whole of XPath 1.0**: the grammar, all 13 axes, all 27 core functions, and XSLT 1.0 patterns with
  default priorities. Functions and variables come from the caller.
- **Stable error codes** (`xpath-*`) with the offset in the expression.

Where it is weaker: XPath 2.0 and later are out of scope; a document is held in memory as a whole (about
200 bytes per node plus its text); the limit on node-sets is per set, not on their sum. In the comparison
above, reading a document takes about twice as long as in lestrrat-go/helium, two libraries add less to
a program, and compiling an expression is no faster than in helium or antchfx/xpath.

## Contents

- [`xpath`](xpath) is the whole library: `Parse`, `ReadDocument`, `FromTree`, `Builder`, `Compile`,
  `CompilePattern`.

## Usage

```go
doc, err := xpath.Parse(r, xpath.ParseOptions{})
if err != nil {
	return err
}
opts := xpath.CompileOptions{Namespaces: xpath.Namespaces{"f": "urn:example:invoice"}}
e, err := xpath.Compile("/f:Faktura/f:Fa/f:FaWiersz[f:P_11 > $min]/f:P_7", opts)
if err != nil {
	return err
}
v, err := e.Evaluate(ctx, doc.Root(), xpath.EvalOptions{
	Variables: xpath.VariableMap{{Local: "min"}: 200.0},
})
if err != nil {
	return err
}
for _, n := range v.(xpath.NodeSet) {
	fmt.Println(n.StringValue(), "at line", n.Line())
}
```

The result of `Evaluate` is a `NodeSet`, a `string`, a `float64` or a `bool`. Names in an expression have no
default namespace (XPath 1.0): bind a prefix to the namespace of the document. Runnable examples are in
[xpath/example_test.go](xpath/example_test.go).

## Status

v0.1.0 (2026-12-09) is the first release; before 1.0.0 a minor version may change the API. The code was moved
from goxsltgo, where it was written from the recommendations ([docs/provenance.md](docs/provenance.md)); what
comes next is in [docs/roadmap.md](docs/roadmap.md). Fuzzing of the released code: 72 core hours on three fuzzers (24 each, 7 h 12 min of wall clock, 13.5
billion executions) without a failure ([docs/test-log.md](docs/test-log.md)).

## The test corpus

The tests are in the package: expressions and patterns with references to the sections of the
recommendations, the builders, the limits with hostile expressions and documents, and three fuzzers. Every
accepted requirement in [requirements](requirements) has a test, which a test checks.

[testdata/oracle](testdata/oracle) is a corpus of 1564 expressions on four documents, compared with xsltproc
(libxml2) run as a black box: 1486 give the same result, and the 78 that differ are places where xsltproc
departs from XPath 1.0 ([docs/adr/0003-spec-over-libxml2.md](docs/adr/0003-spec-over-libxml2.md)). The tool
that makes the expected results is [tools/oracle](tools/oracle).

## How the comparison was measured

[tools/compare](tools/compare) runs every library on the same input through its exported API: the 1564 cases
of the corpus for the agreement of results, a generated document with 16 expressions for the time (median of
20 runs), and one small program per library for the size. The candidates, their versions and settings, the
commands, the statistics and the known sources of noise and of bias are in
[docs/methodology.md](docs/methodology.md); the raw results are in [docs/results](docs/results), and
`compare-differences.tsv` there lists every case in which a library does not give the reference answer.
Libraries for XPath 2.0 and later are not in the table, because they give other results by design.

## Documentation

- API: `go doc github.com/polestorm/goxpathgo/xpath`
- Error codes: [docs/errors.md](docs/errors.md)
- Changes: [docs/CHANGELOG.md](docs/CHANGELOG.md)
- Decisions (in Polish, like the other design documents): [docs/adr](docs/adr)

## License

Apache 2.0, see [LICENSE](LICENSE) and [NOTICE](NOTICE).
