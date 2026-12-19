// A fake `fetch` for tests: answers by route in order and records what was sent.

export interface RecordedCall {
  method: string;
  path: string;
  authorization: string | null;
  body: unknown;
}

export type FakeAnswer = { status: number; body?: unknown; headers?: Record<string, string> };
type Answer = FakeAnswer | (() => FakeAnswer | Promise<FakeAnswer>);

export function createFakeGateway(routes: Record<string, Answer[]>) {
  const calls: RecordedCall[] = [];
  const remaining = new Map(Object.entries(routes).map(([key, answers]) => [key, [...answers]]));

  const fetchFunction: typeof fetch = async (input, init) => {
    const method = init?.method ?? "GET";
    const path = String(input);
    const headers = new Headers(init?.headers);
    calls.push({
      method,
      path,
      authorization: headers.get("Authorization"),
      body: typeof init?.body === "string" ? JSON.parse(init.body) : undefined,
    });
    const queue = remaining.get(`${method} ${path.split("?")[0]}`);
    const next = queue && queue.length > 1 ? queue.shift() : queue?.[0];
    if (!next) throw new Error(`fake gateway: no answer for ${method} ${path}`);
    const answer = typeof next === "function" ? await next() : next;
    const responseHeaders = new Headers(answer.headers);
    if (answer.body !== undefined) responseHeaders.set("Content-Type", "application/json");
    return new Response(answer.status === 204 ? null : JSON.stringify(answer.body ?? {}), {
      status: answer.status,
      headers: responseHeaders,
    });
  };

  return {
    fetchFunction,
    calls,
    callsTo: (route: string) => calls.filter((call) => `${call.method} ${call.path}` === route),
  };
}

export const profileAnswer = {
  status: 200,
  body: {
    id: 7,
    username: "demo.collector",
    display_name: "Demo Collector",
    bio: "",
    country: "",
    joined_at: "2026-01-01T00:00:00Z",
    is_active: true,
    role: "user",
  },
} satisfies FakeAnswer;

export const tokenAnswer = (token: string): FakeAnswer => ({
  status: 200,
  body: { access_token: token, access_token_expires_at: "2099-01-01T00:00:00Z" },
});

export const problemAnswer = (
  status: number,
  extra: { reason?: string; detail?: string; headers?: Record<string, string> } = {},
): FakeAnswer => ({
  status,
  body: { title: "problem", status, reason: extra.reason, detail: extra.detail },
  headers: extra.headers,
});
