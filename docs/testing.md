# Pomiary

Datowane pomiary szybkości i limitów. Każda liczba ma datę, commit i sposób pomiaru.

Benchmarki budowy modelu, kompilacji i wartościowania są krokiem 4 planu (`docs/roadmap.md`). Wcześniejszy pomiar
kodu przed przeniesieniem leży w goxsltgo ADR 0004 (kompilacja arkusza FA(3), 2026-12-07, `e91b752`).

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
