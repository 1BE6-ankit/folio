import { colors, type ThemeName } from "@folio/shared/tokens";
import { vars } from "nativewind";
import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { useColorScheme, View } from "react-native";

import { prefs } from "./prefs";
import { themeVariables } from "../theme/vars";

export type ThemePreference = "system" | "dark" | "light";
const KEY = "folio.theme";

interface ThemeState {
  preference: ThemePreference;
  resolved: ThemeName;
  colors: (typeof colors)[ThemeName];
  setPreference: (p: ThemePreference) => void;
}

const ThemeContext = createContext<ThemeState | null>(null);
const VARS = { dark: vars(themeVariables("dark")), light: vars(themeVariables("light")) };

export function useTheme(): ThemeState {
  const v = useContext(ThemeContext);
  if (!v) throw new Error("useTheme must be used inside <ThemeProvider>");
  return v;
}

/** OLED dark / light / system; the token variables cascade from this root view. */
export function ThemeProvider({ children, initial }: { children: ReactNode; initial?: ThemePreference }) {
  const system = useColorScheme();
  const [preference, setPref] = useState<ThemePreference>(initial ?? "system");
  // Hold the first paint until the stored preference is known (no light→dark flash).
  const [loaded, setLoaded] = useState(!!initial);
  useEffect(() => {
    if (initial) return;
    void prefs.get(KEY).then((v) => {
      if (v === "dark" || v === "light" || v === "system") setPref(v);
      setLoaded(true);
    });
  }, [initial]);
  const resolved: ThemeName = preference === "system" ? (system === "light" ? "light" : "dark") : preference;
  const value = useMemo<ThemeState>(
    () => ({
      preference,
      resolved,
      colors: colors[resolved],
      setPreference: (p) => {
        setPref(p);
        void prefs.set(KEY, p);
      },
    }),
    [preference, resolved],
  );
  return (
    <ThemeContext.Provider value={value}>
      <View style={[{ flex: 1, backgroundColor: colors[resolved].background }, VARS[resolved]]}>{loaded ? children : null}</View>
    </ThemeContext.Provider>
  );
}
