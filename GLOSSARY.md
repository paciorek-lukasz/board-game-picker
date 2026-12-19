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
| **Pula kandydatów** (candidate pool) | Do 250 gier spełniających twarde warunki, o najwyższym `bayes_average`, z których wybieramy najwyżej 10. |
| **Losowanie na wieczór** (game for tonight) | Jednostajny wybór (równe szanse) jednej posiadanej gry spełniającej warunki (gracze, czas). |
| **Podobna gra** (similar game) | Gra o podobnym zestawie `mechanics` i `categories`: im większa część cech obu gier jest wspólna (Jaccard), tym podobniejsza. |
| **Lubiana gra** (liked game) | Gra z półki oceniona przez użytkownika na ≥ `min_rating` (domyślnie 7). `GetBasedOnRatings` szuka gier podobnych do lubianych. |
| **Powód** (reason) | Krótki, czytelny dla człowieka tekst, dlaczego gra pasuje. Losowanie i rekomendacja ich nie mają. |
| **Indeks gier** (game index) | Zwarta kopia gier bazowych katalogu w `recommendgame`: dla każdej tylko `id`, `bayes_average` i cechy jako bity. Służy do porównywania gier bez pytania katalogu o każdą. Odświeżany po `RECOMMEND_INDEX_TTL`. |
| **Profil gry** (profile) | Wpis indeksu: `id`, `bayes_average`, liczba cech i cechy jako bity według słownika cech. |
| **Poświadczenia** (credentials) | To, czym użytkownik się loguje: `username`, hash hasła i rola. Należą do `auth`, nie do `users`. |
| **Konto bez poświadczeń** (orphaned account) | Użytkownik, który jest w `users`, a nie ma poświadczeń w `auth`. Ponowny `Register` je dopisuje. |
| **Access token** | Podpisany token (JWT), ważny 15 min, mówi kim jest użytkownik i jaką ma rolę. |
| **Refresh token** | Jednorazowy token, za który `auth` wydaje nową parę tokenów. |
| **Sesja** (session) | Łańcuch refresh tokenów od jednego logowania, najwyżej 30 dni. `Logout` i ponowne użycie zużytego tokenu kasują ją całą. |
| **Gateway** | Jedyne publiczne wejście do aplikacji. Sprawdza, kim jest wołający i co mu wolno; pozostałe serwisy mu ufają. |
| **Gość** (guest) | Ktoś niezalogowany. Może tylko przeglądać gry. |
| **Konto demo** (demo account) | Jedno z kont `demo.collector`, `demo.casual`, `demo.newbie`, współdzielone przez odwiedzających wdrożenie demo. Frontend ma dla nich przyciski logowania tylko w buildzie z `VITE_DEMO_PASSWORD`. |
| **Odtworzenie sesji** (session restore) | Pierwsze wywołanie frontendu po załadowaniu strony: `POST /v1/auth/refresh` z ciasteczka, bo access token żyje tylko w pamięci karty. |
| **Fallback SPA** | Zwrócenie `index.html` dla nieznanego adresu, żeby odświeżenie strony pod `/games/42` nie dawało 404. `/v1/*` idzie do gatewaya. |
