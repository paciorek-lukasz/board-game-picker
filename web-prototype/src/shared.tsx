// PROTOTYPE, wipe me. Throwaway shared bits: data, URL routing, placeholder cover, switcher.
import { useEffect, useState } from "react";
import gamesJson from "./games.json";

export type Game = (typeof gamesJson)[number];
export const games: Game[] = gamesJson;
export type Screen = "catalog" | "game" | "shelf";

// Stub shelf (read-only prototype).
export const shelf = {
  owned: [
    { id: 1, rating: 9, notes: "Best with 4" }, { id: 4, rating: 8, notes: "" }, { id: 7, rating: 10, notes: "Our Friday classic" },
    { id: 12, rating: 7, notes: "" }, { id: 20, rating: 8, notes: "Long, but worth it" }, { id: 33, rating: 6, notes: "" },
  ],
  wishlist: [{ id: 2 }, { id: 9 }, { id: 15 }, { id: 41 }],
} as { owned: { id: number; rating: number; notes: string }[]; wishlist: { id: number }[] };

export const byId = (id: number) => games.find((g) => g.id === id) ?? games[0];
export const similarTo = (game: Game) =>
  games.filter((g) => g.id !== game.id)
    .map((g) => ({ g, s: g.mechanics.filter((m) => game.mechanics.includes(m)).length + g.categories.filter((c) => game.categories.includes(c)).length }))
    .sort((a, b) => b.s - a.s).slice(0, 6).map((x) => x.g);

export const players = (g: Game) => (g.minPlayers === g.maxPlayers ? `${g.minPlayers}` : `${g.minPlayers}-${g.maxPlayers}`);
export const minutes = (g: Game) => (g.minTime && g.maxTime && g.minTime !== g.maxTime ? `${g.minTime}-${g.maxTime} min` : `${g.time ?? "?"} min`);

export type Route = { variant: string; screen: Screen; id: number };
const read = (): Route => {
  const p = new URLSearchParams(location.search);
  return { variant: p.get("variant") ?? "A", screen: (p.get("screen") as Screen) ?? "catalog", id: Number(p.get("id") ?? 1) };
};
export function useRoute() {
  const [route, setRoute] = useState<Route>(read);
  useEffect(() => { const f = () => setRoute(read()); addEventListener("popstate", f); return () => removeEventListener("popstate", f); }, []);
  const go = (next: Partial<Route>, replace = false) => {
    const merged = { ...read(), ...next };
    const p = new URLSearchParams({ variant: merged.variant, screen: merged.screen, id: String(merged.id) });
    history[replace ? "replaceState" : "pushState"]({}, "", `?${p}`);
    setRoute(read());
    if (!replace) scrollTo(0, 0);
  };
  return { route, go };
}

// Placeholder "cover": the data has no images, so every variant has to invent one.
export const hue = (id: number) => (id * 47) % 360;
export const initials = (name: string) => name.split(/[\s:]+/).filter(Boolean).slice(0, 2).map((w) => w[0]).join("").toUpperCase();
export function Cover({ game, className = "" }: { game: Game; className?: string }) {
  const h = hue(game.id);
  return (
    <div className={`flex items-center justify-center font-black text-white/90 select-none ${className}`}
      style={{ background: `linear-gradient(135deg, hsl(${h} 60% 42%), hsl(${(h + 50) % 360} 65% 28%))` }} aria-hidden>
      {initials(game.name)}
    </div>
  );
}

export function PrototypeSwitcher({ variants, current, onPick }: { variants: Record<string, string>; current: string; onPick: (v: string) => void }) {
  const keys = Object.keys(variants);
  const step = (d: number) => onPick(keys[(keys.indexOf(current) + d + keys.length) % keys.length]);
  useEffect(() => {
    const f = (e: KeyboardEvent) => {
      if ((e.target as HTMLElement).closest("input,textarea,[contenteditable]")) return;
      if (e.key === "ArrowLeft") step(-1);
      if (e.key === "ArrowRight") step(1);
    };
    addEventListener("keydown", f); return () => removeEventListener("keydown", f);
  });
  return (
    <div className="fixed bottom-20 left-1/2 z-50 -translate-x-1/2 md:bottom-4 flex items-center gap-3 rounded-full bg-black px-4 py-2 text-sm text-white shadow-2xl ring-2 ring-yellow-400">
      <button onClick={() => step(-1)} className="px-2 text-lg" aria-label="Previous variant">←</button>
      <span className="whitespace-nowrap font-mono">PROTOTYPE {current} ({variants[current]})</span>
      <button onClick={() => step(1)} className="px-2 text-lg" aria-label="Next variant">→</button>
    </div>
  );
}

export type VariantProps = { route: Route; go: (r: Partial<Route>) => void };
export const Pager = ({ page = 1, pages = 84 }: { page?: number; pages?: number }) => (
  <nav className="flex items-center justify-center gap-4 py-6 text-sm" aria-label="Pagination">
    <button disabled className="rounded-md border px-3 py-1.5 opacity-40">Previous</button>
    <span>Page {page} of {pages}</span>
    <button className="rounded-md border px-3 py-1.5">Next</button>
  </nav>
);
