function shuffled<T>(items: readonly T[], random: () => number): T[] {
  const copy = items.slice();
  for (let index = copy.length - 1; index > 0; index--) {
    const other = Math.floor(random() * (index + 1));
    [copy[index], copy[other]] = [copy[other] as T, copy[index] as T];
  }
  return copy;
}

// Hands out every joke once, in random order, before any repeats. A new round never starts
// with the joke that ended the previous one.
export function createJokeDeck(jokes: readonly string[], random: () => number = Math.random) {
  let deck: string[] = [];
  let last: string | undefined;

  return {
    next(): string {
      if (deck.length === 0) {
        deck = shuffled(jokes, random);
        const lastIndex = deck.length - 1;
        if (deck.length > 1 && deck[lastIndex] === last) {
          [deck[0], deck[lastIndex]] = [deck[lastIndex] as string, deck[0] as string];
        }
      }
      last = deck.pop() as string;
      return last;
    },
  };
}
