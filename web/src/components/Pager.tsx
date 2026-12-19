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
    <nav aria-label="Pages" className="flex items-center justify-center gap-4 py-8 text-sm">
      <button
        type="button"
        disabled={page <= 1}
        onClick={() => onChange(page - 1)}
        className="rounded-full border border-line px-4 py-2 hover:bg-surface disabled:opacity-40"
      >
        Previous
      </button>
      <span aria-live="polite">
        Page {page} of {pageCount}
      </span>
      <button
        type="button"
        disabled={page >= pageCount}
        onClick={() => onChange(page + 1)}
        className="rounded-full border border-line px-4 py-2 hover:bg-surface disabled:opacity-40"
      >
        Next
      </button>
    </nav>
  );
}
