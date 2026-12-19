// What the catalog screen shows is decided by its address (?min_players=2&sort_by=name&page=3), so a
// result can be sent as a link and the back button works. This file turns the address into filters,
// the filters back into an address, and the filters into the query of the gateway.

export const GAMES_PER_PAGE = 24;

export const SORT_FIELDS = [
  "rank",
  "bayes_average",
  "average",
  "users_rated",
  "year_published",
  "name",
  "playing_time",
] as const;
export type SortField = (typeof SORT_FIELDS)[number];
export type SortOrder = "asc" | "desc";

export interface CatalogFilters {
  nameContains: string;
  minPlayers: number | undefined;
  maxPlayers: number | undefined;
  playingTimeMax: number | undefined;
  minAge: number | undefined;
  minBayesAverage: number | undefined;
  mechanics: string[];
  categories: string[];
  sortBy: SortField;
  sortOrder: SortOrder;
  /** Counted from 1, as people say it. */
  page: number;
}

export const DEFAULT_SORT = { sortBy: "rank", sortOrder: "asc" } as const satisfies {
  sortBy: SortField;
  sortOrder: SortOrder;
};

export const NO_FILTERS: CatalogFilters = {
  nameContains: "",
  minPlayers: undefined,
  maxPlayers: undefined,
  playingTimeMax: undefined,
  minAge: undefined,
  minBayesAverage: undefined,
  mechanics: [],
  categories: [],
  ...DEFAULT_SORT,
  page: 1,
};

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

/** An address edited by hand may hold nonsense: a parameter that cannot be read is treated as not given. */
export function parseCatalogFilters(parameters: URLSearchParams): CatalogFilters {
  const sortByText = parameters.get("sort_by");
  const sortBy = SORT_FIELDS.find((field) => field === sortByText) ?? DEFAULT_SORT.sortBy;
  const sortOrderText = parameters.get("sort_order");
  const sortOrder: SortOrder =
    sortOrderText === "asc" || sortOrderText === "desc" ? sortOrderText : DEFAULT_SORT.sortOrder;
  return {
    nameContains: (parameters.get("name_contains") ?? "").trim(),
    minPlayers: readPositiveInteger(parameters, "min_players"),
    maxPlayers: readPositiveInteger(parameters, "max_players"),
    playingTimeMax: readPositiveInteger(parameters, "playing_time_max"),
    minAge: readPositiveInteger(parameters, "min_age"),
    minBayesAverage: readPositiveNumber(parameters, "min_bayes_average"),
    mechanics: parameters.getAll("mechanics").filter(Boolean),
    categories: parameters.getAll("categories").filter(Boolean),
    sortBy,
    sortOrder,
    page: readPositiveInteger(parameters, "page") ?? 1,
  };
}

/** The address of a set of filters: what is the default is left out, so the plain catalog has a plain address. */
export function toUrlSearchParams(filters: CatalogFilters): URLSearchParams {
  const parameters = new URLSearchParams();
  if (filters.nameContains) parameters.set("name_contains", filters.nameContains);
  const numbers: [string, number | undefined][] = [
    ["min_players", filters.minPlayers],
    ["max_players", filters.maxPlayers],
    ["playing_time_max", filters.playingTimeMax],
    ["min_age", filters.minAge],
    ["min_bayes_average", filters.minBayesAverage],
  ];
  for (const [name, value] of numbers) {
    if (value !== undefined) parameters.set(name, String(value));
  }
  filters.mechanics.forEach((mechanic) => parameters.append("mechanics", mechanic));
  filters.categories.forEach((category) => parameters.append("categories", category));
  if (filters.sortBy !== DEFAULT_SORT.sortBy || filters.sortOrder !== DEFAULT_SORT.sortOrder) {
    parameters.set("sort_by", filters.sortBy);
    parameters.set("sort_order", filters.sortOrder);
  }
  if (filters.page > 1) parameters.set("page", String(filters.page));
  return parameters;
}

/** The query of GET /v1/games: the same names, with the page turned into limit and offset. */
export function toGamesQuery(filters: CatalogFilters) {
  return {
    name_contains: filters.nameContains || undefined,
    min_players: filters.minPlayers,
    max_players: filters.maxPlayers,
    playing_time_max: filters.playingTimeMax,
    min_age: filters.minAge,
    min_bayes_average: filters.minBayesAverage,
    mechanics: filters.mechanics.length > 0 ? filters.mechanics : undefined,
    categories: filters.categories.length > 0 ? filters.categories : undefined,
    sort_by: filters.sortBy,
    sort_order: filters.sortOrder,
    limit: GAMES_PER_PAGE,
    offset: (filters.page - 1) * GAMES_PER_PAGE,
  };
}

export function countPages(totalGames: number): number {
  return Math.max(1, Math.ceil(totalGames / GAMES_PER_PAGE));
}

/** A change of any filter starts from the first page: the old page may not exist any more. */
export function withFilterChange(
  filters: CatalogFilters,
  change: Partial<CatalogFilters>,
): CatalogFilters {
  return { ...filters, ...change, page: change.page ?? 1 };
}

export interface ActiveFilter {
  key: string;
  label: string;
  /** What to change to take this filter away. */
  removal: Partial<CatalogFilters>;
}

/** The filters that are on, as labelled chips; sorting and the page are not filters. */
export function listActiveFilters(filters: CatalogFilters): ActiveFilter[] {
  const active: ActiveFilter[] = [];
  if (filters.nameContains) {
    active.push({
      key: "name",
      label: `“${filters.nameContains}”`,
      removal: { nameContains: "" },
    });
  }
  const { minPlayers, maxPlayers } = filters;
  if (minPlayers !== undefined && minPlayers === maxPlayers) {
    active.push({
      key: "players",
      label: `${minPlayers} ${minPlayers === 1 ? "player" : "players"}`,
      removal: { minPlayers: undefined, maxPlayers: undefined },
    });
  } else {
    if (minPlayers !== undefined) {
      active.push({
        key: "min-players",
        label: `Fits ${minPlayers}+ players`,
        removal: { minPlayers: undefined },
      });
    }
    if (maxPlayers !== undefined) {
      active.push({
        key: "max-players",
        label: `Fits ${maxPlayers} or fewer`,
        removal: { maxPlayers: undefined },
      });
    }
  }
  if (filters.playingTimeMax !== undefined) {
    active.push({
      key: "time",
      label: `Up to ${filters.playingTimeMax} min`,
      removal: { playingTimeMax: undefined },
    });
  }
  if (filters.minAge !== undefined) {
    active.push({ key: "age", label: `Age ${filters.minAge}+`, removal: { minAge: undefined } });
  }
  if (filters.minBayesAverage !== undefined) {
    active.push({
      key: "rating",
      label: `Rating ${filters.minBayesAverage}+`,
      removal: { minBayesAverage: undefined },
    });
  }
  for (const mechanic of filters.mechanics) {
    active.push({
      key: `mechanic:${mechanic}`,
      label: mechanic,
      removal: { mechanics: filters.mechanics.filter((other) => other !== mechanic) },
    });
  }
  for (const category of filters.categories) {
    active.push({
      key: `category:${category}`,
      label: category,
      removal: { categories: filters.categories.filter((other) => other !== category) },
    });
  }
  return active;
}

export const SORT_CHOICES: { label: string; sortBy: SortField; sortOrder: SortOrder }[] = [
  { label: "Best ranked", sortBy: "rank", sortOrder: "asc" },
  { label: "Highest rating", sortBy: "bayes_average", sortOrder: "desc" },
  { label: "Most rated", sortBy: "users_rated", sortOrder: "desc" },
  { label: "Newest", sortBy: "year_published", sortOrder: "desc" },
  { label: "Oldest", sortBy: "year_published", sortOrder: "asc" },
  { label: "Name A–Z", sortBy: "name", sortOrder: "asc" },
  { label: "Shortest first", sortBy: "playing_time", sortOrder: "asc" },
  { label: "Longest first", sortBy: "playing_time", sortOrder: "desc" },
];
