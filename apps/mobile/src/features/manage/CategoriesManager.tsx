import { isFolioApiError } from "@folio/shared/api";
import { errorMessage } from "@folio/shared/features";
import { categoryPath, useCategories, useCreateCategory, useDeleteCategory, useMoveCategory, useUpdateCategory } from "@folio/shared/query";
import type { Category, CategoryTreeNode } from "@folio/shared/schemas";
import { CATEGORY_ICON_KEYS, UMBRELLA_PALETTE, tint } from "@folio/shared/tokens";
import clsx from "clsx";
import { ArrowDown, ArrowUp, ChevronRight, FolderTree, Pencil, Plus } from "lucide-react-native";
import { useState } from "react";
import { Pressable, Text, View } from "react-native";

import { haptic } from "../../lib/haptics";
import { useTheme } from "../../lib/theme";
import { useLookups, useWorkspace } from "../../lib/workspace";
import { CategoryPicker } from "../../domain/CategoryPicker";
import { Button, Card, EmptyState, ErrorNote, IconButton, Skeleton, Tag } from "../../ui/core";
import { Field, Input, Toggle } from "../../ui/fields";
import { CategoryIcon } from "../../ui/icons";
import { Sheet } from "../../ui/Sheet";
import { useToast } from "../../ui/Toast";
import { ColorPicker } from "./ColorPicker";

export function CategoriesManager() {
  const { wid } = useWorkspace();
  const { colors } = useTheme();
  const cats = useCategories(wid, { includeArchived: true });
  const [showArchived, setShowArchived] = useState(false);
  const [collapsed, setCollapsed] = useState<Set<string>>(new Set());
  const [editing, setEditing] = useState<Category | null>(null);
  const [adding, setAdding] = useState<{ parent: Category | null } | null>(null);
  if (cats.isLoading) return <Skeleton className="h-96" />;
  if (cats.error) return <ErrorNote error={errorMessage(cats.error)} onRetry={() => void cats.refetch()} />;
  const render = (nodes: CategoryTreeNode[]): React.ReactNode[] =>
    nodes
      .filter((n) => showArchived || !n.archived)
      .sort((a, b) => a.sort_order - b.sort_order || a.name.localeCompare(b.name))
      .flatMap((n, i, arr) => [
        <TreeRow key={n.id} node={n} siblings={arr} index={i} open={!collapsed.has(n.id)} onToggle={() => setCollapsed((s) => { const x = new Set(s); if (x.has(n.id)) x.delete(n.id); else x.add(n.id); return x; })} onEdit={() => setEditing(n)} onAdd={() => setAdding({ parent: n })} />,
        ...(n.children.length > 0 && !collapsed.has(n.id) ? render(n.children) : []),
      ]);
  const tree = cats.data!.tree;
  return (
    <View className="gap-3">
      <View className="flex-row items-center justify-between">
        <View className="flex-row items-center">
          <Toggle value={showArchived} onChange={setShowArchived} label="Show archived" />
          <Text className="ml-2 text-[13px] text-muted">Show archived</Text>
        </View>
        <Button variant="primary" size="sm" title="New umbrella" icon={<Plus size={14} color={colors.background} />} onPress={() => setAdding({ parent: null })} />
      </View>
      <Card className="overflow-hidden">{tree.length === 0 ? <EmptyState icon={<FolderTree size={20} color={colors.textSecondary} />} title="No categories yet" body="Create an umbrella (e.g. Essentials) and nest as deep as you like." /> : render(tree)}</Card>
      {editing ? <EditCategorySheet category={editing} onClose={() => setEditing(null)} /> : null}
      {adding ? <AddCategorySheet parent={adding.parent} onClose={() => setAdding(null)} /> : null}
    </View>
  );
}

function TreeRow({ node, siblings, index, open, onToggle, onEdit, onAdd }: { node: CategoryTreeNode; siblings: CategoryTreeNode[]; index: number; open: boolean; onToggle: () => void; onEdit: () => void; onAdd: () => void }) {
  const { wid } = useWorkspace();
  const { colors } = useTheme();
  const update = useUpdateCategory(wid);
  const toast = useToast();
  const root = node.parent_id === null;
  const move = async (delta: -1 | 1) => {
    const order = siblings.map((s) => s.id);
    const j = index + delta;
    [order[index], order[j]] = [order[j]!, order[index]!];
    try {
      await Promise.all(order.map((id, k) => (siblings.find((x) => x.id === id)!.sort_order === (k + 1) * 10 ? null : update.mutateAsync({ id, patch: { sort_order: (k + 1) * 10 } }))));
      haptic.tap();
    } catch (e) {
      toast.show(errorMessage(e), { tone: "error" });
    }
  };
  return (
    <View className={clsx("min-h-[50px] flex-row items-center line-b pr-1", node.archived && "opacity-50")} style={{ paddingLeft: 8 + Math.min(node.depth, 8) * 16 }}>
      <Pressable accessibilityRole="button" accessibilityLabel={open ? `Collapse ${node.name}` : `Expand ${node.name}`} disabled={node.children.length === 0} onPress={onToggle} hitSlop={8} style={{ opacity: node.children.length ? 1 : 0, transform: [{ rotate: open ? "90deg" : "0deg" }] }}>
        <ChevronRight size={16} color={colors.textTertiary} />
      </Pressable>
      <View className="ml-1 h-7 w-7 items-center justify-center rounded-lg" style={{ backgroundColor: tint(node.effective_color, 0.15) }}>
        <CategoryIcon name={node.icon} size={14} color={node.effective_color} />
      </View>
      <Pressable accessibilityRole="button" accessibilityLabel={`Edit ${node.name}`} onPress={onEdit} className="ml-2 flex-1">
        <Text className={clsx("text-[15px] text-fg", root ? "font-semibold" : "font-medium")} numberOfLines={1}>
          {node.name}
        </Text>
      </Pressable>
      {node.archived ? <Tag label="Archived" /> : null}
      {root ? <Toggle value={node.include_in_baseline} label={`${node.name} counts towards baseline`} onChange={(v) => update.mutate({ id: node.id, patch: { include_in_baseline: v } }, { onError: (e) => toast.show(errorMessage(e), { tone: "error" }) })} /> : null}
      <IconButton label={`Move ${node.name} up`} disabled={index === 0} onPress={() => void move(-1)} icon={<ArrowUp size={15} color={colors.textSecondary} />} />
      <IconButton label={`Move ${node.name} down`} disabled={index === siblings.length - 1} onPress={() => void move(1)} icon={<ArrowDown size={15} color={colors.textSecondary} />} />
      <IconButton label={`Add sub-category to ${node.name}`} onPress={onAdd} icon={<Plus size={15} color={colors.textSecondary} />} />
      <IconButton label={`Edit ${node.name} details`} onPress={onEdit} icon={<Pencil size={14} color={colors.textSecondary} />} />
    </View>
  );
}

function AddCategorySheet({ parent, onClose }: { parent: Category | null; onClose: () => void }) {
  const { wid } = useWorkspace();
  const { umbrellas, categoryById } = useLookups();
  const create = useCreateCategory(wid);
  const toast = useToast();
  const [name, setName] = useState("");
  const [color, setColor] = useState<string | null>(parent ? null : UMBRELLA_PALETTE[umbrellas.length % UMBRELLA_PALETTE.length]!.hex);
  const [baseline, setBaseline] = useState(false);
  const submit = () =>
    create.mutate(
      { parent_id: parent?.id ?? null, name: name.trim(), ...(color ? { color_hex: color } : {}), ...(parent ? {} : { include_in_baseline: baseline }) },
      { onSuccess: (c) => (haptic.success(), toast.show(`Created “${c.name}”`), onClose()), onError: (e) => toast.show(errorMessage(e), { tone: "error" }) },
    );
  return (
    <Sheet open onClose={onClose} title={parent ? `New in ${categoryPath(parent, categoryById)}` : "New umbrella"} footer={<Button variant="primary" title="Create" disabled={!name.trim()} loading={create.isPending} onPress={submit} />}>
      <View className="gap-4">
        <Field label="Name">
          <Input value={name} onChangeText={setName} accessibilityLabel="Name" maxLength={80} autoFocus onSubmitEditing={() => name.trim() && submit()} />
        </Field>
        <Field label="Color">
          <ColorPicker value={color} onChange={setColor} allowInherit={!!parent} />
        </Field>
        {!parent ? (
          <View className="flex-row items-center justify-between">
            <Text className="flex-1 pr-3 text-[14px] text-fg">Counts towards the Baseline (fixed + essentials)</Text>
            <Toggle value={baseline} onChange={setBaseline} label="Counts towards the Baseline" />
          </View>
        ) : null}
      </View>
    </Sheet>
  );
}

function EditCategorySheet({ category, onClose }: { category: Category; onClose: () => void }) {
  const { wid } = useWorkspace();
  const { categoryById } = useLookups();
  const { colors } = useTheme();
  const update = useUpdateCategory(wid);
  const move = useMoveCategory(wid);
  const remove = useDeleteCategory(wid);
  const toast = useToast();
  const [name, setName] = useState(category.name);
  const [color, setColor] = useState<string | null>(category.color_hex);
  const [icon, setIcon] = useState<string | null>(category.icon);
  const [inUse, setInUse] = useState<{ item_count: number; bill_count: number; template_count: number } | null>(null);
  const [reassign, setReassign] = useState<string | null>(null);
  const root = category.parent_id === null;
  const fail = (e: unknown) => toast.show(errorMessage(e), { tone: "error" });
  const done = (msg: string) => () => (haptic.success(), toast.show(msg), onClose());
  const del = (reassignTo?: string) =>
    remove.mutate(
      { id: category.id, mode: "delete", ...(reassignTo ? { reassignTo } : {}) },
      {
        onSuccess: done(`Deleted “${category.name}”`),
        onError: (e) => (isFolioApiError(e) && e.code === "category_in_use" ? setInUse(e.details as { item_count: number; bill_count: number; template_count: number }) : fail(e)),
      },
    );
  return (
    <Sheet open onClose={onClose} title={categoryPath(category, categoryById)} footer={<Button variant="primary" title="Save" disabled={!name.trim()} loading={update.isPending} onPress={() => update.mutate({ id: category.id, patch: { name: name.trim(), icon, ...(color ? { color_hex: color } : { clear_color: true }) } }, { onSuccess: done("Saved"), onError: fail })} />}>
      <View className="gap-5">
        <Field label="Name">
          <Input value={name} onChangeText={setName} accessibilityLabel="Name" maxLength={80} />
        </Field>
        <Field label="Color" hint={!root && color === null ? "Inherits its umbrella's color" : undefined}>
          <ColorPicker value={color} onChange={setColor} allowInherit={!root} />
        </Field>
        <Field label="Icon">
          <View accessibilityRole="radiogroup" accessibilityLabel="Icon" className="flex-row flex-wrap gap-1.5">
            {CATEGORY_ICON_KEYS.map((k) => (
              <Pressable key={k} accessibilityRole="radio" accessibilityLabel={k} accessibilityState={{ checked: icon === k }} onPress={() => setIcon(icon === k ? null : k)} className={clsx("h-10 w-10 items-center justify-center rounded-lg", icon === k ? "bg-fg" : "bg-surface")}>
                <CategoryIcon name={k} size={17} color={icon === k ? colors.background : colors.textSecondary} />
              </Pressable>
            ))}
          </View>
        </Field>
        <Field label="Move under…">
          <CategoryPicker value={null} placeholder="Choose new parent" label="Move under" onChange={(pid) => move.mutate({ id: category.id, move: { parent_id: pid } }, { onSuccess: done("Moved"), onError: fail })} />
        </Field>
        {!root ? <Button title="Make it an umbrella" onPress={() => move.mutate({ id: category.id, move: { parent_id: null, color_hex: category.effective_color } }, { onSuccess: done("Moved"), onError: fail })} /> : null}
        <View className="flex-row gap-2">
          <Button title={category.archived ? "Restore" : "Archive"} loading={update.isPending} onPress={() => update.mutate({ id: category.id, patch: { archived: !category.archived } }, { onSuccess: done(category.archived ? "Restored" : "Archived"), onError: fail })} />
          <Button variant="danger" title="Delete" loading={remove.isPending} onPress={() => del()} />
        </View>
        {inUse ? (
          <View accessibilityRole="alert" className="gap-3 rounded-xl bg-warning/10 p-3">
            <Text className="text-[13px] text-fg">
              “{category.name}” and its sub-categories are used by {inUse.item_count} item(s), {inUse.bill_count} bill(s) and {inUse.template_count} recurring template(s). Archive it to keep history, or move everything to another category and delete it.
            </Text>
            <CategoryPicker value={reassign} onChange={setReassign} placeholder="Move everything to…" label="Move everything to" />
            <Button variant="danger" title="Move & delete" disabled={!reassign || reassign === category.id} loading={remove.isPending} onPress={() => reassign && del(reassign)} />
          </View>
        ) : null}
      </View>
    </Sheet>
  );
}
