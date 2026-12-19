import { useState } from "react";
import { useChangeRole, useSetAccountActive } from "../api/accountQueries";
import { describeError } from "../api/describeError";
import type { Account, Role } from "../api/types";
import { ModalDialog } from "../components/ModalDialog";
import { Alert, PrimaryButton, SecondaryButton } from "../components/formControls";

const ROLES: Role[] = ["user", "admin"];

/** The two things an admin can do to an account: give it a role, archive or restore it. */
export function AccountDialog({
  account,
  onClose,
}: {
  account: Account | undefined;
  onClose: () => void;
}) {
  const [role, setRole] = useState<Role>("user");
  const changeRole = useChangeRole(account?.id ?? 0);
  const setActive = useSetAccountActive(account?.id ?? 0);
  const failure = changeRole.error ?? setActive.error;
  const busy = changeRole.isPending || setActive.isPending;

  function close() {
    changeRole.reset();
    setActive.reset();
    onClose();
  }

  return (
    <ModalDialog
      open={account !== undefined}
      onClose={close}
      title="Manage account"
      description={account ? `@${account.username}` : undefined}
    >
      <div className="space-y-6 overflow-y-auto px-5 py-5">
        {failure && <Alert>{describeError(failure).message}</Alert>}

        <fieldset>
          <legend className="mb-1 text-sm font-semibold">Role</legend>
          <p className="mb-2 text-xs text-muted">
            The list does not show roles. A change reaches the person within 15 minutes.
          </p>
          <div className="flex flex-wrap items-center gap-2">
            {ROLES.map((name) => (
              <button
                key={name}
                type="button"
                aria-pressed={role === name}
                onClick={() => setRole(name)}
                className={`rounded-full border px-4 py-2 text-sm capitalize ${
                  role === name
                    ? "border-transparent bg-ink text-page"
                    : "border-line hover:bg-page"
                }`}
              >
                {name}
              </button>
            ))}
            <PrimaryButton
              type="button"
              disabled={busy}
              onClick={() => changeRole.mutate(role, { onSuccess: close })}
              className="ml-auto"
            >
              Set role
            </PrimaryButton>
          </div>
        </fieldset>

        <section aria-labelledby="account-status-heading">
          <h3 id="account-status-heading" className="mb-1 text-sm font-semibold">
            Status
          </h3>
          <p className="mb-2 text-xs text-muted">
            {account?.is_active
              ? "Archiving stops the person from signing in. Their data is kept."
              : "This account is archived. Restoring lets the person sign in again."}
          </p>
          <SecondaryButton
            type="button"
            disabled={busy}
            onClick={() => setActive.mutate(!account?.is_active, { onSuccess: close })}
          >
            {account?.is_active ? "Archive account" : "Restore account"}
          </SecondaryButton>
        </section>
      </div>
    </ModalDialog>
  );
}
