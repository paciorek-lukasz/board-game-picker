import { Link, useSearchParams } from "react-router";
import { describeError } from "../api/describeError";
import { useRecommendations } from "../api/recommendationQueries";
import { ApiError } from "../api/problem";
import { ChoiceGroup } from "../components/ChoiceGroup";
import { ErrorPanel } from "../components/ErrorPanel";
import { GameTile, GameTileSkeleton } from "../components/GameTile";
import {
  countActiveCriteria,
  parseRecommendationView,
  toRecommendationSearchParams,
  type RecommendationMode,
  type RecommendationView,
} from "../recommendations/criteria";
import { CriteriaDialog } from "../recommendations/CriteriaDialog";

const MODES: { mode: RecommendationMode; label: string; explanation: string }[] = [
  {
    mode: "new",
    label: "New for you",
    explanation: "Well-rated games you do not have yet, matched to your taste.",
  },
  {
    mode: "ratings",
    label: "Like your favorites",
    explanation: "Games similar to the ones you rated high.",
  },
];

const MIN_RATINGS = [6, 7, 8, 9, 10];

function Refusal({ error }: { error: ApiError }) {
  const description = describeError(error);
  const needsRatings = error.reason === "NOT_ENOUGH_RATINGS";
  return (
    <div className="mx-auto max-w-md rounded-2xl border border-line p-6 text-center">
      <p className="font-semibold">{description.message}</p>
      {error.message && error.message !== description.message && (
        <p className="mt-1 text-sm text-muted">{error.message}.</p>
      )}
      <p className="mt-3 text-sm">
        <Link to={needsRatings ? "/shelf" : "/"} className="text-link underline">
          {needsRatings ? "Go to your shelf" : "Browse the catalog"}
        </Link>
      </p>
    </div>
  );
}

export function RecommendationsPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const view = parseRecommendationView(searchParams);
  const recommendations = useRecommendations(view);
  const show = (next: RecommendationView) => setSearchParams(toRecommendationSearchParams(next));
  const activeMode = MODES.find((candidate) => candidate.mode === view.mode) ?? MODES[0]!;
  const activeCriteria = countActiveCriteria(view.criteria);

  return (
    <div className="mx-auto max-w-6xl px-4 pb-8">
      <h1 className="text-3xl font-black">For you</h1>
      <nav aria-label="Kinds of recommendation" className="mt-4 flex flex-wrap gap-2">
        {MODES.map(({ mode, label }) => (
          <button
            key={mode}
            type="button"
            aria-pressed={view.mode === mode}
            onClick={() => show({ ...view, mode })}
            className={`rounded-full border px-4 py-2 text-sm ${
              view.mode === mode
                ? "border-transparent bg-ink font-semibold text-page"
                : "border-line hover:bg-surface"
            }`}
          >
            {label}
          </button>
        ))}
      </nav>
      <p className="mt-3 text-muted">{activeMode.explanation}</p>

      <div className="mt-4">
        {view.mode === "new" ? (
          <CriteriaDialog
            criteria={view.criteria}
            onApply={(criteria) => show({ ...view, criteria })}
            trigger={
              <button
                type="button"
                className="rounded-full border border-line px-4 py-2 text-sm hover:bg-surface"
              >
                Conditions{activeCriteria > 0 && ` · ${activeCriteria}`}
              </button>
            }
          />
        ) : (
          <ChoiceGroup
            legend="Count games I rated at least"
            values={MIN_RATINGS}
            chosen={view.minRating}
            label={(rating) => `${rating}/10`}
            onChoose={(minRating) => show({ ...view, minRating: minRating ?? view.minRating })}
            allowAny={false}
          />
        )}
      </div>

      <div className="mt-6" aria-live="polite">
        {recommendations.isPending && (
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5" aria-busy="true">
            {Array.from({ length: 5 }, (_, index) => (
              <GameTileSkeleton key={index} />
            ))}
          </div>
        )}
        {recommendations.isError &&
          (recommendations.error instanceof ApiError && recommendations.error.status === 409 ? (
            <Refusal error={recommendations.error} />
          ) : (
            <ErrorPanel
              error={recommendations.error}
              onRetry={() => void recommendations.refetch()}
            />
          ))}
        {recommendations.data && recommendations.data.length === 0 && (
          <div className="py-12 text-center">
            <p className="text-lg font-semibold">Nothing to recommend with these conditions.</p>
            <p className="mt-1 text-muted">Loosen them, or add more games to your shelf.</p>
          </div>
        )}
        {recommendations.data && recommendations.data.length > 0 && (
          <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5">
            {recommendations.data.map((game) => (
              <li key={game.id}>
                <GameTile game={game} />
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}
