import { describe, expect, it } from "vitest";
import { createJokeDeck } from "./deck";
import { NOT_FOUND_JOKES } from "./jokes";

describe("NOT_FOUND_JOKES", () => {
  it("has 50 distinct jokes", () => {
    expect(NOT_FOUND_JOKES).toHaveLength(50);
    expect(new Set(NOT_FOUND_JOKES).size).toBe(50);
  });
});

describe("createJokeDeck", () => {
  const jokes = ["a", "b", "c", "d", "e"];

  it("shows every joke once before any repeats", () => {
    const deck = createJokeDeck(jokes);
    const firstRound = Array.from({ length: jokes.length }, () => deck.next());
    expect([...firstRound].sort()).toEqual(jokes);
  });

  it("never starts a new round with the joke that ended the previous one", () => {
    for (let attempt = 0; attempt < 200; attempt++) {
      const deck = createJokeDeck(jokes);
      let previous = "";
      for (let step = 0; step < jokes.length * 3; step++) {
        const joke = deck.next();
        expect(joke).not.toBe(previous);
        previous = joke;
      }
    }
  });

  it("copes with a single joke", () => {
    const deck = createJokeDeck(["only"]);
    expect(deck.next()).toBe("only");
    expect(deck.next()).toBe("only");
  });
});
