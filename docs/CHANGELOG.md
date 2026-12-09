# Changelog

All notable changes to goxpathgo. Versions follow semantic versioning; before 1.0.0 a minor version may change
the API (with an ADR).

All release tags of this repository are signed (`git tag -s`); check one with `git tag -v vX.Y.Z`.

## v0.1.0 (2026-12-09)

The first release.

- Package `github.com/polestorm/goxpathgo/xpath`, moved from goxsltgo (`internal/xpath`, `internal/tree`;
  history in docs/provenance.md).
- The XPath 1.0 data model as one node type read through methods; `Parse` and `ReadDocument` build it directly
  from the token stream of goxmlgo, `Builder` node by node, `FromTree` from a goxmlgo tree with a link back to
  the source node.
- XPath 1.0: the full grammar, all 27 core functions, all 13 axes; `Compile` and `Evaluate` with functions and
  variables of the caller; XSLT 1.0 patterns with `CompilePattern`, `Matches` and default priorities.
- Limits that are on by default: expression nesting, evaluation steps, node-set size, string length, document
  nodes and depth, and the limits of the XML reader; `context.Context` stops an evaluation. The default values
  are deliberately low and provisional (docs/adr/0002-api-and-provisional-limits.md).
- `BuildOptions.Opaque` for XSLT result tree fragments: usable as a whole, not as a node-set (XSLT 1.0, 11.1).
- Stable error codes `xpath-*`: docs/errors.md.
- Comparison with xsltproc used as a black box (`tools/oracle`, `testdata/oracle`): 1564 expressions, 1486 with
  the same result; the 78 differences are places where xsltproc departs from XPath 1.0
  (docs/adr/0003-spec-over-libxml2.md).
- Faster: `//T[predicate]` with a predicate that does not depend on the position is one step over the descendants
  (about 4 to 7 times faster on a document of 5000 items), and a pattern `T[k]` no longer collects all siblings
  for every node (docs/testing.md).
- `string()` of an integer above 2^53 gives its exact decimal value (`12345678901234567168`), not the shortest
  digits padded with zeros (XPath 1.0, 4.2).
- Default limits set from a budget of about one second and 64 MB for one evaluation (ADR 0004): `MaxSteps` is
  20 000 000, and every 8 bytes of text that an expression reads or builds count as a step, so the limit also
  bounds the time on documents with long text.
- Comparison with five other XPath 1.0 libraries in pure Go (`tools/compare`): agreement of results on the
  oracle corpus, speed and size; method in docs/methodology.md, results in docs/results.
- Benchmarks of building, compiling, evaluating and pattern matching (`xpath/bench_test.go`), and of the
  goxmlgo reader alone, which takes about two thirds of the time of `Parse` (docs/testing.md).
- Two results differ from the code as it was in goxsltgo, both towards the recommendation: `round()` just
  below a half, and `number()` of a very long string of digits (docs/provenance.md).
