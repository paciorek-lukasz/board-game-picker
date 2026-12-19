// The conditions of "games for you" live in the address too (/recommendations?players_count=3&mechanics=...),
// the same way the filters of the catalog do.

export type RecommendationMode = "new" | "ratings";

export interface RecommendationCriteria {
  playersCount: number | undefined;
  playingTimeMax: number | undefined;
  minAge: number | undefined;
  minBayesAverage: number | undefined;
  mechanics: string[];
  categories: string[];
}

export const NO_CRITERIA: RecommendationCriteria = {
  playersCount: undefined,
  playingTimeMax: undefined,
  minAge: undefined,
  minBayesAverage: undefined,
  mechanics: [],
  categories: [],
};

/** A game rated at least this is "liked" unless the person says otherwise (the default of the service). */
export const DEFAULT_MIN_RATING = 7;

export interface RecommendationView {
  mode: RecommendationMode;
  criteria: RecommendationCriteria;
  minRating: number;
}

function readPositiveInteger(parameters: URLSearchParams, name: string): number | undefined {
  const text = parameters.get(name);
  if (text === null || !/^\d+$/.test(text)) return undefined;
  const value = Number(text);
  return value >= 1 ? value : undefined;
}

function readPositiveNumber(parameters: URLSearchParams, name: string): number | undefined {
  const text = parameters.get(name);
  if (text === null || !/^\d+(\.\d+)?$/.test(text)) return undefined;
  const value = Number(text);
  return value > 0 ? value : undefined;
}

/** A parameter that cannot be read is treated as not given (an address may be edited by hand). */
export function parseRecommendationView(parameters: URLSearchParams): RecommendationView {
  const minRating = readPositiveInteger(parameters, "min_rating");
  return {
    mode: parameters.get("mode") === "ratings" ? "ratings" : "new",
    minRating: minRating !== undefined && minRating <= 10 ? minRating : DEFAULT_MIN_RATING,
    criteria: {
      playersCount: readPositiveInteger(parameters, "players_count"),
      playingTimeMax: readPositiveInteger(parameters, "playing_time_max"),
      minAge: readPositiveInteger(parameters, "min_age"),
      minBayesAverage: readPositiveNumber(parameters, "min_bayes_average"),
      mechanics: parameters.getAll("mechanics").filter(Boolean),
      categories: parameters.getAll("categories").filter(Boolean),
    },
  };
}

export function toRecommendationSearchParams(view: RecommendationView): URLSearchParams {
  const parameters = new URLSearchParams();
  if (view.mode === "ratings") {
    parameters.set("mode", "ratings");
    if (view.minRating !== DEFAULT_MIN_RATING) parameters.set("min_rating", String(view.minRating));
    return parameters;
  }
  const { criteria } = view;
  const numbers: [string, number | undefined][] = [
    ["players_count", criteria.playersCount],
    ["playing_time_max", criteria.playingTimeMax],
    ["min_age", criteria.minAge],
    ["min_bayes_average", criteria.minBayesAverage],
  ];
  for (const [name, value] of numbers) {
    if (value !== undefined) parameters.set(name, String(value));
  }
  criteria.mechanics.forEach((mechanic) => parameters.append("mechanics", mechanic));
  criteria.categories.forEach((category) => parameters.append("categories", category));
  return parameters;
}

/** The query of GET /v1/me/recommendations: the same names as the address. */
export function toNewGamesQuery(criteria: RecommendationCriteria) {
  return {
    players_count: criteria.playersCount,
    playing_time_max: criteria.playingTimeMax,
    min_age: criteria.minAge,
    min_bayes_average: criteria.minBayesAverage,
    mechanics: criteria.mechanics.length > 0 ? criteria.mechanics : undefined,
    categories: criteria.categories.length > 0 ? criteria.categories : undefined,
  };
}

export function countActiveCriteria(criteria: RecommendationCriteria): number {
  return (
    [
      criteria.playersCount,
      criteria.playingTimeMax,
      criteria.minAge,
      criteria.minBayesAverage,
    ].filter((value) => value !== undefined).length +
    criteria.mechanics.length +
    criteria.categories.length
  );
}
