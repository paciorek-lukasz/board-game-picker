import { useTheme } from "../theme/useTheme";

export function ThemeToggle() {
  const { theme, chooseTheme } = useTheme();
  const nextTheme = theme === "dark" ? "light" : "dark";
  return (
    <button
      type="button"
      onClick={() => chooseTheme(nextTheme)}
      aria-label={`Switch to ${nextTheme} theme`}
      className="rounded-full border border-line px-3 py-1.5 text-sm text-ink hover:bg-surface"
    >
      <span aria-hidden>{theme === "dark" ? "☀" : "☾"}</span>
      <span className="ml-1.5 hidden sm:inline">{theme === "dark" ? "Light" : "Dark"}</span>
    </button>
  );
}
