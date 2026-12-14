import type { Mapping } from "@folio/shared/schemas";
import { tint } from "@folio/shared/tokens";
import { History } from "lucide-react-native";
import { Pressable, Text, View } from "react-native";

import { haptic } from "../lib/haptics";
import { useTheme } from "../lib/theme";
import { useLookups } from "../lib/workspace";
import { Pill, Tag } from "../ui/core";

/** One-tap modifier chips (+, -L, -X …). */
export function ModifierPills({ selected, onToggle, dense, label = "Modifiers" }: { selected: readonly string[]; onToggle: (id: string) => void; dense?: boolean; label?: string }) {
  const { modifiers } = useLookups();
  const { colors } = useTheme();
  const visible = modifiers.filter((m) => !m.archived || selected.includes(m.id));
  if (visible.length === 0) return null;
  return (
    <View accessibilityLabel={label} className="flex-row flex-wrap gap-1.5">
      {visible.map((m) => {
        const on = selected.includes(m.id);
        return dense ? (
          <Pressable
            key={m.id}
            accessibilityRole="button"
            accessibilityLabel={m.name}
            accessibilityState={{ selected: on }}
            onPress={() => (haptic.tap(), onToggle(m.id))}
            className="h-7 min-w-[30px] items-center justify-center rounded-md px-1.5"
            style={{ backgroundColor: on ? tint(m.color_hex, 0.2) : colors.surface }}
          >
            <Text style={{ color: on ? m.color_hex : colors.textTertiary, fontSize: 12, fontWeight: "600" }}>{m.short_code}</Text>
          </Pressable>
        ) : (
          <Pill key={m.id} label={m.name} color={m.color_hex} active={on} onPress={() => onToggle(m.id)} />
        );
      })}
    </View>
  );
}

export function ModifierTags({ ids }: { ids: readonly string[] }) {
  const { modifierById } = useLookups();
  return (
    <View className="flex-row gap-1">
      {ids.map((id) => {
        const m = modifierById.get(id);
        return m ? <Tag key={id} label={m.short_code} color={m.color_hex} /> : null;
      })}
    </View>
  );
}

/** Top-5 mapping history: one tap switches category + modifiers + display name. */
export function MappingChips({ mappings, categoryId, modifierIds, onApply }: { mappings: readonly Mapping[]; categoryId: string | null; modifierIds: readonly string[]; onApply: (m: Mapping) => void }) {
  const { categoryById, modifierById } = useLookups();
  const { colors } = useTheme();
  if (mappings.length === 0) return null;
  const same = (m: Mapping) => m.category_id === categoryId && m.modifier_ids.length === modifierIds.length && m.modifier_ids.every((x) => modifierIds.includes(x));
  return (
    <View accessibilityLabel="Previous categories for this item" className="flex-row flex-wrap items-center gap-1.5">
      <History size={13} color={colors.textTertiary} />
      {mappings.slice(0, 5).map((m) => {
        const c = categoryById.get(m.category_id);
        const on = same(m);
        const codes = m.modifier_ids.map((id) => modifierById.get(id)?.short_code).filter(Boolean).join(" ");
        const text = `${m.display_name ? `${m.display_name} · ` : ""}${c?.name ?? "Archived"}${codes ? ` ${codes}` : ""}`;
        return (
          <Pressable
            key={m.id}
            accessibilityRole="button"
            accessibilityLabel={text}
            accessibilityState={{ selected: on }}
            onPress={() => (haptic.tap(), onApply(m))}
            className="h-7 flex-row items-center rounded-full border px-2.5"
            style={on && c ? { backgroundColor: tint(c.effective_color, 0.18), borderColor: "transparent" } : { borderColor: colors.hairline }}
          >
            <View className="mr-1 h-1.5 w-1.5 rounded-full" style={{ backgroundColor: c?.effective_color ?? "#888" }} />
            <Text style={{ color: on && c ? c.effective_color : colors.textSecondary, fontSize: 12, fontWeight: "500" }}>{text}</Text>
          </Pressable>
        );
      })}
    </View>
  );
}
