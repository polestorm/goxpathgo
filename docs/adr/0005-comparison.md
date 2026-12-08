# 0005 Porównanie z bibliotekami XPath 1.0 w czystym Go

Status: **proponowana** · 2026-12-07 (wykonanie kroku 5 planu i kryterium z ADR 0001: „README z tabelą porównania
z innymi bibliotekami XPath w czystym Go, metodologią i surowymi wynikami”). Do potwierdzenia przez właściciela:
dobór kandydatów i sposób liczenia zgodności.

## Decyzja

1. **Kandydaci**: biblioteki XPath 1.0 w czystym Go wydane jako moduły: `antchfx/xpath` (z `xmlquery`),
   `ChrisTrenkamp/goxpath`, `santhosh-tekuri/xpath` (z `dom`), `lestrrat-go/helium` (pakiet `xpath1`),
   `go-nokogiri/nokogiri`. Nie mierzymy bibliotek XPath 2.0 i nowszych (`speedata/goxpath`, `knroy/go-xml`), bo
   ten sam zapis ma tam z założenia inny wynik, ani nakładek cgo na libxml2.
2. **Trzy pomiary** jednym narzędziem `tools/compare` (osobny moduł, `go 1.26.11`, bo wymaga tego helium):
   - **zgodność wyników** na korpusie wyroczni (`testdata/oracle`, 1564 przypadki). Wzorcem jest `xsltproc`;
     w 78 przypadkach, w których `xsltproc` odchodzi od rekomendacji (ADR 0003), wzorcem jest odpowiedź
     rekomendacji. Obie grupy liczymy osobno, żeby główna liczba (1486 przypadków) nie zależała od naszego
     czytania normy;
   - **szybkość**: dokument i 16 wyrażeń z `BenchmarkEvaluate`; czytanie dokumentu, kompilacja, wartościowanie;
     mediana z 20 przebiegów branych na przemian; czas liczy się do rankingu tylko przy tym samym wyniku;
   - **rozmiar**: ten sam mały program dla każdej biblioteki, minus program bazowy.
3. **Uczciwość wobec kandydatów**: każdy dostaje ustawienia, przy których wypada najlepiej, o ile opisuje je jego
   dokumentacja (helium: scalanie CDATA i rozwijanie encji; antchfx: panika z komunikatem liczona jako błąd,
   iterator w pomiarze czasu bez kopiowania węzłów). Wszystko, co nie jest „equal”, wypisuje
   `compare-differences.tsv`.
4. **README mówi wprost o stronniczości korpusu**: korpus powstał w tym projekcie i goxpathgo był na nim
   rozwijany, więc jego komplet jest z konstrukcji; wyrażenia szybkości to te, na których go strojono.
5. **README mówi, gdzie przegrywamy**: czytanie dokumentu (helium jest ok. 2 razy szybszy), rozmiar (nokogiri
   i santhosh-tekuri dodają mniej do programu), czas kompilacji na równi z dwiema bibliotekami.
6. Odstępstwo „README bez tabeli porównania do czasu pomiaru” (`CLAUDE.md` projektu) wygasa.

## Wynik z 2026-12-07 (commit biblioteki `842f29c`, Apple M4)

Pełne dane: `docs/results/compare.md`.

| Biblioteka | Zgodne z 1486 | Zgodne z normą z 78 | Paniki | Wartościowanie (średnia geom.) | Czytanie dokumentu | Dodaje do programu |
|---|---:|---:|---:|---:|---:|---:|
| goxpathgo | 1486 | 78 | 0 | 268 µs | 8,00 ms | 421 kB |
| lestrrat-go/helium | 1473 | 40 | 0 | 1,23 ms | 4,20 ms | 2252 kB |
| santhosh-tekuri/xpath | 1396 | 46 | 48 | 5,79 ms | 11,4 ms | 394 kB |
| go-nokogiri/nokogiri | 1310 | 48 | 0 | 3,15 ms | 11,0 ms | 255 kB |
| ChrisTrenkamp/goxpath | 1156 | 35 | 46 | 6,63 ms | 25,5 ms | 1528 kB |
| antchfx/xpath | 1146 | 48 | 17 | 965 µs | 12,9 ms | 3245 kB |

## Skutki i pytania

- Lista implementacji, których nie czytamy (`docs/provenance.md`), dostaje `santhosh-tekuri/xpath`, `dom`
  i `lestrrat-go/helium`.
- Czytanie dokumentu jest wolniejsze niż w helium: do zbadania przed v0.1.0 albo po nim (pytanie otwarte nr 8).
- Korpus neutralny (np. zestaw OASIS/NIST, pytanie otwarte nr 5) dałby liczbę zgodności wolną od naszej
  stronniczości.
