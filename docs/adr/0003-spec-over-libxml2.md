# 0003 Rekomendacja W3C zamiast libxml2 tam, gdzie się różnią

Status: **przyjęta** · 2026-12-07 (decyzja właściciela z 2026-12-07: „jeśli nasze różnice są zgodne z normami, to
one są ważniejsze niż libxml2”; ten sam kierunek co ADR 0003 goxsltgo).

## Kontekst

Krok 3 planu: `tools/oracle` uruchamia `xsltproc` (libxslt 1.1.35 z XPath biblioteki libxml2 2.9.13, jako czarna
skrzynka) na korpusie `testdata/oracle/cases.txt` (1564 wyrażenia na czterech dokumentach) i zapisuje wyniki
w `testdata/oracle/expected.tsv`. Test `TestOracle` porównuje z nimi wynik goxpathgo: typ, wartość, a dla zbioru
węzłów tożsamość każdego węzła. Przebieg z 2026-12-07: 1486 wyników równych, 78 różnych.

## Decyzja

1. Tam, gdzie `xsltproc` odchodzi od XPath 1.0, goxpathgo trzyma się rekomendacji. Każda taka różnica jest
   w `testdata/oracle/differences.tsv` z wynikiem goxpathgo i kluczem powodu z tabeli niżej; test wymaga
   dokładnie tego wyniku, a każda inna różnica wobec wyroczni jest błędem.
2. Zbiory węzłów porównujemy bez kolejności (zbiór w XPath 1.0 jej nie ma), a kolejność dokumentu w wyniku
   goxpathgo test sprawdza osobno. Powód: `xsl:for-each` wyroczni dla osi `preceding` podał raz węzły nie
   w kolejności dokumentu, a kolejność węzłów przestrzeni nazw zależy od implementacji (XPath 5.4).
3. Błędy porównujemy tylko co do faktu: wyrażenie odrzucone przez obie strony jest zgodne, bez porównania kodu.

| Klucz | Przypadków | Rekomendacja | `xsltproc` | goxpathgo |
|---|---|---|---|---|
| `number-format` | 48 | XPath 4.2: liczba jako napis w zapisie dziesiętnym bez wykładnika, z tyloma cyframi, ile trzeba do odróżnienia od sąsiednich liczb IEEE 754 | wykładnik dla dużych i małych liczb (`1e+20`, `1e-06`), najwyżej 15 cyfr (`0.333333333333333`, `0.1 + 0.2` jako `0.3`) | zapis dziesiętny, liczba całkowita dokładnie, ułamek najkrócej jednoznacznie (`100000000000000000000`, `0.000001`, `0.3333333333333333`, `0.30000000000000004`) |
| `exponent` | 15 | XPath 3.7: `Number` to cyfry z opcjonalną kropką; 4.4: napis, który nie jest taką liczbą, daje NaN | przyjmuje wykładnik: `1e3` w wyrażeniu i `number('1e3')` dają 1000 | `1e3` to błąd składni, `number('1e3')` to NaN |
| `lone-minus` | 1 | XPath 4.4: napis bez cyfr daje NaN | `number('-')` daje 0 | NaN |
| `operator-name` | 4 | XPath 3.7: najdłuższy token, więc `div2` to jedna nazwa, a nazwa po liczbie albo po `]` nie jest operatorem | `4div2`, `4 div2`, `4 mod2` liczy jak `4 div 2` | błąd składni |
| `qname-whitespace` | 1 | XML Names: w `QName` nie ma odstępów | `/nums/p :v` czyta jak `p:v` | błąd składni |
| `following-of-attribute` | 4 | XPath 2.2: oś `following` to węzły po węźle kontekstu w kolejności dokumentu bez jego potomków; atrybut i węzeł przestrzeni nazw stoją przed dziećmi swojego elementu | dla atrybutu liczy jak dla jego elementu (pomija dzieci elementu); dla węzła przestrzeni nazw daje zbiór pusty | dzieci elementu należą do osi |
| `undeclared-default-namespace` | 2 | XPath 5.4: element ma węzeł przestrzeni nazw dla każdej przestrzeni w zasięgu; `xmlns=""` niczego nie wiąże | element z `xmlns=""` dostaje węzeł o pustym prefiksie i pustym URI | bez takiego węzła |
| `id-whitespace` | 1 | XPath 4.1: argument `id()` to lista identyfikatorów rozdzielonych białymi znakami | `id(' a   c ')` z odstępem na początku gubi pierwszy identyfikator | oba elementy |
| `id-order` | 2 | XPath 2.4: predykat wyrażenia filtrującego liczy pozycję w kolejności dokumentu | `id('c a')[1]` liczy w kolejności identyfikatorów | w kolejności dokumentu |

## Skutki

- goxsltgo dziedziczy te zachowania; jego ADR 0003 opisuje te z nich, które widać w wyniku arkusza (zapis liczb).
- Wyrocznia jest odtwarzalna: `go -C tools/oracle run . -repo ../..` (wymaga `xsltproc`); wersję zapisuje
  `testdata/oracle/README.md`. Inna wersja libxml2 może dać inne wyniki; wtedy różnice trafiają tutaj.
- Nowy przypadek w `cases.txt` wymaga uruchomienia narzędzia (`TestExpectedInSync` w `tools/oracle`).
- Liczba całkowita jest zapisywana dokładnie, także powyżej 2^53 (decyzja właściciela z 2026-12-07, pytanie
  otwarte nr 7): `12345678901234567890` daje `12345678901234567168`, a `1000000000000000000000000` daje
  `999999999999999983222784`, bo taką wartość ma najbliższa liczba IEEE 754. Najkrótszy jednoznaczny zapis
  dotyczy tylko części ułamkowej, jak mówi XPath 4.2.
