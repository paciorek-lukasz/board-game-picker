/** "12 March 2026" from a timestamp of the API; an unreadable one is shown as it came. */
export function formatDate(timestamp: string): string {
  const date = new Date(timestamp);
  return Number.isNaN(date.getTime())
    ? timestamp
    : date.toLocaleDateString("en-GB", { day: "numeric", month: "long", year: "numeric" });
}
