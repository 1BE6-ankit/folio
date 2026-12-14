import type { EditorAction, EditorIssue, EditorItem } from "@folio/shared/features";
import type { ItemTotals } from "@folio/shared/math";
import { useMappingSuggestions } from "@folio/shared/query";
import type { Mapping } from "@folio/shared/schemas";
import clsx from "clsx";
import { ArrowDown, ArrowUp, Percent, Split, Trash2 } from "lucide-react-native";
import { useEffect, useState, type Dispatch } from "react";
import { Text, View } from "react-native";

import { useDebounced } from "../../lib/useDebounced";
import { useTheme } from "../../lib/theme";
import { useWorkspace } from "../../lib/workspace";
import { CategoryPicker } from "../../domain/CategoryPicker";
import { MappingChips, ModifierPills } from "../../domain/Modifiers";
import { IconButton } from "../../ui/core";
import { AmountInput, Input, Segmented } from "../../ui/fields";
import { Money } from "../../ui/Money";

export function ItemEditor({ item, index, count, merchant, currency, totals, issues, dispatch }: { item: EditorItem; index: number; count: number; merchant: string; currency: string; totals: ItemTotals | undefined; issues: EditorIssue[]; dispatch: Dispatch<EditorAction> }) {
  const { wid } = useWorkspace();
  const { colors } = useTheme();
  const key = item.key;
  const n = index + 1;
  const err = (f: EditorIssue["itemField"]) => issues.find((i) => i.itemField === f);
  const [showDiscount, setShowDiscount] = useState(item.discount !== "");
  const [showSplit, setShowSplit] = useState(item.splitMode !== "none");

  // Mapping history: scans deliver it; typed / renamed lines look it up (same rules as web).
  const debounced = useDebounced(item.rawName.trim(), 350);
  const needLookup = !item.suggestions && item.nameEdited && debounced.length >= 2 && debounced === item.rawName.trim();
  const lookup = useMappingSuggestions(wid, merchant.trim(), needLookup ? debounced : "");
  useEffect(() => {
    if (!needLookup || !lookup.data || lookup.data.normalized_raw_name === "") return;
    const s = lookup.data;
    dispatch({ type: "updateItem", key, patch: { suggestions: { defaultMapping: s.default_mapping, alternatives: s.alternative_mappings } } });
    if (!item.categoryId && s.default_mapping) dispatch({ type: "applyMapping", key, mapping: s.default_mapping });
  }, [needLookup, lookup.data, dispatch, key, item.categoryId]);

  const mappings: Mapping[] = item.suggestions ? [...(item.suggestions.defaultMapping ? [item.suggestions.defaultMapping] : []), ...item.suggestions.alternatives] : [];
  const rowIssue = issues[0];
  const iconColor = colors.textSecondary;

  return (
    <View accessibilityLabel={`Item ${n}`} testID={`item-${index}`} className={clsx("rounded-2xl border p-3", rowIssue ? "border-negative/50 bg-negative/5" : "border-hairline bg-card")}>
      <View className="flex-row gap-2">
        <Input className="flex-1 font-medium" value={item.rawName} onChangeText={(t) => dispatch({ type: "renameItem", key, rawName: t })} placeholder="Item as printed" accessibilityLabel={`Item ${n} name`} invalid={!!err("rawName")} />
        <AmountInput className="w-28" value={item.gross} onChangeText={(t) => dispatch({ type: "updateItem", key, patch: { gross: t } })} accessibilityLabel={`Item ${n} amount`} invalid={!!err("gross")} />
      </View>
      {item.confidence !== undefined && item.confidence < 0.6 ? <Text className="mt-1 text-[11px] text-warning">Low OCR confidence — check this line</Text> : null}
      <View className="mt-2 flex-row gap-2">
        <View className="flex-1">
          <CategoryPicker value={item.categoryId} onChange={(id) => dispatch({ type: "setItemCategory", key, categoryId: id })} invalid={!!err("category")} label={`Item ${n} category`} compact />
        </View>
        <Input className="w-16 text-right" value={item.quantity} onChangeText={(t) => dispatch({ type: "updateItem", key, patch: { quantity: t } })} keyboardType="decimal-pad" accessibilityLabel={`Item ${n} quantity`} invalid={!!err("quantity")} style={{ fontVariant: ["tabular-nums"] }} />
      </View>
      {mappings.length > 0 ? (
        <View className="mt-2.5">
          <MappingChips mappings={mappings} categoryId={item.categoryId} modifierIds={item.modifierIds} onApply={(m) => dispatch({ type: "applyMapping", key, mapping: m })} />
        </View>
      ) : null}
      <View className="mt-2.5 flex-row items-center justify-between">
        <ModifierPills dense selected={item.modifierIds} onToggle={(id) => dispatch({ type: "toggleItemModifier", key, modifierId: id })} label={`Item ${n} modifiers`} />
        <View className="flex-row">
          <IconButton label="Line discount" onPress={() => setShowDiscount(!showDiscount)} icon={<Percent size={15} color={showDiscount ? colors.textPrimary : iconColor} />} className={showDiscount ? "bg-surface" : ""} />
          <IconButton label="Split this line" onPress={() => setShowSplit(!showSplit)} icon={<Split size={15} color={showSplit ? colors.textPrimary : iconColor} />} className={showSplit ? "bg-surface" : ""} />
          <IconButton label="Move up" disabled={index === 0} onPress={() => dispatch({ type: "moveItem", key, delta: -1 })} icon={<ArrowUp size={15} color={iconColor} />} />
          <IconButton label="Move down" disabled={index === count - 1} onPress={() => dispatch({ type: "moveItem", key, delta: 1 })} icon={<ArrowDown size={15} color={iconColor} />} />
          <IconButton label={`Remove item ${n}`} onPress={() => dispatch({ type: "removeItem", key })} icon={<Trash2 size={15} color={colors.negative} />} />
        </View>
      </View>
      {showDiscount || showSplit ? (
        <View className="mt-3 gap-3 line-t pt-3">
          {showDiscount ? (
            <View className="flex-row items-center">
              <Text className="w-24 text-[13px] text-muted">Discount</Text>
              <AmountInput className="flex-1" value={item.discount} onChangeText={(t) => dispatch({ type: "updateItem", key, patch: { discount: t } })} accessibilityLabel={`Item ${n} discount`} invalid={!!err("discount")} />
            </View>
          ) : null}
          {showSplit ? (
            <View className="gap-2">
              <Segmented
                small
                label={`Item ${n} split`}
                value={item.splitMode}
                onChange={(v) => dispatch({ type: "updateItem", key, patch: { splitMode: v, split: v === "divisor" ? "2" : "" } })}
                options={[
                  { value: "none", label: "Mine" },
                  { value: "divisor", label: "Split ÷" },
                  { value: "share", label: "My share" },
                ]}
              />
              {item.splitMode !== "none" ? (
                <AmountInput className="w-32" value={item.split} onChangeText={(t) => dispatch({ type: "updateItem", key, patch: { split: t } })} accessibilityLabel={item.splitMode === "divisor" ? `Item ${n} split between` : `Item ${n} my share`} invalid={!!err("split")} suffix={item.splitMode === "divisor" ? "ppl" : undefined} placeholder={item.splitMode === "divisor" ? "2" : "0,00"} />
              ) : null}
            </View>
          ) : null}
        </View>
      ) : null}
      <View className="mt-2 flex-row items-center justify-between">
        <Text accessibilityRole={rowIssue ? "alert" : undefined} className={clsx("flex-1 text-[12px]", rowIssue ? "text-negative" : "text-faint")}>
          {rowIssue?.message ?? (item.displayName ? `Shown as “${item.displayName}”` : "")}
        </Text>
        {totals && (totals.effectiveMinor !== totals.netMinor || item.discount || item.splitMode !== "none") ? (
          <View className="flex-row items-center">
            <Text className="mr-1 text-[12px] text-faint">counts as</Text>
            <Money minor={totals.effectiveMinor} currency={currency} size="xs" />
          </View>
        ) : null}
      </View>
    </View>
  );
}
