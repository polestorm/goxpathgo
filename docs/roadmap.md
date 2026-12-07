# Plan — goxpathgo

Stan 2026-12-07: krok 1 zrobiony, API przyjęte przez właściciela (ADR 0002).

| Krok | Zakres | Stan |
|---|---|---|
| 1 | **Przeniesienie z goxsltgo**: publiczny pakiet `xpath` z jednym typem węzła, `Parse` ze strumienia, `Builder`, `FromTree`, `Compile`/`Evaluate`, `CompilePattern`, limity, kody `xpath-*`, testy, fuzzery, wymagania, szkielet rodziny | **zrobione 2026-12-07** (ADR 0002 przyjęta) |
| 2 | **goxsltgo na goxpathgo** (zadanie w repozytorium goxsltgo): wszystkie jego testy, w tym korpus CRD w trzech warstwach; fragment drzewa wyniku przez `BuildOptions.Opaque` | **zrobione 2026-12-07** (commit w goxsltgo „Use the module goxpathgo”): testy przechodzą, wynik na korpusie bez zmian, szybciej niż przed przejściem (`docs/testing.md`) |
| 3 | **Wyrocznia**: `tools/oracle` (`xsltproc` z arkuszem-nakładką), korpus wyrażeń i dokumentów w `testdata/`, zapisane wyniki; różnice wobec libxml2 w ADR z testem | do zrobienia |
| 4 | **Pomiar limitów i szybkości**: benchmarki budowy, kompilacji i wartościowania (`docs/testing.md`), wartości domyślne limitów z pomiaru (zastępuje ADR 0002 pkt 9) | do zrobienia |
| 5 | **Porównanie z bibliotekami XPath w czystym Go**: `tools/compare`, `docs/methodology.md`, surowe wyniki, tabela w README (blokuje v0.1.0) | do zrobienia |
| 6 | **Kampania fuzzingu wydania** na stacjach (`FuzzCompileEval`, `FuzzPattern`, `FuzzParse`), wpis w `docs/test-log.md`; v0.1.0 z podpisanym tagiem | do zrobienia |

Kolejność jest zależnością: 2 potwierdza API przed 3–5; 6 na końcu, na kodzie kandydata do wydania.

Kryteria gotowości v0.1.0: ADR 0001.
