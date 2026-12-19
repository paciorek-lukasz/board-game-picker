// What the gateway says when it refuses: RFC 9457 `application/problem+json`.

export interface FieldProblem {
  field: string;
  message: string;
}

export interface ProblemBody {
  title: string;
  status: number;
  detail?: string;
  reason?: string;
  errors?: FieldProblem[];
}

export class ApiError extends Error {
  readonly status: number;
  readonly reason: string | undefined;
  readonly fieldProblems: FieldProblem[];
  readonly retryAfterSeconds: number | undefined;

  constructor(body: ProblemBody, retryAfterSeconds?: number) {
    super(body.detail ?? body.title);
    this.name = "ApiError";
    this.status = body.status;
    this.reason = body.reason;
    this.fieldProblems = body.errors ?? [];
    this.retryAfterSeconds = retryAfterSeconds;
  }
}

/** The network failed or the answer could not be read: there is no status to show. */
export class NetworkError extends Error {
  constructor(options?: { cause?: unknown }) {
    super("The server could not be reached", options);
    this.name = "NetworkError";
  }
}

export function parseRetryAfterSeconds(headerValue: string | null): number | undefined {
  if (headerValue === null) return undefined;
  const seconds = Number(headerValue);
  return Number.isFinite(seconds) && seconds >= 0 ? Math.ceil(seconds) : undefined;
}

/** Builds an ApiError from a failed response. A body that is not a problem still gives a usable error. */
export async function readApiError(response: Response): Promise<ApiError> {
  const retryAfterSeconds = parseRetryAfterSeconds(response.headers.get("Retry-After"));
  let body: ProblemBody = { title: response.statusText || "Error", status: response.status };
  try {
    const parsed: unknown = await response.json();
    if (typeof parsed === "object" && parsed !== null && "title" in parsed) {
      body = { ...(parsed as ProblemBody), status: response.status };
    }
  } catch {
    // not JSON (for example a 502 page from a proxy): keep the status text
  }
  return new ApiError(body, retryAfterSeconds);
}
