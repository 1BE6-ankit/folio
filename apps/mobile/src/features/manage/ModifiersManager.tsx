import { errorMessage } from "@folio/shared/features";
import { useDeleteModifier, useSaveModifier } from "@folio/shared/query";
import type { Modifier } from "@folio/shared/schemas";
import { DEFAULT_MODIFIER_COLOR } from "@folio/shared/tokens";
import { Plus, Tags } from "lucide-react-native";
import { useState } from "react";
import { Pressable, Text, View } from "react-native";

import { haptic } from "../../lib/haptics";
import { useTheme } from "../../lib/theme";
import { useLookups, useWorkspace } from "../../lib/workspace";
import { Button, Card, EmptyState, Tag } from "../../ui/core";
import { Field, Input } from "../../ui/fields";
import { Sheet } from "../../ui/Sheet";
import { useToast } from "../../ui/Toast";
import { ColorPicker } from "./ColorPicker";

export function ModifiersManager() {
  const { modifiers } = useLookups();
  const { colors } = useTheme();
  const [editing, setEditing] = useState<Modifier | "new" | null>(null);
  const sorted = [...modifiers].sort((a, b) => Number(a.archived) - Number(b.archived) || a.sort_order - b.sort_order || a.name.localeCompare(b.name));
  return (
    <View className="gap-3">
      <View className="flex-row items-center justify-between">
        <Text className="flex-1 pr-3 text-[13px] text-muted">Modifiers tag items and bills across categories.</Text>
        <Button variant="primary" size="sm" title="New modifier" icon={<Plus size={14} color={colors.background} />} onPress={() => setEditing("new")} />
      </View>
      <Card className="overflow-hidden">
        {sorted.length === 0 ? <EmptyState icon={<Tags size={20} color={colors.textSecondary} />} title="No modifiers yet" /> : null}
        {sorted.map((m, i) => (
          <Pressable key={m.id} accessibilityRole="button" accessibilityLabel={`Edit ${m.name}`} onPress={() => setEditing(m)} className={`flex-row items-center gap-3 px-4 py-3.5 ${i > 0 ? "line-t" : ""}`}>
            <Tag label={m.short_code} color={m.color_hex} />
            <Text className="flex-1 text-[15px] font-medium text-fg">{m.name}</Text>
            {m.archived ? <Tag label="Archived" /> : null}
          </Pressable>
        ))}
      </Card>
      {editing ? <ModifierSheet modifier={editing === "new" ? null : editing} onClose={() => setEditing(null)} /> : null}
    </View>
  );
}

function ModifierSheet({ modifier, onClose }: { modifier: Modifier | null; onClose: () => void }) {
  const { wid } = useWorkspace();
  const save = useSaveModifier(wid);
  const remove = useDeleteModifier(wid);
  const toast = useToast();
  const [name, setName] = useState(modifier?.name ?? "");
  const [code, setCode] = useState(modifier?.short_code ?? "");
  const [color, setColor] = useState<string | null>(modifier?.color_hex ?? DEFAULT_MODIFIER_COLOR);
  const codeOk = /^\S{1,8}$/.test(code);
  const fail = (e: unknown) => toast.show(errorMessage(e), { tone: "error" });
  const done = (msg: string) => () => (haptic.success(), toast.show(msg), onClose());
  return (
    <Sheet
      open
      onClose={onClose}
      title={modifier ? `Edit ${modifier.name}` : "New modifier"}
      footer={
        <>
          {modifier ? <Button title={modifier.archived ? "Restore" : "Archive"} onPress={() => save.mutate({ id: modifier.id, body: { archived: !modifier.archived } }, { onSuccess: done(modifier.archived ? "Restored" : "Archived"), onError: fail })} /> : null}
          {modifier ? <Button variant="danger" title="Delete" loading={remove.isPending} onPress={() => remove.mutate({ id: modifier.id, mode: "delete" }, { onSuccess: done("Deleted"), onError: fail })} /> : null}
          <Button variant="primary" title="Save" disabled={!name.trim() || !codeOk} loading={save.isPending} onPress={() => save.mutate({ ...(modifier ? { id: modifier.id } : {}), body: { name: name.trim(), short_code: code, color_hex: color ?? DEFAULT_MODIFIER_COLOR } }, { onSuccess: done("Saved"), onError: fail })} />
        </>
      }
    >
      <View className="gap-4">
        <Field label="Name">
          <Input value={name} onChangeText={setName} accessibilityLabel="Name" placeholder="Healthy" maxLength={60} />
        </Field>
        <Field label="Short code" error={code && !codeOk ? "1–8 characters, no spaces" : undefined}>
          <Input value={code} onChangeText={setCode} accessibilityLabel="Short code" placeholder="+" maxLength={8} autoCapitalize="none" invalid={!!code && !codeOk} />
        </Field>
        <Field label="Color">
          <ColorPicker value={color} onChange={setColor} />
        </Field>
      </View>
    </Sheet>
  );
}
