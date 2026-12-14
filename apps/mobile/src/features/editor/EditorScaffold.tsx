import { ChevronLeft } from "lucide-react-native";
import { type ReactNode } from "react";
import { KeyboardAvoidingView, Platform, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";

import { useTheme } from "../../lib/theme";
import { IconButton } from "../../ui/core";

/** Pushed-screen chrome: back button + title, keyboard-aware body. */
export function EditorScaffold({ title, subtitle, onClose, children }: { title: string; subtitle?: string | undefined; onClose: () => void; children: ReactNode }) {
  const insets = useSafeAreaInsets();
  const { colors } = useTheme();
  return (
    <KeyboardAvoidingView behavior={Platform.OS === "ios" ? "padding" : undefined} className="flex-1 bg-bg">
      <View className="flex-row items-center line-b px-2 pb-2" style={{ paddingTop: insets.top + 4 }}>
        <IconButton label="Back" onPress={onClose} icon={<ChevronLeft size={24} color={colors.textPrimary} />} />
        <View className="flex-1 pr-10">
          <Text accessibilityRole="header" className="text-center text-[17px] font-semibold text-fg" numberOfLines={1}>
            {title}
          </Text>
          {subtitle ? <Text className="text-center text-[12px] text-muted" numberOfLines={1}>{subtitle}</Text> : null}
        </View>
      </View>
      {children}
    </KeyboardAvoidingView>
  );
}
