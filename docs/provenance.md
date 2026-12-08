# Rodowód

## Źródła, z których piszemy

- W3C, *XML Path Language (XPath) Version 1.0*, Recommendation 16 November 1999 (z erratą).
- W3C, *XSL Transformations (XSLT) Version 1.0*, Recommendation 16 November 1999, rozdz. 5.2 (wzorce) i 5.5
  (priorytety domyślne).
- W3C, *Namespaces in XML*; *XML 1.0* — przez `goxmlgo` (czytnik `xmlreader`, drzewo `xmltree`, tablice znaków
  `xmlchars`).

## Historia przeniesienia z goxsltgo (2026-12-07)

Kod XPath powstał w goxsltgo (`github.com/polestorm/goxsltgo`, repozytorium prywatne) w tym samym rodowodzie:
napisany z rekomendacji W3C w commicie `72f5c08` (2026-12-07, „Implement stage A: XSLT 1.0 subset and full XPath
1.0”) i od tamtej pory niezmieniany. Przeniesiony ze stanu `c11aa99` (ADR 0004 w goxsltgo, ADR 0001 tutaj).

| Plik w goxsltgo (`72f5c08`) | Plik tutaj | Co się zmieniło |
|---|---|---|
| `internal/tree/tree.go` | `xpath/node.go` | pola węzła ukryte, odczyt przez metody (`Kind()`, `Space()`, `Child(i)`…); `Doc` to `Document`; stałe `KindRoot`…; pozycja wśród rodzeństwa zapisana w węźle; węzły przydzielane blokami; `Before` rozstrzyga remis `Sequence` licznikiem dokumentów; `SortUnique` bez `sort.SliceStable`, z szybką ścieżką dla kolejności odwrotnej; `InScope` to `InScopeNamespaces` bez mapy; `NamespaceNodes` prywatne (oś `namespace`) |
| `internal/tree/build.go` | `xpath/build.go` | `FromXMLTree` to `FromTree` z odsyłaczem `Node.Source`; nowe: `Parse` i `ReadDocument` wprost z tokenów, publiczny `Builder` (w goxsltgo budował go `xslt/exec.go`, typ `builder`), limity węzłów i głębokości, `IDAttributes`; `Renumber` usunięte (numer nadawany przy dopisaniu) |
| `internal/xpath/lex.go` | `xpath/lex.go` | bez zmian |
| `internal/xpath/parse.go` | `xpath/parse.go` | `Static` to `CompileOptions` (`NamespaceResolver`, funkcje po nazwie rozszerzonej `Name`); limit zagnieżdżenia; zapis `//T` bez predykatu kompilowany do `descendant::T` |
| `internal/xpath/axis.go` | `xpath/axis.go` | osie zbierają węzły bez funkcji zwrotnej i liczą kroki; `preceding` bez przejścia całego dokumentu i bez mapy przodków |
| `internal/xpath/eval.go` | `xpath/eval.go` | `Eval(*Context)` to `Evaluate(ctx, node, EvalOptions)`; `Env` to `Variables`; licznik kroków, limity, anulowanie; błąd zmiennej opakowany; predykat liczbowy (`[3]`) bez wartościowania dla każdego węzła |
| `internal/xpath/funcs.go` | `xpath/funcs.go` | `Func` to `Function`; `substring()` bez kopii na runy; limit długości w `concat()` |
| `internal/xpath/value.go` | `xpath/value.go` | bez typu `Fragment` (zostaje w goxsltgo jako zbiór z jednym korzeniem, ADR 0001 pkt 6) |
| `internal/xpath/pattern.go` | `xpath/pattern.go` | `Priority` to metoda `DefaultPriority()`; `Matches(ctx, node, EvalOptions)`; limit liczby kroków |
| `internal/xpath/errors.go` | `xpath/errors.go` | te same osiem kodów i nowe: `xpath-variable`, `xpath-value`, `xpath-document`, `xpath-build`, `xpath-usage`, `xpath-canceled`, sześć `xpath-limit-*` |
| `internal/xpath/xpath_test.go`, `pattern_test.go`, `internal/tree/tree_test.go` | `xpath/xpath_test.go`, `pattern_test.go`, `node_test.go` | wszystkie przypadki zachowane (94 wyrażenia, 23 przypadki składni, 20 wzorców i wiersz `node()`, który test pomijał, 15 priorytetów, 9 nie-wzorców), przepisane na nowe API; dodane nowe |
| ziarna `FuzzCompileEval` (13, w kodzie testu) | `xpath/fuzz_test.go` | zachowane, dodane 11; nowe fuzzery `FuzzPattern` i `FuzzParse` |
| `requirements/xpath.md` (XP-001…XP-008) | `requirements/xpath.md` | te same identyfikatory i znaczenie |

**Dwie zmiany wyniku wobec kodu przenoszonego** (obie w stronę rekomendacji, każda z testem w `TestExpressions`
i `TestConversions`):

1. `round()` i `Round`: liczba tuż poniżej połówki (`0.49999999999999994`) daje 0, nie 1. Poprzednio
   `floor(x + 0.5)` zaokrąglało sumę w górę.
2. `number()` i `StringToNumber`: bardzo długi ciąg cyfr daje `Infinity` (najbliższa wartość IEEE 754, XPath
   4.4), tak jak ten sam zapis jako literał w wyrażeniu; poprzednio `NaN`.

goxsltgo nadal ma własną kopię `internal/xpath` i `internal/tree`; usunie ją, gdy przejdzie na ten moduł (osobne
zadanie w jego repozytorium).

Wejścia z lokalnej pamięci fuzzera goxsltgo (`FuzzCompileEval`, 577 wejść z krótkiego przebiegu 2026-12-07)
przeszły przez nowy fuzzer bez błędu (2026-12-07); nie są w repozytorium. Ziarna z kampanii `goxsltgo-d25f936`
na M6 zabierzemy po jej zakończeniu.

## Uruchamiane jako czarna skrzynka

`xsltproc` (libxslt z XPath biblioteki libxml2) jako wyrocznia: `tools/oracle` pisze dla każdego wyrażenia mały
arkusz, uruchamia `xsltproc` i zapisuje wynik (`testdata/oracle/`, wersja w `testdata/oracle/README.md`). Do
rozpoznania typu wyniku służy funkcja `exsl:object-type` z libexslt. Korpus wyrażeń i dokumenty są napisane dla
tego projektu z rekomendacji; kodu ani testów libxml2 nie czytamy.

## Implementacji nie czytamy

Wolno je uruchamiać jako czarną skrzynkę (wyrocznia, porównanie wyników i szybkości); kodu źródłowego, testów
wewnętrznych ani dokumentacji projektowej nie czytamy i nie kopiujemy. Wolno czytać tylko README i dokumentację
eksportowanego API (`go doc`), żeby je uruchomić:

- libxml2 (`xmllint`, `xsltproc`) i nakładki Go na nią (cgo);
- Saxon, Xalan (Java i C++), MSXML / System.Xml.XPath (.NET), implementacje w przeglądarkach;
- biblioteki XPath w Go: `github.com/antchfx/xpath` (i `xmlquery`, `htmlquery`), `github.com/ChrisTrenkamp/goxpath`,
  `github.com/knroy/go-xml`, `github.com/go-nokogiri/nokogiri`, `github.com/speedata/goxpath`,
  `github.com/santhosh-tekuri/xpath` (i `dom`), `github.com/lestrrat-go/helium`,
  `gopkg.in/xmlpath.v2`, `github.com/lestrrat-go/libxml2` i podobne.
