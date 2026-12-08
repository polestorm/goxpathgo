# Methodology of the comparison

Every number and every row in the README that compares goxpathgo with another XPath library leads here. This
file says what was measured, on what input, with which versions, on which machine and with which commands, so
that anyone can repeat the measurement. The raw results are in [`results/`](results/):
`compare-agreement.tsv`, `compare-differences.tsv`, `compare-speed.tsv`, `compare-size.tsv`, and `compare.md`,
which the tool generates from them (a test checks that it was not edited by hand).

## Rules

- **Input** is in the repository: the corpus of expressions and documents in
  [`testdata/oracle`](../testdata/oracle) and a document that the tool generates the same way on every run.
  No private files.
- **The tool** is [`tools/compare`](../tools/compare), a separate Go module in this repository.
- **Candidates are only run**, through their exported API, as documented in their README and `go doc`. Their
  source code is not read ([provenance.md](provenance.md)).
- When the input, a candidate's version, the method or a result changes, the whole measurement is run again
  with the same tool. Numbers are not edited by hand.

## Command

```sh
cd tools/compare
go run . -repo ../.. -runs 20
```

The run takes about two minutes on an Apple M4 and needs no network once the modules are downloaded.
`-only agreement,speed,size` runs a part.

## Candidates

Libraries that implement XPath 1.0 in pure Go and are published as Go modules. Each builds with
`CGO_ENABLED=0`. Versions are pinned in `tools/compare/go.mod`, and every result file records the versions that
were linked. That file says `go 1.26.11`, because lestrrat-go/helium requires it; the library itself requires
only `go 1.26`.

| Candidate | Version | Document | How it is called |
|---|---|---|---|
| goxpathgo | the working tree at the recorded commit (`replace ../..`) | `xpath.Parse` | `xpath.Compile` with `CompileOptions.Namespaces`, `Expr.Evaluate` with `EvalOptions.Variables` |
| [antchfx/xpath](https://github.com/antchfx/xpath) | v1.3.9, with antchfx/xmlquery v1.5.2 | `xmlquery.Parse` | `xpath.CompileWithNS`, `Expr.Evaluate` on a navigator from `xmlquery.CreateXPathNavigator` |
| [ChrisTrenkamp/goxpath](https://github.com/ChrisTrenkamp/goxpath) | pseudo-version of 2021-04-04 (the latest) | `xmltree.ParseXML` | `goxpath.Parse`, `XPathExec.Exec` with `Opts.NS` and `Opts.Vars` |
| [santhosh-tekuri/xpath](https://github.com/santhosh-tekuri/xpath) | v1.0.0, with santhosh-tekuri/dom v1.0.0 | `dom.Unmarshal` on an `encoding/xml` decoder | `Compiler.Compile` with `Namespaces`, `XPath.Eval` with a `VariableMap` |
| [lestrrat-go/helium](https://github.com/lestrrat-go/helium) (package `xpath1`) | v0.12.0 | `helium.NewParser().MergeCDATA(true).SubstituteEntities(true).Parse` | `xpath1.Compile`, `Evaluator.Namespaces(...).Variables(...).Evaluate` |
| [go-nokogiri/nokogiri](https://github.com/go-nokogiri/nokogiri) | v0.1.0 | `nokogiri.XML` | `Node.EvalXPathCtx` with a namespace map and `XPathContext.Vars` |

Settings and what follows from the API of a candidate:

- **lestrrat-go/helium** gets the two parser options with which its tree matches the XPath data model (CDATA
  sections merged into text, entity references replaced). Without them it would lose 13 more cases.
- **antchfx/xpath** has no variables, so the 45 expressions with a variable are errors there. `Evaluate`
  returns no error: the library reports an error of an evaluation by a panic with a message. Such a panic is
  counted as an error; a panic of the Go runtime (nil pointer, index out of range) is counted as a panic.
  A node-set comes as an iterator. For the agreement the tool copies every node; in the timed runs it only
  walks the iterator to its end.
- **go-nokogiri/nokogiri** has no separate compilation: it reads the expression at every evaluation, so its
  evaluation times include that and its compilation time is not given.
- The other libraries have no setting that concerns XPath.

Not measured:

- [speedata/goxpath](https://github.com/speedata/goxpath) and the XPath package of
  [knroy/go-xml](https://github.com/knroy/go-xml): they implement XPath 2.0 or later, where the same expression
  can give another result by design (sequences, typed comparisons, number formatting), so a count of equal
  results would not measure their quality.
- `gopkg.in/xmlpath.v2`: by its documentation a subset of XPath.
- Bindings to libxml2 (for example `lestrrat-go/libxml2`): they use cgo, so they are not pure Go. libxml2
  itself is the reference of the agreement, through xsltproc.

## Agreement of results

**Input.** The corpus of [`testdata/oracle`](../testdata/oracle): 1564 cases, each a document (one of four),
a context node and an expression, with the prefixes `p`, `q`, `d` and the variables `$n`, `$s`, `$t`, `$e`,
`$first` described at the top of `cases.txt`.

**Reference.** `expected.tsv` holds the results of xsltproc (libxslt 1.1.35, libxml2 2.9.13), made by
[`tools/oracle`](../tools/oracle). For 1486 cases the reference is that result. In 78 cases xsltproc departs
from the XPath 1.0 recommendation ([adr/0003](adr/0003-spec-over-libxml2.md) gives the section of the
recommendation for each group); there the reference is the answer of the recommendation, written in
`differences.tsv`. The two groups are counted separately, so the first number does not depend on our reading
of the recommendation.

**What is compared.** The type of the result and its value. A number is compared as a `float64` (the tool
formats the numbers of every candidate the same way; the formatting of the library is tested by the cases
with `string()`). A node-set is compared as a set of node identities: the path of the node from the root with
positions, such as `/doc[1]/chapter[2]/@n`, built by the tool from the tree of each candidate, with local
names. The order of a node-set is not compared, because a node-set of XPath 1.0 has none. Where the reference
is an error, any error of the candidate counts as equal.

**Statuses.** `equal`; `different` (another value); `error` (an error where the reference has a value);
`accepted` (a value where the reference is an error); `panic`; `timeout` (no result in 10 s); `no-context`
(the candidate did not select the context node of the case with its own evaluation, for example a namespace
node). Everything except `equal` counts against the candidate. `compare-agreement.tsv` has one row per case
with the status of every candidate, `compare-differences.tsv` every case that is not equal with the result.

**What this number is not.** The corpus was written for this project, and goxpathgo was developed against it,
so the full score of goxpathgo is by construction: it says that the corpus passes, not that goxpathgo has no
bugs. For the other libraries it is a first encounter. The corpus also weighs areas by the number of cases we
wrote, not by how often they are used: 21 cases have a namespace node as the context and 36 call `id()`, which
needs the attribute types of a DTD that a library reading through `encoding/xml` does not see. A different
corpus would give other numbers. `compare-differences.tsv` shows which cases a library loses.

## Speed

**Input.** A catalogue of 5000 items generated by the tool (`benchDocument` in `tools/compare/speed.go`, the
same generator as in `xpath/bench_test.go`): 682 kB, about 65 000 nodes. The 16 expressions are those of
`BenchmarkEvaluate` in `xpath/bench_test.go`; goxpathgo was tuned on them
([testing.md](testing.md)), which is a second reason to read the numbers with care.

**Operations.** Reading the document from bytes into the tree of the library; compiling the 16 expressions
(time per expression); evaluating each compiled expression from the root. An evaluation is timed only if it
ends without an error, and it is ranked only if the result equals that of goxpathgo, compared as in the
agreement. In this run every library gave the same result for all 16.

**Statistics.** Every operation is first run once to choose the number of repetitions that fills about 40 ms.
Then 20 runs are taken, in turn over all operations of all libraries, so that noise spreads evenly; a run times
the repetitions with a garbage collection before it. The reported time is the median of the 20 runs per
operation; `compare-speed.tsv` also has the minimum, the repetitions, and the bytes allocated per operation
(from `runtime.MemStats.TotalAlloc`, first run). The summary column is the geometric mean of the medians over
the expressions that every library evaluates with the same result.

**Noise.** One process, one goroutine doing the work, on a laptop: other programs, the thermal state and the
efficiency cores change times by several percent between runs. Differences below 10% are not a ranking.

## Size

For each library the same small program (`tools/compare/size/<name>`): read an XML file, evaluate one
expression, print the result. It is built with `CGO_ENABLED=0 go build -trimpath -ldflags="-s -w"`. The number
is the size of the program minus the size of `size/baseline`, which only reads the file. The tool runs each
program on `testdata/oracle/docs/chapters.xml` and records its output. "Other modules" are the modules outside
the standard library that the program links, apart from the module of the library itself; for goxpathgo that
is goxmlgo, the XML reader of the same family.

## Machine

Apple M4 (MacBook, 10 logical CPUs), macOS, on AC power; Go 1.26.11, darwin/arm64. The date, the commit, the Go
version, the platform and the processor are in the first line of every result file.
