// Runs before the first paint so the page does not flash the wrong theme.
(function applyStoredTheme() {
  var stored = null;
  try {
    stored = localStorage.getItem("theme");
  } catch {
    // storage may be blocked; fall back to the system preference
  }
  var prefersDark = window.matchMedia("(prefers-color-scheme: dark)").matches;
  var dark = stored === "dark" || (stored !== "light" && prefersDark);
  document.documentElement.classList.toggle("dark", dark);
})();
