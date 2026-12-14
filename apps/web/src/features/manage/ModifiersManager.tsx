import { useDeleteModifier, useSaveModifier } from "@folio/shared/query";
import type { Modifier } from "@folio/shared/schemas";
import { DEFAULT_MODIFIER_COLOR } from "@folio/shared/tokens";
import { Plus, Tags } from "lucide-react";
import { useState } from "react";

import { errorMessage } from "../../app/errors";
import { useLookups, useWorkspace } from "../../app/workspace";
import { Button, Card, Dialog, EmptyState, Field, Input, Tag, useToast } from "../../components/ui";
import { ColorPicker } from "./ColorPicker";

export function ModifiersManager() {
  const { modifiers } = useLookups();
  const [editing, setEditing] = useState<Modifier | "new" | null>(null);
  const sorted = [...modifiers].sort((a, b) => Number(a.archived) - Number(b.archived) || a.sort_order - b.sort_order || a.name.localeCompare(b.name));
  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-3">
        <p className="text-sm text-muted">Modifiers tag items and bills (Healthy, Lazy, Treat…) across categories.</p>
        <Button variant="primary" icon={<Plus className="size-4" />} onClick={() => setEditing("new")}>
          New modifier
        </Button>
      </div>
      <Card className="divide-y divide-hairline overflow-hidden">
        {sorted.length === 0 && <EmptyState icon={<Tags className="size-5" />} title="No modifiers yet" />}
        {sorted.map((m) => (
          <button key={m.id} type="button" onClick={() => setEditing(m)} className="flex w-full items-center gap-3 px-4 py-3 text-left hover:bg-surface/40">
            <Tag color={m.color_hex} className="min-w-9 justify-center">
              {m.short_code}
            </Tag>
            <span className="flex-1 text-sm font-medium">{m.name}</span>
            {m.archived && <Tag>Archived</Tag>}
          </button>
        ))}
      </Card>
      {editing && <ModifierDialog modifier={editing === "new" ? null : editing} onClose={() => setEditing(null)} />}
    </div>
  );
}

function ModifierDialog({ modifier, onClose }: { modifier: Modifier | null; onClose: () => void }) {
  const { wid } = useWorkspace();
  const save = useSaveModifier(wid);
  const remove = useDeleteModifier(wid);
  const toast = useToast();
  const [name, setName] = useState(modifier?.name ?? "");
  const [code, setCode] = useState(modifier?.short_code ?? "");
  const [color, setColor] = useState<string | null>(modifier?.color_hex ?? DEFAULT_MODIFIER_COLOR);
  const codeOk = /^\S{1,8}$/.test(code);
  const fail = (e: unknown) => toast.show(errorMessage(e), { tone: "error" });
  const done = (msg: string) => () => {
    toast.show(msg);
    onClose();
  };
  return (
    <Dialog
      open
      onClose={onClose}
      title={modifier ? `Edit ${modifier.name}` : "New modifier"}
      footer={
        <>
          {modifier && (
            <>
              <Button size="md" onClick={() => save.mutate({ id: modifier.id, body: { archived: !modifier.archived } }, { onSuccess: done(modifier.archived ? "Restored" : "Archived"), onError: fail })}>
                {modifier.archived ? "Restore" : "Archive"}
              </Button>
              <Button variant="danger" loading={remove.isPending} onClick={() => remove.mutate({ id: modifier.id, mode: "delete" }, { onSuccess: done("Deleted"), onError: fail })}>
                Delete
              </Button>
            </>
          )}
          <Button
            variant="primary"
            disabled={!name.trim() || !codeOk}
            loading={save.isPending}
            onClick={() => save.mutate({ ...(modifier ? { id: modifier.id } : {}), body: { name: name.trim(), short_code: code, color_hex: color ?? DEFAULT_MODIFIER_COLOR } }, { onSuccess: done("Saved"), onError: fail })}
          >
            Save
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <div className="grid grid-cols-[1fr_110px] gap-3">
          <Field label="Name">{(id) => <Input id={id} value={name} onChange={(e) => setName(e.target.value)} maxLength={60} placeholder="Healthy" />}</Field>
          <Field label="Short code" error={code && !codeOk ? "1–8 chars, no spaces" : undefined}>
            {(id, d) => <Input id={id} aria-describedby={d} value={code} onChange={(e) => setCode(e.target.value)} placeholder="+" maxLength={8} aria-invalid={(!!code && !codeOk) || undefined} />}
          </Field>
        </div>
        <Field label="Color">{() => <ColorPicker value={color} onChange={setColor} />}</Field>
      </div>
    </Dialog>
  );
}
