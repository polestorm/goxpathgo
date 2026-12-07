# Wymagania: bezpieczeństwo i zasoby

Status: przyjęte

Źródło: ADR 0001, pkt 7. Przyjęte 2026-12-07. Wartości domyślne limitów pochodzą z budżetu ok. 1 s i 64 MB na jedno obliczenie (ADR 0004); do kroków liczy się też długość tekstu.

| Id | Wymaganie |
|---|---|
| SAFE-001 | Zagnieżdżenie wyrażenia (nawiasy, predykaty, argumenty, łańcuch operatorów, liczba kroków wzorca) ogranicza `CompileOptions.MaxDepth`; przekroczenie daje `xpath-limit-expr-depth`, a nie przepełnienie stosu. |
| SAFE-002 | Praca jednego wartościowania jest liczona w krokach i ograniczona `EvalOptions.MaxSteps` (`xpath-limit-steps`); anulowanie albo termin kontekstu przerywa wartościowanie i dopasowanie wzorca w krótkim czasie (`xpath-canceled`). |
| SAFE-003 | Rozmiar zbioru węzłów ogranicza `EvalOptions.MaxNodeSet` (`xpath-limit-node-set`), długość napisu budowanego przez `concat()` `EvalOptions.MaxStringLength` (`xpath-limit-string`). |
| SAFE-004 | Dokument ma limit liczby węzłów (`xpath-limit-nodes`) i zagnieżdżenia elementów (`xpath-limit-tree-depth`) w `Parse`, `ReadDocument`, `FromTree` i `Builder`; `Parse` stosuje limity czytnika goxmlgo (głębokość, encje, rozmiary). Limitu nie da się wyłączyć: zero i wartość ujemna znaczą wartość domyślną. |
| SAFE-005 | Biblioteka nie otwiera plików ani połączeń: nie importuje pakietów wejścia i wyjścia systemu, sieci ani `unsafe`. |
| SAFE-006 | Dowolne bajty na wejściu `Parse` kończą się dokumentem albo `*xpath.Error`, bez paniki; dokument ze strumienia równa się dokumentowi z drzewa (fuzzing `FuzzParse`). |
