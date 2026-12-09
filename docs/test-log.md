# Test log

Release, fuzzing and corpus runs, newest last. Entries are appended, never edited. Times are local
(Europe/Warsaw).

## Unreleased (code moved from goxsltgo, working tree on top of `1e9918c`)

### Test runs

| Date | Commit | What | Result | How |
|---|---|---|---|---|
| 2026-12-07 | working tree on `1e9918c` | unit tests of the package, with the race detector | pass | `go test -race ./...` |
| 2026-12-07 | working tree on `1e9918c` | 577 inputs from the local fuzz cache of goxsltgo's `FuzzCompileEval` (short run of 2026-12-07), replayed as seeds of the moved fuzzer; the inputs are not in the repository, so this run **cannot be repeated from outside** | 577 / 577 without failure | copied to `xpath/testdata/fuzz/FuzzCompileEval`, `go test -run '^FuzzCompileEval$' ./xpath`, removed |
| 2026-12-07 | working tree on `550dc86` | comparison with xsltproc (libxslt 1.1.35, libxml2 2.9.13) on `testdata/oracle/cases.txt`: 1489 expressions on 4 documents | 1412 equal; 77 different on purpose in 9 groups (docs/adr/0003-spec-over-libxml2.md, `testdata/oracle/differences.tsv`) | `go -C tools/oracle run . -repo ../..`, then `go test -run TestOracle -v ./xpath` |
| 2026-12-07 | working tree on `5cdb158` | the same comparison after 75 more cases (`//` with predicates, position in predicates) and the two speed changes | 1564 expressions: 1486 equal, 78 different on purpose (one more in the group `exponent`) | as above |
| 2026-12-07 | `842f29c` | comparison with five XPath 1.0 libraries in pure Go on the same 1564 cases (`tools/compare`, docs/methodology.md) | goxpathgo 1564 equal to the reference; lestrrat-go/helium 1513, santhosh-tekuri/xpath 1442, go-nokogiri/nokogiri 1358, antchfx/xpath 1194, ChrisTrenkamp/goxpath 1191 | `go -C tools/compare run . -repo ../.. -runs 20`; docs/results/compare-agreement.tsv |

### Fuzzing

Short local checks only (owner's Mac, Apple M-series, on AC power, `-parallel 2`); the release campaign will run
on the fuzzing stations.

| Fuzzer | Station | Date | Wall clock | Processes | Core hours | Execs | New inputs | Failures |
|---|---|---|---|---|---|---|---|---|
| `FuzzCompileEval` (`./xpath`) | owner's Mac (darwin/arm64) | 2026-12-07 | 25 s | 2 | 0.01 | 1 283 445 | 448 | 0 |
| `FuzzPattern` (`./xpath`) | owner's Mac (darwin/arm64) | 2026-12-07 | 25 s | 2 | 0.01 | 1 856 577 | 362 | 0 |
| `FuzzParse` (`./xpath`) | owner's Mac (darwin/arm64) | 2026-12-07 | 25 s | 2 | 0.01 | 1 693 710 | 226 | 0 |

Release campaign for v0.1.0 on commit `d52b269` (the code of `./xpath` is the same as at `842f29c`, plus one
benchmark). Queued on M5 Pro and moved to pgx1 before it started; the three fuzzers ran at once, 6 processes
each, 18 in all. On pgx1 only the 10 fast cores count, so core hours are wall clock × processes × 10/18. The
test binary was built with `-fuzz` (the logs start with `gathering baseline coverage`), Go 1.26.6.

| Fuzzer | Station | Date | Wall clock | Processes | Core hours | Execs | New inputs | Failures |
|---|---|---|---|---|---|---|---|---|
| `FuzzCompileEval` (`./xpath`) | pgx1 (linux/arm64, GB10) | 2026-12-08 10:35–17:47 | 7 h 12 min | 6 | 24.0 | 5 738 246 910 | 2044 | 0 |
| `FuzzPattern` (`./xpath`) | pgx1 (linux/arm64, GB10) | 2026-12-08 10:35–17:47 | 7 h 12 min | 6 | 24.0 | 5 637 666 571 | 1780 | 0 |
| `FuzzParse` (`./xpath`) | pgx1 (linux/arm64, GB10) | 2026-12-08 10:35–17:47 | 7 h 12 min | 6 | 24.0 | 2 118 687 396 | 1099 | 0 |

## v0.1.0 (2026-12-09)

Released from the commit tagged `v0.1.0` (signed tag). The code of `./xpath` is that of `d52b269`, on which the
release campaign above ran (3 fuzzers, 24 core hours each, no failure); the commits after it change documents
only.

| Date | Commit | What | Result | How |
|---|---|---|---|---|
| 2026-12-09 | the release commit | unit tests with the race detector, the oracle corpus, the tests of `tools/compare` and `tools/oracle` | pass | `go test -race ./...`, `go -C tools/compare test ./...`, `go -C tools/oracle test ./...` |
