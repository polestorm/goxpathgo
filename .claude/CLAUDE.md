# goxpathgo — instrukcje dla Claude Code

Projekt: **XPath 1.0 w czystym Go** (model danych, parser, interpreter, wzorce XSLT 1.0) na czytniku `goxmlgo`.
Jedno źródło XPath dla rodziny go*go. Powstał 2026-12-07 z decyzji właściciela: „chcę *xpath (XPath 1.0) osobno
przed *xslt 0.1.0”; kod przenoszony z `goxsltgo` (`internal/xpath`, `internal/tree`).

**Stan (2026-12-07):** ADR 0001 przyjęta; repozytorium prywatne `polestorm/goxpathgo` (zgoda właściciela
z 2026-12-07: „zakładaj repozytorium”). Kod jeszcze nie przeniesiony. Następny krok: przeniesienie `internal/xpath`
i `internal/tree` z goxsltgo, budowa ze strumienia, publiczne API.

## Jak pracujemy

- **reguły wspólne rodziny go*go** są w globalnym `~/.claude/CLAUDE.md` i nie są tu powtarzane;
- priorytety właściciela: bezpieczeństwo, szybkość, niezależność (własny kod), walidowalność; rozmiar na końcu;
- najpierw test, potem kod; commit i push tylko na prośbę właściciela;
- **czysty rodowód**: piszemy z rekomendacji W3C (XPath 1.0, XSLT 1.0 §5 dla wzorców); cudzych implementacji nie
  czytamy (lista w `docs/provenance.md`, gdy powstanie: libxml2, Saxon, Xalan, `antchfx/xpath`, `ChrisTrenkamp/goxpath`,
  `knroy/go-xml`, `go-nokogiri`, `speedata/goxpath` i podobne), wolno je uruchamiać jako czarną skrzynkę.
