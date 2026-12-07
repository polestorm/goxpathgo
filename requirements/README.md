# Wymagania

Każde wymaganie ma identyfikator `PREFIKS-nnn`. Testy odwołują się do nich komentarzem `REQ: PREFIKS-nnn`;
`TestRequirementsCovered` (`xpath/project_test.go`) sprawdza pokrycie w obie strony: każde przyjęte wymaganie ma
test, każde odwołanie wskazuje istniejące wymaganie.

| Prefiks | Plik | Zakres | Status |
|---|---|---|---|
| `XP` | `xpath.md` | XPath 1.0: składnia, typy, funkcje, osie, wzorce XSLT | przyjęte |
| `MOD` | `model.md` | budowa modelu danych: `Parse`, `Builder`, `FromTree`, porządek, przestrzenie nazw | przyjęte |
| `SAFE` | `safety.md` | limity, anulowanie, brak wejścia i wyjścia | przyjęte |
| `API` | `api.md` | API, kody błędów, dokumentacja, zależności | przyjęte |

Plik ma wiersz `Status: szkic` albo `Status: przyjęte`; dotyczy tabel pod nim, do następnego takiego wiersza.
Test jest wymagany tylko dla wymagań przyjętych. Identyfikator raz przyjęty nie zmienia znaczenia; wymaganie
wycofane zostaje w pliku z dopiskiem.

Wymagania `XP-001`…`XP-008` przyszły z goxsltgo (`requirements/xpath.md` tamże, commit `c11aa99`) z tymi samymi
identyfikatorami i znaczeniem.
