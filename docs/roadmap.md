# Plan — goxpathgo

Stan 2026-12-08: kroki 1–5 zrobione (ADR 0003 i 0004 przyjęte, ADR 0005 przyjęta 2026-12-08); kampania fuzzingu wydania przeszła 2026-12-08; zostaje wydanie.

| Krok | Zakres | Stan |
|---|---|---|
| 1 | **Przeniesienie z goxsltgo**: publiczny pakiet `xpath` z jednym typem węzła, `Parse` ze strumienia, `Builder`, `FromTree`, `Compile`/`Evaluate`, `CompilePattern`, limity, kody `xpath-*`, testy, fuzzery, wymagania, szkielet rodziny | **zrobione 2026-12-07** (ADR 0002 przyjęta) |
| 2 | **goxsltgo na goxpathgo** (zadanie w repozytorium goxsltgo): wszystkie jego testy, w tym korpus CRD w trzech warstwach; fragment drzewa wyniku przez `BuildOptions.Opaque` | **zrobione 2026-12-07** (commit w goxsltgo „Use the module goxpathgo”): testy przechodzą, wynik na korpusie bez zmian, szybciej niż przed przejściem (`docs/testing.md`) |
| 3 | **Wyrocznia**: `tools/oracle` (`xsltproc` z arkuszem-nakładką), korpus wyrażeń i dokumentów w `testdata/`, zapisane wyniki; różnice wobec libxml2 w ADR z testem | **zrobione 2026-12-07**: 1564 wyrażenia, 1486 równych `xsltproc`, 78 różnic w 9 grupach (ADR 0003, przyjęta) |
| 4 | **Pomiar limitów i szybkości**: benchmarki budowy, kompilacji i wartościowania (`docs/testing.md`), wartości domyślne limitów z pomiaru (zastępuje ADR 0002 pkt 9) | **zrobione 2026-12-07**: benchmarki, dwie poprawki szybkości, limity z budżetu 1 s i 64 MB (ADR 0004, `docs/testing.md`) |
| 5 | **Porównanie z bibliotekami XPath w czystym Go**: `tools/compare`, `docs/methodology.md`, surowe wyniki, tabela w README (blokuje v0.1.0) | **zrobione 2026-12-07** (ADR 0005, przyjęta 2026-12-08): pięć bibliotek, zgodność na korpusie wyroczni, szybkość, rozmiar; `docs/results/compare.md` |
| 6 | **Kampania fuzzingu wydania** na stacjach (`FuzzCompileEval`, `FuzzPattern`, `FuzzParse`), wpis w `docs/test-log.md`; v0.1.0 z podpisanym tagiem | **kampania zrobiona 2026-12-08** na `d52b269`: 3 × 24 h rdzenia na pgx1, bez błędów; zostaje wydanie (tag na prośbę właściciela) |

Kolejność jest zależnością: 2 potwierdza API przed 3–5; 6 na końcu, na kodzie kandydata do wydania.

Kryteria gotowości v0.1.0: ADR 0001.

## Po v0.1.0: szybsze czytanie dokumentu (v0.2.0)

Decyzja właściciela z 2026-12-08: v0.1.0 wychodzi z obecną szybkością `Parse` (słabość opisana w README),
przyspieszenie jest planem na kolejną wersję. Punkt wyjścia (`docs/testing.md`, „Skąd bierze się czas czytania
dokumentu”): dokument 682 kB czytamy w 8,0 ms, z czego ok. 5,3 ms to czytnik goxmlgo i ok. 2,7 ms budowa modelu;
`lestrrat-go/helium` robi całość w 4,2 ms. Cel: `Parse` nie wolniejszy niż najszybszy kandydat z porównania.

| Krok | Zakres | Gdzie |
|---|---|---|
| A | **Pomiar w goxmlgo**: dokument z porównania (generator `benchDocument`) jako benchmark czytnika obok obecnych, żeby koszt na token (ok. 120 ns) był mierzony u źródła | goxmlgo |
| B | **Czytnik**: znacznik otwierający (ok. 40% czasu): rozwiązywanie nazw i przestrzeni nazw bez ponownego dzielenia nazwy, tablica nazw bez haszowania przy powtórzeniu nazwy z ostatnio widzianych; potem koniec znacznika, tekst i dopełnianie bufora. Każda zmiana z pomiarem przed i po; bez zmiany API i wyników (korpus zgodności goxmlgo bez różnic) | goxmlgo, osobne wydanie z własnym fuzzingiem |
| C | **Model**: mniejszy węzeł (dziś 176 bajtów): wspólny zapis nazwy zamiast trzech napisów w każdym węźle, pola dzieci, atrybutów i deklaracji tylko w elementach. Warunek: żadne wyrażenie z `BenchmarkEvaluate` nie zwalnia; decyzja o układzie danych w ADR | goxpathgo |
| D | **Powtórzenie porównania** tym samym narzędziem (`tools/compare`), nowe `docs/results`, tabela w README; goxsltgo na nowej wersji z pomiarem FA(3) | goxpathgo, goxsltgo |

Kolejność: A przed B (bez pomiaru u źródła nie wiadomo, co poprawiać), B i C są niezależne, D na końcu.
Sprawdzone i odrzucone 2026-12-08: mniejsze bloki węzłów (wolniej o 5–10%), strojenie odśmiecania (bez wpływu).
