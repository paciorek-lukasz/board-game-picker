const buttonClass =
  "rounded-full border border-line px-4 py-2 hover:bg-surface disabled:opacity-40";

/**
 * On a phone the page number has a row of its own above the four buttons; from a small tablet up
 * everything is in one row: First, Previous, Page X of Y, Next, Last.
 */
export function Pager({
  page,
  pageCount,
  onChange,
}: {
  page: number;
  pageCount: number;
  onChange: (page: number) => void;
}) {
  return (
    <nav
      aria-label="Pages"
      className="flex flex-wrap items-center justify-center gap-2 py-8 text-sm sm:gap-3"
    >
      <span
        aria-live="polite"
        className="order-first w-full text-center sm:order-none sm:w-auto sm:px-1"
      >
        Page {page} of {pageCount}
      </span>
      <button
        type="button"
        aria-label="First page"
        disabled={page <= 1}
        onClick={() => onChange(1)}
        className={`${buttonClass} sm:order-first`}
      >
        First
      </button>
      <button
        type="button"
        disabled={page <= 1}
        onClick={() => onChange(page - 1)}
        className={`${buttonClass} sm:order-first`}
      >
        Previous
      </button>
      <button
        type="button"
        disabled={page >= pageCount}
        onClick={() => onChange(page + 1)}
        className={buttonClass}
      >
        Next
      </button>
      <button
        type="button"
        aria-label="Last page"
        disabled={page >= pageCount}
        onClick={() => onChange(pageCount)}
        className={buttonClass}
      >
        Last
      </button>
    </nav>
  );
}
