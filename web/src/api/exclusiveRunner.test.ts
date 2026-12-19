import { describe, expect, it } from "vitest";
import { createBrowserExclusiveRunner, createInTabExclusiveRunner } from "./exclusiveRunner";

describe("the in-tab runner", () => {
  it("never runs two tasks of one name together and keeps going after a failure", async () => {
    const runExclusively = createInTabExclusiveRunner();
    const log: string[] = [];
    const slow = runExclusively("refresh", async () => {
      log.push("slow start");
      await new Promise((resolve) => setTimeout(resolve, 20));
      log.push("slow end");
      throw new Error("failed");
    });
    const fast = runExclusively("refresh", async () => {
      log.push("fast");
    });

    await expect(slow).rejects.toThrow("failed");
    await fast;

    expect(log).toEqual(["slow start", "slow end", "fast"]);
  });
});

describe("the browser runner", () => {
  it("uses the Web Locks API when the browser has it", async () => {
    const requestedLocks: string[] = [];
    const fakeLocks = {
      request: async (name: string, _options: unknown, task: () => Promise<unknown>) => {
        requestedLocks.push(name);
        return task();
      },
    } as unknown as LockManager;

    const result = await createBrowserExclusiveRunner(fakeLocks)("refresh", async () => "done");

    expect(result).toBe("done");
    expect(requestedLocks).toEqual(["refresh"]);
  });

  it("falls back to the queue of the tab without it", async () => {
    const result = await createBrowserExclusiveRunner(undefined)("refresh", async () => "done");

    expect(result).toBe("done");
  });
});
