import DateTimePicker, { DateTimePickerAndroid } from "@react-native-community/datetimepicker";
import { dateLabel } from "@folio/shared/features";
import { isValidDate } from "@folio/shared/math";
import { Platform, Pressable, Text, View } from "react-native";

import { useTheme } from "../lib/theme";

const toDate = (s: string) => {
  const [y, m, d] = s.split("-").map(Number);
  return new Date(y!, (m ?? 1) - 1, d ?? 1);
};
const toISO = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;

/** Native date picker (compact on iOS, dialog on Android); value is YYYY-MM-DD. */
export function DateField({ value, onChange, locale, label }: { value: string; onChange: (v: string) => void; locale: string; label: string }) {
  const { resolved } = useTheme();
  const date = isValidDate(value) ? toDate(value) : new Date();
  const set = (_: unknown, d: Date) => onChange(toISO(d));
  if (Platform.OS === "ios")
    return (
      <View className="items-start">
        <DateTimePicker accessibilityLabel={label} value={date} mode="date" display="compact" onValueChange={set} themeVariant={resolved} locale={locale} maximumDate={new Date(2100, 0, 1)} />
      </View>
    );
  return (
    <Pressable accessibilityRole="button" accessibilityLabel={label} onPress={() => DateTimePickerAndroid.open({ value: date, mode: "date", onValueChange: set })} className="h-11 justify-center rounded-xl border border-hairline bg-surface px-3">
      <Text className="text-[15px] text-fg">{isValidDate(value) ? dateLabel(value, locale) : "Choose date"}</Text>
    </Pressable>
  );
}
