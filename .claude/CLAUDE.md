# goxpathgo — instrukcje dla Claude Code

Projekt: **XPath 1.0 w czystym Go** (model danych, parser, interpreter, wzorce XSLT 1.0) na czytniku `goxmlgo`.
Jedno źródło XPath dla rodziny go*go. Powstał 2026-12-07 z decyzji właściciela: „chcę *xpath (XPath 1.0) osobno
przed *xslt 0.1.0”; kod przenoszony z `goxsltgo` (`internal/xpath`, `internal/tree`).

**Stan (2026-12-09):** wydane v0.1.0 (podpisany tag; kampania fuzzingu 3 × 24 h rdzenia na `d52b269`, `docs/test-log.md`); następna wersja: szybsze czytanie dokumentu (`docs/roadmap.md`). ADR 0001 przyjęta; repozytorium prywatne `polestorm/goxpathgo` (zgoda właściciela
z 2026-12-07: „zakładaj repozytorium”). Kod przeniesiony do publicznego pakietu `xpath/` (model danych, `Parse`,
`Builder`, `FromTree`, `Compile`/`Evaluate`, `CompilePattern`, limity, kody `xpath-*`); API przyjęte przez
właściciela 2026-12-07 (ADR 0002, w tym `BuildOptions.Opaque` dla fragmentu drzewa wyniku i celowo niewysokie,
tymczasowe limity). goxsltgo korzysta z modułu od 2026-12-07 (krok 2 planu; szybciej niż przed przejściem, `docs/testing.md`). Wyrocznia
`xsltproc` (krok 3): `tools/oracle`, `testdata/oracle/`, test `TestOracle`; ADR 0003 z różnicami wobec libxml2 jest
przyjęta (2026-12-07: normy są ważniejsze niż libxml2). Benchmarki: `xpath/bench_test.go`, `docs/testing.md`. Porównanie z pięcioma
bibliotekami XPath 1.0 w czystym Go (krok 5): `tools/compare`, `docs/methodology.md`, `docs/results/` (ADR 0005, przyjęta 2026-12-08). Plan: `docs/roadmap.md`; pytania bez decyzji: `docs/adr/open-questions.md`.

## Jak pracujemy

- **reguły wspólne rodziny go*go** są w globalnym `~/.claude/CLAUDE.md` i nie są tu powtarzane;
- priorytety właściciela: bezpieczeństwo, szybkość, niezależność (własny kod), walidowalność; rozmiar na końcu;
- najpierw test, potem kod; commit i push tylko na prośbę właściciela;
- **czysty rodowód**: piszemy z rekomendacji W3C (XPath 1.0, XSLT 1.0 §5 dla wzorców); cudzych implementacji nie
  czytamy (lista w `docs/provenance.md`: libxml2, Saxon, Xalan, `antchfx/xpath`, `ChrisTrenkamp/goxpath`,
  `knroy/go-xml`, `go-nokogiri`, `speedata/goxpath`, `santhosh-tekuri/xpath`, `lestrrat-go/helium` i podobne), wolno je uruchamiać jako czarną skrzynkę.
- wartości domyślne limitów pochodzą z budżetu 1 s i 64 MB na obliczenie (ADR 0004, pomiar `TestLimitBudget`);
  zmiana tylko po powtórzeniu pomiaru, nie „na oko”;
- fuzzery: `FuzzCompileEval`, `FuzzPattern`, `FuzzParse` w `./xpath`.

## Odstępstwa od reguł wspólnych

- **`tools/compare/go.mod` ma `go 1.26.11`**, nie `go 1.26`: wymaga tego kandydat `lestrrat-go/helium` (ADR 0005).
  Moduł biblioteki ma `go 1.26`.
