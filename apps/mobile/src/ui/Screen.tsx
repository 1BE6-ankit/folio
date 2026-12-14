import { useQueryClient } from "@tanstack/react-query";
import { useState, type ReactNode } from "react";
import { RefreshControl, ScrollView, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";

import { useTheme } from "../lib/theme";

/** Scrollable screen with safe-area padding and pull-to-refresh (refetches active queries). */
export function Screen({ children, refresh = true, bottomInset = 110, header }: { children: ReactNode; refresh?: boolean; bottomInset?: number; header?: ReactNode }) {
  const insets = useSafeAreaInsets();
  const qc = useQueryClient();
  const { colors } = useTheme();
  const [refreshing, setRefreshing] = useState(false);
  return (
    <View className="flex-1 bg-bg">
      {header}
      <ScrollView
        keyboardShouldPersistTaps="handled"
        contentContainerStyle={{ paddingTop: header ? 12 : insets.top + 12, paddingBottom: insets.bottom + bottomInset, paddingHorizontal: 16 }}
        refreshControl={
          refresh ? (
            <RefreshControl
              tintColor={colors.textSecondary}
              refreshing={refreshing}
              onRefresh={async () => {
                setRefreshing(true);
                await qc.refetchQueries({ type: "active" });
                setRefreshing(false);
              }}
            />
          ) : undefined
        }
      >
        {children}
      </ScrollView>
      {!header ? <View pointerEvents="none" className="absolute inset-x-0 top-0" style={{ height: insets.top, backgroundColor: colors.background, opacity: 0.94 }} /> : null}
    </View>
  );
}

export function FullScreenMessage({ title, body, children }: { title: string; body?: string | undefined; children?: ReactNode }) {
  return (
    <View className="flex-1 items-center justify-center bg-bg px-8">
      <Text accessibilityRole="header" className="text-center text-[18px] font-semibold text-fg">
        {title}
      </Text>
      {body ? <Text className="mt-2 text-center text-[14px] text-muted">{body}</Text> : null}
      {children}
    </View>
  );
}
