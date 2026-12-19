import type { ShelfItem, ShelfSection } from "../api/types";

export const MAX_RATING = 10;
export const MAX_NOTES_LENGTH = 1000;

/** What the person is editing: no rating is `undefined`, no notes are an empty text. */
export interface ShelfDraft {
  section: ShelfSection;
  rating: number | undefined;
  notes: string;
}

export interface ShelfWriteBody {
  section: ShelfSection;
  rating?: number;
  notes?: string;
}

export function draftOf(item: ShelfItem | undefined, section: ShelfSection): ShelfDraft {
  return { section: item?.section ?? section, rating: item?.rating, notes: item?.notes ?? "" };
}

/**
 * The body of PUT /v1/me/shelf/{game_id}. The gateway keeps a field that is left out, and clears a
 * rating of 0 and notes of "", so removing a rating or notes must be sent explicitly.
 */
export function toShelfWriteBody(draft: ShelfDraft): ShelfWriteBody {
  return { section: draft.section, rating: draft.rating ?? 0, notes: draft.notes.trim() };
}

export function findNotesProblem(notes: string): string | undefined {
  return notes.trim().length > MAX_NOTES_LENGTH
    ? `Notes can have at most ${MAX_NOTES_LENGTH} characters.`
    : undefined;
}

export function describeShelfItem(item: ShelfItem): string {
  const section = item.section === "owned" ? "Owned" : "Wishlisted";
  return item.rating ? `${section} · your rating ${item.rating}/${MAX_RATING}` : section;
}
