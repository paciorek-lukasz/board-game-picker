import { describe, expect, it } from "vitest";
import type { ShelfItem } from "../api/types";
import { isServerOrder, parseShelfSort, sortShelfItems } from "./shelfSort";

function item(
  gameId: number,
  extra: Partial<ShelfItem> & { name?: string; bayes?: number } = {},
): ShelfItem {
  const { name, bayes, ...rest } = extra;
  return {
    game_id: gameId,
    section: "owned",
    added_at: `2026-01-0${gameId}T00:00:00Z`,
    game:
      name === undefined
        ? undefined
        : {
            id: gameId,
            type: "boardgame",
            name,
            description: "",
            mechanics: [],
            categories: [],
            stats:
              bayes === undefined
                ? undefined
                : { users_rated: 1, average: bayes, bayes_average: bayes, owned: 1 },
          },
    ...rest,
  };
}

const idsOf = (items: ShelfItem[]) => items.map((entry) => entry.game_id);

describe("sorting the shelf", () => {
  const shelf = [
    item(1, { name: "Cascadia", rating: 7, bayes: 7.7 }),
    item(2, { name: "azul", rating: 9, bayes: 7.8 }),
    item(3, { name: "Brass", bayes: 8.4 }),
    item(4, { name: "Dune", rating: 7 }),
  ];

  it("keeps the order of the API for recently added, and reverses it for first added", () => {
    expect(idsOf(sortShelfItems(shelf, "added_desc"))).toEqual([4, 3, 2, 1]);
    expect(idsOf(sortShelfItems(shelf, "added_asc"))).toEqual([1, 2, 3, 4]);
  });

  it("puts the games without a rating of yours last in both directions, ties by newest", () => {
    expect(idsOf(sortShelfItems(shelf, "rating_desc"))).toEqual([2, 4, 1, 3]);
    expect(idsOf(sortShelfItems(shelf, "rating_asc"))).toEqual([4, 1, 2, 3]);
  });

  it("sorts by name without caring about the case", () => {
    expect(idsOf(sortShelfItems(shelf, "name_asc"))).toEqual([2, 3, 1, 4]);
    expect(idsOf(sortShelfItems(shelf, "name_desc"))).toEqual([4, 1, 3, 2]);
  });

  it("sorts by the rating of everyone and puts the games with none last", () => {
    expect(idsOf(sortShelfItems(shelf, "catalog_rating"))).toEqual([3, 2, 1, 4]);
  });

  it("does not change the list it was given, and places a game gone from the catalog by its number", () => {
    const original = [item(2, { name: "Zoo" }), item(1)];

    const sorted = sortShelfItems(original, "name_asc");

    expect(idsOf(original)).toEqual([2, 1]);
    expect(idsOf(sorted)).toEqual([1, 2]); // "Game #1" before "Zoo"
  });
});

describe("the choice of order", () => {
  it("falls back to recently added for what it does not know", () => {
    expect(parseShelfSort("name_desc")).toBe("name_desc");
    expect(parseShelfSort("size")).toBe("added_desc");
    expect(parseShelfSort(null)).toBe("added_desc");
  });

  it("only recently added can be asked of the server page by page", () => {
    expect(isServerOrder("added_desc")).toBe(true);
    expect(isServerOrder("name_asc")).toBe(false);
  });
});
