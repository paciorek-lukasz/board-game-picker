import { Link } from "react-router";
import { describeError } from "../api/describeError";
import { useDrawGameForTonight } from "../api/recommendationQueries";
import { ApiError } from "../api/problem";
import { ChoiceGroup } from "../components/ChoiceGroup";
import { PLAYER_COUNTS, TIME_LIMITS } from "../components/choices";
import { Cover } from "../components/GameTile";
import { PrimaryButton } from "../components/formControls";
import { summarizeGame } from "../components/gameFormatting";
import { useState } from "react";

export function TonightPage() {
  const [playersCount, setPlayersCount] = useState<number | undefined>();
  const [playingTimeMax, setPlayingTimeMax] = useState<number | undefined>();
  const draw = useDrawGameForTonight();
  const failure = draw.error ? describeError(draw.error) : undefined;
  const needsGames = draw.error instanceof ApiError && draw.error.reason === "NO_OWNED_GAMES";
  const game = draw.data?.game;

  return (
    <div className="mx-auto max-w-2xl px-4 pb-8">
      <h1 className="text-3xl font-black">Tonight</h1>
      <p className="mt-2 text-muted">
        Cannot decide what to play? We pick one of the games you own, at random.
      </p>

      <div className="mt-6 space-y-5">
        <ChoiceGroup
          legend="How many players?"
          values={PLAYER_COUNTS}
          chosen={playersCount}
          label={(count) => String(count)}
          onChoose={setPlayersCount}
        />
        <ChoiceGroup
          legend="How much time do you have?"
          values={TIME_LIMITS}
          chosen={playingTimeMax}
          label={(minutes) => `≤ ${minutes} min`}
          onChoose={setPlayingTimeMax}
        />
        <PrimaryButton
          type="button"
          disabled={draw.isPending}
          onClick={() => draw.mutate({ playersCount, playingTimeMax })}
        >
          {draw.isPending ? "Picking…" : game ? "Pick another" : "Pick a game"}
        </PrimaryButton>
      </div>

      <div className="mt-8" aria-live="polite">
        {failure && (
          <div role="alert" className="rounded-2xl border border-line p-6 text-center">
            <p className="font-semibold">{failure.message}</p>
            {draw.error instanceof ApiError && draw.error.reason === "NO_MATCHING_GAMES" && (
              <p className="mt-1 text-sm text-muted">
                None of the games you own fits. Loosen the conditions above.
              </p>
            )}
            {needsGames && (
              <p className="mt-2 text-sm">
                <Link to="/" className="text-link underline">
                  Browse the catalog
                </Link>
              </p>
            )}
          </div>
        )}
        {game && (
          <Link
            to={`/games/${game.id}`}
            className="flex flex-col items-center gap-4 rounded-3xl border border-line bg-surface p-6 text-center hover:border-ink sm:flex-row sm:text-left"
          >
            <Cover game={game} className="aspect-[3/4] w-32 shrink-0 rounded-2xl text-4xl" />
            <div>
              <p className="text-sm text-muted">Tonight you play</p>
              <h2 className="text-3xl font-black">{game.name}</h2>
              <p className="mt-1 text-muted">{summarizeGame(game)}</p>
              <p className="mt-3 text-sm text-link underline">See the game</p>
            </div>
          </Link>
        )}
      </div>
    </div>
  );
}
