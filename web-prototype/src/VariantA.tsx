// PROTOTYPE A: classic. Top bar (desktop) / bottom tab bar (phone), permanent filter sidebar, card grid.
import { useState } from "react";
import { Cover, Pager, byId, games, minutes, players, shelf, similarTo, type Game, type VariantProps } from "./shared";

const tabs = [["catalog", "Games"], ["shelf", "My shelf"]] as const;

function Card({ game, onOpen }: { game: Game; onOpen: () => void }) {
  return (
    <button onClick={onOpen} className="group overflow-hidden rounded-xl border border-slate-200 bg-white text-left shadow-sm transition hover:shadow-md focus-visible:outline-2 focus-visible:outline-indigo-600">
      <Cover game={game} className="aspect-[4/3] text-4xl" />
      <div className="space-y-1 p-3">
        <h3 className="truncate font-semibold group-hover:text-indigo-700">{game.name}</h3>
        <p className="text-xs text-slate-500">{game.year} · {players(game)} players · {minutes(game)}</p>
        <p className="text-sm font-medium text-indigo-700">★ {game.bayes.toFixed(2)}</p>
      </div>
    </button>
  );
}

function Filters() {
  return (
    <form className="space-y-4 text-sm" onSubmit={(e) => e.preventDefault()}>
      <label className="block">Name<input className="mt-1 w-full rounded-md border px-2 py-1.5" placeholder="e.g. Brass" /></label>
      <label className="block">Players<select className="mt-1 w-full rounded-md border px-2 py-1.5"><option>Any</option><option>2</option><option>3</option><option>4</option><option>5+</option></select></label>
      <label className="block">Max time<select className="mt-1 w-full rounded-md border px-2 py-1.5"><option>Any</option><option>30 min</option><option>60 min</option><option>120 min</option></select></label>
      <label className="block">Min. age<input type="number" className="mt-1 w-full rounded-md border px-2 py-1.5" placeholder="12" /></label>
      <fieldset><legend className="mb-1">Mechanics</legend>
        {["Hand Management", "Worker Placement", "Deck Building", "Cooperative Game"].map((m) => <label key={m} className="flex gap-2 py-0.5"><input type="checkbox" />{m}</label>)}
        <button type="button" className="mt-1 text-indigo-700 underline">Show all 181</button></fieldset>
      <fieldset><legend className="mb-1">Categories</legend>
        {["Economic", "Fantasy", "Science Fiction"].map((m) => <label key={m} className="flex gap-2 py-0.5"><input type="checkbox" />{m}</label>)}
        <button type="button" className="mt-1 text-indigo-700 underline">Show all 84</button></fieldset>
      <button className="w-full rounded-md bg-indigo-600 py-2 font-medium text-white">Apply</button>
    </form>
  );
}

function Catalog({ go }: Pick<VariantProps, "go">) {
  const [open, setOpen] = useState(false);
  return (
    <div className="mx-auto grid max-w-7xl gap-6 p-4 md:grid-cols-[240px_1fr]">
      <aside className="md:sticky md:top-20 md:self-start">
        <button className="mb-2 w-full rounded-md border bg-white py-2 md:hidden" onClick={() => setOpen(!open)} aria-expanded={open}>{open ? "Hide filters" : "Filters"}</button>
        <div className={`${open ? "block" : "hidden"} rounded-xl border bg-white p-4 md:block`}><Filters /></div>
      </aside>
      <section>
        <div className="mb-3 flex items-center justify-between text-sm"><span>1 998 games</span>
          <label>Sort <select className="rounded-md border px-2 py-1"><option>Rank</option><option>Rating</option><option>Year</option><option>Name</option></select></label></div>
        <div className="grid grid-cols-2 gap-3 lg:grid-cols-3 xl:grid-cols-4">
          {games.slice(0, 24).map((g) => <Card key={g.id} game={g} onOpen={() => go({ screen: "game", id: g.id })} />)}
        </div>
        <Pager />
      </section>
    </div>
  );
}

function GamePage({ id, go }: { id: number } & Pick<VariantProps, "go">) {
  const g = byId(id);
  return (
    <div className="mx-auto max-w-5xl space-y-6 p-4">
      <button onClick={() => go({ screen: "catalog" })} className="text-sm text-indigo-700">← Back to games</button>
      <div className="grid gap-6 md:grid-cols-[320px_1fr]">
        <Cover game={g} className="aspect-square rounded-2xl text-7xl" />
        <div className="space-y-4">
          <h1 className="text-3xl font-bold">{g.name} <span className="text-lg font-normal text-slate-500">({g.year})</span></h1>
          <p className="text-slate-700">{g.description}</p>
          <dl className="grid grid-cols-2 gap-3 sm:grid-cols-4">
            {[["Players", players(g)], ["Time", minutes(g)], ["Age", `${g.age}+`], ["Rating", g.bayes.toFixed(2)]].map(([k, v]) => <div key={k} className="rounded-lg bg-slate-100 p-3"><dt className="text-xs text-slate-500">{k}</dt><dd className="text-lg font-semibold">{v}</dd></div>)}
          </dl>
          <div className="flex flex-wrap gap-1.5">{[...g.categories, ...g.mechanics].map((t) => <span key={t} className="rounded-full bg-indigo-50 px-2.5 py-0.5 text-xs text-indigo-800">{t}</span>)}</div>
          <div className="flex gap-2"><button className="rounded-md bg-indigo-600 px-4 py-2 text-white">Add to owned</button><button className="rounded-md border px-4 py-2">Add to wishlist</button></div>
        </div>
      </div>
      <section><h2 className="mb-3 text-xl font-semibold">Similar games</h2>
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6">{similarTo(g).map((s) => <Card key={s.id} game={s} onOpen={() => go({ id: s.id })} />)}</div></section>
    </div>
  );
}

function Shelf({ go }: Pick<VariantProps, "go">) {
  const [section, setSection] = useState<"owned" | "wishlist">("owned");
  const items = shelf[section] as { id: number; rating?: number; notes?: string }[];
  return (
    <div className="mx-auto max-w-5xl space-y-4 p-4">
      <h1 className="text-2xl font-bold">My shelf</h1>
      <div role="tablist" className="flex gap-1 border-b">
        {(["owned", "wishlist"] as const).map((s) => <button key={s} role="tab" aria-selected={section === s} onClick={() => setSection(s)} className={`px-4 py-2 capitalize ${section === s ? "border-b-2 border-indigo-600 font-semibold" : "text-slate-500"}`}>{s} ({shelf[s].length})</button>)}
      </div>
      <div className="grid grid-cols-2 gap-3 md:grid-cols-3 lg:grid-cols-4">
        {items.map((it) => { const g = byId(it.id); return (
          <div key={it.id} className="relative">
            <Card game={g} onOpen={() => go({ screen: "game", id: g.id })} />
            {it.rating && <span className="absolute right-2 top-2 rounded-full bg-black/70 px-2 py-0.5 text-xs text-white">Your {it.rating}/10</span>}
          </div>); })}
      </div>
    </div>
  );
}

export default function VariantA({ route, go }: VariantProps) {
  return (
    <div className="min-h-screen bg-slate-50 pb-16 text-slate-900 md:pb-0">
      <header className="sticky top-0 z-40 hidden border-b bg-white md:block">
        <div className="mx-auto flex h-14 max-w-7xl items-center gap-6 px-4">
          <span className="font-extrabold text-indigo-700">BoardGamePicker</span>
          {tabs.map(([s, l]) => <button key={s} onClick={() => go({ screen: s })} className={route.screen === s ? "font-semibold" : "text-slate-500"}>{l}</button>)}
          <button className="text-slate-500">Recommendations</button><button className="text-slate-500">Tonight</button>
          <span className="ml-auto text-sm">demo.collector ▾</span>
        </div>
      </header>
      <header className="flex h-12 items-center justify-between border-b bg-white px-4 md:hidden"><span className="font-extrabold text-indigo-700">BoardGamePicker</span><span className="text-sm">demo.collector</span></header>
      {route.screen === "catalog" && <Catalog go={go} />}
      {route.screen === "game" && <GamePage id={route.id} go={go} />}
      {route.screen === "shelf" && <Shelf go={go} />}
      <nav className="fixed inset-x-0 bottom-0 z-40 grid grid-cols-4 border-t bg-white text-xs md:hidden" aria-label="Main">
        {[["catalog", "Games"], ["shelf", "Shelf"], ["rec", "For you"], ["tonight", "Tonight"]].map(([s, l]) => <button key={s} onClick={() => (s === "catalog" || s === "shelf") && go({ screen: s })} className={`py-3 ${route.screen === s ? "font-bold text-indigo-700" : "text-slate-500"}`}>{l}</button>)}
      </nav>
    </div>
  );
}
