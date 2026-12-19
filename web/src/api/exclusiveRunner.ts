// Runs a task so that no other tab (or this tab) runs the same named task at the same time.
// The refresh token rotates: two refreshes with the same token end the whole session, so the tabs
// of one browser must queue. The Web Locks API does that across tabs; without it the queue is
// only inside this tab.

export type ExclusiveRunner = <Result>(
  name: string,
  task: () => Promise<Result>,
) => Promise<Result>;

export function createBrowserExclusiveRunner(
  locks: LockManager | undefined = typeof navigator === "undefined" ? undefined : navigator.locks,
): ExclusiveRunner {
  if (locks) {
    return async <Result>(name: string, task: () => Promise<Result>) =>
      (await locks.request(name, { mode: "exclusive" }, task)) as Result;
  }
  return createInTabExclusiveRunner();
}

export function createInTabExclusiveRunner(): ExclusiveRunner {
  const queues = new Map<string, Promise<unknown>>();
  return (name, task) => {
    const previous = queues.get(name) ?? Promise.resolve();
    const result = previous.then(task, task);
    queues.set(
      name,
      result.catch(() => undefined),
    );
    return result;
  };
}
