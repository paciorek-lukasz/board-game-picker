# Sample data builder

Makes `fixtures/games_fixture.json` from real data of BoardGameGeek (BGG), and moves the shelves of
`fixtures/users_fixture.json` to those games. Only the standard library; own Go module.

## What is real and what is not

| Field | Source |
|---|---|
| name, year, rank, users rated, average, Bayes average, rankings in categories (`subranks`) | the ranking dump `boardgames_ranks.csv` of BGG (**needs a BGG account to download**) |
| players, playing time, minimum age, categories, mechanics, expansions, owned | `details.csv` of the [TidyTuesday 2022-01-25 dataset](https://github.com/rfordatascience/tidytuesday/tree/master/data/2022/2022-01-25) (public, from early 2022) |
| description | **generated** from the attributes (`Brass: Birmingham is a board game from 2018 featuring hand management, income and loans. Ideal for 2-4 players, playing time approx. 60-120 minutes.`); the descriptions of BGG are not copied |
| standard deviation and median of the ratings | in no source, so `0` (unknown) |

What BGG does not know (0 players, 0 minutes, no year) is stored as no value. A game has as many
categories and mechanics as BGG lists, possibly none, and its expansions as they are listed, each once (one game has
over 500).

The games are the **2000 best ranked base games that have attributes**: expansions, games that are not
ranked and games with the name of a better ranked one are skipped. The dataset is from January 2022, so
games published later (such as SETI or Heat) are not in the catalog. The ids are the places in that
ranking, from 1.

**Terms of use:** the data comes from BGG and from a public dataset made from it. Read the terms of BGG
before the repository is made public; this tool and the output are meant for a non-commercial portfolio
demo. The two input files are not in the repository.

## Use

`-count` defaults to 2000 and `-seed` to 1.

```sh
go build -o /tmp/build ./fixtures/build        # from the repository root
RANKING=~/tmp/boardgames_ranks.csv
DETAILS=~/tmp/details.csv                       # raw.githubusercontent.com/rfordatascience/tidytuesday/master/data/2022/2022-01-25/details.csv

/tmp/build games -ranking $RANKING -details $DETAILS -count 2000 \
  -out fixtures/games_fixture.json -dictionary-out /tmp/dictionary.sql
```

`-dictionary-out` writes the `insert` statements for the dictionaries of the catalog (categories and
mechanics the games use). They are in migration `000004` of the catalog; after a change of the games,
a new migration has to bring the dictionaries in step (`fixtures/seed` tests fail until it does).

The shelves of the sample users were made for an earlier set of games, and moved once:

```sh
/tmp/build shelves -ranking $RANKING -details $DETAILS -count 2000 \
  -previous-games <the earlier games_fixture.json, from git history> \
  -users fixtures/users_fixture.json -out fixtures/users_fixture.json -seed 1
```

An item of a game that is still in the catalog gets its new id. An item of a game that is not gets another
game chosen at random (the same `-seed` gives the same choice) that is not on the shelf yet, and keeps its
section, rating, notes and date. So every shelf keeps its size and the demo accounts keep what they are there
for (`demo.collector` owns at least 15 games rated 7 or more, `demo.casual` likes exactly 2 games, `demo.newbie` has no shelf).

## Tests

`go test ./...` here tests the tool on small samples. The finished files are checked by `go test ./...` in
`fixtures/seed` (ids, names, dictionaries, demo accounts), and `make seed` checks them against the database.
After the data changed, reset the local database: `make db-reset`, then `make start`.
