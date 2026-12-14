import { motion } from "@folio/shared/tokens";
import { type ReactNode } from "react";
import { Text, View } from "react-native";
import { Gesture, GestureDetector } from "react-native-gesture-handler";
import Animated, { interpolate, useAnimatedStyle, useSharedValue, withSpring } from "react-native-reanimated";
import { scheduleOnRN } from "react-native-worklets";

import { haptic } from "../lib/haptics";

const SPRING = { stiffness: motion.spring.stiffness, damping: motion.spring.damping, mass: motion.spring.mass };

/**
 * Swipe-to-act row (PRD §7.1: swipe-to-reconcile / swipe-to-confirm). Drag
 * past the threshold and release to trigger; a haptic marks the commit point.
 * The visible buttons inside the row stay the accessible alternative.
 */
export function SwipeRow({ children, onSwipe, label, color, icon, direction = "left", threshold = 88, enabled = true }: { children: ReactNode; onSwipe: () => void; label: string; color: string; icon?: ReactNode; direction?: "left" | "right"; threshold?: number; enabled?: boolean }) {
  const x = useSharedValue(0);
  const armed = useSharedValue(0);
  const sign = direction === "left" ? -1 : 1;
  const pan = Gesture.Pan()
    .enabled(enabled)
    .activeOffsetX(direction === "left" ? [-14, 1000] : [-1000, 14])
    .failOffsetY([-12, 12])
    .onUpdate((e) => {
      const v = Math.max(0, Math.min(threshold * 1.6, e.translationX * sign));
      x.value = v * sign;
      const on = v > threshold ? 1 : 0;
      if (on !== armed.value) {
        armed.value = on;
        if (on) scheduleOnRN(haptic.impact);
      }
    })
    .onEnd(() => {
      if (armed.value) scheduleOnRN(onSwipe);
      armed.value = 0;
      x.value = withSpring(0, SPRING);
    });
  const rowStyle = useAnimatedStyle(() => ({ transform: [{ translateX: x.value }] }));
  const actionStyle = useAnimatedStyle(() => ({ opacity: interpolate(Math.abs(x.value), [0, threshold], [0, 1]) }));
  return (
    <View>
      <Animated.View style={[{ position: "absolute", top: 0, bottom: 0, left: 0, right: 0, backgroundColor: color, flexDirection: "row", alignItems: "center", justifyContent: direction === "left" ? "flex-end" : "flex-start", paddingHorizontal: 20 }, actionStyle]} importantForAccessibility="no-hide-descendants">
        {icon}
        <Text style={{ color: "#000", fontWeight: "600", marginLeft: 6 }}>{label}</Text>
      </Animated.View>
      <GestureDetector gesture={pan}>
        <Animated.View style={rowStyle}>{children}</Animated.View>
      </GestureDetector>
    </View>
  );
}
