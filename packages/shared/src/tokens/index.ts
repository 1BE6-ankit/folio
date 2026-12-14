/**
 * Folio design tokens (PRD §7.1) — "Trade Republic sleekness + color-coded
 * umbrellas". Plain data so the web (Tailwind v4 CSS variables) and mobile
 * (NativeWind / StyleSheet) consume identical values.
 */

export type ThemeName = "dark" | "light";

export interface ThemeColors {
  background: string;
  card: string; // elevated card
  surface: string; // secondary surface
  hairline: string; // 1px borders
  textPrimary: string;
  textSecondary: string;
  textTertiary: string;
  accent: string;
  positive: string;
  negative: string;
  warning: string;
  overlay: string;
}

export const colors: Readonly<Record<ThemeName, ThemeColors>> = {
  // OLED first: true black background.
  dark: {
    background: "#000000",
    card: "#0F1115",
    surface: "#171A21",
    hairline: "rgba(255,255,255,0.08)",
    textPrimary: "#FAFAFA",
    textSecondary: "#8E95A2",
    textTertiary: "#5B616C",
    accent: "#FAFAFA",
    positive: "#10B981",
    negative: "#F43F5E",
    warning: "#F59E0B",
    overlay: "rgba(0,0,0,0.72)",
  },
  light: {
    background: "#FFFFFF",
    card: "#F7F8FA",
    surface: "#EFEFF3",
    hairline: "rgba(0,0,0,0.07)",
    textPrimary: "#0A0B0E",
    textSecondary: "#646B78",
    textTertiary: "#9AA0AA",
    accent: "#0A0B0E",
    positive: "#059669",
    negative: "#E11D48",
    warning: "#D97706",
    overlay: "rgba(10,11,14,0.40)",
  },
};

export interface UmbrellaColor {
  key: string;
  label: string;
  hex: string;
}

/** Curated default umbrella palette, in assignment order (matches services/api). */
export const UMBRELLA_PALETTE: readonly UmbrellaColor[] = [
  { key: "emerald", label: "Essentials", hex: "#10B981" },
  { key: "indigo", label: "Fixed", hex: "#6366F1" },
  { key: "amber", label: "Misc / Extras", hex: "#F59E0B" },
  { key: "violet", label: "Investments & Heavy", hex: "#8B5CF6" },
  { key: "sky", label: "Travel & Experiences", hex: "#0EA5E9" },
  { key: "rose", label: "Health & Wellness", hex: "#F43F5E" },
];

/** Default modifier chip color when none is chosen. */
export const DEFAULT_MODIFIER_COLOR = "#8E95A2";

/** Umbrella colors are applied with restraint: rails, tinted pills, dots. */
export const umbrellaStyle = {
  railWidth: 3,
  pillTintAlpha: 0.12,
  dotSize: 8,
} as const;

/** "#10B981" + 0.12 -> "rgba(16,185,129,0.12)". */
export function tint(hex: string, alpha: number = umbrellaStyle.pillTintAlpha): string {
  const m = /^#?([0-9a-f]{6})$/i.exec(hex.trim());
  if (!m) throw new Error(`tint: expected #RRGGBB, got ${hex}`);
  const n = parseInt(m[1]!, 16);
  const a = Math.min(1, Math.max(0, alpha));
  return `rgba(${(n >> 16) & 255},${(n >> 8) & 255},${n & 255},${Number(a.toFixed(3))})`;
}

export const spacing = { 0: 0, 0.5: 2, 1: 4, 1.5: 6, 2: 8, 3: 12, 4: 16, 5: 20, 6: 24, 8: 32, 10: 40, 12: 48, 16: 64 } as const;

export const radii = { sm: 6, md: 10, lg: 14, xl: 20, pill: 999 } as const;

export const typography = {
  fontFamily: {
    sans: "Inter, 'SF Pro Display', -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif",
    mono: "'SF Mono', 'JetBrains Mono', Menlo, monospace",
  },
  // Every currency figure, price, discount and percentage uses tabular numerals.
  numeric: { fontVariantNumeric: "tabular-nums", fontFeatureSettings: "'tnum' 1" },
  size: { xs: 12, sm: 13, base: 15, md: 17, lg: 20, xl: 24, "2xl": 32, hero: 44 },
  lineHeight: { tight: 1.1, snug: 1.25, normal: 1.45 },
  tracking: { hero: "-0.025em", tight: "-0.01em", normal: "0", wide: "0.02em" },
  weight: { regular: 400, medium: 500, semibold: 600, bold: 700 },
} as const;

export const motion = {
  // Crisp spring (framer-motion / react-native-reanimated).
  spring: { stiffness: 420, damping: 32, mass: 1 },
  duration: { fast: 120, base: 200, slow: 320 },
  easing: "cubic-bezier(0.2, 0.8, 0.2, 1)",
} as const;

export const hairlineWidth = 1;

/** CSS custom properties for a theme (web: :root / [data-theme]). */
export function toCssVariables(theme: ThemeName): Record<string, string> {
  const c = colors[theme];
  const vars: Record<string, string> = {
    "--folio-bg": c.background,
    "--folio-card": c.card,
    "--folio-surface": c.surface,
    "--folio-hairline": c.hairline,
    "--folio-text": c.textPrimary,
    "--folio-text-secondary": c.textSecondary,
    "--folio-text-tertiary": c.textTertiary,
    "--folio-accent": c.accent,
    "--folio-positive": c.positive,
    "--folio-negative": c.negative,
    "--folio-warning": c.warning,
    "--folio-overlay": c.overlay,
    "--folio-font-sans": typography.fontFamily.sans,
    "--folio-font-mono": typography.fontFamily.mono,
    "--folio-tracking-hero": typography.tracking.hero,
    "--folio-radius-md": `${radii.md}px`,
    "--folio-radius-lg": `${radii.lg}px`,
    "--folio-rail-width": `${umbrellaStyle.railWidth}px`,
  };
  for (const u of UMBRELLA_PALETTE) vars[`--folio-umbrella-${u.key}`] = u.hex;
  return vars;
}

/** Serializes variables into a CSS block, e.g. for `[data-theme="dark"]`. */
export function cssBlock(selector: string, vars: Record<string, string>): string {
  return `${selector} {\n${Object.entries(vars).map(([k, v]) => `  ${k}: ${v};`).join("\n")}\n}`;
}

/**
 * Category icon keys stored in categories.icon. Each platform maps every key
 * to its own lucide component (curated: never the whole icon set), typed as
 * Record<CategoryIconKey, …> so web and mobile cannot drift.
 */
export const CATEGORY_ICON_KEYS = [
  "home", "cart", "bag", "utensils", "coffee", "apple", "wine", "car", "fuel", "bus", "train", "bike", "plane", "health", "pill", "fitness",
  "shirt", "gift", "film", "music", "game", "tv", "ticket", "book", "education", "work", "laptop", "phone", "wifi", "power", "light", "water",
  "laundry", "tools", "pet", "baby", "beauty", "sparkles", "insurance", "bank", "cash", "wallet", "tag", "receipt", "other",
] as const;
export type CategoryIconKey = (typeof CATEGORY_ICON_KEYS)[number];
