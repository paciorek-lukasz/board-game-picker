const edgeButtonClass =
  "rounded-full border border-line px-3 py-2 hover:bg-surface disabled:opacity-40";
const stepButtonClass =
  "rounded-full border border-line px-4 py-2 hover:bg-surface disabled:opacity-40";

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
      className="flex items-center justify-center gap-2 py-8 text-sm sm:gap-3"
    >
      <button
        type="button"
        aria-label="First page"
        disabled={page <= 1}
        onClick={() => onChange(1)}
        className={edgeButtonClass}
      >
        <span aria-hidden>«</span>
      </button>
      <button
        type="button"
        disabled={page <= 1}
        onClick={() => onChange(page - 1)}
        className={stepButtonClass}
      >
        Previous
      </button>
      <span aria-live="polite" className="px-1 text-center">
        Page {page} of {pageCount}
      </span>
      <button
        type="button"
        disabled={page >= pageCount}
        onClick={() => onChange(page + 1)}
        className={stepButtonClass}
      >
        Next
      </button>
      <button
        type="button"
        aria-label="Last page"
        disabled={page >= pageCount}
        onClick={() => onChange(pageCount)}
        className={edgeButtonClass}
      >
        <span aria-hidden>»</span>
      </button>
    </nav>
  );
}
