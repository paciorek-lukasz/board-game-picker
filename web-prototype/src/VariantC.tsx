// PROTOTYPE C: visual. No sidebar. Big cover tiles, search + chips on top, filters in a bottom sheet,
// hero detail page, shelf as horizontal "shelves".
import { useState } from "react";
import { Cover, Pager, byId, games, hue, minutes, players, shelf, similarTo, type Game, type VariantProps } from "./shared";

function Tile({ game, onOpen, badge }: { game: Game; onOpen: () => void; badge?: string }) {
  return (
    <button onClick={onOpen} className="group relative block w-full overflow-hidden rounded-2xl text-left focus-visible:outline-2 focus-visible:outline-amber-400">
      <Cover game={game} className="aspect-[3/4] text-6xl transition group-hover:scale-105" />
      <div className="absolute inset-x-0 bottom-0 bg-gradient-to-t from-black/85 to-transparent p-3 pt-10 text-white">
        <h3 className="line-clamp-2 text-sm font-bold leading-tight">{game.name}</h3>
        <p className="text-xs text-white/70">{players(game)}p · {minutes(game)}</p>
      </div>
      <span className="absolute left-2 top-2 rounded-full bg-black/60 px-2 py-0.5 text-xs font-semibold text-amber-300">{badge ?? `★ ${game.bayes.toFixed(1)}`}</span>
    </button>
  );
}

function Sheet({ onClose }: { onClose: () => void }) {
  return (
    <div className="fixed inset-0 z-50 flex items-end bg-black/50 md:items-center md:justify-center" role="dialog" aria-modal="true" aria-label="Filters" onClick={onClose}>
      <div className="max-h-[85vh] w-full overflow-y-auto rounded-t-3xl bg-white p-5 text-slate-900 md:max-w-lg md:rounded-3xl" onClick={(e) => e.stopPropagation()}>
        <div className="mb-4 flex items-center justify-between"><h2 className="text-lg font-bold">Filters</h2><button onClick={onClose} aria-label="Close" className="text-2xl">×</button></div>
        <p className="mb-1 text-sm font-medium">Players</p><div className="mb-4 flex gap-2">{["1", "2", "3", "4", "5+"].map((n) => <button key={n} className="h-10 w-10 rounded-full border">{n}</button>)}</div>
        <p className="mb-1 text-sm font-medium">Time</p><div className="mb-4 flex gap-2">{["≤30", "≤60", "≤120", "any"].map((n) => <button key={n} className="rounded-full border px-4 py-2 text-sm">{n}</button>)}</div>
        <p className="mb-1 text-sm font-medium">Mechanics</p><div className="mb-4 flex flex-wrap gap-2">{["Hand Management", "Worker Placement", "Deck Building", "Cooperative Game", "Dice Rolling", "Set Collection"].map((n) => <button key={n} className="rounded-full border px-3 py-1.5 text-sm">{n}</button>)}<button className="px-2 text-sm text-amber-700 underline">+175 more</button></div>
        <button onClick={onClose} className="w-full rounded-full bg-slate-900 py-3 font-semibold text-white">Show 1 998 games</button>
      </div>
    </div>
  );
}

function Catalog({ go }: Pick<VariantProps, "go">) {
  const [sheet, setSheet] = useState(false);
  return (
    <div className="mx-auto max-w-6xl px-4 pb-6">
      <div className="sticky top-0 z-30 -mx-4 flex gap-2 bg-slate-950/95 px-4 py-3 backdrop-blur">
        <input className="min-w-0 flex-1 rounded-full bg-white/10 px-4 py-2.5 text-white placeholder-white/40" placeholder="Search 1 998 games…" />
        <button onClick={() => setSheet(true)} className="rounded-full bg-amber-400 px-5 font-semibold text-slate-900">Filters · 2</button>
      </div>
      <div className="mb-4 flex gap-2 overflow-x-auto text-sm"><span className="shrink-0 rounded-full bg-white/10 px-3 py-1">2 players ×</span><span className="shrink-0 rounded-full bg-white/10 px-3 py-1">≤ 60 min ×</span><span className="ml-auto shrink-0 text-white/50">Sort: Rank ▾</span></div>
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5">{games.slice(0, 24).map((g) => <Tile key={g.id} game={g} onOpen={() => go({ screen: "game", id: g.id })} />)}</div>
      <div className="text-white"><Pager /></div>
      {sheet && <Sheet onClose={() => setSheet(false)} />}
    </div>
  );
}

function GamePage({ id, go }: { id: number } & Pick<VariantProps, "go">) {
  const g = byId(id); const h = hue(g.id);
  return (
    <div>
      <div className="relative px-4 pb-8 pt-4" style={{ background: `linear-gradient(180deg, hsl(${h} 55% 30%), #020617)` }}>
        <button onClick={() => go({ screen: "catalog" })} className="mb-4 text-sm text-white/70">← Back</button>
        <div className="mx-auto flex max-w-4xl flex-col items-center gap-5 md:flex-row md:items-end">
          <Cover game={g} className="aspect-[3/4] w-40 rounded-2xl text-5xl shadow-2xl md:w-56" />
          <div className="text-center md:text-left"><p className="text-sm text-white/60">#{g.rank} overall · {g.year}</p><h1 className="text-3xl font-black md:text-5xl">{g.name}</h1>
            <div className="mt-3 flex flex-wrap justify-center gap-2 md:justify-start">{[`★ ${g.bayes.toFixed(2)}`, `${players(g)} players`, minutes(g), `${g.age}+`].map((p) => <span key={p} className="rounded-full bg-white/15 px-3 py-1 text-sm font-semibold">{p}</span>)}</div>
            <div className="mt-4 flex justify-center gap-2 md:justify-start"><button className="rounded-full bg-amber-400 px-5 py-2.5 font-semibold text-slate-900">Add to owned</button><button className="rounded-full border border-white/40 px-5 py-2.5">Wishlist</button></div></div>
        </div>
      </div>
      <div className="mx-auto max-w-4xl space-y-6 px-4 py-6">
        <p className="text-lg leading-relaxed text-white/80">{g.description}</p>
        <div className="flex flex-wrap gap-2">{[...g.mechanics, ...g.categories].map((t) => <span key={t} className="rounded-full border border-white/20 px-3 py-1 text-xs text-white/70">{t}</span>)}</div>
        <h2 className="text-xl font-bold">If you like this</h2>
        <div className="-mx-4 flex gap-3 overflow-x-auto px-4 pb-2">{similarTo(g).map((s) => <div key={s.id} className="w-36 shrink-0"><Tile game={s} onOpen={() => go({ id: s.id })} /></div>)}</div>
      </div>
    </div>
  );
}

function Shelf({ go }: Pick<VariantProps, "go">) {
  return (
    <div className="mx-auto max-w-6xl space-y-8 px-4 py-6">
      <h1 className="text-3xl font-black">Your shelf</h1>
      {(["owned", "wishlist"] as const).map((s) => (
        <section key={s}>
          <div className="mb-2 flex items-baseline justify-between"><h2 className="text-xl font-bold capitalize">{s}</h2><span className="text-sm text-white/50">{shelf[s].length} games</span></div>
          <div className="-mx-4 flex gap-3 overflow-x-auto px-4 pb-3">
            {(shelf[s] as { id: number; rating?: number }[]).map((it) => <div key={it.id} className="w-36 shrink-0 md:w-44"><Tile game={byId(it.id)} badge={it.rating ? `You: ${it.rating}` : undefined} onOpen={() => go({ screen: "game", id: it.id })} /></div>)}
          </div>
          <div className="h-1.5 rounded-full bg-gradient-to-r from-amber-900 via-amber-700 to-amber-900" />
        </section>))}
    </div>
  );
}

export default function VariantC({ route, go }: VariantProps) {
  const nav = [["catalog", "Discover"], ["shelf", "Shelf"], ["rec", "For you"], ["tonight", "Tonight"]] as const;
  return (
    <div className="min-h-screen bg-slate-950 pb-16 text-white md:pb-0">
      <header className="hidden items-center justify-between px-6 py-4 md:flex">
        <span className="text-xl font-black tracking-tight text-amber-400">BGP</span>
        <nav className="flex gap-1 rounded-full bg-white/10 p-1" aria-label="Main">{nav.map(([s, l]) => <button key={s} onClick={() => (s === "catalog" || s === "shelf") && go({ screen: s })} className={`rounded-full px-4 py-1.5 text-sm ${route.screen === s || (s === "catalog" && route.screen === "game") ? "bg-white text-slate-900 font-semibold" : "text-white/70"}`}>{l}</button>)}</nav>
        <span className="rounded-full bg-white/10 px-3 py-1.5 text-sm">demo.collector</span>
      </header>
      {route.screen === "catalog" && <Catalog go={go} />}
      {route.screen === "game" && <GamePage id={route.id} go={go} />}
      {route.screen === "shelf" && <Shelf go={go} />}
      <nav className="fixed inset-x-4 bottom-3 z-40 grid grid-cols-4 rounded-full bg-white/95 p-1 text-xs text-slate-900 shadow-xl md:hidden" aria-label="Main">
        {nav.map(([s, l]) => <button key={s} onClick={() => (s === "catalog" || s === "shelf") && go({ screen: s })} className={`rounded-full py-2.5 ${route.screen === s || (s === "catalog" && route.screen === "game") ? "bg-slate-900 font-semibold text-white" : ""}`}>{l}</button>)}
      </nav>
    </div>
  );
}
