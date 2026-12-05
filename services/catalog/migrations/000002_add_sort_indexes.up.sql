-- The listings sorted by rating or popularity (best first). The expressions and the tie-break
-- are exactly those of ORDER BY in the repository (gameSortColumns and gameOrderBy), so
-- PostgreSQL can read the games in the requested order and stop after the first page instead
-- of sorting the whole table. Only the descending order is indexed: it is the "best first"
-- listing; the ascending order of the same columns still sorts.
create index games_by_bayes_average on games ((nullif(bayes_average, 0)) desc nulls last, id);
create index games_by_average       on games ((nullif(average, 0))       desc nulls last, id);
create index games_by_users_rated   on games ((nullif(users_rated, 0))   desc nulls last, id);

-- Statistics on the expressions of the numeric filters. PostgreSQL has no statistics on an
-- expression such as coalesce(nullif(max_play_time, 0), nullif(playing_time, 0), 0), so it
-- guessed that almost no game matches (17 instead of about 3,000), expected to walk a long way
-- through the indexes above and chose to scan and sort the whole table. With these statistics
-- the estimate is right and the index is used: a page takes about 0.05 ms instead of 2-30 ms.
create statistics games_filter_expressions_stats
    on (coalesce(max_players, 0)),
       (coalesce(nullif(max_play_time, 0), nullif(playing_time, 0), 0)),
       (coalesce(min_age, 0))
    from games;
analyze games;
