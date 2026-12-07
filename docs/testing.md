# Pomiary

Datowane pomiary szybkości i limitów. Każda liczba ma datę, commit i sposób pomiaru.

Wcześniejszy pomiar kodu przed przeniesieniem leży w goxsltgo ADR 0004 (kompilacja arkusza FA(3), 2026-12-07,
`e91b752`). Wartości domyślne limitów pochodzą z pomiaru `TestLimitBudget` (wyniki i sposób: ADR 0004).

## Benchmarki pakietu (2026-12-07)

`xpath/bench_test.go`, working tree na `5cdb158` z dwiema poprawkami opisanymi niżej. Polecenie:
`go test -run '^$' -bench . -benchmem -benchtime 0.5s -count 5 ./xpath`, mediana z 5; Mac właściciela (Apple M4,
zasilacz), Go 1.26.6. Dokument testowy: powtarzalny katalog z 5000 pozycji (ok. 0,68 MB), generowany w teście.

| Pomiar | Czas | Pamięć | Alokacje |
|---|---|---|---|
| `Parse` dokumentu 0,68 MB | 8,14 ms (84 MB/s) | 12,7 MB | 75 123 |
| `FromTree` tego samego dokumentu (bez czytania XML) | 2,62 ms | 15,2 MB | 50 115 |
| `Compile`, wyrażenia korpusu wyroczni | 559 ns na wyrażenie | | |
| `Evaluate`, te same wyrażenia na małym dokumencie | 481 ns na wyrażenie | | |
| `/catalog/item/name` | 0,17 ms | 0,31 MB | 37 |
| `//name` | 0,24 ms | 0,15 MB | 20 |
| `count(//item)` | 0,24 ms | 0,15 MB | 22 |
| `/catalog/item[@id = '2500']` | 0,41 ms | 0,43 MB | 20 024 |
| `//item[@id = '2500']/name` | 0,60 ms | 0,43 MB | 20 024 |
| `/catalog/item[2500]/name` | 0,05 ms | 0,15 MB | 23 |
| `/catalog/item[last()]/name` | 0,11 ms | 0,19 MB | 5 025 |
| `/catalog/item[price > 90]` | 0,55 ms | 0,41 MB | 20 030 |
| `sum(/catalog/item/price)` | 0,31 ms | 0,31 MB | 39 |
| `/catalog/item[contains(note, 'item 49')]` | 0,63 ms | 0,60 MB | 25 028 |
| `//p:tag[@p:w = '1']` | 0,60 ms | 0,50 MB | 20 032 |
| `/catalog/item[@kind = 'k1'] \| /catalog/item[@kind = 'k2']` | 0,90 ms | 0,93 MB | 40 062 |
| `/catalog/item[4000]/preceding-sibling::item[1]/name` | 0,09 ms | 0,26 MB | 39 |
| `count(/catalog/item[4000]/following::name)` | 0,09 ms | 0,17 MB | 35 |
| `//note[. = '…']/ancestor::item/@id` | 0,60 ms | 0,43 MB | 20 025 |
| `string(/catalog)` | 0,22 ms | 0,91 MB | 32 |
| wzorzec `name` na każdym z 25 001 elementów | 27 ns na węzeł | | |
| wzorzec `catalog/item/name` | 29 ns na węzeł | | |
| wzorzec `item[@kind = 'k3']` | 45 ns na węzeł | | |
| wzorzec `catalog//p:tag` | 30 ns na węzeł | | |
| wzorzec `item[1]` | 29 ns na węzeł | | |

Dwie poprawki z pierwszego przebiegu tych benchmarków (ten sam sprzęt, jeden przebieg `-benchtime 0.5s`):

| Co | Przed | Po | Zmiana |
|---|---|---|---|
| `//item[@id = '2500']/name`: `//T[predykat]` z predykatem niezależnym od pozycji liczy się jednym krokiem `descendant::T[predykat]` | 2,37 ms, 4,2 MB | 0,60 ms, 0,43 MB | 4 razy szybciej |
| `//p:tag[@p:w = '1']`, to samo | 4,38 ms | 0,60 ms | 7 razy szybciej |
| wzorzec `item[1]` dopasowywany do każdego elementu: pozycja liczona po poprzednich braciach zamiast zbierania całego rodzeństwa | 10 044 ns na węzeł, 776 MB na przebieg | 29 ns na węzeł, 2 MB | ponad 300 razy szybciej |

Słabe miejsca, które zostają: predykat na każdym węźle kosztuje ok. 4 alokacje (20 000 alokacji na 5000 pozycji),
a `Parse` jest wolniejszy niż samo czytanie XML przez goxmlgo (pomiar porównawczy w kroku 5).

## Czy przeniesienie nie spowolniło goxsltgo (2026-12-07)

goxsltgo przed przejściem (własne `internal/xpath` i `internal/tree`, working tree na `c11aa99`) i po przejściu na
ten moduł (`70e46ec`), urzędowy arkusz faktury FA(3) z korpusu CRD i próbka `sprzedaz`. Benchmarki goxsltgo
`BenchmarkTransformFA3` i `BenchmarkCompileFA3`; dwie binarki testu uruchamiane na przemian, mediana z 7 przebiegów
(w nawiasie najmniejsza i największa wartość), domyślne `GOMAXPROCS`; Mac właściciela (Apple M4, zasilacz), Go 1.26.6.

| Pomiar | Przed | Po | Zmiana |
|---|---|---|---|
| transformacja FA(3) | 1,26 ms/op (1,23–1,28), 2,51 MB/op, 21 490 alokacji/op | 1,09 ms/op (1,08–1,10), 2,08 MB/op, 20 653 alokacji/op | −14% czasu, −17% pamięci |
| kompilacja arkusza FA(3) | 3,89 ms/op (3,86–3,91), 6,63 MB/op, 63 817 alokacji/op | 3,29 ms/op (3,21–3,33), 5,13 MB/op, 53 290 alokacji/op | −16% czasu, −23% pamięci |

Na jednym rdzeniu (`-test.cpu 1`, mediana z 6): transformacja 1,65 → 1,46 ms/op, kompilacja 4,94 → 4,05 ms/op.
Wynik goxsltgo na korpusie (FA(3), FA(2), VAT-UE(5) wobec wyroczni) jest bez zmian. Pomiar obejmuje jeden arkusz;
porównanie `tools/compare` na 15 próbkach nie było powtarzane. Te same liczby: goxsltgo `docs/testing.md`.
