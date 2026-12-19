/** One of a few numbers, or "Any": a row of toggle buttons. */
export function ChoiceGroup<Value extends number>({
  legend,
  values,
  chosen,
  label,
  onChoose,
  allowAny = true,
}: {
  legend: string;
  values: Value[];
  chosen: number | undefined;
  label: (value: Value) => string;
  onChoose: (value: Value | undefined) => void;
  /** Whether "Any" (no choice) is offered; a choice that must be made leaves it out. */
  allowAny?: boolean;
}) {
  return (
    <fieldset>
      <legend className="mb-2 text-sm font-semibold">{legend}</legend>
      <div className="flex flex-wrap gap-2">
        {(allowAny ? [undefined, ...values] : values).map((value) => {
          const isChosen = chosen === value;
          return (
            <button
              key={value ?? "any"}
              type="button"
              aria-pressed={isChosen}
              onClick={() => onChoose(value)}
              className={`rounded-full border px-4 py-2 text-sm ${
                isChosen ? "border-transparent bg-ink text-page" : "border-line hover:bg-page"
              }`}
            >
              {value === undefined ? "Any" : label(value)}
            </button>
          );
        })}
      </div>
    </fieldset>
  );
}
