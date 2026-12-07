# goxpathgo

XPath 1.0 in pure Go: the XPath data model, a parser and an evaluator, plus the XSLT 1.0 patterns built on the
same grammar. No cgo; the only dependency is the XML reader of [goxmlgo](https://github.com/polestorm/goxmlgo)
of the same family. Written from the W3C recommendations.

**Status: not released.** There is no comparison with other XPath libraries yet: it is required before v0.1.0
([docs/adr/0001-scope-and-acceptance.md](docs/adr/0001-scope-and-acceptance.md)) and will come with its input,
method and raw results.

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
200 bytes per node plus its text); the limit on node-sets is per set, not on their sum; speed has not yet been
compared with other XPath libraries.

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

Not released. The code was moved from goxsltgo, where it was written from the recommendations
([docs/provenance.md](docs/provenance.md)); what is left before v0.1.0 is in [docs/roadmap.md](docs/roadmap.md).
Fuzzing so far: short local checks only, no release campaign ([docs/test-log.md](docs/test-log.md)).

## The test corpus

The tests are in the package: expressions and patterns with references to the sections of the
recommendations, the builders, the limits with hostile expressions and documents, and three fuzzers. Every
accepted requirement in [requirements](requirements) has a test, which a test checks.

[testdata/oracle](testdata/oracle) is a corpus of 1564 expressions on four documents, compared with xsltproc
(libxml2) run as a black box: 1486 give the same result, and the 78 that differ are places where xsltproc
departs from XPath 1.0 ([docs/adr/0003-spec-over-libxml2.md](docs/adr/0003-spec-over-libxml2.md)). The tool
that makes the expected results is [tools/oracle](tools/oracle).

## How the comparison was measured

Nothing is measured yet, so there are no numbers here.

## Documentation

- API: `go doc github.com/polestorm/goxpathgo/xpath`
- Error codes: [docs/errors.md](docs/errors.md)
- Changes: [docs/CHANGELOG.md](docs/CHANGELOG.md)
- Decisions (in Polish, like the other design documents): [docs/adr](docs/adr)

## License

Apache 2.0, see [LICENSE](LICENSE) and [NOTICE](NOTICE).
