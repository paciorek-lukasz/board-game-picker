import { useState } from "react";
import { Link, useLocation } from "react-router";
import { findOnShelf, useShelfOverview } from "../api/shelfQueries";
import type { Game, ShelfSection } from "../api/types";
import { useSession } from "../app/AuthProvider";
import { PrimaryButton, SecondaryButton } from "../components/formControls";
import { ShelfItemEditor } from "./ShelfItemEditor";
import { describeShelfItem } from "./shelfWrite";

/** On a game page: where the game is on your shelf, and the buttons to put it there or change it. */
export function ShelfControls({ game }: { game: Game }) {
  const session = useSession();
  const location = useLocation();
  const overview = useShelfOverview();
  const [editing, setEditing] = useState<ShelfSection | undefined>();

  if (session.status === "signed-out") {
    return (
      <p className="mt-4 text-sm text-muted">
        <Link to="/login" state={{ from: location.pathname }} className="text-link underline">
          Sign in
        </Link>{" "}
        to add this game to your shelf.
      </p>
    );
  }
  if (session.status !== "signed-in") return null;
  if (overview.isPending) return <p className="mt-4 text-sm text-muted">Checking your shelf…</p>;
  if (overview.isError) {
    return <p className="mt-4 text-sm text-muted">Your shelf could not be loaded right now.</p>;
  }

  const item = findOnShelf(overview.data, game.id);
  return (
    <div className="mt-4 flex flex-wrap items-center justify-center gap-3 md:justify-start">
      {item ? (
        <>
          <span className="text-sm font-semibold">{describeShelfItem(item)}</span>
          <SecondaryButton type="button" onClick={() => setEditing(item.section)}>
            Edit
          </SecondaryButton>
        </>
      ) : (
        <>
          <PrimaryButton type="button" onClick={() => setEditing("owned")}>
            Add to owned
          </PrimaryButton>
          <SecondaryButton type="button" onClick={() => setEditing("wishlist")}>
            Add to wishlist
          </SecondaryButton>
        </>
      )}
      <ShelfItemEditor
        open={editing !== undefined}
        onClose={() => setEditing(undefined)}
        gameId={game.id}
        gameName={game.name}
        item={item}
        startSection={editing ?? "owned"}
      />
    </div>
  );
}
