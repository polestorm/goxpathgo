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
   *(2026-12-08, właściciel: zbadać przed v0.1.0. Zbadane, `docs/testing.md`, „Skąd bierze się czas czytania
   dokumentu”: ok. 5,3 ms z 8,0 ms to czytnik goxmlgo, ok. 2,7 ms budowa modelu. Sam czytnik jest wolniejszy niż
   całe czytanie w helium, więc różnicy nie da się zamknąć w tym repozytorium. Do decyzji zostaje pytanie 9.)*
9. **Przyspieszenie czytnika goxmlgo.** Profil czytnika na dokumencie z porównania jest płaski (znacznik
   otwierający ok. 40% czasu, w tym rozwiązywanie nazw i przestrzeni ok. 13% i tablica nazw ok. 12%; koniec
   znacznika, tekst i dopełnianie bufora po 10–14%), więc nie ma jednej taniej poprawki. Czy podjąć tę pracę
   w goxmlgo (osobne repozytorium, własne wydanie i fuzzing) przed v0.1.0 goxpathgo, czy wydać v0.1.0 z tą
   słabością opisaną w README i wrócić do niej później?
   *(2026-12-08, właściciel: plan na kolejną wersję. v0.1.0 wychodzi bez tej zmiany; plan w `docs/roadmap.md`,
   „Po v0.1.0: szybsze czytanie dokumentu”. Zamknięte.)*
