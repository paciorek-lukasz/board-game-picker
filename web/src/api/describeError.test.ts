import { describe, expect, it } from "vitest";
import { describeError } from "./describeError";
import { ApiError, NetworkError, parseRetryAfterSeconds } from "./problem";

const problem = (
  status: number,
  extra: { reason?: string; detail?: string; errors?: { field: string; message: string }[] } = {},
) => new ApiError({ title: "t", status, ...extra }, undefined);

describe("describeError", () => {
  it.each([
    ["NOT_ENOUGH_RATINGS", "Rate a few more games"],
    ["NO_OWNED_GAMES", "Add some games to your owned shelf"],
    ["NO_MATCHING_GAMES", "No games match"],
    ["CANNOT_CHANGE_OWN_ACCOUNT", "cannot change your own role"],
  ])("explains the reason %s", (reason, expectedStart) => {
    expect(describeError(problem(409, { reason })).message).toContain(expectedStart);
  });

  it("puts the first problem of each field under its field", () => {
    const description = describeError(
      problem(400, {
        errors: [
          { field: "username", message: "is too short" },
          { field: "username", message: "other" },
          { field: "password", message: "is required" },
        ],
      }),
    );

    expect(description.fieldMessages).toEqual({
      username: "is too short",
      password: "is required",
    });
  });

  it("carries the time to wait of a rate limit", () => {
    const limited = new ApiError({ title: "t", status: 429, reason: "RATE_LIMITED" }, 12);

    expect(describeError(limited)).toMatchObject({
      retryAfterSeconds: 12,
      message: expect.stringContaining("too fast"),
    });
  });

  it("calls a busy or slow service busy and does not reveal a server failure", () => {
    expect(describeError(problem(503)).message).toContain("busy");
    expect(describeError(problem(504)).message).toContain("busy");
    expect(
      describeError(problem(500, { detail: "database password is wrong" })).message,
    ).not.toContain("database");
    expect(describeError(problem(502)).message).toContain("went wrong");
  });

  it("passes on what the gateway says about a mistake of the client", () => {
    expect(describeError(problem(404, { detail: "game not found" })).message).toBe(
      "game not found",
    );
  });

  it("describes a lost connection and an unexpected error", () => {
    expect(describeError(new NetworkError()).message).toContain("Could not reach");
    expect(describeError(new Error("boom")).message).toContain("went wrong");
  });
});

describe("parseRetryAfterSeconds", () => {
  it("rounds up and ignores nonsense", () => {
    expect(parseRetryAfterSeconds("2.1")).toBe(3);
    expect(parseRetryAfterSeconds("soon")).toBeUndefined();
    expect(parseRetryAfterSeconds(null)).toBeUndefined();
  });
});
