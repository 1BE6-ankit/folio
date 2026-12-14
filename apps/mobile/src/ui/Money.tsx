import { formatMinorParts } from "@folio/shared/math";
import { Text, type TextStyle } from "react-native";

import { useTheme } from "../lib/theme";
import { useNumberLocale } from "../lib/workspace";

const SIZES = {
  xs: [12, 12, "400"],
  sm: [13, 13, "400"],
  md: [15, 15, "500"],
  lg: [20, 15, "600"],
  xl: [30, 20, "600"],
  hero: [46, 26, "600"],
} as const;
type Size = keyof typeof SIZES;
const SHRINK: Partial<Record<Size, [Size, Size]>> = { hero: ["xl", "lg"], xl: ["lg", "md"], lg: ["md", "sm"] };

/** Tabular numerals, big integer + smaller decimals; long figures step down a size. */
export function Money({ minor, currency, size = "md", signed, tone = "default", locale, testID }: { minor: number; currency: string; size?: Size; signed?: boolean; tone?: "default" | "muted" | "positive" | "negative"; locale?: string; testID?: string }) {
  const fallback = useNumberLocale();
  const { colors } = useTheme();
  const p = formatMinorParts(minor, currency, { locale: locale ?? fallback, signDisplay: signed ? "exceptZero" : "auto" });
  const steps = SHRINK[size];
  const fit: Size = steps ? (p.integer.length > 17 ? steps[1] : p.integer.length > 11 ? steps[0] : size) : size;
  const [intSize, fracSize, weight] = SIZES[fit];
  const color = tone === "muted" ? colors.textSecondary : tone === "positive" ? colors.positive : tone === "negative" ? colors.negative : colors.textPrimary;
  const base: TextStyle = { color, fontVariant: ["tabular-nums"], fontWeight: weight, letterSpacing: fit === "hero" ? -1 : 0 };
  const sym = p.symbol ? <Text style={{ fontSize: fracSize, opacity: 0.8, fontWeight: "400" }}>{p.symbol}</Text> : null;
  const sep = /^[A-Za-z]/.test(p.symbol) ? " " : "";
  return (
    <Text style={[base, { fontSize: intSize }]} numberOfLines={1} testID={testID ?? "money"} accessibilityLabel={`${p.sign}${p.integer}${p.decimal}${p.fraction} ${p.symbol}`.trim()}>
      {p.sign ? (p.sign === "-" ? "−" : p.sign) : ""}
      {!p.symbolAfter && sym}
      {!p.symbolAfter && sep}
      {p.integer}
      {p.decimal ? (
        <Text style={{ fontSize: fracSize }}>
          {p.decimal}
          {p.fraction}
        </Text>
      ) : null}
      {p.symbolAfter ? " " : ""}
      {p.symbolAfter && sym}
    </Text>
  );
}
