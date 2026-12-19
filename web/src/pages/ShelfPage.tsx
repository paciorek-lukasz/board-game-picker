import { useState } from "react";
import { Link, useSearchParams } from "react-router";
import { SHELF_PAGE_SIZE, useShelfOverview, useShelfPage } from "../api/shelfQueries";
import type { ShelfItem, ShelfSection } from "../api/types";
import { ErrorPanel } from "../components/ErrorPanel";
import { GameTile, GameTileSkeleton } from "../components/GameTile";
import { Pager } from "../components/Pager";
import { SecondaryButton } from "../components/formControls";
import { ShelfItemEditor } from "../shelf/ShelfItemEditor";
import { describeShelfItem } from "../shelf/shelfWrite";

const SECTION_TITLES: Record<ShelfSection, string> = { owned: "Owned", wishlist: "Wishlist" };

function sectionFrom(parameters: URLSearchParams): ShelfSection {
  return parameters.get("section") === "wishlist" ? "wishlist" : "owned";
}

function pageFrom(parameters: URLSearchParams): number {
  const text = parameters.get("page") ?? "";
  return /^\d+$/.test(text) && Number(text) >= 1 ? Number(text) : 1;
}

function ShelfEntry({ item, onEdit }: { item: ShelfItem; onEdit: () => void }) {
  const name = item.game?.name ?? `Game #${item.game_id}`;
  return (
    <li className="flex flex-col gap-2">
      {item.game ? (
        <GameTile game={item.game} />
      ) : (
        <div className="flex aspect-[3/4] items-center justify-center rounded-2xl border border-line p-3 text-center text-sm text-muted">
          {name} is no longer in the catalog.
        </div>
      )}
      <p className="text-sm font-semibold">{describeShelfItem(item)}</p>
      {item.notes && <p className="line-clamp-2 text-sm text-muted">{item.notes}</p>}
      <SecondaryButton
        type="button"
        onClick={onEdit}
        aria-label={`Edit ${name} on your shelf`}
        className="py-1.5 text-sm"
      >
        Edit
      </SecondaryButton>
    </li>
  );
}

export function ShelfPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const section = sectionFrom(searchParams);
  const page = pageFrom(searchParams);
  const shelf = useShelfPage(section, page);
  const overview = useShelfOverview();
  const [editedItem, setEditedItem] = useState<ShelfItem | undefined>();
  const pageCount = Math.max(1, Math.ceil((shelf.data?.total ?? 0) / SHELF_PAGE_SIZE));

  return (
    <div className="mx-auto max-w-6xl px-4 pb-6">
      <h1 className="text-3xl font-black">Your shelf</h1>
      <nav aria-label="Shelf sections" className="mt-4 flex gap-2">
        {(Object.keys(SECTION_TITLES) as ShelfSection[]).map((name) => {
          const total = overview.data?.[name].total;
          return (
            <Link
              key={name}
              to={`/shelf?section=${name}`}
              aria-current={name === section ? "page" : undefined}
              className={`rounded-full border px-4 py-2 text-sm ${
                name === section
                  ? "border-transparent bg-ink font-semibold text-page"
                  : "border-line hover:bg-surface"
              }`}
            >
              {SECTION_TITLES[name]}
              {total !== undefined && ` (${total})`}
            </Link>
          );
        })}
      </nav>

      <div className="mt-6">
        {shelf.isError && <ErrorPanel error={shelf.error} onRetry={() => void shelf.refetch()} />}
        {shelf.isPending && (
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5" aria-busy="true">
            {Array.from({ length: 5 }, (_, index) => (
              <GameTileSkeleton key={index} />
            ))}
          </div>
        )}
        {shelf.data && shelf.data.items.length === 0 && (
          <div className="py-16 text-center">
            <p className="text-lg font-semibold">
              {section === "owned" ? "No games on your shelf yet." : "Your wishlist is empty."}
            </p>
            <p className="mt-1 text-muted">
              <Link to="/" className="text-link underline">
                Browse the catalog
              </Link>{" "}
              and add some.
            </p>
          </div>
        )}
        {shelf.data && shelf.data.items.length > 0 && (
          <ul
            className={`grid grid-cols-2 gap-x-3 gap-y-6 sm:grid-cols-3 lg:grid-cols-5 ${shelf.isPlaceholderData ? "opacity-60" : ""}`}
          >
            {shelf.data.items.map((item) => (
              <ShelfEntry key={item.game_id} item={item} onEdit={() => setEditedItem(item)} />
            ))}
          </ul>
        )}
        {shelf.data && shelf.data.total > SHELF_PAGE_SIZE && (
          <Pager
            page={Math.min(page, pageCount)}
            pageCount={pageCount}
            onChange={(next) => {
              setSearchParams({ section, page: String(next) });
              window.scrollTo(0, 0);
            }}
          />
        )}
      </div>
      <ShelfItemEditor
        key={editedItem?.game_id ?? "none"}
        open={editedItem !== undefined}
        onClose={() => setEditedItem(undefined)}
        gameId={editedItem?.game_id ?? 0}
        gameName={editedItem?.game?.name ?? `Game #${editedItem?.game_id}`}
        item={editedItem}
        startSection={editedItem?.section ?? section}
      />
    </div>
  );
}
