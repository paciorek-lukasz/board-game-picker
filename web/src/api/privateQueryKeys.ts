/**
 * The first part of the cache keys that hold one person's data (their shelf, recommendations, profile,
 * the admin lists). When the person signing in changes, these are thrown away, so nobody sees what
 * the previous person on this browser had loaded. Public data (games) stays.
 */
export const PRIVATE_QUERY_KEYS = [
  "shelf",
  "recommendations",
  "tonight",
  "profile",
  "admin",
] as const;
