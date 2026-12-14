import { localeFormat } from "@folio/shared/math";
import { normalizeKeypadDecimal } from "@folio/shared/features";
import clsx from "clsx";
import { getLocales } from "expo-localization";
import React, { forwardRef, type ReactNode } from "react";
import { Pressable, Switch as RNSwitch, Text, TextInput, View, type TextInputProps } from "react-native";

import { haptic } from "../lib/haptics";
import { useTheme } from "../lib/theme";
import { useNumberLocale } from "../lib/workspace";

export const Input = forwardRef<React.ComponentRef<typeof TextInput>, TextInputProps & { invalid?: boolean | undefined; className?: string }>(function Input({ invalid, className, style, ...rest }, ref) {
  const { colors } = useTheme();
  return (
    <TextInput
      ref={ref}
      placeholderTextColor={colors.textTertiary}
      className={clsx("h-11 rounded-xl border bg-surface px-3 text-[15px] text-fg", invalid ? "border-negative/70" : "border-hairline", className)}
      style={style}
      {...rest}
    />
  );
});

export function Field({ label, error, hint, children }: { label: string; error?: string | undefined; hint?: string | undefined; children: ReactNode }) {
  return (
    <View className="gap-1.5">
      <Text className="text-[13px] font-medium text-muted">{label}</Text>
      {children}
      {error || hint ? <Text className={clsx("text-[12px]", error ? "text-negative" : "text-faint")}>{error ?? hint}</Text> : null}
    </View>
  );
}

/** The device's keypad decimal (".", ","), used to map typed text to the profile's format. */
export function deviceDecimal(): string {
  try {
    return getLocales()[0]?.decimalSeparator ?? ".";
  } catch {
    return ".";
  }
}

/**
 * Amount entry: keeps the raw text; the decimal keypad types the DEVICE's
 * separator, mapped to the profile's (en-DE profile on a US iPhone types "1.99"
 * → "1,99"), so parseUserAmount sees the profile's format.
 */
export function AmountInput({ value, onChangeText, invalid, suffix, accessibilityLabel, placeholder = "0,00", className, testID }: { value: string; onChangeText: (t: string) => void; invalid?: boolean | undefined; suffix?: string | undefined; accessibilityLabel: string; placeholder?: string; className?: string; testID?: string }) {
  const locale = useNumberLocale();
  const profileDecimal = localeFormat(locale).decimal;
  return (
    <View className={clsx("justify-center", className)}>
      <Input
        value={value}
        onChangeText={(t) => onChangeText(normalizeKeypadDecimal(t, deviceDecimal(), profileDecimal))}
        keyboardType="decimal-pad"
        accessibilityLabel={accessibilityLabel}
        invalid={invalid}
        placeholder={placeholder}
        testID={testID}
        className={clsx("text-right", suffix && "pr-10")}
        style={{ fontVariant: ["tabular-nums"] }}
        aria-invalid={invalid || undefined}
      />
      {suffix ? <Text className="absolute right-3 text-[12px] text-faint">{suffix}</Text> : null}
    </View>
  );
}

export function Segmented<T extends string>({ value, onChange, options, label, small }: { value: T; onChange: (v: T) => void; options: { value: T; label: string }[]; label: string; small?: boolean }) {
  return (
    <View accessibilityRole="radiogroup" accessibilityLabel={label} className="flex-row self-start rounded-full bg-surface p-1">
      {options.map((o) => {
        const on = o.value === value;
        return (
          <Pressable
            key={o.value}
            accessibilityRole="radio"
            accessibilityLabel={o.label}
            accessibilityState={{ checked: on }}
            onPress={() => (haptic.tap(), onChange(o.value))}
            className={clsx("items-center justify-center rounded-full", small ? "h-7 px-3" : "h-8 px-3.5", on && "border border-hairline bg-card")}
          >
            <Text className={clsx(small ? "text-[12px]" : "text-[13px]", "font-medium", on ? "text-fg" : "text-muted")}>{o.label}</Text>
          </Pressable>
        );
      })}
    </View>
  );
}

export function Toggle({ value, onChange, label, disabled }: { value: boolean; onChange: (v: boolean) => void; label: string; disabled?: boolean }) {
  const { colors } = useTheme();
  return (
    <RNSwitch
      accessibilityLabel={label}
      value={value}
      disabled={disabled}
      onValueChange={(v) => (haptic.tap(), onChange(v))}
      trackColor={{ true: colors.positive, false: colors.surface }}
      ios_backgroundColor={colors.surface}
    />
  );
}
