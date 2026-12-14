import { tint } from "@folio/shared/tokens";
import clsx from "clsx";
import { ActivityIndicator, Pressable, Text, View, type PressableProps, type ViewProps } from "react-native";
import { type ReactNode } from "react";

import { haptic } from "../lib/haptics";
import { useTheme } from "../lib/theme";

type Variant = "primary" | "secondary" | "ghost" | "positive" | "danger";

export function Button({ title, onPress, variant = "secondary", size = "md", icon, loading, disabled, className, accessibilityLabel, testID }: { title?: string; onPress?: () => void; variant?: Variant; size?: "sm" | "md" | "lg"; icon?: ReactNode; loading?: boolean; disabled?: boolean; className?: string; accessibilityLabel?: string; testID?: string }) {
  const { colors } = useTheme();
  const bg = { primary: "bg-fg", secondary: "bg-surface", ghost: "", positive: "bg-positive", danger: "bg-negative/15" }[variant];
  const fg = { primary: colors.background, secondary: colors.textPrimary, ghost: colors.textSecondary, positive: "#000000", danger: colors.negative }[variant];
  const h = { sm: "h-9 px-3.5", md: "h-11 px-4", lg: "h-[52px] px-5" }[size];
  const off = disabled || loading;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={accessibilityLabel ?? title}
      accessibilityState={{ disabled: !!off, busy: !!loading }}
      disabled={off}
      testID={testID}
      onPress={() => {
        haptic.tap();
        onPress?.();
      }}
      className={clsx("flex-row items-center justify-center rounded-full", bg, h, off && "opacity-40", className)}
      style={({ pressed }) => (pressed ? { opacity: 0.75 } : undefined)}
    >
      {loading ? <ActivityIndicator size="small" color={fg} /> : icon}
      {title ? <Text style={{ color: fg, fontSize: size === "sm" ? 13 : 15, fontWeight: "600", marginLeft: icon || loading ? 8 : 0 }}>{title}</Text> : null}
    </Pressable>
  );
}

export function IconButton({ icon, onPress, label, disabled, className }: { icon: ReactNode; onPress: () => void; label: string; disabled?: boolean; className?: string }) {
  return (
    <Pressable accessibilityRole="button" accessibilityLabel={label} hitSlop={8} disabled={disabled} onPress={onPress} className={clsx("h-9 w-9 items-center justify-center rounded-full", disabled && "opacity-30", className)}>
      {icon}
    </Pressable>
  );
}

export function Card({ className, ...rest }: ViewProps & { className?: string }) {
  return <View className={clsx("rounded-card border border-hairline bg-card", className)} {...rest} />;
}

export function SectionTitle({ children, action }: { children: ReactNode; action?: ReactNode }) {
  return (
    <View className="mb-3 flex-row items-center justify-between">
      <Text className="text-[12px] font-semibold uppercase tracking-widest text-muted">{children}</Text>
      {action}
    </View>
  );
}

export function PageHeader({ title, subtitle, right }: { title: string; subtitle?: string | undefined; right?: ReactNode }) {
  return (
    <View className="mb-5 flex-row items-end justify-between gap-3">
      <View className="flex-1">
        <Text accessibilityRole="header" className="text-[28px] font-semibold tracking-tight text-fg" numberOfLines={1}>
          {title}
        </Text>
        {subtitle ? <Text className="mt-1 text-[14px] text-muted">{subtitle}</Text> : null}
      </View>
      {right}
    </View>
  );
}

export function Pill({ label, color, active, onPress, right }: { label: string; color?: string | undefined; active?: boolean; onPress: () => void; right?: ReactNode }) {
  const { colors } = useTheme();
  const style = active ? (color ? { backgroundColor: tint(color, 0.16), borderColor: tint(color, 0.45) } : { backgroundColor: colors.textPrimary, borderColor: colors.textPrimary }) : undefined;
  const fg = active ? (color ?? colors.background) : colors.textSecondary;
  return (
    <Pressable accessibilityRole="button" accessibilityLabel={label} accessibilityState={{ selected: !!active }} onPress={() => (haptic.tap(), onPress())} className="h-9 flex-row items-center rounded-full border border-hairline px-3.5" style={style}>
      {color ? <View className="mr-1.5 h-2 w-2 rounded-full" style={{ backgroundColor: color }} /> : null}
      <Text style={{ color: fg, fontSize: 13, fontWeight: "500" }}>{label}</Text>
      {right}
    </Pressable>
  );
}

export function Tag({ label, color }: { label: string; color?: string | undefined }) {
  const { colors } = useTheme();
  return (
    <View className="h-5 justify-center rounded-md px-1.5" style={{ backgroundColor: color ? tint(color, 0.16) : colors.surface }}>
      <Text style={{ color: color ?? colors.textSecondary, fontSize: 11, fontWeight: "600" }}>{label}</Text>
    </View>
  );
}

export function EmptyState({ icon, title, body, action }: { icon?: ReactNode; title: string; body?: string; action?: ReactNode }) {
  return (
    <View className="items-center px-6 py-10">
      {icon ? <View className="mb-4 h-12 w-12 items-center justify-center rounded-full bg-surface">{icon}</View> : null}
      <Text className="text-[15px] font-medium text-fg">{title}</Text>
      {body ? <Text className="mt-1.5 text-center text-[13px] text-muted">{body}</Text> : null}
      {action ? <View className="mt-5">{action}</View> : null}
    </View>
  );
}

export function ErrorNote({ error, onRetry }: { error: string; onRetry?: () => void }) {
  return (
    <View accessibilityRole="alert" className="flex-row items-center justify-between rounded-xl border border-negative/30 bg-negative/10 px-4 py-3">
      <Text className="flex-1 text-[13px] text-negative">{error}</Text>
      {onRetry ? (
        <Pressable onPress={onRetry} accessibilityRole="button" accessibilityLabel="Retry">
          <Text className="ml-3 text-[13px] font-semibold text-negative">Retry</Text>
        </Pressable>
      ) : null}
    </View>
  );
}

export function Skeleton({ className }: { className?: string }) {
  return <View className={clsx("rounded-xl bg-surface opacity-70", className)} />;
}

export function Spinner() {
  const { colors } = useTheme();
  return <ActivityIndicator color={colors.textSecondary} accessibilityLabel="Loading" />;
}

export function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <View className="flex-row items-center justify-between py-1">
      <Text className="text-[14px] text-muted">{label}</Text>
      {children}
    </View>
  );
}

export type { PressableProps };
