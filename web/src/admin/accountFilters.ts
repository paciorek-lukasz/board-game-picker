// The list of accounts for the admin keeps its search, status, sorting and page in the address.

export const ACCOUNTS_PER_PAGE = 50;

export type AccountSortField = "username" | "joined_at";
export type AccountStatus = "all" | "active" | "archived";

export interface AccountFilters {
  usernameContains: string;
  status: AccountStatus;
  sortBy: AccountSortField;
  sortOrder: "asc" | "desc";
  page: number;
}

export const DEFAULT_ACCOUNT_FILTERS: AccountFilters = {
  usernameContains: "",
  status: "all",
  sortBy: "joined_at",
  sortOrder: "desc",
  page: 1,
};

export const ACCOUNT_SORT_CHOICES = [
  { label: "Newest first", sortBy: "joined_at", sortOrder: "desc" },
  { label: "Oldest first", sortBy: "joined_at", sortOrder: "asc" },
  { label: "Username A–Z", sortBy: "username", sortOrder: "asc" },
  { label: "Username Z–A", sortBy: "username", sortOrder: "desc" },
] as const satisfies { label: string; sortBy: AccountSortField; sortOrder: "asc" | "desc" }[];

export function parseAccountFilters(parameters: URLSearchParams): AccountFilters {
  const sortChoice =
    ACCOUNT_SORT_CHOICES.find(
      (choice) =>
        choice.sortBy === parameters.get("sort_by") &&
        choice.sortOrder === parameters.get("sort_order"),
    ) ?? ACCOUNT_SORT_CHOICES[0];
  const isActive = parameters.get("is_active");
  const pageText = parameters.get("page") ?? "";
  return {
    usernameContains: (parameters.get("username_contains") ?? "").trim(),
    status: isActive === "true" ? "active" : isActive === "false" ? "archived" : "all",
    sortBy: sortChoice.sortBy,
    sortOrder: sortChoice.sortOrder,
    page: /^\d+$/.test(pageText) && Number(pageText) >= 1 ? Number(pageText) : 1,
  };
}

export function toAccountSearchParams(filters: AccountFilters): URLSearchParams {
  const parameters = new URLSearchParams();
  if (filters.usernameContains) parameters.set("username_contains", filters.usernameContains);
  if (filters.status !== "all") parameters.set("is_active", String(filters.status === "active"));
  if (
    filters.sortBy !== DEFAULT_ACCOUNT_FILTERS.sortBy ||
    filters.sortOrder !== DEFAULT_ACCOUNT_FILTERS.sortOrder
  ) {
    parameters.set("sort_by", filters.sortBy);
    parameters.set("sort_order", filters.sortOrder);
  }
  if (filters.page > 1) parameters.set("page", String(filters.page));
  return parameters;
}

export function toAccountsQuery(filters: AccountFilters) {
  return {
    username_contains: filters.usernameContains || undefined,
    is_active: filters.status === "all" ? undefined : filters.status === "active",
    sort_by: filters.sortBy,
    sort_order: filters.sortOrder,
    limit: ACCOUNTS_PER_PAGE,
    offset: (filters.page - 1) * ACCOUNTS_PER_PAGE,
  };
}
