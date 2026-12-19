import { useEffect, useState } from "react";
import { useSearchParams } from "react-router";
import { useGamesPage } from "../api/gameQueries";
import {
  countPages,
  listActiveFilters,
  parseCatalogFilters,
  SORT_CHOICES,
  toUrlSearchParams,
  withFilterChange,
  type CatalogFilters,
} from "../catalog/catalogFilters";
import { FilterDialog } from "../catalog/FilterDialog";
import { ErrorPanel } from "../components/ErrorPanel";
import { GameTile, GameTileSkeleton } from "../components/GameTile";
import { Pager } from "../components/Pager";

const SEARCH_PAUSE_MILLISECONDS = 350;

export function CatalogPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const filters = parseCatalogFilters(searchParams);
  const gamesPage = useGamesPage(filters);

  const showFilters = (next: CatalogFilters) => setSearchParams(toUrlSearchParams(next));

  // The text box keeps what is typed; the address (and so the list) follows a moment after typing stops.
  const [typedName, setTypedName] = useState(filters.nameContains);
  useEffect(() => setTypedName(filters.nameContains), [filters.nameContains]);
  useEffect(() => {
    const trimmed = typedName.trim();
    if (trimmed === filters.nameContains) return;
    const timer = setTimeout(
      () =>
        setSearchParams(toUrlSearchParams(withFilterChange(filters, { nameContains: trimmed }))),
      SEARCH_PAUSE_MILLISECONDS,
    );
    return () => clearTimeout(timer);
  });

  const total = gamesPage.data?.total;
  const pageCount = total === undefined ? 1 : countPages(total);
  const activeFilters = listActiveFilters(filters);
  const currentSort = SORT_CHOICES.findIndex(
    (choice) => choice.sortBy === filters.sortBy && choice.sortOrder === filters.sortOrder,
  );

  return (
    <div className="mx-auto max-w-6xl px-4 pb-6">
      <h1 className="sr-only">Discover games</h1>
      <form
        role="search"
        onSubmit={(event) => event.preventDefault()}
        className="sticky top-0 z-30 -mx-4 flex gap-2 bg-page/95 px-4 py-3 backdrop-blur"
      >
        <label htmlFor="game-search" className="sr-only">
          Search games by name
        </label>
        <input
          id="game-search"
          type="search"
          value={typedName}
          onChange={(event) => setTypedName(event.target.value)}
          placeholder="Search games…"
          className="min-w-0 flex-1 rounded-full border border-line bg-surface px-4 py-2.5"
        />
        <FilterDialog
          filters={filters}
          onApply={showFilters}
          trigger={
            <button
              type="button"
              className="rounded-full bg-accent px-5 font-semibold whitespace-nowrap text-on-accent"
            >
              Filters{activeFilters.length > 0 && ` · ${activeFilters.length}`}
            </button>
          }
        />
      </form>

      <div className="mb-4 flex flex-wrap items-center gap-2 text-sm">
        {activeFilters.map((filter) => (
          <button
            key={filter.key}
            type="button"
            aria-label={`Remove filter: ${filter.label}`}
            onClick={() => showFilters(withFilterChange(filters, filter.removal))}
            className="rounded-full border border-line bg-surface px-3 py-1 hover:border-ink"
          >
            {filter.label} <span aria-hidden>×</span>
          </button>
        ))}
        <span className="text-muted" aria-live="polite">
          {total === undefined ? "" : `${total.toLocaleString("en")} games`}
        </span>
        <label className="ml-auto flex items-center gap-2 text-muted">
          Sort
          <select
            value={currentSort >= 0 ? currentSort : 0}
            onChange={(event) => {
              const choice = SORT_CHOICES[Number(event.target.value)];
              if (choice) {
                showFilters(
                  withFilterChange(filters, { sortBy: choice.sortBy, sortOrder: choice.sortOrder }),
                );
              }
            }}
            className="rounded-full border border-line bg-surface px-3 py-1.5 text-ink"
          >
            {SORT_CHOICES.map((choice, index) => (
              <option key={choice.label} value={index}>
                {choice.label}
              </option>
            ))}
          </select>
        </label>
      </div>

      {gamesPage.isError && (
        <ErrorPanel error={gamesPage.error} onRetry={() => void gamesPage.refetch()} />
      )}
      {gamesPage.isPending && (
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5" aria-busy="true">
          {Array.from({ length: 10 }, (_, index) => (
            <GameTileSkeleton key={index} />
          ))}
        </div>
      )}
      {gamesPage.data && gamesPage.data.games.length === 0 && (
        <div className="py-16 text-center">
          <p className="text-lg font-semibold">No games match.</p>
          <p className="mt-1 text-muted">Try loosening the filters.</p>
        </div>
      )}
      {gamesPage.data && gamesPage.data.games.length > 0 && (
        <div
          className={`grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5 ${gamesPage.isPlaceholderData ? "opacity-60" : ""}`}
        >
          {gamesPage.data.games.map((game) => (
            <GameTile key={game.id} game={game} />
          ))}
        </div>
      )}
      {gamesPage.data && gamesPage.data.total > 0 && (
        <Pager
          page={Math.min(filters.page, pageCount)}
          pageCount={pageCount}
          onChange={(page) => {
            showFilters({ ...filters, page });
            window.scrollTo(0, 0);
          }}
        />
      )}
    </div>
  );
}
