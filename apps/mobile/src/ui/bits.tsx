import { currentMonth, shiftMonth } from "@folio/shared/math";
import { monthLabel, percentLabel } from "@folio/shared/features";
import { ArrowDownRight, ArrowUpRight, ChevronLeft, ChevronRight } from "lucide-react-native";
import { Pressable, Text, View } from "react-native";

import { useTheme } from "../lib/theme";
import { useNumberLocale } from "../lib/workspace";
import { IconButton } from "./core";
import { Money } from "./Money";

export function MonthSwitcher({ month, onChange, locale }: { month: string; onChange: (m: string) => void; locale: string }) {
  const { colors } = useTheme();
  return (
    <View className="flex-row items-center rounded-full bg-surface p-1">
      <IconButton label="Previous month" onPress={() => onChange(shiftMonth(month, -1))} icon={<ChevronLeft size={18} color={colors.textSecondary} />} className="h-8 w-8" />
      <Pressable accessibilityRole="button" accessibilityLabel="Jump to this month" onPress={() => onChange(currentMonth())}>
        <Text className="min-w-[118px] text-center text-[13px] font-semibold text-fg">{monthLabel(month, locale)}</Text>
      </Pressable>
      <IconButton label="Next month" onPress={() => onChange(shiftMonth(month, 1))} icon={<ChevronRight size={18} color={colors.textSecondary} />} className="h-8 w-8" />
    </View>
  );
}

/** Month-over-month change: spending more is red, less is green. */
export function Delta({ deltaMinor, previousMinor, currency, label = "vs last month" }: { deltaMinor: number; previousMinor: number; currency: string; label?: string }) {
  const { colors } = useTheme();
  const locale = useNumberLocale();
  const pct = previousMinor !== 0 ? Math.round((deltaMinor / Math.abs(previousMinor)) * 1000) / 10 : null;
  const up = deltaMinor > 0;
  const tone = deltaMinor === 0 ? "muted" : up ? "negative" : "positive";
  const color = deltaMinor === 0 ? colors.textSecondary : up ? colors.negative : colors.positive;
  const Icon = up ? ArrowUpRight : ArrowDownRight;
  return (
    <View className="flex-row flex-wrap items-center">
      {deltaMinor !== 0 ? <Icon size={14} color={color} /> : null}
      <Money minor={deltaMinor} currency={currency} size="sm" signed tone={tone} />
      {pct !== null ? <Text style={{ color, fontSize: 13, fontVariant: ["tabular-nums"] }}> ({percentLabel(pct, locale, true)})</Text> : null}
      <Text className="ml-1.5 text-[13px] text-faint">{label}</Text>
    </View>
  );
}
