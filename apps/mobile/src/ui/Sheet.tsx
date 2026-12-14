import { X } from "lucide-react-native";
import { type ReactNode } from "react";
import { KeyboardAvoidingView, Modal, Platform, Pressable, ScrollView, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";

import { useTheme } from "../lib/theme";
import { IconButton } from "./core";

/** Bottom sheet dialog (native slide-up modal). */
export function Sheet({ open, onClose, title, children, footer, scroll = true }: { open: boolean; onClose: () => void; title: string; children: ReactNode; footer?: ReactNode; scroll?: boolean }) {
  const { colors } = useTheme();
  const insets = useSafeAreaInsets();
  return (
    <Modal visible={open} transparent animationType="slide" onRequestClose={onClose} statusBarTranslucent>
      <KeyboardAvoidingView behavior={Platform.OS === "ios" ? "padding" : undefined} className="flex-1 justify-end">
        <Pressable accessibilityLabel="Close" className="absolute inset-0" style={{ backgroundColor: colors.overlay }} onPress={onClose} />
        <View accessibilityViewIsModal className="max-h-[90%] rounded-t-3xl border border-hairline bg-card" style={{ paddingBottom: Math.max(insets.bottom, 12) }}>
          <View className="flex-row items-center justify-between px-5 pb-2 pt-4">
            <Text accessibilityRole="header" className="flex-1 text-[17px] font-semibold text-fg" numberOfLines={1}>
              {title}
            </Text>
            <IconButton label="Close" onPress={onClose} icon={<X size={18} color={colors.textSecondary} />} />
          </View>
          {scroll ? (
            <ScrollView className="px-5" keyboardShouldPersistTaps="handled" contentContainerStyle={{ paddingBottom: 16 }}>
              {children}
            </ScrollView>
          ) : (
            <View className="flex-shrink px-5">{children}</View>
          )}
          {footer ? <View className="flex-row justify-end gap-2 line-t px-5 pt-3">{footer}</View> : null}
        </View>
      </KeyboardAvoidingView>
    </Modal>
  );
}
