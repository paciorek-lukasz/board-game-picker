import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
} from "@tanstack/react-query";
import { useApiClient, useSession } from "../app/AuthProvider";
import type { ShelfDraft } from "../shelf/shelfWrite";
import { toShelfWriteBody } from "../shelf/shelfWrite";
import type { ShelfItem, ShelfPage, ShelfSection } from "./types";

/** Divides by the 2, 3 and 4 columns of the grid, so every full page ends with a full row. */
export const SHELF_PAGE_SIZE = 48;
/** The most the gateway gives in one answer. */
const OVERVIEW_SIZE = 100;

const shelfKey = "shelf";

/** The recommendations are made from the shelf, so a change of the shelf makes them old. */
function invalidateWhatDependsOnTheShelf(queryClient: QueryClient) {
  return Promise.all([
    queryClient.invalidateQueries({ queryKey: [shelfKey] }),
    queryClient.invalidateQueries({ queryKey: ["recommendations"] }),
  ]);
}

export function useShelfPage(section: ShelfSection, page: number, enabled = true) {
  const client = useApiClient();
  return useQuery({
    enabled,
    queryKey: [shelfKey, "page", section, page],
    queryFn: ({ signal }) =>
      client.request<ShelfPage>("/v1/me/shelf", {
        query: { section, limit: SHELF_PAGE_SIZE, offset: (page - 1) * SHELF_PAGE_SIZE },
        signal,
      }),
    placeholderData: keepPreviousData,
  });
}

/**
 * Every item of a section, page after page (100 at a time): what sorting by anything but the order of
 * the API needs. A shelf has no size limit, so a very long one means many requests.
 */
export function useWholeShelfSection(section: ShelfSection, enabled: boolean) {
  const client = useApiClient();
  return useQuery({
    enabled,
    queryKey: [shelfKey, "whole", section],
    queryFn: async ({ signal }) => {
      const items: ShelfItem[] = [];
      let total = 0;
      do {
        const page = await client.request<ShelfPage>("/v1/me/shelf", {
          query: { section, limit: OVERVIEW_SIZE, offset: items.length },
          signal,
        });
        total = page.total;
        if (page.items.length === 0) break;
        items.push(...page.items);
      } while (items.length < total);
      return { total, items };
    },
  });
}

/**
 * Both sections at once (the first 100 items of each): the number on each tab and whether a game is
 * on the shelf. A shelf longer than that is not seen whole, so a game beyond it looks as if it were
 * not on the shelf; writing it again only moves or updates it.
 */
export function useShelfOverview() {
  const client = useApiClient();
  const session = useSession();
  return useQuery({
    queryKey: [shelfKey, "overview"],
    enabled: session.status === "signed-in",
    queryFn: async ({ signal }) => {
      const [owned, wishlist] = await Promise.all(
        (["owned", "wishlist"] as const).map((section) =>
          client.request<ShelfPage>("/v1/me/shelf", {
            query: { section, limit: OVERVIEW_SIZE },
            signal,
          }),
        ),
      );
      return { owned: owned!, wishlist: wishlist! };
    },
  });
}

export function findOnShelf(
  overview: { owned: ShelfPage; wishlist: ShelfPage } | undefined,
  gameId: number,
): ShelfItem | undefined {
  return [...(overview?.owned.items ?? []), ...(overview?.wishlist.items ?? [])].find(
    (item) => item.game_id === gameId,
  );
}

export function useSaveToShelf(gameId: number) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (draft: ShelfDraft) =>
      client.request<ShelfItem>(`/v1/me/shelf/${gameId}`, {
        method: "PUT",
        body: toShelfWriteBody(draft),
      }),
    onSuccess: () => invalidateWhatDependsOnTheShelf(queryClient),
  });
}

export function useRemoveFromShelf(gameId: number) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => client.request<void>(`/v1/me/shelf/${gameId}`, { method: "DELETE" }),
    onSuccess: () => invalidateWhatDependsOnTheShelf(queryClient),
  });
}
