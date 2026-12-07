# 0001 Zakres, API i kryteria gotowości

Status: **przyjęta** · 2026-12-07 (decyzja właściciela z 2026-12-07: „zgoda, dopisz do ADR i zakładaj repozytorium”).

## Kontekst

Decyzja właściciela z 2026-12-07: „chcę *xpath (XPath 1.0) osobno przed *xslt 0.1.0”. Model danych XPath 1.0
(scalony tekst, atrybuty i przestrzenie nazw jako węzły, porządek dokumentu) jest dziś w rodzinie zbudowany trzy
razy:

- goxsltgo `internal/tree` i `internal/xpath`: pełny XPath 1.0, ok. 2 900 wierszy, testy i fuzzer;
- goxadesgo `internal/xpath`: drugi parser i podzbiór XPath 1.0, tylko do testów (1 200 wierszy);
- goxadesgo `c14n`: własny widok modelu XPath nad `xmltree` (ADR 0008 tamże).

goxmlgo wprost wyłącza XPath ze swojego zakresu. Jego drzewo służy do edycji i zapisu bez cichej utraty
(zachowuje CDATA, osobne kawałki tekstu, nie ma numeracji), więc jest innym modelem niż ten, którego wymaga XPath.

Priorytety właściciela (2026-12-07), w tej kolejności: **bezpieczeństwo, szybkość, niezależność (własny kod),
walidowalność**; rozmiar na końcu.

## Decyzja

1. **Moduł `github.com/polestorm/goxpathgo`**, czyste Go, bez cgo. Jedyna zależność: `goxmlgo` (czytnik XML).
   Jedno źródło XPath 1.0 dla rodziny: goxsltgo przechodzi na ten moduł przed swoim v0.1.0, goxadesgo może usunąć
   swój testowy XPath (osobna decyzja tamże).

   **Dlaczego osobno, choć korzysta z goxmlgo.** Zależność mówi tylko o kierunku warstw: goxsdgo, goxadesgo
   i godocxgo też korzystają z goxmlgo i są osobnymi modułami. Powody, w kolejności priorytetów:

   - *bezpieczeństwo*: każde wydanie modułu wymaga kampanii fuzzingu; czytnik goxmlgo, przez który wchodzą
     niezaufane dane, ma się zmieniać rzadko, a XPath na początku będzie się zmieniał często. W goxmlgo każda
     zmiana XPath oznaczałaby nowe wydanie biblioteki, od której zależą projekty bez XPath;
   - *dwa modele danych*: drzewo goxmlgo jest do edycji i zapisu bez cichej utraty (CDATA, osobne kawałki
     tekstu, zmiany); model XPath jest tylko do odczytu, ze scalonym tekstem, numeracją i atrybutami jako
     węzłami. Jeden moduł z dwoma drzewami myli użytkownika i kusi, by naginać drzewo do edycji pod XPath;
     README goxmlgo wprost wyłącza XPath;
   - *szybkość*: podział nic nie kosztuje, Go łączy statycznie i wstawia funkcje także między modułami;
     goxpathgo czyta tokeny goxmlgo bezpośrednio;
   - *niezależność*: osobne wersje; API XPath może przejść kilka wersji v0.x bez ruszania goxmlgo;
   - *walidowalność*: każdy moduł ma własną miarę (goxmlgo: zestaw zgodności W3C dla XML; goxpathgo: wyrocznia
     na korpusie wyrażeń), własne wymagania, dziennik testów i porównanie z innymi konkurentami.

   Rozmiar nie jest argumentem (linker usuwa nieużywane pakiety). Koszt: jeszcze jedno repozytorium, a gdy XPath
   potrzebuje czegoś nowego od czytnika, dwa wydania po kolei. Odrzucone warianty:
   - XPath w goxmlgo (powody wyżej);
   - publiczny pakiet w goxsltgo (goxadesgo zależałby od procesora XSLT);
   - osobny moduł w repozytorium goxmlgo (reguła rodziny: jedno repozytorium na moduł; tagi zagnieżdżonych
     modułów komplikują wydania).
2. **Zakres: XPath 1.0** (rekomendacja W3C z 1999 r. z erratą) w całości: gramatyka, 27 funkcji rdzenia, 13 osi,
   model danych z §5. Do tego **wzorce XSLT 1.0** (§5.2 XSLT), bo norma XSLT definiuje je na gramatyce XPath,
   a goxsltgo nie powinien sięgać do wnętrza parsera. XPath 2.0 i wyżej poza zakresem v1.
3. **Kod przenosimy z goxsltgo** (`internal/xpath`, `internal/tree`, napisane ze specyfikacji w tym samym
   rodowodzie), razem z testami, ziarnami fuzzingu i historią w `docs/provenance.md`.
4. **Model danych to jeden konkretny typ węzła** (struktura), bez interfejsu na gorącej ścieżce; pola
   nieeksportowane, odczyt przez metody, więc wywołujący nie zepsuje niezmienników (rodzic, porządek, scalony
   tekst). Dokument jest po zbudowaniu tylko do odczytu i można go czytać z wielu wątków.
5. **Budowa modelu**:
   - `Parse` czyta wprost ze strumienia tokenów `goxmlgo/xmlreader`, bez drzewa pośredniego; numer porządku
     nadawany przy dopisywaniu węzła, bez osobnego przejścia;
   - `Builder` buduje dokument węzeł po węźle (goxsltgo buduje tak fragmenty drzewa wyniku); tylko dopisywanie na
     końcu, więc porządek zgadza się z budową;
   - `FromTree(*xmltree.Document)` dla wywołujących, którzy mają już drzewo goxmlgo (goxadesgo), z odsyłaczem
     do węzła źródłowego.
6. **API wyrażeń** (szkic):

   ```go
   doc, err := xpath.Parse(r, xpath.ParseOptions{})
   e, err := xpath.Compile("//Faktura/Fa/P_15", xpath.CompileOptions{Namespaces: ns})
   v, err := e.Evaluate(ctx, doc.Root(), xpath.EvalOptions{Variables: vars})
   ```

   Wartości: `NodeSet`, `string`, `float64`, `bool`. Zmienne i dodatkowe funkcje dostarcza wywołujący (goxsltgo
   dokłada `current()`, `document()`, `key()`, `generate-id()`); wyrażenie skompilowane raz można wartościować
   współbieżnie.

   **Fragment drzewa wyniku XSLT nie jest typem XPath.** XPath 1.0 go nie zna; goxsltgo trzyma go u siebie jako
   zbiór węzłów z jednym korzeniem z własnym oznaczeniem i sam pilnuje reguł XSLT 1.0 §11.1 (np. zakaz kroków
   ścieżki na fragmencie). Odrzucony wariant: typ rozszerzenia w goxpathgo (prościej dla goxsltgo, ale miesza
   XSLT do XPath).
7. **Bezpieczeństwo, limity włączone domyślnie**, każde z kodem błędu `xpath-limit-*`:
   - głębokość zagnieżdżenia wyrażenia przy kompilacji (parser rekurencyjny);
   - liczba kroków wartościowania i `context.Context` sprawdzany w pętlach osi i predykatów;
   - rozmiar zbioru węzłów i budowanych napisów;
   - limity czytnika goxmlgo (głębokość, liczba węzłów, encje) przy `Parse`.

   Limit można podnieść, nie można go wyłączyć. Wartości domyślne ustalamy pomiarem na korpusie (z zapasem
   wobec największego zmierzonego użycia) i zapisujemy w osobnym ADR.

   Zero wejścia i wyjścia: moduł nie otwiera plików ani sieci; inne dokumenty tylko przez funkcję wywołującego.
8. **Błędy po angielsku ze stałym kodem** (`xpath-syntax`, `xpath-unknown-function`, …, katalog w `docs/errors.md`),
   z pozycją w wyrażeniu; błąd czytnika opakowany (`Unwrap`), nie przepisany.
9. **Walidowalność**:
   - testy z odsyłaczami do sekcji rekomendacji, test pokrycia wymagań (`requirements/`);
   - wyrocznia: libxml2 jako czarna skrzynka (`xsltproc` z arkuszem-nakładką), korpus wyrażeń i dokumentów
     w `testdata/` z zapisanymi wynikami i narzędziem `tools/oracle`; zbiory węzłów porównywane jako ścieżki
     węzłów, liczby z uwzględnieniem różnic opisanych w goxsltgo ADR 0003; tam, gdzie libxml2 odbiega od
     rekomendacji, goxpathgo trzyma się rekomendacji, a każdą różnicę zapisuje ADR z testem;
   - testy zgodności spoza projektu, jeśli licencja pozwala (zestaw OASIS/NIST dla XSLT 1.0 zawiera wyrażenia
     XPath; licencja do sprawdzenia);
   - fuzzing parsera, wartościowania i budowy modelu według reguły rodziny.
10. **Szybkość**: benchmarki budowy modelu, kompilacji i wartościowania na korpusie z datowanymi wynikami
    w `docs/testing.md`; zmiana na gorącej ścieżce z porównaniem przed/po (`benchstat`).

## Kryteria gotowości v0.1.0

| Kryterium | ROADIE |
|-----------|--------|
| goxsltgo na goxpathgo przechodzi wszystkie swoje testy, w tym korpus CRD w trzech warstwach | R, D |
| wynik równy wyroczni libxml2 na korpusie wyrażeń (różnice tylko udokumentowane, ADR) | R, D |
| limity z pkt 7 z testami złośliwych wyrażeń i dokumentów | E |
| fuzzing parsera, wartościowania i budowy modelu poza Makiem właściciela, wpis w `docs/test-log.md` | R |
| zero cgo, zależność tylko od goxmlgo, test importów | I |
| README z tabelą porównania z innymi bibliotekami XPath w czystym Go, metodologią i surowymi wynikami (blokuje v0.1.0, reguła rodziny) | O |
| dokumentacja publicznego API po angielsku, przykład `Example` | O, A |

## Skutki

- goxsltgo v0.1.0 czeka na goxpathgo v0.1.0; kampania fuzzingu goxsltgo na `d25f936` przestaje być kampanią
  wydania (jej wyniki nadal liczą się jako testy przenoszonego kodu).
- Budowa ze strumienia przyspiesza także goxsltgo: arkusze i dokumenty wejściowe wczytuje ta sama droga.
- Konkurenci w czystym Go (np. `antchfx/xpath`) trafiają na listę implementacji, których nie czytamy.
