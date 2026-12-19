import { ApiError, NetworkError, readApiError } from "./problem";
import type { ExclusiveRunner } from "./exclusiveRunner";
import type {
  Credentials,
  OwnProfile,
  Registration,
  RefreshedAnswer,
  SignedInAnswer,
} from "./types";

const REFRESH_LOCK_NAME = "board-game-picker-refresh";
const TOKEN_EXPIRED_REASON = "TOKEN_EXPIRED";

export type SessionState =
  | { status: "restoring" }
  | { status: "signed-out" }
  /** The session could not be checked (the gateway is busy or down); the visitor is not signed out. */
  | { status: "unavailable"; error: ApiError | NetworkError }
  | { status: "signed-in"; profile: OwnProfile };

export interface RequestOptions {
  method?: "GET" | "POST" | "PUT" | "PATCH" | "DELETE";
  query?: Record<string, string | number | boolean | readonly string[] | undefined>;
  body?: unknown;
  signal?: AbortSignal;
  /** Public routes are sent without the token (and without a refresh when it expired). */
  authenticated?: boolean;
}

export interface ApiClientDependencies {
  fetchFunction: typeof fetch;
  runExclusively: ExclusiveRunner;
}

export interface ApiClient {
  request<Answer>(path: string, options?: RequestOptions): Promise<Answer>;
  logIn(credentials: Credentials): Promise<void>;
  register(registration: Registration): Promise<void>;
  logOut(): Promise<void>;
  /** Called once when the page loads: the access token lives only in memory, the cookie survives. */
  restoreSession(): Promise<void>;
  /** After the person changed their own profile: the menu and the profile page show the new data. */
  replaceProfile(profile: OwnProfile): void;
  getSessionState(): SessionState;
  subscribeToSession(listener: () => void): () => void;
}

export function createApiClient({
  fetchFunction,
  runExclusively,
}: ApiClientDependencies): ApiClient {
  let accessToken: string | undefined;
  let sessionState: SessionState = { status: "restoring" };
  let refreshInFlight: Promise<boolean> | undefined;
  const listeners = new Set<() => void>();

  function setSessionState(next: SessionState) {
    sessionState = next;
    listeners.forEach((listener) => listener());
  }

  function endSession() {
    accessToken = undefined;
    setSessionState({ status: "signed-out" });
  }

  function buildUrl(path: string, query: RequestOptions["query"]): string {
    if (!query) return path;
    const parameters = new URLSearchParams();
    for (const [name, value] of Object.entries(query)) {
      if (value === undefined) continue;
      for (const single of Array.isArray(value) ? value : [value]) {
        parameters.append(name, String(single));
      }
    }
    const text = parameters.toString();
    return text ? `${path}?${text}` : path;
  }

  async function send(path: string, options: RequestOptions): Promise<Response> {
    const headers: Record<string, string> = {};
    if (options.body !== undefined) headers["Content-Type"] = "application/json";
    if (options.authenticated !== false && accessToken) {
      headers["Authorization"] = `Bearer ${accessToken}`;
    }
    try {
      return await fetchFunction(buildUrl(path, options.query), {
        method: options.method ?? "GET",
        headers,
        body: options.body === undefined ? undefined : JSON.stringify(options.body),
        signal: options.signal,
        credentials: "same-origin",
      });
    } catch (cause) {
      if (cause instanceof DOMException && cause.name === "AbortError") throw cause;
      throw new NetworkError({ cause });
    }
  }

  /**
   * Exchanges the cookie for a new access token. Returns false when the session is over (the
   * cookie is missing, used or expired). Any other failure is thrown: the cookie was not used.
   * Calls from this tab share one request; other tabs queue behind it (Web Locks).
   */
  function refreshAccessToken(): Promise<boolean> {
    refreshInFlight ??= runExclusively(REFRESH_LOCK_NAME, async () => {
      const response = await send("/v1/auth/refresh", { method: "POST", authenticated: false });
      if (response.status === 401) return false;
      if (!response.ok) throw await readApiError(response);
      accessToken = ((await response.json()) as RefreshedAnswer).access_token;
      return true;
    }).finally(() => {
      refreshInFlight = undefined;
    });
    return refreshInFlight;
  }

  async function request<Answer>(path: string, options: RequestOptions = {}): Promise<Answer> {
    let response = await send(path, options);
    const sendsToken = options.authenticated !== false;

    if (sendsToken && response.status === 401) {
      const problem = await readApiError(response);
      if (problem.reason !== TOKEN_EXPIRED_REASON) {
        // an invalid token (not just an old one): refreshing would not help
        if (accessToken) endSession();
        throw problem;
      }
      if (!(await refreshAccessToken())) {
        endSession();
        throw problem;
      }
      response = await send(path, options);
      if (response.status === 401) {
        endSession();
      }
    }

    if (!response.ok) throw await readApiError(response);
    if (response.status === 204) return undefined as Answer;
    return (await response.json()) as Answer;
  }

  async function loadOwnProfile(): Promise<OwnProfile> {
    return request<OwnProfile>("/v1/me");
  }

  async function startSession(path: string, body: Credentials | Registration) {
    const answer = await request<SignedInAnswer>(path, {
      method: "POST",
      body,
      authenticated: false,
    });
    accessToken = answer.access_token;
    setSessionState({ status: "signed-in", profile: await loadOwnProfile() });
  }

  return {
    request,
    logIn: (credentials) => startSession("/v1/auth/login", credentials),
    register: (registration) => startSession("/v1/auth/register", registration),

    async logOut() {
      try {
        await request<void>("/v1/auth/logout", { method: "POST", authenticated: false });
      } finally {
        // the cookie is deleted by the gateway whatever it answers; the page forgets the token anyway
        endSession();
      }
    },

    async restoreSession() {
      try {
        if (!(await refreshAccessToken())) {
          endSession();
          return;
        }
        setSessionState({ status: "signed-in", profile: await loadOwnProfile() });
      } catch (error) {
        if (error instanceof ApiError && error.status === 401) {
          endSession();
          return;
        }
        if (error instanceof ApiError || error instanceof NetworkError) {
          accessToken = undefined;
          setSessionState({ status: "unavailable", error });
          return;
        }
        throw error;
      }
    },

    replaceProfile(profile) {
      if (sessionState.status === "signed-in") setSessionState({ status: "signed-in", profile });
    },
    getSessionState: () => sessionState,
    subscribeToSession(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
  };
}
