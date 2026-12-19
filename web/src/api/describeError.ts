import { ApiError, NetworkError } from "./problem";

export interface ErrorDescription {
  /** One sentence for a banner or an alert. */
  message: string;
  /** Message per request field, for showing under the form fields. */
  fieldMessages: Record<string, string>;
  /** Set for 429 and busy services: when it makes sense to try again. */
  retryAfterSeconds: number | undefined;
}

const MESSAGES_BY_REASON: Record<string, string> = {
  RATE_LIMITED: "You are going too fast. Please wait a moment.",
  NOT_ENOUGH_RATINGS: "Rate a few more games on your shelf to get recommendations.",
  NO_OWNED_GAMES: "Add some games to your owned shelf first.",
  NO_MATCHING_GAMES: "No games match. Try loosening the filters.",
  CANNOT_CHANGE_OWN_ACCOUNT: "You cannot change your own role or archive your own account.",
  INVALID_TOKEN: "Your session is no longer valid. Please sign in again.",
  TOKEN_EXPIRED: "Your session has expired. Please sign in again.",
};

const SERVICE_BUSY_MESSAGE = "The service is busy right now. Please try again in a moment.";
const SERVER_FAILURE_MESSAGE = "Something went wrong on our side. Please try again later.";
const NETWORK_MESSAGE = "Could not reach the server. Check your connection and try again.";

/**
 * Turns whatever a request threw into text for people. The gateway does not reveal the cause of a
 * 5xx, so neither do we; for a 4xx its own `detail` is meant to be read.
 */
export function describeError(error: unknown): ErrorDescription {
  if (error instanceof NetworkError) {
    return { message: NETWORK_MESSAGE, fieldMessages: {}, retryAfterSeconds: undefined };
  }
  if (!(error instanceof ApiError)) {
    return { message: SERVER_FAILURE_MESSAGE, fieldMessages: {}, retryAfterSeconds: undefined };
  }

  const fieldMessages: Record<string, string> = {};
  for (const { field, message } of error.fieldProblems) {
    fieldMessages[field] ??= message;
  }

  const retryAfterSeconds = error.retryAfterSeconds;
  const messageForReason = error.reason ? MESSAGES_BY_REASON[error.reason] : undefined;
  if (messageForReason) {
    return { message: messageForReason, fieldMessages, retryAfterSeconds };
  }
  if (error.status === 429 || error.status === 503 || error.status === 504) {
    return { message: SERVICE_BUSY_MESSAGE, fieldMessages, retryAfterSeconds };
  }
  if (error.status >= 500) {
    return { message: SERVER_FAILURE_MESSAGE, fieldMessages, retryAfterSeconds };
  }
  if (error.status === 401) {
    return { message: "Wrong username or password.", fieldMessages, retryAfterSeconds };
  }
  if (error.status === 403) {
    return { message: "You do not have access to this.", fieldMessages, retryAfterSeconds };
  }
  return { message: error.message, fieldMessages, retryAfterSeconds };
}
