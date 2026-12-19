// PROTOTYPE B: dense. Left nav rail, filter chips in a toolbar, table-like rows, split view (list + detail panel) on desktop.
import { useState } from "react";
import { Cover, Pager, byId, games, minutes, players, shelf, similarTo, type Game, type VariantProps } from "./shared";

const Chip = ({ children, on }: { children: React.ReactNode; on?: boolean }) => <button className={`rounded-md border px-2.5 py-1 text-xs ${on ? "border-emerald-600 bg-emerald-50 text-emerald-800" : "bg-white"}`}>{children}</button>;

function Row({ game, active, onOpen, extra }: { game: Game; active?: boolean; onOpen: () => void; extra?: React.ReactNode }) {
  return (
    <button onClick={onOpen} className={`grid w-full grid-cols-[40px_1fr_auto] items-center gap-3 border-b px-3 py-2 text-left hover:bg-emerald-50 md:grid-cols-[40px_1fr_70px_80px_80px_60px] ${active ? "bg-emerald-50" : "bg-white"}`}>
      <Cover game={game} className="h-10 w-10 rounded text-xs" />
      <span className="min-w-0"><span className="block truncate font-medium">{game.name}</span><span className="block truncate text-xs text-slate-500 md:hidden">{players(game)}p · {minutes(game)} · {game.year}</span></span>
      <span className="text-right text-sm font-semibold md:order-last md:text-left">{extra ?? game.bayes.toFixed(2)}</span>
      <span className="hidden text-sm text-slate-600 md:block">{players(game)}p</span>
      <span className="hidden text-sm text-slate-600 md:block">{minutes(game)}</span>
      <span className="hidden text-sm text-slate-600 md:block">{game.year}</span>
    </button>
  );
}

function Detail({ id, go, compact }: { id: number; compact?: boolean } & Pick<VariantProps, "go">) {
  const g = byId(id);
  return (
    <article className="space-y-4 p-4">
      <div className="flex gap-3"><Cover game={g} className="h-20 w-20 shrink-0 rounded-lg text-2xl" />
        <div><h1 className="text-xl font-bold">{g.name}</h1><p className="text-sm text-slate-500">{g.year} · rank #{g.rank} · {g.rated.toLocaleString()} ratings</p>
          <p className="text-sm">Rating <b>{g.bayes.toFixed(2)}</b> (avg {g.average})</p></div></div>
      <table className="w-full text-sm"><tbody>
        {[["Players", players(g)], ["Playing time", minutes(g)], ["Min. age", `${g.age}+`], ["Mechanics", g.mechanics.join(", ")], ["Categories", g.categories.join(", ")]].map(([k, v]) => <tr key={k} className="border-b"><th className="py-1.5 pr-3 text-left font-medium text-slate-500">{k}</th><td>{v}</td></tr>)}
      </tbody></table>
      <p className="text-sm text-slate-700">{g.description}</p>
      <div className="flex gap-2"><button className="rounded bg-emerald-600 px-3 py-1.5 text-sm text-white">+ Owned</button><button className="rounded border px-3 py-1.5 text-sm">+ Wishlist</button></div>
      <h2 className="text-sm font-semibold uppercase tracking-wide text-slate-500">Similar</h2>
      <div className="border-t">{similarTo(g).slice(0, compact ? 4 : 6).map((s) => <Row key={s.id} game={s} onOpen={() => go({ screen: "game", id: s.id })} />)}</div>
    </article>
  );
}

function Catalog({ id, go }: { id: number } & Pick<VariantProps, "go">) {
  const [selected, setSelected] = useState(id);
  const isDesktop = typeof matchMedia !== "undefined" && matchMedia("(min-width: 1024px)").matches;
  return (
    <div className="lg:grid lg:h-[calc(100vh-0px)] lg:grid-cols-[1fr_420px]">
      <section className="lg:overflow-y-auto">
        <div className="sticky top-0 z-10 space-y-2 border-b bg-slate-50 p-3">
          <div className="flex gap-2"><input className="min-w-0 flex-1 rounded-md border bg-white px-3 py-1.5 text-sm" placeholder="Search by name" /><select className="rounded-md border bg-white px-2 text-sm"><option>Rank</option><option>Rating</option><option>Year</option></select></div>
          <div className="flex gap-1.5 overflow-x-auto pb-1"><Chip on>2 players</Chip><Chip>≤ 60 min</Chip><Chip>Age 10+</Chip><Chip>Mechanics ▾</Chip><Chip>Categories ▾</Chip><Chip>Min. rating ▾</Chip><Chip>Clear</Chip></div>
        </div>
        <div className="hidden grid-cols-[40px_1fr_70px_80px_80px_60px] gap-3 border-b bg-slate-100 px-3 py-1.5 text-xs font-semibold uppercase text-slate-500 md:grid"><span /><span>Name</span><span>Players</span><span>Time</span><span>Year</span><span>Rating</span></div>
        {games.slice(0, 24).map((g) => <Row key={g.id} game={g} active={isDesktop && selected === g.id} onOpen={() => (isDesktop ? setSelected(g.id) : go({ screen: "game", id: g.id }))} />)}
        <Pager />
      </section>
      <aside className="hidden border-l bg-white lg:block lg:overflow-y-auto"><Detail id={selected} go={go} compact /></aside>
    </div>
  );
}

function Shelf({ go }: Pick<VariantProps, "go">) {
  return (
    <div className="max-w-4xl">
      {(["owned", "wishlist"] as const).map((s) => (
        <section key={s}><h2 className="sticky top-0 border-b bg-slate-100 px-3 py-2 text-sm font-semibold capitalize">{s} · {shelf[s].length}</h2>
          {(shelf[s] as { id: number; rating?: number }[]).map((it) => <Row key={it.id} game={byId(it.id)} onOpen={() => go({ screen: "game", id: it.id })} extra={it.rating ? `${it.rating}/10` : "-"} />)}
        </section>))}
      <p className="p-3 text-xs text-slate-500">Click a row to open the game. Rating shown is yours.</p>
    </div>
  );
}

export default function VariantB({ route, go }: VariantProps) {
  const nav = [["catalog", "Games", "▦"], ["shelf", "Shelf", "☰"], ["rec", "For you", "★"], ["tonight", "Tonight", "☾"]] as const;
  return (
    <div className="min-h-screen bg-slate-50 pb-14 text-slate-900 md:grid md:grid-cols-[72px_1fr] md:pb-0">
      <nav className="fixed inset-x-0 bottom-0 z-40 grid grid-cols-4 border-t bg-slate-900 text-xs text-slate-300 md:static md:flex md:h-screen md:flex-col md:border-r md:border-t-0 md:pt-4" aria-label="Main">
        {nav.map(([s, l, icon]) => <button key={s} onClick={() => (s === "catalog" || s === "shelf") && go({ screen: s })} className={`flex flex-col items-center gap-0.5 py-2.5 md:py-4 ${route.screen === s || (s === "catalog" && route.screen === "game") ? "bg-emerald-600 text-white" : ""}`}><span className="text-lg">{icon}</span>{l}</button>)}
        <span className="hidden md:mt-auto md:block md:py-4 md:text-center md:text-[10px]">demo.<br />collector</span>
      </nav>
      <main>
        {route.screen === "catalog" && <Catalog id={route.id} go={go} />}
        {route.screen === "game" && <div className="max-w-2xl bg-white"><button onClick={() => go({ screen: "catalog" })} className="px-4 pt-3 text-sm text-emerald-700">← Games</button><Detail id={route.id} go={go} /></div>}
        {route.screen === "shelf" && <Shelf go={go} />}
      </main>
    </div>
  );
}
