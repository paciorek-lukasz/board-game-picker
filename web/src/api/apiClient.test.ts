import { describe, expect, it } from "vitest";
import { createApiClient } from "./apiClient";
import { createInTabExclusiveRunner } from "./exclusiveRunner";
import { ApiError } from "./problem";
import { createFakeGateway, problemAnswer, profileAnswer, tokenAnswer } from "../test/fakeGateway";

function buildClient(routes: Parameters<typeof createFakeGateway>[0]) {
  const gateway = createFakeGateway(routes);
  const client = createApiClient({
    fetchFunction: gateway.fetchFunction,
    runExclusively: createInTabExclusiveRunner(),
  });
  return { gateway, client };
}

const signedInAnswer = {
  status: 200,
  body: { user_id: 7, access_token: "token-1", access_token_expires_at: "2099-01-01T00:00:00Z" },
};

describe("signing in", () => {
  it("keeps the access token for later requests and loads the profile", async () => {
    const { client, gateway } = buildClient({
      "POST /v1/auth/login": [signedInAnswer],
      "GET /v1/me": [profileAnswer],
    });

    await client.logIn({ username: "demo.collector", password: "secret" });

    expect(client.getSessionState()).toMatchObject({
      status: "signed-in",
      profile: { username: "demo.collector", role: "user" },
    });
    expect(gateway.callsTo("GET /v1/me")[0]?.authorization).toBe("Bearer token-1");
    expect(gateway.callsTo("POST /v1/auth/login")[0]?.authorization).toBeNull();
  });

  it("does not refresh after a wrong password and passes the problem on", async () => {
    const { client, gateway } = buildClient({
      "POST /v1/auth/login": [problemAnswer(401, { detail: "invalid username or password" })],
    });

    const failure = await client.logIn({ username: "a", password: "b" }).catch((error) => error);

    expect(failure).toBeInstanceOf(ApiError);
    expect(failure.status).toBe(401);
    expect(gateway.callsTo("POST /v1/auth/refresh")).toHaveLength(0);
    expect(client.getSessionState().status).toBe("restoring");
  });
});

describe("an expired access token", () => {
  const signedIn = {
    "POST /v1/auth/login": [signedInAnswer],
    "GET /v1/me": [profileAnswer],
  };

  it("is refreshed once and the request is repeated with the new token", async () => {
    const { client, gateway } = buildClient({
      ...signedIn,
      "GET /v1/me/shelf": [
        problemAnswer(401, { reason: "TOKEN_EXPIRED" }),
        { status: 200, body: { total: 0, items: [] } },
      ],
      "POST /v1/auth/refresh": [tokenAnswer("token-2")],
    });
    await client.logIn({ username: "u", password: "p" });

    const shelf = await client.request<{ total: number }>("/v1/me/shelf");

    expect(shelf.total).toBe(0);
    expect(gateway.callsTo("POST /v1/auth/refresh")).toHaveLength(1);
    const shelfCalls = gateway.callsTo("GET /v1/me/shelf");
    expect(shelfCalls.map((call) => call.authorization)).toEqual([
      "Bearer token-1",
      "Bearer token-2",
    ]);
  });

  it("is refreshed only once when several requests find it expired together", async () => {
    const { client, gateway } = buildClient({
      ...signedIn,
      "GET /v1/me/shelf": [
        problemAnswer(401, { reason: "TOKEN_EXPIRED" }),
        { status: 200, body: {} },
      ],
      "GET /v1/me/tonight": [
        problemAnswer(401, { reason: "TOKEN_EXPIRED" }),
        { status: 200, body: {} },
      ],
      "POST /v1/auth/refresh": [
        async () => {
          await new Promise((resolve) => setTimeout(resolve, 10));
          return tokenAnswer("token-2");
        },
      ],
    });
    await client.logIn({ username: "u", password: "p" });

    await Promise.all([client.request("/v1/me/shelf"), client.request("/v1/me/tonight")]);

    expect(gateway.callsTo("POST /v1/auth/refresh")).toHaveLength(1);
  });

  it("ends the session when the refresh is refused", async () => {
    const { client } = buildClient({
      ...signedIn,
      "GET /v1/me/shelf": [problemAnswer(401, { reason: "TOKEN_EXPIRED" })],
      "POST /v1/auth/refresh": [problemAnswer(401)],
    });
    await client.logIn({ username: "u", password: "p" });

    await expect(client.request("/v1/me/shelf")).rejects.toBeInstanceOf(ApiError);

    expect(client.getSessionState().status).toBe("signed-out");
  });

  it("keeps the session when the refresh fails for a reason other than a refusal", async () => {
    const { client } = buildClient({
      ...signedIn,
      "GET /v1/me/shelf": [problemAnswer(401, { reason: "TOKEN_EXPIRED" })],
      "POST /v1/auth/refresh": [problemAnswer(503, { headers: { "Retry-After": "2" } })],
    });
    await client.logIn({ username: "u", password: "p" });

    const failure = await client.request("/v1/me/shelf").then(
      () => undefined,
      (error: ApiError) => error,
    );

    expect(failure?.status).toBe(503);
    expect(failure?.retryAfterSeconds).toBe(2);
    expect(client.getSessionState().status).toBe("signed-in");
  });
});

describe("a 401 that is not an expired token", () => {
  it("signs out without refreshing", async () => {
    const { client, gateway } = buildClient({
      "POST /v1/auth/login": [signedInAnswer],
      "GET /v1/me": [profileAnswer],
      "GET /v1/me/shelf": [problemAnswer(401, { reason: "INVALID_TOKEN" })],
    });
    await client.logIn({ username: "u", password: "p" });

    await expect(client.request("/v1/me/shelf")).rejects.toBeInstanceOf(ApiError);

    expect(gateway.callsTo("POST /v1/auth/refresh")).toHaveLength(0);
    expect(client.getSessionState().status).toBe("signed-out");
  });
});

describe("restoring the session after a page load", () => {
  it("signs in again from the cookie", async () => {
    const { client, gateway } = buildClient({
      "POST /v1/auth/refresh": [tokenAnswer("token-9")],
      "GET /v1/me": [profileAnswer],
    });

    await client.restoreSession();

    expect(client.getSessionState().status).toBe("signed-in");
    expect(gateway.callsTo("GET /v1/me")[0]?.authorization).toBe("Bearer token-9");
  });

  it("leaves a visitor without a cookie signed out", async () => {
    const { client } = buildClient({ "POST /v1/auth/refresh": [problemAnswer(401)] });

    await client.restoreSession();

    expect(client.getSessionState().status).toBe("signed-out");
  });

  it("does not sign anybody out when the gateway is busy", async () => {
    const { client } = buildClient({ "POST /v1/auth/refresh": [problemAnswer(503)] });

    await client.restoreSession();

    expect(client.getSessionState().status).toBe("unavailable");
  });
});

describe("signing out", () => {
  it("forgets the token even when the gateway fails", async () => {
    const { client, gateway } = buildClient({
      "POST /v1/auth/login": [signedInAnswer],
      "GET /v1/me": [profileAnswer],
      "POST /v1/auth/logout": [problemAnswer(503)],
    });
    await client.logIn({ username: "u", password: "p" });

    await client.logOut().catch(() => undefined);

    expect(client.getSessionState().status).toBe("signed-out");
    expect(gateway.callsTo("POST /v1/auth/logout")[0]?.authorization).toBeNull();
  });
});

describe("the profile of the person", () => {
  it("is replaced in the session after they change it, and only while they are signed in", async () => {
    const { client } = buildClient({
      "POST /v1/auth/login": [signedInAnswer],
      "GET /v1/me": [profileAnswer],
    });
    const changed = { ...profileAnswer.body, display_name: "New Name" };

    client.replaceProfile(changed as never);
    expect(client.getSessionState().status).toBe("restoring");

    await client.logIn({ username: "u", password: "p" });
    client.replaceProfile(changed as never);
    expect(client.getSessionState()).toMatchObject({
      status: "signed-in",
      profile: { display_name: "New Name" },
    });
  });
});

describe("requests", () => {
  it("repeats a parameter for a list and skips an undefined one", async () => {
    const { client, gateway } = buildClient({ "GET /v1/games": [{ status: 200, body: {} }] });

    await client.request("/v1/games", {
      authenticated: false,
      query: {
        mechanics: ["Deck Building", "Dice Rolling"],
        min_players: 2,
        name_contains: undefined,
      },
    });

    expect(gateway.calls[0]?.path).toBe(
      "/v1/games?mechanics=Deck+Building&mechanics=Dice+Rolling&min_players=2",
    );
  });
});
