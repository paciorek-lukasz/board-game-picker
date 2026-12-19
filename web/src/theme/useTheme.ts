import { useCallback, useSyncExternalStore } from "react";

export type ThemeChoice = "light" | "dark";

const STORAGE_KEY = "theme";
const listeners = new Set<() => void>();

function readCurrentTheme(): ThemeChoice {
  return document.documentElement.classList.contains("dark") ? "dark" : "light";
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

/** The theme is on <html> (theme-init.js sets it before the first paint); this only flips and remembers it. */
export function useTheme() {
  const theme = useSyncExternalStore(subscribe, readCurrentTheme, () => "light" as ThemeChoice);

  const chooseTheme = useCallback((choice: ThemeChoice) => {
    document.documentElement.classList.toggle("dark", choice === "dark");
    try {
      localStorage.setItem(STORAGE_KEY, choice);
    } catch {
      // storage may be blocked: the choice then lasts until the page is closed
    }
    listeners.forEach((listener) => listener());
  }, []);

  return { theme, chooseTheme };
}
