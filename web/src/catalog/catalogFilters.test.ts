import { describe, expect, it } from "vitest";
import {
  countPages,
  listActiveFilters,
  NO_FILTERS,
  parseCatalogFilters,
  toGamesQuery,
  toUrlSearchParams,
  withFilterChange,
} from "./catalogFilters";

const parse = (query: string) => parseCatalogFilters(new URLSearchParams(query));

describe("the address of the catalog", () => {
  it("is plain when nothing is chosen", () => {
    expect(toUrlSearchParams(NO_FILTERS).toString()).toBe("");
    expect(parse("")).toEqual(NO_FILTERS);
  });

  it("keeps every filter through address and back", () => {
    const filters = {
      ...NO_FILTERS,
      nameContains: "brass",
      minPlayers: 2,
      maxPlayers: 2,
      playingTimeMax: 90,
      minAge: 12,
      minBayesAverage: 7.5,
      mechanics: ["Deck Building", "Dice Rolling"],
      categories: ["Economic"],
      sortBy: "name" as const,
      sortOrder: "desc" as const,
      page: 3,
    };

    expect(parseCatalogFilters(toUrlSearchParams(filters))).toEqual(filters);
  });

  it("names the parameters as the API does", () => {
    const text = toUrlSearchParams({ ...NO_FILTERS, minPlayers: 4, page: 2 }).toString();

    expect(text).toBe("min_players=4&page=2");
  });

  it("treats what cannot be read as not given", () => {
    const filters = parse(
      "min_players=abc&playing_time_max=-5&page=0&sort_by=weight&sort_order=up&min_bayes_average=1e3",
    );

    expect(filters).toEqual(NO_FILTERS);
  });
});

describe("the query of the gateway", () => {
  it("turns the page into limit and offset and leaves out what is not set", () => {
    const query = toGamesQuery({ ...NO_FILTERS, page: 3, mechanics: ["Deck Building"] });

    expect(query).toMatchObject({ limit: 24, offset: 48, mechanics: ["Deck Building"] });
    expect(query.name_contains).toBeUndefined();
    expect(query.categories).toBeUndefined();
  });
});

describe("pages", () => {
  it("counts a partly filled page and shows at least one", () => {
    expect(countPages(1998)).toBe(84);
    expect(countPages(24)).toBe(1);
    expect(countPages(25)).toBe(2);
    expect(countPages(0)).toBe(1);
  });

  it("starts from the first page when a filter changes", () => {
    const filters = { ...NO_FILTERS, page: 5 };

    expect(withFilterChange(filters, { minAge: 10 }).page).toBe(1);
    expect(withFilterChange(filters, { page: 6 }).page).toBe(6);
  });
});

describe("active filters", () => {
  it("shows an exact number of players as one chip and removes both ends together", () => {
    const [chip] = listActiveFilters({ ...NO_FILTERS, minPlayers: 4, maxPlayers: 4 });

    expect(chip?.label).toBe("4 players");
    expect(chip?.removal).toEqual({ minPlayers: undefined, maxPlayers: undefined });
  });

  it("does not list sorting or the page", () => {
    expect(listActiveFilters({ ...NO_FILTERS, sortBy: "name", page: 4 })).toEqual([]);
  });

  it("removes one mechanic and keeps the others", () => {
    const chips = listActiveFilters({ ...NO_FILTERS, mechanics: ["A", "B"] });

    expect(chips.map((chip) => chip.label)).toEqual(["A", "B"]);
    expect(chips[0]?.removal).toEqual({ mechanics: ["B"] });
  });
});
