import { Link, useParams } from "react-router";
import { useGame, useSimilarGames } from "../api/gameQueries";
import { ApiError } from "../api/problem";
import { Cover, GameTile, GameTileSkeleton } from "../components/GameTile";
import { ErrorPanel } from "../components/ErrorPanel";
import { ShelfControls } from "../shelf/ShelfControls";
import { PageMessage } from "../components/PageMessage";
import { describePlayers, describePlayingTime, formatRating } from "../components/gameFormatting";

function SimilarGames({ gameId }: { gameId: number }) {
  const similar = useSimilarGames(gameId);
  return (
    <section aria-labelledby="similar-heading" className="mt-8">
      <h2 id="similar-heading" className="mb-3 text-xl font-bold">
        If you like this
      </h2>
      {similar.isPending && (
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6" aria-busy="true">
          {Array.from({ length: 6 }, (_, index) => (
            <GameTileSkeleton key={index} />
          ))}
        </div>
      )}
      {similar.isError && (
        <ErrorPanel error={similar.error} onRetry={() => void similar.refetch()} />
      )}
      {similar.data && similar.data.length === 0 && (
        <p className="text-muted">No similar games found.</p>
      )}
      {similar.data && similar.data.length > 0 && (
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6">
          {similar.data.map((game) => (
            <GameTile key={game.id} game={game} />
          ))}
        </div>
      )}
    </section>
  );
}

export function GamePage() {
  const { gameId: gameIdText = "" } = useParams();
  const gameId = /^\d+$/.test(gameIdText) ? Number(gameIdText) : 0;
  const gameQuery = useGame(gameId);

  if (gameId < 1) return <PageMessage title="Game not found" />;
  if (gameQuery.isPending) {
    return (
      <div className="mx-auto max-w-4xl px-4 py-10" aria-busy="true">
        <GameTileSkeleton />
      </div>
    );
  }
  if (gameQuery.isError) {
    if (gameQuery.error instanceof ApiError && gameQuery.error.status === 404) {
      return (
        <PageMessage title="Game not found" text="It may have been removed from the catalog." />
      );
    }
    return (
      <div className="px-4 py-10">
        <ErrorPanel error={gameQuery.error} onRetry={() => void gameQuery.refetch()} />
      </div>
    );
  }

  const game = gameQuery.data;
  const facts = [
    ["Rating", formatRating(game) && `★ ${formatRating(game)}`],
    ["Players", describePlayers(game)],
    ["Time", describePlayingTime(game)],
    ["Age", game.min_age === undefined ? undefined : `${game.min_age}+`],
    ["Year", game.year_published === undefined ? undefined : String(game.year_published)],
    ["Ratings", game.stats?.users_rated.toLocaleString("en")],
  ].filter((fact): fact is [string, string] => Boolean(fact[1]));

  return (
    <article className="mx-auto max-w-5xl px-4 pb-8">
      <Link to="/" className="inline-block py-2 text-sm text-link underline">
        ← All games
      </Link>
      <div className="mt-2 flex flex-col items-center gap-6 md:flex-row md:items-end">
        <Cover game={game} className="aspect-[3/4] w-40 rounded-2xl text-5xl shadow-2xl md:w-56" />
        <div className="text-center md:text-left">
          <h1 className="text-3xl font-black md:text-5xl">{game.name}</h1>
          <dl className="mt-4 flex flex-wrap justify-center gap-2 md:justify-start">
            {facts.map(([label, value]) => (
              <div key={label} className="rounded-2xl border border-line bg-surface px-3 py-1.5">
                <dt className="text-xs text-muted">{label}</dt>
                <dd className="font-semibold">{value}</dd>
              </div>
            ))}
          </dl>
          <ShelfControls game={game} />
        </div>
      </div>

      <p className="mt-8 max-w-3xl text-lg leading-relaxed">{game.description}</p>

      <div className="mt-6 space-y-3">
        {(
          [
            ["Categories", game.categories, "categories"],
            ["Mechanics", game.mechanics, "mechanics"],
          ] as const
        ).map(
          ([label, names, parameter]) =>
            names.length > 0 && (
              <div key={label}>
                <h2 className="mb-1 text-sm font-semibold text-muted">{label}</h2>
                <ul className="flex flex-wrap gap-2">
                  {names.map((name) => (
                    <li key={name}>
                      <Link
                        to={`/?${new URLSearchParams({ [parameter]: name })}`}
                        className="inline-block rounded-full border border-line px-3 py-1 text-xs hover:border-ink"
                      >
                        {name}
                      </Link>
                    </li>
                  ))}
                </ul>
              </div>
            ),
        )}
      </div>

      <SimilarGames gameId={game.id} />
    </article>
  );
}
