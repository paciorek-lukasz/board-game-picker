import { describe, expect, it } from "vitest";
import {
  DEFAULT_ACCOUNT_FILTERS,
  parseAccountFilters,
  toAccountSearchParams,
  toAccountsQuery,
} from "./accountFilters";

const parse = (query: string) => parseAccountFilters(new URLSearchParams(query));

describe("the address of the account list", () => {
  it("is plain by default", () => {
    expect(toAccountSearchParams(DEFAULT_ACCOUNT_FILTERS).toString()).toBe("");
    expect(parse("")).toEqual(DEFAULT_ACCOUNT_FILTERS);
  });

  it("keeps search, status, sorting and page through address and back", () => {
    const filters = {
      usernameContains: "demo",
      status: "archived" as const,
      sortBy: "username" as const,
      sortOrder: "asc" as const,
      page: 2,
    };

    expect(parseAccountFilters(toAccountSearchParams(filters))).toEqual(filters);
  });

  it("falls back to the default for a sorting it does not know", () => {
    expect(parse("sort_by=password&sort_order=asc")).toEqual(DEFAULT_ACCOUNT_FILTERS);
  });
});

describe("the query of the gateway", () => {
  it("turns the status into is_active, leaves out what is not set, and the page into an offset", () => {
    const query = toAccountsQuery({ ...DEFAULT_ACCOUNT_FILTERS, status: "active", page: 3 });

    expect(query).toMatchObject({ is_active: true, limit: 50, offset: 100 });
    expect(query.username_contains).toBeUndefined();
    expect(toAccountsQuery(DEFAULT_ACCOUNT_FILTERS).is_active).toBeUndefined();
  });
});
