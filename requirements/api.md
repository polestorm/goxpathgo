# Wymagania: API i błędy

Status: przyjęte

Źródło: ADR 0001, pkt 6 i 8. Przyjęte 2026-12-07.

| Id | Wymaganie |
|---|---|
| API-001 | Każde wymaganie przyjęte ma test (`TestRequirementsCovered`). |
| API-002 | Błędy biblioteki to `*Error` ze stałym kodem `xpath-*` z `docs/errors.md`; test sprawdza, że każda stała `Code*` jest w katalogu i odwrotnie. Komunikaty po angielsku nie są częścią kontraktu. |
| API-003 | Moduł buduje się z `CGO_ENABLED=0`; jedyna zależność to `goxmlgo`; `go.mod` ma `go 1.26`. |
| API-004 | Każdy eksportowany identyfikator ma komentarz dokumentacyjny po angielsku; główna droga użycia ma `Example`. |
| API-005 | Funkcje dodatkowe (`CompileOptions.Functions`) i zmienne (`EvalOptions.Variables`) dostarcza wywołujący; funkcja widzi kontekst wartościowania i stan wywołującego; funkcja bez przestrzeni nazw nie zastępuje funkcji rdzenia; błąd funkcji i zmiennej jest opakowany (`xpath-function`, `xpath-variable`), wartość spoza czterech typów daje `xpath-value`. |
| API-006 | Skompilowane wyrażenie i wzorzec można wartościować współbieżnie. |
| API-007 | `ToString`, `ToNumber`, `ToBool`, `NumberToString`, `StringToNumber` i `Round` liczą to samo co funkcje rdzenia `string()`, `number()`, `boolean()` i `round()`. |
