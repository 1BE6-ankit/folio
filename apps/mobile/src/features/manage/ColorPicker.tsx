import { UMBRELLA_PALETTE } from "@folio/shared/tokens";
import { Check } from "lucide-react-native";
import { Pressable, Text, View } from "react-native";

const EXTRA = ["#22C55E", "#EAB308", "#F97316", "#EC4899", "#14B8A6", "#8E95A2"];

export function ColorPicker({ value, onChange, allowInherit, label = "Color" }: { value: string | null; onChange: (v: string | null) => void; allowInherit?: boolean; label?: string }) {
  const swatches = [...UMBRELLA_PALETTE.map((p) => p.hex), ...EXTRA];
  return (
    <View accessibilityRole="radiogroup" accessibilityLabel={label} className="flex-row flex-wrap items-center gap-2">
      {allowInherit ? (
        <Pressable accessibilityRole="radio" accessibilityLabel="Inherit" accessibilityState={{ checked: value === null }} onPress={() => onChange(null)} className={`h-9 justify-center rounded-full border px-3 ${value === null ? "border-fg" : "border-hairline"}`}>
          <Text className="text-[12px] text-fg">Inherit</Text>
        </Pressable>
      ) : null}
      {swatches.map((c) => {
        const on = value?.toUpperCase() === c.toUpperCase();
        return (
          <Pressable key={c} accessibilityRole="radio" accessibilityLabel={c} accessibilityState={{ checked: on }} onPress={() => onChange(c)} className="h-9 w-9 items-center justify-center rounded-full" style={{ backgroundColor: c }}>
            {on ? <Check size={16} color="#fff" strokeWidth={3} /> : null}
          </Pressable>
        );
      })}
    </View>
  );
}
