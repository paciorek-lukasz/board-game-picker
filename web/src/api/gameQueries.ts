import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useApiClient } from "../app/AuthProvider";
import { toGamesQuery, type CatalogFilters } from "../catalog/catalogFilters";
import type { Game, GameAttributes, GamesPage } from "./types";

// The catalog is open to guests: these calls never carry the token (and never trigger a refresh).
const asGuest = { authenticated: false } as const;

export function useGamesPage(filters: CatalogFilters) {
  const client = useApiClient();
  return useQuery({
    queryKey: ["games", toGamesQuery(filters)],
    queryFn: ({ signal }) =>
      client.request<GamesPage>("/v1/games", { ...asGuest, query: toGamesQuery(filters), signal }),
    placeholderData: keepPreviousData, // the old page stays while the next one loads
  });
}

export function useGame(gameId: number) {
  const client = useApiClient();
  return useQuery({
    queryKey: ["game", gameId],
    queryFn: ({ signal }) => client.request<Game>(`/v1/games/${gameId}`, { ...asGuest, signal }),
  });
}

export function useSimilarGames(gameId: number) {
  const client = useApiClient();
  return useQuery({
    queryKey: ["similar-games", gameId],
    queryFn: ({ signal }) =>
      client.request<{ games: Game[] }>(`/v1/games/${gameId}/similar`, { ...asGuest, signal }),
    select: (answer) => answer.games,
  });
}

/** The names of all mechanics and categories: they change only with a migration, so they are kept for the visit. */
export function useGameAttributes() {
  const client = useApiClient();
  return useQuery({
    queryKey: ["game-attributes"],
    queryFn: ({ signal }) =>
      client.request<GameAttributes>("/v1/game-attributes", { ...asGuest, signal }),
    staleTime: Infinity,
  });
}
