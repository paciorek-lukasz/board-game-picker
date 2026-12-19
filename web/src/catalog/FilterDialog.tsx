import { cloneElement, useState, type ReactElement } from "react";
import { useGameAttributes } from "../api/gameQueries";
import { ModalDialog } from "../components/ModalDialog";
import { PrimaryButton, SecondaryButton } from "../components/formControls";
import { NO_FILTERS, withFilterChange, type CatalogFilters } from "./catalogFilters";
import { OptionChecklist } from "./OptionChecklist";

const PLAYER_COUNTS = [1, 2, 3, 4, 5, 6];
const TIME_LIMITS = [30, 60, 90, 120];
const AGES = [6, 8, 10, 12, 14];
const RATINGS = [6, 7, 7.5, 8];

function ChoiceGroup<Value extends number>({
  legend,
  values,
  chosen,
  label,
  onChoose,
}: {
  legend: string;
  values: Value[];
  chosen: number | undefined;
  label: (value: Value) => string;
  onChoose: (value: Value | undefined) => void;
}) {
  return (
    <fieldset>
      <legend className="mb-2 text-sm font-semibold">{legend}</legend>
      <div className="flex flex-wrap gap-2">
        {[undefined, ...values].map((value) => {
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

/** The filters that do not fit on the page: a sheet from the bottom on a phone, a window on a desktop. */
export function FilterDialog({
  filters,
  onApply,
  trigger,
}: {
  filters: CatalogFilters;
  onApply: (filters: CatalogFilters) => void;
  trigger: ReactElement<{ onClick?: () => void }>;
}) {
  const [open, setOpen] = useState(false);
  const [draft, setDraft] = useState(filters);
  const attributes = useGameAttributes();

  function changeOpen(next: boolean) {
    if (next) setDraft(filters); // start from what is applied now
    setOpen(next);
  }
  const change = (part: Partial<CatalogFilters>) =>
    setDraft((current) => ({ ...current, ...part }));

  return (
    <>
      {cloneElement(trigger, { onClick: () => changeOpen(true) })}
      <ModalDialog
        open={open}
        onClose={() => changeOpen(false)}
        title="Filters"
        description="Narrow the list of games."
      >
        <div className="space-y-6 overflow-y-auto px-5 py-5">
          <ChoiceGroup
            legend="Players"
            values={PLAYER_COUNTS}
            chosen={draft.minPlayers === draft.maxPlayers ? draft.minPlayers : undefined}
            label={(count) => String(count)}
            onChoose={(count) => change({ minPlayers: count, maxPlayers: count })}
          />
          <ChoiceGroup
            legend="Playing time"
            values={TIME_LIMITS}
            chosen={draft.playingTimeMax}
            label={(minutes) => `≤ ${minutes} min`}
            onChoose={(minutes) => change({ playingTimeMax: minutes })}
          />
          <ChoiceGroup
            legend="Suitable for age"
            values={AGES}
            chosen={draft.minAge}
            label={(age) => `${age}+`}
            onChoose={(age) => change({ minAge: age })}
          />
          <ChoiceGroup
            legend="Minimum rating"
            values={RATINGS}
            chosen={draft.minBayesAverage}
            label={(rating) => `★ ${rating}`}
            onChoose={(rating) => change({ minBayesAverage: rating })}
          />
          {attributes.isError && (
            <p role="alert" className="text-sm text-danger">
              The lists of mechanics and categories could not be loaded.{" "}
              <button type="button" className="underline" onClick={() => void attributes.refetch()}>
                Try again
              </button>
            </p>
          )}
          {attributes.data && (
            <>
              <OptionChecklist
                legend="Mechanics"
                explanation="A game must have all you pick."
                options={attributes.data.mechanics}
                selected={draft.mechanics}
                onChange={(mechanics) => change({ mechanics })}
              />
              <OptionChecklist
                legend="Categories"
                explanation="A game may have any you pick."
                options={attributes.data.categories}
                selected={draft.categories}
                onChange={(categories) => change({ categories })}
              />
            </>
          )}
        </div>

        <div className="flex gap-3 border-t border-line p-4">
          <SecondaryButton
            type="button"
            onClick={() =>
              setDraft({
                ...NO_FILTERS,
                nameContains: draft.nameContains,
                sortBy: draft.sortBy,
                sortOrder: draft.sortOrder,
              })
            }
          >
            Clear
          </SecondaryButton>
          <PrimaryButton
            type="button"
            className="flex-1"
            onClick={() => {
              onApply(withFilterChange(filters, { ...draft, page: 1 }));
              setOpen(false);
            }}
          >
            Show results
          </PrimaryButton>
        </div>
      </ModalDialog>
    </>
  );
}
