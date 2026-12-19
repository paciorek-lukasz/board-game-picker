import { Link } from "react-router";
import type { Game } from "../api/types";
import { formatRating, summarizeGame } from "./gameFormatting";

// The catalog has no pictures, so every game gets a cover made of its own colour and initials.
const hueOf = (gameId: number) => (gameId * 47) % 360;
const initialsOf = (name: string) =>
  name
    .split(/[\s:]+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((word) => word[0])
    .join("")
    .toUpperCase();

export function Cover({ game, className = "" }: { game: Game; className?: string }) {
  const hue = hueOf(game.id);
  return (
    <div
      aria-hidden
      className={`flex items-center justify-center font-black text-white select-none ${className}`}
      style={{
        background: `linear-gradient(135deg, hsl(${hue} 55% 34%), hsl(${(hue + 50) % 360} 60% 20%))`,
      }}
    >
      {initialsOf(game.name)}
    </div>
  );
}

export function GameTile({ game }: { game: Game }) {
  const rating = formatRating(game);
  return (
    <Link
      to={`/games/${game.id}`}
      className="group relative block overflow-hidden rounded-2xl border border-line"
    >
      <Cover
        game={game}
        className="aspect-[3/4] text-5xl transition-transform group-hover:scale-105"
      />
      <div className="absolute inset-x-0 bottom-0 bg-gradient-to-t from-black/90 to-transparent p-3 pt-12 text-white">
        <h3 className="line-clamp-2 text-sm leading-tight font-bold">{game.name}</h3>
        <p className="text-xs text-slate-200">{summarizeGame(game)}</p>
      </div>
      {rating && (
        <span className="absolute top-2 left-2 rounded-full bg-black/70 px-2 py-0.5 text-xs font-semibold text-amber-300">
          ★ {rating}
        </span>
      )}
    </Link>
  );
}

export function GameTileSkeleton() {
  return <div className="aspect-[3/4] animate-pulse rounded-2xl bg-line" aria-hidden />;
}
