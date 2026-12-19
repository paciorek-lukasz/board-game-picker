import { describeError } from "../api/describeError";
import { SecondaryButton } from "./formControls";

/** What a screen shows when its data could not be loaded. */
export function ErrorPanel({ error, onRetry }: { error: unknown; onRetry: () => void }) {
  const description = describeError(error);
  return (
    <div role="alert" className="mx-auto max-w-md rounded-2xl border border-line p-6 text-center">
      <p className="font-semibold">{description.message}</p>
      <SecondaryButton type="button" onClick={onRetry} className="mt-4">
        Try again
      </SecondaryButton>
    </div>
  );
}
