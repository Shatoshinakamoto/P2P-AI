/**
 * theme.tsx -- light, dark or follow-the-system theme for the whole window.
 *
 * Purpose: keeps the person's choice in localStorage (a per-machine convenience, not app data), follows the system
 * setting when the choice is "system", and sets data-theme on <html>, which styles.css reads.
 * Trust boundary: localStorage may be empty, blocked or hold anything; every read goes through readThemePref's
 * allow-list (CWE-20) and every access is wrapped in try/catch so a blocked store never breaks the window.
 * Dependencies: react 19.3.1.
 */
import { useEffect, useState } from "react";
import { readThemePref, resolveTheme, THEME_KEY, type ThemePref } from "./view.ts";

function stored(): ThemePref {
  try {
    return readThemePref(window.localStorage.getItem(THEME_KEY));
  } catch {
    return "system";
  }
}

const query = () => window.matchMedia("(prefers-color-scheme: dark)");

/** The preference, the theme in effect, and a setter that also stores the preference. */
export function useTheme(): { pref: ThemePref; theme: "light" | "dark"; setPref: (p: ThemePref) => void } {
  const [pref, setPrefState] = useState<ThemePref>(stored);
  const [systemDark, setSystemDark] = useState<boolean>(() => query().matches);

  useEffect(() => {
    const q = query();
    const on = (e: MediaQueryListEvent) => setSystemDark(e.matches);
    q.addEventListener("change", on);
    return () => q.removeEventListener("change", on);
  }, []);

  const theme = resolveTheme(pref, systemDark);
  useEffect(() => {
    document.documentElement.dataset.theme = theme;
  }, [theme]);

  const setPref = (p: ThemePref) => {
    setPrefState(p);
    try {
      window.localStorage.setItem(THEME_KEY, p);
    } catch {
      // Storage blocked: the choice lasts until the window closes.
    }
  };
  return { pref, theme, setPref };
}
