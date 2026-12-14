import { isFolioApiError } from "@folio/shared/api";
import { useCategories, useCreateCategory, useDeleteCategory, useMoveCategory, useUpdateCategory } from "@folio/shared/query";
import type { Category, CategoryTreeNode } from "@folio/shared/schemas";
import { UMBRELLA_PALETTE } from "@folio/shared/tokens";
import clsx from "clsx";
import { ArrowDown, ArrowUp, ChevronRight, FolderTree, Pencil, Plus } from "lucide-react";
import { useState } from "react";

import { errorMessage } from "../../app/errors";
import { categoryPath, useLookups, useWorkspace } from "../../app/workspace";
import { CategoryPicker } from "../../components/domain/CategoryPicker";
import { Button, Card, CATEGORY_ICON_KEYS, CategoryIcon, Dialog, EmptyState, ErrorNote, Field, Input, Skeleton, Switch, Tag, useToast } from "../../components/ui";
import { ColorPicker } from "./ColorPicker";

export function CategoriesManager() {
  const { wid } = useWorkspace();
  const [showArchived, setShowArchived] = useState(false);
  const cats = useCategories(wid, { includeArchived: true });
  const [collapsed, setCollapsed] = useState<Set<string>>(new Set());
  const [editing, setEditing] = useState<Category | null>(null);
  const [adding, setAdding] = useState<{ parent: Category | null } | null>(null);
  if (cats.isLoading) return <Skeleton className="h-96" />;
  if (cats.error) return <ErrorNote error={errorMessage(cats.error)} onRetry={() => void cats.refetch()} />;
  const tree = cats.data!.tree;
  const visible = (nodes: CategoryTreeNode[]) => nodes.filter((n) => showArchived || !n.archived);

  const render = (nodes: CategoryTreeNode[]) =>
    visible(nodes)
      .sort((a, b) => a.sort_order - b.sort_order || a.name.localeCompare(b.name))
      .map((n, i, arr) => (
        <li key={n.id}>
          <TreeRow
            node={n}
            siblings={arr}
            index={i}
            open={!collapsed.has(n.id)}
            onToggle={() => setCollapsed((s) => (s.has(n.id) ? new Set([...s].filter((x) => x !== n.id)) : new Set([...s, n.id])))}
            onEdit={() => setEditing(n)}
            onAdd={() => setAdding({ parent: n })}
          />
          {n.children.length > 0 && !collapsed.has(n.id) && <ul role="group">{render(n.children)}</ul>}
        </li>
      ));

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <label className="flex items-center gap-2 text-sm text-muted">
          <Switch checked={showArchived} onChange={setShowArchived} label="Show archived" /> Show archived
        </label>
        <Button variant="primary" icon={<Plus className="size-4" />} onClick={() => setAdding({ parent: null })}>
          New umbrella
        </Button>
      </div>
      <Card className="overflow-hidden">
        {tree.length === 0 ? (
          <EmptyState icon={<FolderTree className="size-5" />} title="No categories yet" body="Create an umbrella (e.g. Essentials) and nest as deep as you like." />
        ) : (
          <ul role="tree" aria-label="Categories" className="divide-y divide-hairline">
            {render(tree)}
          </ul>
        )}
      </Card>
      {editing && <EditCategoryDialog category={editing} onClose={() => setEditing(null)} />}
      {adding && <AddCategoryDialog parent={adding.parent} onClose={() => setAdding(null)} />}
    </div>
  );
}

function TreeRow({ node, siblings, index, open, onToggle, onEdit, onAdd }: { node: CategoryTreeNode; siblings: CategoryTreeNode[]; index: number; open: boolean; onToggle: () => void; onEdit: () => void; onAdd: () => void }) {
  const { wid } = useWorkspace();
  const update = useUpdateCategory(wid);
  const toast = useToast();
  const root = node.parent_id === null;
  // Reorder by rewriting sibling sort orders (10, 20, 30…) with the two swapped.
  const move = async (delta: -1 | 1) => {
    const order = siblings.map((s) => s.id);
    const j = index + delta;
    [order[index], order[j]] = [order[j]!, order[index]!];
    try {
      await Promise.all(
        order.map((id, k) => {
          const s = siblings.find((x) => x.id === id)!;
          return s.sort_order === (k + 1) * 10 ? null : update.mutateAsync({ id, patch: { sort_order: (k + 1) * 10 } });
        }),
      );
    } catch (e) {
      toast.show(errorMessage(e), { tone: "error" });
    }
  };
  return (
    <div role="treeitem" aria-expanded={node.children.length ? open : undefined} aria-selected={false} className={clsx("flex min-h-12 items-center gap-2 pr-3 hover:bg-surface/40", node.archived && "opacity-50")} style={{ paddingLeft: 12 + Math.min(node.depth, 8) * 20 }}>
      <button type="button" onClick={onToggle} aria-label={open ? `Collapse ${node.name}` : `Expand ${node.name}`} className={clsx("grid size-5 place-items-center text-faint", node.children.length === 0 && "invisible")}>
        <ChevronRight className={clsx("size-4 transition-transform", open && "rotate-90")} />
      </button>
      <span className="grid size-7 shrink-0 place-items-center rounded-lg" style={{ backgroundColor: `${node.effective_color}26`, color: node.effective_color }}>
        <CategoryIcon name={node.icon} className="size-3.5" />
      </span>
      <button type="button" onClick={onEdit} className={clsx("min-w-0 flex-1 truncate text-left text-sm", root ? "font-semibold" : "font-medium")}>
        {node.name}
      </button>
      {node.archived && <Tag>Archived</Tag>}
      {root && (
        <label className="hidden items-center gap-2 text-xs text-muted sm:flex" title="Counts towards the Baseline">
          Baseline
          <Switch
            checked={node.include_in_baseline}
            label={`${node.name} counts towards baseline`}
            onChange={(v) => update.mutate({ id: node.id, patch: { include_in_baseline: v } }, { onError: (e) => toast.show(errorMessage(e), { tone: "error" }) })}
          />
        </label>
      )}
      <div className="flex items-center">
        <Button size="iconSm" variant="ghost" aria-label={`Move ${node.name} up`} disabled={index === 0} onClick={() => void move(-1)} icon={<ArrowUp className="size-3.5" />} />
        <Button size="iconSm" variant="ghost" aria-label={`Move ${node.name} down`} disabled={index === siblings.length - 1} onClick={() => void move(1)} icon={<ArrowDown className="size-3.5" />} />
        <Button size="iconSm" variant="ghost" aria-label={`Add sub-category to ${node.name}`} onClick={onAdd} icon={<Plus className="size-3.5" />} />
        <Button size="iconSm" variant="ghost" aria-label={`Edit ${node.name}`} onClick={onEdit} icon={<Pencil className="size-3.5" />} />
      </div>
    </div>
  );
}

function AddCategoryDialog({ parent, onClose }: { parent: Category | null; onClose: () => void }) {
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
      {
        onSuccess: (c) => {
          toast.show(`Created “${c.name}”`);
          onClose();
        },
        onError: (e) => toast.show(errorMessage(e), { tone: "error" }),
      },
    );
  return (
    <Dialog
      open
      onClose={onClose}
      title={parent ? `New in ${categoryPath(parent, categoryById)}` : "New umbrella"}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="primary" disabled={!name.trim()} loading={create.isPending} onClick={submit}>
            Create
          </Button>
        </>
      }
    >
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          if (name.trim()) submit();
        }}
      >
        <Field label="Name">{(id) => <Input id={id} value={name} onChange={(e) => setName(e.target.value)} maxLength={80} data-autofocus />}</Field>
        <Field label="Color">{() => <ColorPicker value={color} onChange={setColor} allowInherit={!!parent} />}</Field>
        {!parent && (
          <label className="flex items-center justify-between text-sm">
            Counts towards the Baseline (fixed + essentials)
            <Switch checked={baseline} onChange={setBaseline} label="Counts towards the Baseline" />
          </label>
        )}
      </form>
    </Dialog>
  );
}

function EditCategoryDialog({ category, onClose }: { category: Category; onClose: () => void }) {
  const { wid } = useWorkspace();
  const { categoryById } = useLookups();
  const update = useUpdateCategory(wid);
  const move = useMoveCategory(wid);
  const remove = useDeleteCategory(wid);
  const toast = useToast();
  const [name, setName] = useState(category.name);
  const [color, setColor] = useState<string | null>(category.color_hex);
  const [icon, setIcon] = useState<string | null>(category.icon);
  const [moving, setMoving] = useState(false);
  const [inUse, setInUse] = useState<{ item_count: number; bill_count: number; template_count: number } | null>(null);
  const [reassign, setReassign] = useState<string | null>(null);
  const root = category.parent_id === null;
  const fail = (e: unknown) => toast.show(errorMessage(e), { tone: "error" });

  const save = () =>
    update.mutate(
      { id: category.id, patch: { name: name.trim(), icon, ...(color ? { color_hex: color } : { clear_color: true }) } },
      {
        onSuccess: () => {
          toast.show("Saved");
          onClose();
        },
        onError: fail,
      },
    );

  const del = (reassignTo?: string) =>
    remove.mutate(
      { id: category.id, mode: "delete", ...(reassignTo ? { reassignTo } : {}) },
      {
        onSuccess: () => {
          toast.show(`Deleted “${category.name}”`);
          onClose();
        },
        onError: (e) => {
          if (isFolioApiError(e) && e.code === "category_in_use") setInUse(e.details as { item_count: number; bill_count: number; template_count: number });
          else fail(e);
        },
      },
    );

  return (
    <Dialog
      open
      onClose={onClose}
      title={categoryPath(category, categoryById)}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="primary" disabled={!name.trim()} loading={update.isPending} onClick={save}>
            Save
          </Button>
        </>
      }
    >
      <div className="space-y-5">
        <Field label="Name">{(id) => <Input id={id} value={name} onChange={(e) => setName(e.target.value)} maxLength={80} />}</Field>
        <Field label="Color" hint={!root && color === null ? "Inherits its umbrella's color" : undefined}>
          {() => <ColorPicker value={color} onChange={setColor} allowInherit={!root} />}
        </Field>
        <Field label="Icon">
          {() => (
            <div role="radiogroup" aria-label="Icon" className="grid grid-cols-9 gap-1.5">
              {CATEGORY_ICON_KEYS.map((k) => (
                <button key={k} type="button" role="radio" aria-checked={icon === k} aria-label={k} onClick={() => setIcon(icon === k ? null : k)} className={clsx("grid aspect-square place-items-center rounded-lg", icon === k ? "bg-fg text-bg" : "bg-surface text-muted hover:text-fg")}>
                  <CategoryIcon name={k} className="size-4" />
                </button>
              ))}
            </div>
          )}
        </Field>
        <div className="space-y-3 border-t border-hairline pt-4">
          {moving ? (
            <div className="space-y-2">
              <p className="text-[13px] font-medium text-muted">Move under…</p>
              <CategoryPicker
                value={null}
                placeholder="Choose new parent"
                onChange={(pid) =>
                  move.mutate(
                    { id: category.id, move: { parent_id: pid } },
                    {
                      onSuccess: () => {
                        toast.show("Moved");
                        onClose();
                      },
                      onError: fail,
                    },
                  )
                }
              />
              {!root && (
                <Button size="sm" onClick={() => move.mutate({ id: category.id, move: { parent_id: null, color_hex: category.effective_color } }, { onSuccess: onClose, onError: fail })}>
                  Make it an umbrella
                </Button>
              )}
            </div>
          ) : (
            <Button size="sm" onClick={() => setMoving(true)}>
              Move…
            </Button>
          )}
          <div className="flex flex-wrap gap-2">
            <Button size="sm" loading={update.isPending} onClick={() => update.mutate({ id: category.id, patch: { archived: !category.archived } }, { onSuccess: onClose, onError: fail })}>
              {category.archived ? "Restore" : "Archive"}
            </Button>
            <Button size="sm" variant="danger" loading={remove.isPending} onClick={() => del()}>
              Delete
            </Button>
          </div>
          {inUse && (
            <div className="space-y-3 rounded-xl bg-warning/10 p-3 text-[13px]" role="alert">
              <p>
                “{category.name}” and its sub-categories are used by {inUse.item_count} item(s), {inUse.bill_count} bill(s) and {inUse.template_count} recurring template(s). Archive it to keep history, or move everything to another category and delete it.
              </p>
              <CategoryPicker value={reassign} onChange={setReassign} placeholder="Move everything to…" />
              <Button size="sm" variant="danger" disabled={!reassign || reassign === category.id} loading={remove.isPending} onClick={() => reassign && del(reassign)}>
                Move & delete
              </Button>
            </div>
          )}
        </div>
      </div>
    </Dialog>
  );
}
