# Pytania otwarte

1. **Krok ścieżki z fragmentu drzewa wyniku.** ADR 0001 pkt 6 trzyma fragment w goxsltgo jako zbiór z jednym
   korzeniem i odrzuca typ rozszerzenia w goxpathgo. Wtedy `$rtf/x` wewnątrz wyrażenia działa (jak
   `exsl:node-set`), a goxsltgo nie ma jak zgłosić błędu wymaganego przez XSLT 1.0 §11.1. Warianty:
   (a) zostawić: goxsltgo jest łagodniejszy niż rekomendacja, zapisać to w jego ADR 0003;
   (b) znacznik dokumentu w `BuildOptions` („z węzłów tego dokumentu nie wolno robić kroku ani predykatu”),
   bez typów XSLT w API, błąd `xpath-not-node-set`;
   (c) wrócić do typu rozszerzenia (XPath 1.0 §1 dopuszcza zmienne „dodatkowych typów”), wbrew ADR 0001.
   *(2026-12-07, właściciel: wariant b. Zrobione: `BuildOptions.Opaque`, ADR 0002 pkt 12. Zamknięte.)*
2. **Wartości domyślne limitów** z pomiaru na korpusie (ADR 0001 pkt 7, ADR 0002 pkt 9): jaki korpus wyrażeń
   i dokumentów, jaki zapas.
   *(2026-12-07, właściciel: z budżetu zasobów, 1 s i 64 MB, korpus jako sprawdzian. Zrobione: ADR 0004. Zamknięte.)*
3. **`xsl:strip-space`** w goxsltgo (dziś nieobsługiwane) będzie wymagać pomijania węzłów białych znaków przy
   budowie: opcja `Parse` z funkcją decydującą po elemencie rodzica, czy filtr tokenów po stronie goxsltgo
   przez `ReadDocument`?
4. **Identyfikatory w `Builder`**: dokument zbudowany nie ma identyfikatorów dla `id()` (także po `Copy`). Czy
   goxsltgo albo goxadesgo tego potrzebują?
5. **Zestaw testów zgodności spoza projektu** (OASIS/NIST dla XSLT 1.0 zawiera wyrażenia XPath): licencja do
   sprawdzenia (ADR 0001 pkt 9).
6. **Limit długości tekstu wyrażenia**: tokenizacja jest liniowa, a pamięć rośnie z długością wyrażenia; dziś bez
   limitu (wyrażenie daje wywołujący). Czy dodać?
7. **Zapis liczby całkowitej większej niż 2^53** (XPath 4.2: „in decimal form as a Number with no decimal point”):
   dziś najkrótszy zapis, który jednoznacznie wskazuje liczbę IEEE 754, dopełniony zerami
   (`12345678901234567890` → `12345678901234567000`), tak jak dla części ułamkowej. Dokładne rozwinięcie wartości
   dałoby `12345678901234567168`. `xsltproc` pisze `1.23456789012346e+19` (ADR 0003, `number-format`).
   *(2026-12-07, właściciel: dokładna wartość. Zrobione w `NumberToString`; ADR 0003. Zamknięte.)*
8. **Szybkość czytania dokumentu.** W porównaniu z 2026-12-07 (`docs/results/compare.md`) `xpath.Parse` czyta
   dokument 682 kB w 8,0 ms, a `lestrrat-go/helium` w 4,2 ms. Czy to koszt czytnika goxmlgo, czy budowy modelu,
   i czy poprawiać przed v0.1.0?
