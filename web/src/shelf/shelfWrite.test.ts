import { describe, expect, it } from "vitest";
import type { ShelfItem } from "../api/types";
import {
  describeShelfItem,
  draftOf,
  findNotesProblem,
  MAX_NOTES_LENGTH,
  toShelfWriteBody,
} from "./shelfWrite";

const item: ShelfItem = {
  game_id: 5,
  section: "wishlist",
  rating: 8,
  notes: "Best with 4",
  added_at: "2026-01-01T00:00:00Z",
};

describe("the body of a shelf write", () => {
  it("sends a rating and notes as they are, with the notes trimmed", () => {
    expect(toShelfWriteBody({ section: "owned", rating: 7, notes: "  fun  " })).toEqual({
      section: "owned",
      rating: 7,
      notes: "fun",
    });
  });

  it("clears the rating and the notes explicitly, because a field left out would keep the old one", () => {
    expect(toShelfWriteBody({ section: "owned", rating: undefined, notes: "   " })).toEqual({
      section: "owned",
      rating: 0,
      notes: "",
    });
  });
});

describe("the draft of an item", () => {
  it("starts from what is stored", () => {
    expect(draftOf(item, "owned")).toEqual({
      section: "wishlist",
      rating: 8,
      notes: "Best with 4",
    });
  });

  it("starts empty in the given section for a game that is not on the shelf", () => {
    expect(draftOf(undefined, "owned")).toEqual({ section: "owned", rating: undefined, notes: "" });
  });
});

describe("notes", () => {
  it("accepts the longest allowed text and refuses one character more", () => {
    expect(findNotesProblem("a".repeat(MAX_NOTES_LENGTH))).toBeUndefined();
    expect(findNotesProblem("a".repeat(MAX_NOTES_LENGTH + 1))).toContain("at most 1000");
  });
});

describe("describeShelfItem", () => {
  it("names the section and the rating when there is one", () => {
    expect(describeShelfItem(item)).toBe("Wishlisted · your rating 8/10");
    expect(describeShelfItem({ ...item, section: "owned", rating: undefined })).toBe("Owned");
  });
});
