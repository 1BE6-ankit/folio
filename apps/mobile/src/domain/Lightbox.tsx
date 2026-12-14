import { useAttachmentUrl } from "@folio/shared/query";
import type { Attachment } from "@folio/shared/schemas";
import { Image } from "expo-image";
import * as WebBrowser from "expo-web-browser";
import { ChevronLeft, ChevronRight, FileText, X } from "lucide-react-native";
import { useState } from "react";
import { ActivityIndicator, Modal, Pressable, Text, View } from "react-native";
import { Gesture, GestureDetector } from "react-native-gesture-handler";
import Animated, { useAnimatedStyle, useSharedValue, withSpring } from "react-native-reanimated";
import { useSafeAreaInsets } from "react-native-safe-area-context";

import { useTheme } from "../lib/theme";
import { useWorkspace } from "../lib/workspace";

type Att = Pick<Attachment, "id" | "content_type">;

export function AttachmentThumb({ attachment, onOpen, size = 72 }: { attachment: Att; onOpen?: () => void; size?: number }) {
  const { wid } = useWorkspace();
  const { colors } = useTheme();
  const pdf = attachment.content_type === "application/pdf";
  const url = useAttachmentUrl(wid, pdf ? undefined : attachment.id);
  return (
    <Pressable accessibilityRole="button" accessibilityLabel="Open receipt" onPress={onOpen} className="overflow-hidden rounded-xl border border-hairline bg-surface" style={{ width: size, height: size }}>
      {pdf ? (
        <View className="flex-1 items-center justify-center">
          <FileText size={22} color={colors.textSecondary} />
        </View>
      ) : url.data ? (
        <Image source={{ uri: url.data.url }} style={{ width: size, height: size }} contentFit="cover" />
      ) : (
        <View className="flex-1 items-center justify-center">
          <ActivityIndicator color={colors.textTertiary} />
        </View>
      )}
    </Pressable>
  );
}

/** Full-screen receipt viewer: pinch to zoom, drag to pan, double-tap to reset. */
export function Lightbox({ attachments, index, onClose }: { attachments: readonly Att[]; index: number | null; onClose: () => void }) {
  const [i, setI] = useState(0);
  const [shown, setShown] = useState<number | null>(null);
  const insets = useSafeAreaInsets();
  if (index !== shown) {
    setShown(index);
    if (index !== null) setI(index);
  }
  const open = index !== null && attachments.length > 0;
  const a = attachments[Math.min(i, attachments.length - 1)];
  return (
    <Modal visible={open} animationType="fade" onRequestClose={onClose} statusBarTranslucent>
      <View className="flex-1 bg-black" accessibilityViewIsModal>
        <View className="flex-row items-center justify-between px-4" style={{ paddingTop: insets.top + 8 }}>
          <Text style={{ color: "#fff", opacity: 0.8, fontVariant: ["tabular-nums"] }}>
            {i + 1} / {attachments.length}
          </Text>
          <Pressable accessibilityRole="button" accessibilityLabel="Close viewer" onPress={onClose} hitSlop={12}>
            <X size={24} color="#fff" />
          </Pressable>
        </View>
        <View className="flex-1 items-center justify-center">{a ? <Zoomable key={a.id} attachment={a} /> : null}</View>
        <View className="flex-row justify-between px-6" style={{ paddingBottom: insets.bottom + 16 }}>
          <Pressable accessibilityRole="button" accessibilityLabel="Previous page" disabled={i === 0} onPress={() => setI(i - 1)} style={{ opacity: i === 0 ? 0.2 : 1 }}>
            <ChevronLeft size={28} color="#fff" />
          </Pressable>
          <Pressable accessibilityRole="button" accessibilityLabel="Next page" disabled={i >= attachments.length - 1} onPress={() => setI(i + 1)} style={{ opacity: i >= attachments.length - 1 ? 0.2 : 1 }}>
            <ChevronRight size={28} color="#fff" />
          </Pressable>
        </View>
      </View>
    </Modal>
  );
}

function Zoomable({ attachment }: { attachment: Att }) {
  const { wid } = useWorkspace();
  const url = useAttachmentUrl(wid, attachment.id);
  const scale = useSharedValue(1);
  const saved = useSharedValue(1);
  const tx = useSharedValue(0);
  const ty = useSharedValue(0);
  const sx = useSharedValue(0);
  const sy = useSharedValue(0);
  const pinch = Gesture.Pinch()
    .onUpdate((e) => {
      scale.value = Math.max(1, Math.min(6, saved.value * e.scale));
    })
    .onEnd(() => {
      saved.value = scale.value;
    });
  const pan = Gesture.Pan()
    .averageTouches(true)
    .onUpdate((e) => {
      tx.value = sx.value + e.translationX;
      ty.value = sy.value + e.translationY;
    })
    .onEnd(() => {
      sx.value = tx.value;
      sy.value = ty.value;
    });
  const reset = Gesture.Tap()
    .numberOfTaps(2)
    .onEnd(() => {
      scale.value = withSpring(1);
      saved.value = 1;
      tx.value = withSpring(0);
      ty.value = withSpring(0);
      sx.value = 0;
      sy.value = 0;
    });
  const style = useAnimatedStyle(() => ({ transform: [{ translateX: tx.value }, { translateY: ty.value }, { scale: scale.value }] }));
  if (!url.data) return <ActivityIndicator color="#fff" accessibilityLabel="Loading receipt" />;
  if (attachment.content_type === "application/pdf")
    return (
      <Pressable accessibilityRole="button" accessibilityLabel="Open PDF" onPress={() => void WebBrowser.openBrowserAsync(url.data!.url)} className="rounded-full bg-white/10 px-5 py-3">
        <Text style={{ color: "#fff" }}>Open PDF</Text>
      </Pressable>
    );
  return (
    <GestureDetector gesture={Gesture.Simultaneous(pinch, pan, reset)}>
      <Animated.View style={[{ width: "100%", height: "100%" }, style]}>
        <Image source={{ uri: url.data.url }} style={{ width: "100%", height: "100%" }} contentFit="contain" accessibilityLabel="Receipt page" />
      </Animated.View>
    </GestureDetector>
  );
}
