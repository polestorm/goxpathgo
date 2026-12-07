# 0002 Publiczne API po przeniesieniu i tymczasowe limity

Status: **przyjęta** · 2026-12-07 (decyzja właściciela z 2026-12-07 po przeglądzie API: „1b, ADR 0002 przyjęta, commituj”).

## Kontekst

ADR 0001 podaje szkic API i zasady (jeden typ węzła z ukrytymi polami, `Parse` ze strumienia, `Builder`,
`FromTree`, limity włączone domyślnie, kody `xpath-*`). Przeniesienie kodu z goxsltgo wymagało rozstrzygnięć,
których szkic nie zawiera. Zapisujemy je tutaj, żeby przegląd API miał jeden dokument.

## Decyzje

1. **Jeden pakiet `github.com/polestorm/goxpathgo/xpath`** (kod w podkatalogu, jak `xslt` w goxsltgo): model
   danych i wyrażenia razem, bo węzeł jest na gorącej ścieżce wartościowania.
2. **Odczyt węzła**: `Kind`, `Space`, `Local`, `Prefix`, `QName`, `Value`, `StringValue`, `Parent`, `Document`,
   dzieci przez `NumChildren`/`Child(i)`/`FirstChild`/`LastChild`/`NextSibling`/`PrevSibling`, atrybuty przez
   `NumAttrs`/`AttrAt(i)`/`Attr(space, local)`. `Children()`, `Attrs()`, `DeclaredNamespaces()`
   i `InScopeNamespaces()` zwracają kopie: wycinek wewnętrzny pozwoliłby podmienić dziecko.
3. **Kolejność dokumentów**: `Sequence` nadaje wywołujący (jak dziś goxsltgo); przy równym `Sequence` rozstrzyga
   licznik utworzonych dokumentów, więc porządek jest zawsze zupełny.
4. **`Builder`**: `StartElement`, `EndElement`, `Attribute` (zastępuje atrybut o tej samej nazwie), `Namespace`,
   `Text`, `Comment`, `ProcInst`, `Copy` (głęboka kopia węzła z dowolnego dokumentu), `Current`, `Document`.
   Reguły drzewa wyniku XSLT (atrybut po dzieciach) zgłasza jako `xpath-build`; goxsltgo zamienia to na swój
   `xslt-result-tree`. Limitu rozmiaru całego wyniku (wiele fragmentów) pilnuje goxsltgo; `Document.NumNodes`
   daje mu liczbę węzłów.
5. **Kontekst statyczny**: `CompileOptions{Namespaces, Functions, MaxDepth}`. `Namespaces` to interfejs
   `NamespaceResolver` z jedną metodą `LookupNamespace`; spełnia go mapa `Namespaces`, `*Node` (element arkusza
   w goxsltgo) i typy goxmlgo. Funkcje po nazwie rozszerzonej `Name{Space, Local}`.
6. **Kontekst wartościowania**: `Evaluate(ctx, node, EvalOptions{Variables, Position, Size, limity})`. Funkcja
   wywołującego dostaje `*Context` (`Node`, `Position`, `Size`, `Variables`, `Context`); swój stan bierze
   z `Context.Variables()` przez asercję typu, tak jak dziś goxsltgo z `Env`. Bez osobnego pola na stan.
7. **Wartości**: tylko `NodeSet`, `string`, `float64`, `bool`. Inna wartość ze zmiennej albo funkcji to
   `xpath-value`. Fragment drzewa wyniku to po stronie goxsltgo `NodeSet` z jednym korzeniem (ADR 0001 pkt 6).
8. **Każdy błąd to `*Error`**: błąd funkcji (`xpath-function`), zmiennej (`xpath-variable`), czytnika
   (`xpath-document`) i kontekstu (`xpath-canceled`) jest opakowany z `Unwrap`.
9. **Limity** (ADR 0001 pkt 7), zero i wartość ujemna znaczą wartość domyślną:

   | Limit | Pole | Tymczasowa wartość domyślna | Kod |
   |---|---|---|---|
   | zagnieżdżenie wyrażenia, kroki wzorca | `CompileOptions.MaxDepth` | 256 | `xpath-limit-expr-depth` |
   | kroki wartościowania | `EvalOptions.MaxSteps` | 10 000 000 | `xpath-limit-steps` |
   | rozmiar zbioru węzłów | `EvalOptions.MaxNodeSet` | 1 000 000 | `xpath-limit-node-set` |
   | napis z `concat()` | `EvalOptions.MaxStringLength` | 16 MiB | `xpath-limit-string` |
   | węzły dokumentu | `ParseOptions.MaxNodes`, `BuildOptions.MaxNodes` | 2 000 000 | `xpath-limit-nodes` |
   | zagnieżdżenie elementów | `ParseOptions.MaxDepth`, `BuildOptions.MaxDepth` | 512 | `xpath-limit-tree-depth` |
   | czytnik XML | `ParseOptions.Reader` | wartości goxmlgo | `xpath-document` (opakowany) |

   *(2026-12-07: wartości i ich uzasadnienie zastępuje ADR 0004; kroki 20 000 000.)*
   **Wartości są tymczasowe i celowo niewysokie** (decyzja właściciela z 2026-12-07: „ustaw nie za duże wartości graniczne, lub później zmierz na korpusie”): nie pochodzą z pomiaru. Węzły dokumentu, głębokość i napis mają wartości goxmlgo (`xmltree.DefaultMaxNodes`, głębokość czytnika 512, token tekstu 16 MiB). ADR 0001 wymaga ustalenia ich pomiarem na korpusie;
   ten ADR zostanie wtedy zastąpiony. Krok to: węzeł odwiedzony na osi, predykat zastosowany do węzła,
   wywołanie funkcji, porównanie pary węzłów, węzeł odwiedzony przy liczeniu wartości tekstowej. Kontekst jest
   sprawdzany co 4096 kroków. Budżet kroków dotyczy jednego wywołania `Evaluate` albo `Matches`.
10. **`//T` bez predykatu kompiluje się do `descendant::T`** (ten sam zbiór, bez zbioru pośredniego ze
    wszystkimi węzłami). Nie dotyczy ścieżki na wierzchu wzorca.
11. **Dwie zmiany wyniku wobec kodu z goxsltgo** (`round()` tuż poniżej połówki, `number()` dla bardzo długich
    ciągów cyfr): opis w `docs/provenance.md`.

12. **Dokument nieprzejrzysty (`BuildOptions.Opaque`)** dla fragmentu drzewa wyniku (decyzja właściciela
    z 2026-12-07, wariant b). Fragment jako zwykły `NodeSet` pozwalałby na krok ścieżki z fragmentu (`$rtf/x`),
    czego XSLT 1.0 §11.1 zabrania, a wywołujący nie widzi wnętrza wartościowania. goxsltgo buduje więc fragment
    z `Opaque: true` i podaje go jako `NodeSet` z jednym korzeniem; goxpathgo traktuje zbiór z węzłami takiego
    dokumentu jako całość (napis, liczba, wartość logiczna, porównanie), a tam, gdzie wymagany jest zbiór węzłów
    (krok ścieżki, predykat, unia, `count()`, `sum()`, `name()` i pokrewne), zgłasza `xpath-not-node-set`, jak
    dotąd goxsltgo. API nie zna typów XSLT; `Document.Opaque()` pozwala wywołującemu rozpoznać fragment.
    Odrzucone: (a) zostawić łagodniej niż rekomendacja; (c) typ rozszerzenia wartości (odrzucony już w ADR 0001).

## Skutki

- goxsltgo przechodzi na moduł osobnym zadaniem: `tree.Node` → `*xpath.Node` z metodami, własny `builder` →
  `xpath.Builder`, `xpath.Static` → `CompileOptions`, `Eval` → `Evaluate`.
- Zmiana wartości domyślnej limitu po pomiarze nie zmienia API.
