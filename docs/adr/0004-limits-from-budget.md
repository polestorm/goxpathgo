# 0004 Wartości domyślne limitów z budżetu czasu i pamięci

Status: **przyjęta** · 2026-12-07 (decyzja właściciela z 2026-12-07: wariant „z budżetu zasobów, korpus jako
sprawdzian”, budżet 1 s i 64 MB na jedno obliczenie; wybór szczegółów zostawiony wykonawcy). Zastępuje ADR 0002
pkt 9 w części o wartościach tymczasowych i zamyka pytanie otwarte nr 2.

## Decyzja

1. **Budżet jednego obliczenia** (`Evaluate`, `Matches`) na sprzęcie odniesienia (Apple M4): najwyżej ok. 1 s
   procesora i ok. 64 MB żywej pamięci przy wartościach domyślnych. Limit ma chronić przed wrogim wyrażeniem
   i dokumentem; nie opisuje naszego małego korpusu.
2. **Krok obejmuje też tekst**: każde 8 bajtów napisu, który wyrażenie czyta albo buduje (wartość tekstowa węzła,
   argument funkcji napisowej, napis porównywany albo zamieniany na liczbę), liczy się jako jeden krok. Bez tego
   czas kroku rósł z długością tekstu w dokumencie: przed zmianą `normalize-space(/)` i `translate(/, …)`
   w predykacie kosztowały 4–5 µs na krok (dokument z 5 kB tekstu w elemencie), po zmianie ok. 30 ns.
3. **Wartości domyślne:**

   | Limit | Wartość | Skąd |
   |---|---|---|
   | kroki obliczenia (`MaxSteps`) | 20 000 000 (było 10 000 000) | najdroższy trwały krok w pomiarze to ok. 45 ns, więc 20 mln kroków to najwyżej ok. 0,9 s; typowy krok kosztuje 5–15 ns (0,1–0,3 s) |
   | zbiór węzłów (`MaxNodeSet`) | 1 000 000 (bez zmiany) | 8 MB na zbiór; obliczenie trzyma zwykle kilka zbiorów naraz (wejście kroku, wynik, kopia do sortowania), czyli 30–60 MB |
   | napis z `concat()` (`MaxStringLength`) | 16 MiB (bez zmiany) | argumenty i wynik razem do ok. 48 MB |
   | zagnieżdżenie wyrażenia (`MaxDepth`) | 256 (bez zmiany) | chroni stos parsera i interpretera; kompilacja i tak jest liniowa |
   | węzły dokumentu (`MaxNodes`) | 2 000 000 (bez zmiany) | poza budżetem obliczenia: dokument daje wywołujący. Pomiar: ok. 190–230 bajtów pamięci na węzeł plus tekst, czyli ok. 400 MB przy 2 mln węzłów (plik XML rzędu 20 MB); ta sama wartość co `xmltree.DefaultMaxNodes` w goxmlgo |
   | zagnieżdżenie elementów | 512 (bez zmiany) | wartość czytnika goxmlgo |

4. Przy okazji: porównanie liczbowe zbiorów (`<`, `>`) zamienia każdą wartość na liczbę raz, a nie przy każdej
   parze; `translate()` używa tablicy dla znaków ASCII.

## Pomiar

`TestLimitBudget` (`xpath/budget_test.go`, uruchamiany ręcznie: `GOXPATHGO_BUDGET=1 go test -run TestLimitBudget -v
./xpath`), 2026-12-07, Apple M4 na zasilaczu, Go 1.26.6. 47 wyrażeń dobranych tak, żeby krok był jak najdroższy
(zagnieżdżone `//*`, porównania zbiorów, funkcje napisowe na całym dokumencie, osie `following`, `preceding`,
`ancestor`, węzły przestrzeni nazw), na trzech dokumentach: szerokim (5000 pozycji, 65 003 węzły), głębokim
(500 zagnieżdżonych elementów) i z długim tekstem (200 elementów po 5 kB). Każde wyrażenie biegnie bez limitów
najwyżej 2 s; test wypisuje liczbę kroków, czas i przydzieloną pamięć na krok.

| Co | Wynik |
|---|---|
| typowy krok (ścieżki, predykaty, porównania) | 4–15 ns |
| najdroższy krok przy ponad milionie kroków | 43 ns (`//*/descendant-or-self::node()/ancestor-or-self::node()`), 32 ns (`normalize-space(/)` na długim tekście), 29 ns (`translate`) |
| pamięć przydzielana na krok (suma, nie szczyt) | zwykle 5–50 bajtów, najwyżej ok. 180 bajtów (`normalize-space(/)`) |
| pamięć dokumentu | 189 bajtów na węzeł (szeroki), 230 (głęboki), plus tekst |

Wyrażenia z kilkoma tysiącami kroków pokazują do 120 ns na krok; to stały koszt wywołania, bez znaczenia dla limitu.

## Czego limity nie obejmują

- **Suma żywych zbiorów węzłów.** Limit dotyczy jednego zbioru. Wyrażenie z wieloma poziomami zagnieżdżonych
  predykatów na dokumencie bliskim limitu węzłów może trzymać po jednym dużym zbiorze na poziom, czyli więcej niż
  64 MB. Wymaga to jednocześnie bardzo dużego dokumentu i wrogiego wyrażenia; limit kroków kończy takie
  obliczenie po ok. 1 s. Licznik sumy zbiorów to osobna praca, jeśli okaże się potrzebny.
- **Sprzęt wolniejszy niż odniesienie**: czas rośnie proporcjonalnie; wywołujący ma `context.Context` z terminem.
- Korpus wyroczni (1564 wyrażenia) i arkusze CRD w goxsltgo mieszczą się w limitach z dużym zapasem (wszystkie
  testy przechodzą przy wartościach domyślnych).
