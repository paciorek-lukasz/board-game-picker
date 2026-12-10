# Glosariusz

Pojęcia używane w kodzie, proto i README. Nazywamy rzeczy tak samo wszędzie.

| Pojęcie | Znaczenie |
|---|---|
| **Gra** (game) | Pozycja katalogu typu `boardgame`. Dodatków nie obsługujemy, bo dane nie mają flagi „samodzielny". |
| **Półka** (shelf) | Lista gier użytkownika w serwisie `users`. Gra jest w dokładnie jednej sekcji. |
| **Posiadana gra** (owned) | Gra w sekcji `owned` półki. Źródło puli dla losowania na wieczór. |
| **Lista życzeń** (wishlist) | Gry w sekcji `wishlist`. Użytkownik je zna, więc nie są rekomendowane. |
| **Rekomendacja** (recommendation) | Gra spoza półki (ani `owned`, ani `wishlist`), którą użytkownik jeszcze nie zna, spełniająca warunki i ułożona według preferencji. |
| **Kryteria** (criteria) | Twarde warunki (liczba graczy, czas, wiek, min. `bayes_average`) delegowane do katalogu oraz miękkie preferencje (`mechanics`, `categories`) liczone w serwisie. |
| **Pula kandydatów** (candidate pool) | Do 500 gier spełniających twarde warunki, o najwyższym `bayes_average`, z których wybieramy najwyżej 10. |
| **Losowanie na wieczór** (game for tonight) | Jednostajny wybór (równe szanse) jednej posiadanej gry spełniającej warunki (gracze, czas). |
| **Podobna gra** (similar game) | Gra o podobnym zestawie `mechanics` i `categories` (Jaccard z wagami), `score` od 0 do 1. |
| **Profil upodobań** (taste profile) | Ważona oceną suma `mechanics` i `categories` z gier ocenionych przez użytkownika na ≥ `min_rating`. |
| **Powód** (reason) | Krótki, czytelny dla człowieka tekst, dlaczego gra pasuje. Losowanie i rekomendacja ich nie mają. |
| **Score** | Liczba od 0 do 1 mówiąca, jak bardzo gra jest podobna. Rekomendacja jej nie ma. |
