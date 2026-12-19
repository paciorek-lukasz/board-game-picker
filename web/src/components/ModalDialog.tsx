import { useEffect, useId, useRef, type ReactNode } from "react";

/**
 * A modal window made of the browser's own <dialog>: it traps the focus, closes on Escape, hides
 * the rest of the page from assistive technology and gives the focus back. A library for this
 * (Radix) was tried first: its scroll lock writes an inline <style>, which the strict CSP refuses.
 * A phone gets a sheet from the bottom, a desktop a window in the middle.
 */
export function ModalDialog({
  open,
  onClose,
  title,
  description,
  children,
}: {
  open: boolean;
  onClose: () => void;
  title: string;
  description?: string;
  children: ReactNode;
}) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  const descriptionId = useId();

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    if (open && !dialog.open) dialog.showModal();
    if (!open && dialog.open) dialog.close();
  }, [open]);

  // the page behind a modal window must not scroll
  useEffect(() => {
    document.body.classList.toggle("overflow-hidden", open);
    return () => document.body.classList.remove("overflow-hidden");
  }, [open]);

  return (
    <dialog
      ref={dialogRef}
      aria-labelledby={titleId}
      aria-describedby={description ? descriptionId : undefined}
      onClose={onClose}
      onClick={(event) => {
        if (event.target === dialogRef.current) onClose(); // a click on the dimmed page behind
      }}
      className="fixed inset-x-0 top-auto bottom-0 m-0 h-fit max-h-[88vh] w-full max-w-none overflow-hidden rounded-t-3xl border border-line bg-surface p-0 text-left text-ink backdrop:bg-black/60 md:inset-0 md:m-auto md:max-w-xl md:rounded-3xl"
    >
      <div className="flex max-h-[88vh] flex-col">
        <div className="flex items-center justify-between px-5 pt-5">
          <h2 id={titleId} className="text-lg font-bold">
            {title}
          </h2>
          <button
            type="button"
            onClick={onClose}
            aria-label={`Close ${title.toLowerCase()}`}
            className="rounded-full px-3 py-1 text-2xl leading-none hover:bg-page"
          >
            <span aria-hidden>×</span>
          </button>
        </div>
        {description && (
          <p id={descriptionId} className="px-5 text-sm text-muted">
            {description}
          </p>
        )}
        {children}
      </div>
    </dialog>
  );
}
