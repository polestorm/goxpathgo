# Wymagania: budowa modelu danych

Status: przyjęte

Źródło: ADR 0001, pkt 4–5. Przyjęte 2026-12-07.

| Id | Wymaganie |
|---|---|
| MOD-001 | `Parse` i `ReadDocument` budują model wprost z tokenów `goxmlgo/xmlreader`, bez drzewa pośredniego; numer porządku dokumentu powstaje przy dopisaniu węzła. Wynik jest równy modelowi zbudowanemu przez `FromTree` z tego samego dokumentu (węzły, numery, miejsca w źródle). Błąd czytnika jest opakowany w `xpath-document` i dostępny przez `errors.As`. |
| MOD-002 | `Builder` buduje dokument węzeł po węźle, tylko dopisując na końcu: tekst w kawałkach staje się jednym węzłem, pusty tekst nie tworzy węzła, atrybut o tej samej nazwie zastępuje poprzedni, atrybut i deklaracja przestrzeni nazw po dzieciach albo poza elementem dają `xpath-build` bez zepsucia budowy; `Copy` kopiuje węzeł z innego dokumentu razem z przestrzeniami nazw w zasięgu. |
| MOD-003 | `FromTree` buduje model z drzewa `goxmlgo/xmltree`; każdy węzeł prowadzi do węzła źródłowego (`Node.Source`): tekst scalony do pierwszego kawałka, atrybut do swojego elementu. |
| MOD-004 | Węzeł ma pola nieeksportowane; metody zwracające wycinki dają kopie, więc wywołujący nie zmieni dokumentu. Gotowy dokument można czytać z wielu gorutyn. |
| MOD-005 | `Before`, `Same` i `SortUnique` realizują porządek dokumentu, także dla węzłów przestrzeni nazw tworzonych na żądanie; węzły różnych dokumentów porządkuje `Sequence`, a przy równym kolejność utworzenia dokumentów. |
| MOD-006 | `LookupNamespace` i `InScopeNamespaces` dają przestrzenie nazw w zasięgu elementu (z prefiksem `xml`, bez przestrzeni domyślnej odwiązanej przez `xmlns=""`); `*Node` jest `NamespaceResolver` dla kompilacji wyrażeń zapisanych w dokumencie. |
| MOD-008 | Dokument zbudowany z `BuildOptions.Opaque` (fragment drzewa wyniku XSLT 1.0 §11.1) działa w wyrażeniu jako całość (napis, liczba, wartość logiczna, porównanie), ale krok ścieżki, predykat, unia i funkcje wymagające zbioru węzłów dają `xpath-not-node-set`. |
| MOD-007 | Identyfikatory dla `id()` i `ElementByID`: atrybuty typu ID z DTD, `xml:id` i nazwy z `ParseOptions.IDAttributes`; przy powtórzeniu wygrywa pierwszy element. |
