import type { ShelfItem } from "../api/types";

// The API gives the shelf newest first and cannot sort it, so every other order is made here, from the
// whole section (see useWholeShelfSection): sorting only the page on the screen would be misleading.

export const SHELF_SORTS = [
  { key: "added_desc", label: "Recently added" },
  { key: "added_asc", label: "Added first" },
  { key: "rating_desc", label: "Your rating, highest first" },
  { key: "rating_asc", label: "Your rating, lowest first" },
  { key: "name_asc", label: "Name A–Z" },
  { key: "name_desc", label: "Name Z–A" },
  { key: "catalog_rating", label: "Best rated by everyone" },
] as const;

export type ShelfSortKey = (typeof SHELF_SORTS)[number]["key"];

export const DEFAULT_SHELF_SORT: ShelfSortKey = "added_desc";

export function parseShelfSort(text: string | null): ShelfSortKey {
  return SHELF_SORTS.find((sort) => sort.key === text)?.key ?? DEFAULT_SHELF_SORT;
}

/** The order the API already gives: the page can be asked for as it is, without loading the rest. */
export const isServerOrder = (sort: ShelfSortKey) => sort === DEFAULT_SHELF_SORT;

function nameOf(item: ShelfItem): string {
  return item.game?.name ?? `Game #${item.game_id}`;
}

const byNewestThenGame = (first: ShelfItem, second: ShelfItem) =>
  second.added_at.localeCompare(first.added_at) || first.game_id - second.game_id;

/** What is not known (no rating of yours, no rating in the catalog) always goes to the end. */
function compareOptionalNumbers(
  first: number | undefined,
  second: number | undefined,
  direction: "asc" | "desc",
): number {
  if (first === undefined && second === undefined) return 0;
  if (first === undefined) return 1;
  if (second === undefined) return -1;
  return direction === "asc" ? first - second : second - first;
}

export function sortShelfItems(items: ShelfItem[], sort: ShelfSortKey): ShelfItem[] {
  const comparisons: Record<ShelfSortKey, (first: ShelfItem, second: ShelfItem) => number> = {
    added_desc: byNewestThenGame,
    added_asc: (first, second) => -byNewestThenGame(first, second),
    rating_desc: (first, second) => compareOptionalNumbers(first.rating, second.rating, "desc"),
    rating_asc: (first, second) => compareOptionalNumbers(first.rating, second.rating, "asc"),
    name_asc: (first, second) =>
      nameOf(first).localeCompare(nameOf(second), "en", { sensitivity: "base" }),
    name_desc: (first, second) =>
      nameOf(second).localeCompare(nameOf(first), "en", { sensitivity: "base" }),
    catalog_rating: (first, second) =>
      compareOptionalNumbers(
        first.game?.stats?.bayes_average,
        second.game?.stats?.bayes_average,
        "desc",
      ),
  };
  const compare = comparisons[sort];
  return [...items].sort(
    (first, second) => compare(first, second) || byNewestThenGame(first, second),
  );
}
