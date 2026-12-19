import { useMutation, useQuery } from "@tanstack/react-query";
import { useApiClient } from "../app/AuthProvider";
import {
  toNewGamesQuery,
  type RecommendationCriteria,
  type RecommendationView,
} from "../recommendations/criteria";
import type { Game } from "./types";

export function useRecommendations(view: RecommendationView) {
  const client = useApiClient();
  const isRatingsMode = view.mode === "ratings";
  return useQuery({
    // the key is the question: the same question is not asked again while the answer is fresh
    queryKey: [
      "recommendations",
      view.mode,
      isRatingsMode ? view.minRating : toNewGamesQuery(view.criteria),
    ],
    queryFn: ({ signal }) =>
      isRatingsMode
        ? client.request<{ games: Game[] }>("/v1/me/recommendations/based-on-ratings", {
            query: { min_rating: view.minRating },
            signal,
          })
        : client.request<{ games: Game[] }>("/v1/me/recommendations", {
            query: toNewGamesQuery(view.criteria),
            signal,
          }),
    select: (answer) => answer.games,
    retry: false, // a refusal (not enough ratings) will not change by asking again
  });
}

export interface TonightConditions {
  playersCount: number | undefined;
  playingTimeMax: number | undefined;
}

/** Drawing is not a lookup: every press gives another game, so it is a mutation and nothing is cached. */
export function useDrawGameForTonight() {
  const client = useApiClient();
  return useMutation({
    mutationFn: (conditions: TonightConditions) =>
      client.request<{ game: Game }>("/v1/me/tonight", {
        query: {
          players_count: conditions.playersCount,
          playing_time_max: conditions.playingTimeMax,
        },
      }),
  });
}

export type { RecommendationCriteria };
