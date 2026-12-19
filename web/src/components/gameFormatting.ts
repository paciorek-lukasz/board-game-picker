import type { Game } from "../api/types";

export function describePlayers(game: Game): string | undefined {
  const { min_players: fewest, max_players: most } = game;
  if (fewest === undefined && most === undefined) return undefined;
  if (fewest === undefined || most === undefined || fewest === most) return String(fewest ?? most);
  return `${fewest}–${most}`;
}

export function describePlayingTime(game: Game): string | undefined {
  const { min_play_time: shortest, max_play_time: longest, playing_time: typical } = game;
  if (shortest !== undefined && longest !== undefined && shortest !== longest) {
    return `${shortest}–${longest} min`;
  }
  const single = typical ?? longest ?? shortest;
  return single === undefined ? undefined : `${single} min`;
}

/** "2–4 players · 60–120 min", leaving out what the catalog does not know. */
export function summarizeGame(game: Game): string {
  const players = describePlayers(game);
  const time = describePlayingTime(game);
  return [players && `${players} players`, time].filter(Boolean).join(" · ");
}

export function formatRating(game: Game): string | undefined {
  return game.stats ? game.stats.bayes_average.toFixed(2) : undefined;
}
