import { CheckCircle2, CircleAlert } from "lucide-react-native";
import { createContext, useCallback, useContext, useMemo, useRef, useState, type ReactNode } from "react";
import { Pressable, Text, View } from "react-native";
import Animated, { FadeInDown, FadeOutDown } from "react-native-reanimated";
import { useSafeAreaInsets } from "react-native-safe-area-context";

import { haptic } from "../lib/haptics";
import { useTheme } from "../lib/theme";

type Tone = "success" | "error";
interface ToastApi {
  show: (message: string, o?: { tone?: Tone; action?: { label: string; run: () => void } }) => void;
}
const Ctx = createContext<ToastApi>({ show: () => {} });
export const useToast = () => useContext(Ctx);

interface Item {
  id: number;
  message: string;
  tone: Tone;
  action?: { label: string; run: () => void } | undefined;
}

export function ToastProvider({ children }: { children: ReactNode }) {
  const [items, setItems] = useState<Item[]>([]);
  const seq = useRef(0);
  const insets = useSafeAreaInsets();
  const { colors } = useTheme();
  const show = useCallback<ToastApi["show"]>((message, o) => {
    const id = ++seq.current;
    const tone = o?.tone ?? "success";
    if (tone === "error") haptic.warning();
    setItems((xs) => [...xs.slice(-1), { id, message, tone, action: o?.action }]);
    setTimeout(() => setItems((xs) => xs.filter((x) => x.id !== id)), tone === "error" ? 6000 : 3200);
  }, []);
  const api = useMemo(() => ({ show }), [show]);
  return (
    <Ctx.Provider value={api}>
      {children}
      <View pointerEvents="box-none" className="absolute inset-x-0 items-center px-4" style={{ bottom: insets.bottom + 92 }}>
        {items.map((t) => (
          <Animated.View key={t.id} entering={FadeInDown.springify().stiffness(420).damping(32)} exiting={FadeOutDown} accessibilityRole={t.tone === "error" ? "alert" : "text"} accessibilityLiveRegion="polite" className="mt-2 w-full max-w-md flex-row items-center rounded-2xl border border-hairline bg-surface px-4 py-3">
            {t.tone === "error" ? <CircleAlert size={16} color={colors.negative} /> : <CheckCircle2 size={16} color={colors.positive} />}
            <Text className="ml-3 flex-1 text-[14px] text-fg">{t.message}</Text>
            {t.action ? (
              <Pressable
                accessibilityRole="button"
                accessibilityLabel={t.action.label}
                onPress={() => {
                  t.action!.run();
                  setItems((xs) => xs.filter((x) => x.id !== t.id));
                }}
              >
                <Text className="ml-3 font-semibold text-fg">{t.action.label}</Text>
              </Pressable>
            ) : null}
          </Animated.View>
        ))}
      </View>
    </Ctx.Provider>
  );
}
