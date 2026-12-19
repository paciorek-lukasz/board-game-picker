import { describe, expect, it } from "vitest";
import {
  countActiveCriteria,
  DEFAULT_MIN_RATING,
  NO_CRITERIA,
  parseRecommendationView,
  toNewGamesQuery,
  toRecommendationSearchParams,
} from "./criteria";

const parse = (query: string) => parseRecommendationView(new URLSearchParams(query));

describe("the address of the recommendations", () => {
  it("is plain for the default view", () => {
    const view = parse("");

    expect(view).toEqual({ mode: "new", criteria: NO_CRITERIA, minRating: DEFAULT_MIN_RATING });
    expect(toRecommendationSearchParams(view).toString()).toBe("");
  });

  it("keeps the criteria through address and back", () => {
    const view = {
      mode: "new" as const,
      minRating: DEFAULT_MIN_RATING,
      criteria: {
        playersCount: 3,
        playingTimeMax: 60,
        minAge: 10,
        minBayesAverage: 7.5,
        mechanics: ["Deck Building"],
        categories: ["Economic", "Fantasy"],
      },
    };

    expect(parseRecommendationView(toRecommendationSearchParams(view))).toEqual(view);
  });

  it("keeps the mode of the liked games and a minimum rating that is not the default", () => {
    const view = { mode: "ratings" as const, criteria: NO_CRITERIA, minRating: 9 };

    expect(toRecommendationSearchParams(view).toString()).toBe("mode=ratings&min_rating=9");
    expect(parseRecommendationView(toRecommendationSearchParams(view))).toEqual(view);
  });

  it("does not carry the criteria into the mode of the liked games", () => {
    const view = {
      mode: "ratings" as const,
      minRating: DEFAULT_MIN_RATING,
      criteria: { ...NO_CRITERIA, playersCount: 4 },
    };

    expect(toRecommendationSearchParams(view).toString()).toBe("mode=ratings");
  });

  it("treats what cannot be read as not given, and a rating above 10 as the default", () => {
    const view = parse("players_count=x&playing_time_max=0&min_rating=11&mode=weird");

    expect(view).toEqual({ mode: "new", criteria: NO_CRITERIA, minRating: DEFAULT_MIN_RATING });
  });
});

describe("the query of the gateway", () => {
  it("leaves out what is not set", () => {
    const query = toNewGamesQuery({ ...NO_CRITERIA, playersCount: 2, mechanics: ["A"] });

    expect(query).toMatchObject({ players_count: 2, mechanics: ["A"] });
    expect(query.categories).toBeUndefined();
    expect(query.min_age).toBeUndefined();
  });

  it("counts each chosen number and each chosen name", () => {
    expect(countActiveCriteria({ ...NO_CRITERIA, playersCount: 2, mechanics: ["A", "B"] })).toBe(3);
    expect(countActiveCriteria(NO_CRITERIA)).toBe(0);
  });
});
