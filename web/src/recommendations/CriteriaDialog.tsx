import { cloneElement, useState, type ReactElement } from "react";
import { useGameAttributes } from "../api/gameQueries";
import { OptionChecklist } from "../catalog/OptionChecklist";
import { ChoiceGroup } from "../components/ChoiceGroup";
import { AGES, PLAYER_COUNTS, RATINGS, TIME_LIMITS } from "../components/choices";
import { ModalDialog } from "../components/ModalDialog";
import { PrimaryButton, SecondaryButton } from "../components/formControls";
import { NO_CRITERIA, type RecommendationCriteria } from "./criteria";

/** The conditions a recommended game must meet, in the same kind of window as the filters of the catalog. */
export function CriteriaDialog({
  criteria,
  onApply,
  trigger,
}: {
  criteria: RecommendationCriteria;
  onApply: (criteria: RecommendationCriteria) => void;
  trigger: ReactElement<{ onClick?: () => void }>;
}) {
  const [open, setOpen] = useState(false);
  const [draft, setDraft] = useState(criteria);
  const attributes = useGameAttributes();
  const change = (part: Partial<RecommendationCriteria>) =>
    setDraft((current) => ({ ...current, ...part }));

  function changeOpen(next: boolean) {
    if (next) setDraft(criteria); // start from what is applied now
    setOpen(next);
  }

  return (
    <>
      {cloneElement(trigger, { onClick: () => changeOpen(true) })}
      <ModalDialog
        open={open}
        onClose={() => changeOpen(false)}
        title="Conditions"
        description="Only games that meet all of these are recommended."
      >
        <div className="space-y-6 overflow-y-auto px-5 py-5">
          <ChoiceGroup
            legend="Players"
            values={PLAYER_COUNTS}
            chosen={draft.playersCount}
            label={(count) => String(count)}
            onChoose={(count) => change({ playersCount: count })}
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
                explanation="Games with these are preferred."
                options={attributes.data.mechanics}
                selected={draft.mechanics}
                onChange={(mechanics) => change({ mechanics })}
              />
              <OptionChecklist
                legend="Categories"
                explanation="Games in these are preferred."
                options={attributes.data.categories}
                selected={draft.categories}
                onChange={(categories) => change({ categories })}
              />
            </>
          )}
        </div>
        <div className="flex gap-3 border-t border-line p-4">
          <SecondaryButton type="button" onClick={() => setDraft(NO_CRITERIA)}>
            Clear
          </SecondaryButton>
          <PrimaryButton
            type="button"
            className="flex-1"
            onClick={() => {
              onApply(draft);
              setOpen(false);
            }}
          >
            Show games
          </PrimaryButton>
        </div>
      </ModalDialog>
    </>
  );
}
