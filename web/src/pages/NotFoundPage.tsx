import { useState } from "react";
import { Link } from "react-router";
import { createJokeDeck } from "../notfound/deck";
import { NOT_FOUND_JOKES } from "../notfound/jokes";

export function NotFoundPage() {
  const [deck] = useState(() => createJokeDeck(NOT_FOUND_JOKES));
  const [joke, setJoke] = useState(() => deck.next());

  return (
    <section
      aria-labelledby="not-found-title"
      className="mx-auto flex max-w-2xl flex-col items-center gap-4 px-4 py-12 text-center"
    >
      <p aria-hidden className="text-8xl leading-none font-extrabold tracking-tighter text-link">
        404
      </p>
      <h1 id="not-found-title" className="text-3xl font-bold">
        This page isn't here
      </h1>
      <p className="max-w-prose text-muted">
        I checked memory, cache, and under the couch.{" "}
        <code className="rounded-md border border-line bg-surface px-1.5 py-0.5 text-sm">
          NullPointerException
        </code>{" "}
        says it hasn't seen it either.
      </p>
      <blockquote className="my-2 w-full rounded-xl border border-line border-l-4 border-l-accent bg-surface px-6 py-5 text-left font-mono text-sm leading-7">
        {joke}
      </blockquote>
      <div className="flex flex-wrap justify-center gap-3">
        <Link to="/" className="rounded-full border border-line px-4 py-2 text-sm hover:bg-surface">
          ← Back to Discover
        </Link>
        <button
          type="button"
          onClick={() => setJoke(deck.next())}
          className="rounded-full bg-accent px-4 py-2 text-sm font-semibold text-on-accent"
        >
          Another joke
        </button>
      </div>
    </section>
  );
}
