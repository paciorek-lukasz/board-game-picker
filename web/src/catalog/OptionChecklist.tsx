import { useId, useState } from "react";

/** A long list of names (181 mechanics, 84 categories) with a search box, as checkboxes. */
export function OptionChecklist({
  legend,
  explanation,
  options,
  selected,
  onChange,
}: {
  legend: string;
  explanation: string;
  options: string[];
  selected: string[];
  onChange: (selected: string[]) => void;
}) {
  const [search, setSearch] = useState("");
  const searchId = useId();
  const needle = search.trim().toLowerCase();
  const shown = options.filter((option) => option.toLowerCase().includes(needle));

  function toggle(option: string) {
    onChange(
      selected.includes(option)
        ? selected.filter((other) => other !== option)
        : [...selected, option],
    );
  }

  return (
    <fieldset className="space-y-2">
      <legend className="text-sm font-semibold">
        {legend}
        {selected.length > 0 && ` (${selected.length})`}
      </legend>
      <p className="text-xs text-muted">{explanation}</p>
      <label htmlFor={searchId} className="sr-only">
        Search {legend.toLowerCase()}
      </label>
      <input
        id={searchId}
        type="search"
        value={search}
        onChange={(event) => setSearch(event.target.value)}
        placeholder={`Search ${options.length}…`}
        className="w-full rounded-xl border border-line bg-surface px-3 py-2 text-sm"
      />
      <div className="max-h-44 overflow-y-auto rounded-xl border border-line p-2">
        {shown.length === 0 && <p className="p-1 text-sm text-muted">Nothing matches.</p>}
        {shown.map((option) => (
          <label key={option} className="flex items-center gap-2 rounded-md px-1 py-1.5 text-sm">
            <input
              type="checkbox"
              checked={selected.includes(option)}
              onChange={() => toggle(option)}
              className="size-4 accent-amber-500"
            />
            {option}
          </label>
        ))}
      </div>
    </fieldset>
  );
}
