import { useState } from "react";
import { describeError } from "../api/describeError";
import { useRemoveFromShelf, useSaveToShelf } from "../api/shelfQueries";
import type { ShelfItem, ShelfSection } from "../api/types";
import { ModalDialog } from "../components/ModalDialog";
import { Alert, PrimaryButton, SecondaryButton } from "../components/formControls";
import {
  draftOf,
  findNotesProblem,
  MAX_NOTES_LENGTH,
  MAX_RATING,
  type ShelfDraft,
} from "./shelfWrite";

const SECTIONS: { value: ShelfSection; label: string }[] = [
  { value: "owned", label: "Owned" },
  { value: "wishlist", label: "Wishlist" },
];

/** Adds a game to the shelf or changes it: section, your rating and notes. Also takes it off. */
export function ShelfItemEditor({
  open,
  onClose,
  gameId,
  gameName,
  item,
  startSection,
}: {
  open: boolean;
  onClose: () => void;
  gameId: number;
  gameName: string;
  /** The stored item; missing when the game is not on the shelf yet. */
  item: ShelfItem | undefined;
  startSection: ShelfSection;
}) {
  const [draft, setDraft] = useState<ShelfDraft>(() => draftOf(item, startSection));
  // every time the window opens it starts from what is stored now
  const [wasOpen, setWasOpen] = useState(open);
  if (open !== wasOpen) {
    setWasOpen(open);
    if (open) setDraft(draftOf(item, startSection));
  }
  const save = useSaveToShelf(gameId);
  const remove = useRemoveFromShelf(gameId);
  const notesProblem = findNotesProblem(draft.notes);
  const failure = save.error ?? remove.error;
  const busy = save.isPending || remove.isPending;

  function closeAndForget() {
    save.reset();
    remove.reset();
    onClose();
  }

  return (
    <ModalDialog
      open={open}
      onClose={closeAndForget}
      title={item ? "Edit shelf entry" : "Add to shelf"}
      description={gameName}
    >
      <form
        className="flex min-h-0 flex-1 flex-col"
        onSubmit={(event) => {
          event.preventDefault();
          if (notesProblem) return;
          save.mutate(draft, { onSuccess: closeAndForget });
        }}
      >
        <div className="space-y-5 overflow-y-auto px-5 py-5">
          {failure && <Alert>{describeError(failure).message}</Alert>}

          <fieldset>
            <legend className="mb-2 text-sm font-semibold">Shelf</legend>
            <div className="flex gap-2">
              {SECTIONS.map(({ value, label }) => (
                <button
                  key={value}
                  type="button"
                  aria-pressed={draft.section === value}
                  onClick={() => setDraft({ ...draft, section: value })}
                  className={`rounded-full border px-4 py-2 text-sm ${
                    draft.section === value
                      ? "border-transparent bg-ink text-page"
                      : "border-line hover:bg-page"
                  }`}
                >
                  {label}
                </button>
              ))}
            </div>
          </fieldset>

          <fieldset>
            <legend className="mb-2 text-sm font-semibold">Your rating</legend>
            <div className="flex flex-wrap gap-2">
              {[undefined, ...Array.from({ length: MAX_RATING }, (_, index) => index + 1)].map(
                (rating) => (
                  <button
                    key={rating ?? "none"}
                    type="button"
                    aria-pressed={draft.rating === rating}
                    aria-label={
                      rating === undefined ? "No rating" : `Rate ${rating} out of ${MAX_RATING}`
                    }
                    onClick={() => setDraft({ ...draft, rating })}
                    className={`rounded-full border px-3.5 py-2 text-sm ${
                      draft.rating === rating
                        ? "border-transparent bg-ink text-page"
                        : "border-line hover:bg-page"
                    }`}
                  >
                    {rating ?? "None"}
                  </button>
                ),
              )}
            </div>
          </fieldset>

          <div>
            <label htmlFor="shelf-notes" className="mb-1 block text-sm font-semibold">
              Notes
            </label>
            <textarea
              id="shelf-notes"
              rows={4}
              value={draft.notes}
              onChange={(event) => setDraft({ ...draft, notes: event.target.value })}
              aria-invalid={notesProblem ? true : undefined}
              aria-describedby="shelf-notes-hint"
              className="w-full rounded-xl border border-line bg-surface px-3 py-2.5 text-ink"
            />
            <p
              id="shelf-notes-hint"
              className={`mt-1 text-sm ${notesProblem ? "text-danger" : "text-muted"}`}
            >
              {notesProblem ?? `${draft.notes.trim().length} / ${MAX_NOTES_LENGTH}`}
            </p>
          </div>
        </div>

        <div className="flex flex-wrap gap-3 border-t border-line p-4">
          {item && (
            <SecondaryButton
              type="button"
              disabled={busy}
              onClick={() => remove.mutate(undefined, { onSuccess: closeAndForget })}
            >
              Remove
            </SecondaryButton>
          )}
          <PrimaryButton
            type="submit"
            disabled={busy || notesProblem !== undefined}
            className="ml-auto flex-1 sm:flex-none"
          >
            {save.isPending ? "Saving…" : "Save"}
          </PrimaryButton>
        </div>
      </form>
    </ModalDialog>
  );
}
