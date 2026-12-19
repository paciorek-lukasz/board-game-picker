import { useEffect, useState } from "react";
import { useSearchParams } from "react-router";
import { useAccounts } from "../api/accountQueries";
import { ApiError } from "../api/problem";
import { useSession } from "../app/AuthProvider";
import {
  ACCOUNT_SORT_CHOICES,
  ACCOUNTS_PER_PAGE,
  parseAccountFilters,
  toAccountSearchParams,
  type AccountFilters,
} from "../admin/accountFilters";
import { AccountDialog } from "../admin/AccountDialog";
import type { Account } from "../api/types";
import { ErrorPanel } from "../components/ErrorPanel";
import { formatDate } from "../components/formatDate";
import { Pager } from "../components/Pager";
import { PageMessage } from "../components/PageMessage";
import { SecondaryButton } from "../components/formControls";

const SEARCH_PAUSE_MILLISECONDS = 350;

export function AdminAccountsPage() {
  const session = useSession();
  const ownId = session.status === "signed-in" ? session.profile.id : undefined;
  const [searchParams, setSearchParams] = useSearchParams();
  const filters = parseAccountFilters(searchParams);
  const accounts = useAccounts(filters);
  const [managed, setManaged] = useState<Account | undefined>();

  const show = (next: AccountFilters) => setSearchParams(toAccountSearchParams(next));
  const [typedName, setTypedName] = useState(filters.usernameContains);
  useEffect(() => setTypedName(filters.usernameContains), [filters.usernameContains]);
  useEffect(() => {
    const trimmed = typedName.trim();
    if (trimmed === filters.usernameContains) return;
    const timer = setTimeout(
      () => show({ ...filters, usernameContains: trimmed, page: 1 }),
      SEARCH_PAUSE_MILLISECONDS,
    );
    return () => clearTimeout(timer);
  });

  if (accounts.error instanceof ApiError && accounts.error.status === 403) {
    return <PageMessage title="No access" text="You no longer have access to this part." />;
  }
  const total = accounts.data?.total ?? 0;
  const pageCount = Math.max(1, Math.ceil(total / ACCOUNTS_PER_PAGE));
  const currentSort = ACCOUNT_SORT_CHOICES.findIndex(
    (choice) => choice.sortBy === filters.sortBy && choice.sortOrder === filters.sortOrder,
  );

  return (
    <div className="mx-auto max-w-5xl px-4 pb-8">
      <h1 className="text-3xl font-black">Accounts</h1>

      <form
        role="search"
        onSubmit={(event) => event.preventDefault()}
        className="mt-4 flex flex-wrap items-end gap-3"
      >
        <div className="min-w-48 flex-1">
          <label htmlFor="account-search" className="mb-1 block text-sm font-medium">
            Username contains
          </label>
          <input
            id="account-search"
            type="search"
            value={typedName}
            onChange={(event) => setTypedName(event.target.value)}
            className="w-full rounded-full border border-line bg-surface px-4 py-2.5"
          />
        </div>
        <label className="text-sm">
          <span className="mb-1 block font-medium">Status</span>
          <select
            value={filters.status}
            onChange={(event) =>
              show({ ...filters, status: event.target.value as AccountFilters["status"], page: 1 })
            }
            className="rounded-full border border-line bg-surface px-3 py-2.5"
          >
            <option value="all">All</option>
            <option value="active">Active</option>
            <option value="archived">Archived</option>
          </select>
        </label>
        <label className="text-sm">
          <span className="mb-1 block font-medium">Sort</span>
          <select
            value={currentSort >= 0 ? currentSort : 0}
            onChange={(event) => {
              const choice = ACCOUNT_SORT_CHOICES[Number(event.target.value)];
              if (choice) {
                show({ ...filters, sortBy: choice.sortBy, sortOrder: choice.sortOrder, page: 1 });
              }
            }}
            className="rounded-full border border-line bg-surface px-3 py-2.5"
          >
            {ACCOUNT_SORT_CHOICES.map((choice, index) => (
              <option key={choice.label} value={index}>
                {choice.label}
              </option>
            ))}
          </select>
        </label>
      </form>

      <p className="mt-4 text-sm text-muted" aria-live="polite">
        {accounts.data ? `${total.toLocaleString("en")} accounts` : ""}
      </p>

      <div className="mt-2">
        {accounts.isError && (
          <ErrorPanel error={accounts.error} onRetry={() => void accounts.refetch()} />
        )}
        {accounts.isPending && <p className="py-8 text-center text-muted">Loading…</p>}
        {accounts.data && accounts.data.users.length === 0 && (
          <p className="py-12 text-center text-lg font-semibold">No accounts match.</p>
        )}
        {accounts.data && accounts.data.users.length > 0 && (
          <ul
            className={`divide-y divide-line rounded-2xl border border-line ${accounts.isPlaceholderData ? "opacity-60" : ""}`}
          >
            {accounts.data.users.map((account) => {
              const isOwn = account.id === ownId;
              return (
                <li
                  key={account.id}
                  className="flex flex-col gap-2 p-4 sm:flex-row sm:items-center sm:justify-between"
                >
                  <div className="min-w-0">
                    <p className="truncate font-semibold">
                      {account.display_name || account.username}
                      {isOwn && <span className="ml-2 text-sm font-normal text-muted">(you)</span>}
                    </p>
                    <p className="truncate text-sm text-muted">
                      @{account.username}
                      {account.country && ` · ${account.country}`} · joined{" "}
                      {formatDate(account.joined_at)}
                      {!account.is_active && " · archived"}
                    </p>
                  </div>
                  <SecondaryButton
                    type="button"
                    disabled={isOwn}
                    onClick={() => setManaged(account)}
                    aria-label={`Manage @${account.username}`}
                    title={isOwn ? "You cannot change your own account" : undefined}
                    className="shrink-0 py-1.5 text-sm"
                  >
                    Manage
                  </SecondaryButton>
                </li>
              );
            })}
          </ul>
        )}
        {accounts.data && total > ACCOUNTS_PER_PAGE && (
          <Pager
            page={Math.min(filters.page, pageCount)}
            pageCount={pageCount}
            onChange={(page) => {
              show({ ...filters, page });
              window.scrollTo(0, 0);
            }}
          />
        )}
      </div>

      <AccountDialog
        key={managed?.id ?? "none"}
        account={managed}
        onClose={() => setManaged(undefined)}
      />
    </div>
  );
}
