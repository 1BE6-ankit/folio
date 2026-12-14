import { errorMessage, searchCategories, type CategoryOption } from "@folio/shared/features";
import { useCreateCategory } from "@folio/shared/query";
import { UMBRELLA_PALETTE } from "@folio/shared/tokens";
import clsx from "clsx";
import { Check, ChevronDown, Plus, Search } from "lucide-react-native";
import { useMemo, useState } from "react";
import { FlatList, Pressable, Text, TextInput, View } from "react-native";

import { haptic } from "../lib/haptics";
import { useTheme } from "../lib/theme";
import { useLookups, useWorkspace } from "../lib/workspace";
import { Sheet } from "../ui/Sheet";
import { useToast } from "../ui/Toast";

/**
 * Searchable, unlimited-depth category picker (bottom sheet) with on-the-fly
 * creation: "+" on any row adds a sub-category right there; the footer adds
 * a new umbrella. Same search ranking as web (@folio/shared/features).
 */
export function CategoryPicker({ value, onChange, invalid, label = "Category", placeholder = "Choose category", compact }: { value: string | null; onChange: (id: string) => void; invalid?: boolean; label?: string; placeholder?: string; compact?: boolean }) {
  const { wid } = useWorkspace();
  const { options, categoryById, umbrellas } = useLookups();
  const { colors } = useTheme();
  const create = useCreateCategory(wid);
  const toast = useToast();
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [creatingUnder, setCreatingUnder] = useState<string | null | undefined>(undefined);
  const [newName, setNewName] = useState("");
  const results = useMemo(() => (query.trim() ? searchCategories(options, query, 60) : options), [options, query]);
  const selected = value ? categoryById.get(value) : undefined;
  const selectedOpt = value ? options.find((o) => o.id === value) : undefined;
  const searching = query.trim().length > 0;

  const close = () => {
    setOpen(false);
    setQuery("");
    setCreatingUnder(undefined);
    setNewName("");
  };
  const pick = (o: CategoryOption) => {
    haptic.tap();
    onChange(o.id);
    close();
  };
  const submitNew = async () => {
    const name = newName.trim();
    if (!name || creatingUnder === undefined) return;
    try {
      const color = creatingUnder === null ? UMBRELLA_PALETTE[umbrellas.length % UMBRELLA_PALETTE.length]!.hex : undefined;
      const c = await create.mutateAsync({ parent_id: creatingUnder, name, ...(color ? { color_hex: color } : {}) });
      haptic.success();
      onChange(c.id);
      toast.show(`Created “${c.name}”`);
      close();
    } catch (e) {
      toast.show(errorMessage(e), { tone: "error" });
    }
  };

  return (
    <>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={selected ? `${label}: ${selectedOpt?.label ?? selected.name}` : label}
        accessibilityState={{ expanded: open }}
        onPress={() => setOpen(true)}
        className={clsx("h-11 flex-row items-center rounded-xl border bg-surface px-3", invalid ? "border-negative/70" : "border-hairline")}
      >
        {selected ? (
          <>
            <View className="mr-2 h-2.5 w-2.5 rounded-full" style={{ backgroundColor: selected.effective_color }} />
            <Text className="flex-1 text-[15px] text-fg" numberOfLines={1}>
              {!compact && selectedOpt && selectedOpt.path.length > 1 ? <Text className="text-faint">{selectedOpt.path.slice(0, -1).join(" › ")} › </Text> : null}
              {selected.name}
            </Text>
          </>
        ) : (
          <Text className="flex-1 text-[15px] text-faint">{placeholder}</Text>
        )}
        <ChevronDown size={16} color={colors.textTertiary} />
      </Pressable>
      <Sheet open={open} onClose={close} title={label} scroll={false}>
        <View className="mb-2 flex-row items-center rounded-xl border border-hairline bg-surface px-3">
          <Search size={16} color={colors.textTertiary} />
          <TextInput value={query} onChangeText={setQuery} placeholder="Search categories…" placeholderTextColor={colors.textTertiary} accessibilityLabel="Search categories" autoFocus className="h-11 flex-1 pl-2 text-[15px] text-fg" />
        </View>
        <FlatList
          data={results}
          keyExtractor={(o) => o.id}
          keyboardShouldPersistTaps="handled"
          style={{ maxHeight: 420 }}
          ListEmptyComponent={<Text className="px-2 py-6 text-center text-[13px] text-muted">No category matches “{query}”. Tap + on a category to add it there.</Text>}
          renderItem={({ item: o }) => (
            <View>
              <Pressable accessibilityRole="button" accessibilityLabel={o.label} accessibilityState={{ selected: o.id === value }} onPress={() => pick(o)} className="flex-row items-center py-2.5 pr-1" style={{ paddingLeft: 4 + (searching ? 0 : Math.min(o.depth, 6) * 16) }}>
                <View className="mr-2.5 h-2 w-2 rounded-full" style={{ backgroundColor: o.color }} />
                <Text className={clsx("flex-1 text-[15px] text-fg", o.depth === 0 && "font-semibold")} numberOfLines={1}>
                  {o.name}
                  {searching && o.path.length > 1 ? <Text className="text-[12px] text-faint">  {o.path.slice(0, -1).join(" › ")}</Text> : null}
                </Text>
                {o.id === value ? <Check size={16} color={colors.positive} /> : null}
                <Pressable
                  accessibilityRole="button"
                  accessibilityLabel={`New sub-category in ${o.name}`}
                  hitSlop={8}
                  onPress={() => {
                    setCreatingUnder(o.id);
                    setNewName(searching && !results.some((r) => r.name.toLowerCase() === query.trim().toLowerCase()) ? query.trim() : "");
                  }}
                  className="ml-2 h-8 w-8 items-center justify-center rounded-lg"
                >
                  <Plus size={16} color={colors.textTertiary} />
                </Pressable>
              </Pressable>
              {creatingUnder === o.id ? <NewRow value={newName} onChange={setNewName} onSubmit={submitNew} busy={create.isPending} parent={o.name} indent={4 + (Math.min(o.depth, 6) + 1) * 16} /> : null}
            </View>
          )}
        />
        <View className="mt-2 line-t pt-2">
          {creatingUnder === null ? (
            <NewRow value={newName} onChange={setNewName} onSubmit={submitNew} busy={create.isPending} parent={null} indent={0} />
          ) : (
            <Pressable accessibilityRole="button" accessibilityLabel="New umbrella" onPress={() => (setCreatingUnder(null), setNewName(query.trim()))} className="flex-row items-center py-3">
              <Plus size={16} color={colors.textSecondary} />
              <Text className="ml-2 text-[15px] text-muted">New umbrella{query.trim() ? ` “${query.trim()}”` : ""}</Text>
            </Pressable>
          )}
        </View>
      </Sheet>
    </>
  );
}

function NewRow({ value, onChange, onSubmit, busy, parent, indent }: { value: string; onChange: (v: string) => void; onSubmit: () => void; busy: boolean; parent: string | null; indent: number }) {
  const { colors } = useTheme();
  return (
    <View className="flex-row items-center gap-2 py-1.5" style={{ paddingLeft: indent }}>
      <Plus size={14} color={colors.positive} />
      <TextInput
        autoFocus
        value={value}
        onChangeText={onChange}
        onSubmitEditing={onSubmit}
        returnKeyType="done"
        placeholder={parent ? `New in ${parent}` : "New umbrella name"}
        placeholderTextColor={colors.textTertiary}
        accessibilityLabel={parent ? `New category name in ${parent}` : "New umbrella name"}
        maxLength={80}
        className="h-10 flex-1 rounded-lg border border-hairline bg-surface px-2.5 text-[15px] text-fg"
      />
      <Pressable accessibilityRole="button" accessibilityLabel="Add" disabled={!value.trim() || busy} onPress={onSubmit} className={clsx("h-10 justify-center rounded-lg bg-fg px-3.5", (!value.trim() || busy) && "opacity-40")}>
        <Text style={{ color: colors.background, fontWeight: "600" }}>Add</Text>
      </Pressable>
    </View>
  );
}
