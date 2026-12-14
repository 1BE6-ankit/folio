import { toCssVariables, type ThemeName } from "@folio/shared/tokens";

/** "#10B981" -> "16 185 129" (Tailwind's rgb(var(--x) / <alpha>) form). */
export function hexToChannels(hex: string): string | null {
  const m = /^#([0-9a-f]{6})$/i.exec(hex.trim());
  if (!m) return null;
  const n = parseInt(m[1]!, 16);
  return `${(n >> 16) & 255} ${(n >> 8) & 255} ${n & 255}`;
}

/**
 * CSS variables for one theme, straight from @folio/shared/tokens (the same
 * source as the web stylesheet). Hex colors become channel triplets; other
 * values (rgba hairlines, fonts, radii) pass through unchanged.
 */
export function themeVariables(theme: ThemeName): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [k, v] of Object.entries(toCssVariables(theme))) out[k] = hexToChannels(v) ?? v;
  return out;
}
