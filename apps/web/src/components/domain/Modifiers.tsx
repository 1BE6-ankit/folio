import type { Mapping, Modifier } from "@folio/shared/schemas";
import { tint } from "@folio/shared/tokens";
import clsx from "clsx";
import { History } from "lucide-react";

import { useLookups } from "../../app/workspace";
import { Pill, Tag } from "../ui";

/** Toggle pills for modifiers (Healthy, Lazy, Treat…). */
export function ModifierPills({ selected, onToggle, dense, label = "Modifiers" }: { selected: readonly string[]; onToggle: (id: string) => void; dense?: boolean; label?: string }) {
  const { modifiers } = useLookups();
  const visible = modifiers.filter((m) => !m.archived || selected.includes(m.id));
  if (visible.length === 0) return null;
  return (
    <div role="group" aria-label={label} className="flex flex-wrap gap-1.5">
      {visible.map((m) =>
        dense ? (
          <button
            key={m.id}
            type="button"
            aria-pressed={selected.includes(m.id)}
            title={m.name}
            aria-label={m.name}
            onClick={() => onToggle(m.id)}
            className={clsx("h-6 min-w-7 rounded-md px-1.5 text-[11px] font-semibold transition-colors", !selected.includes(m.id) && "bg-surface text-faint hover:text-fg")}
            style={selected.includes(m.id) ? { backgroundColor: tint(m.color_hex, 0.2), color: m.color_hex } : undefined}
          >
            {m.short_code}
          </button>
        ) : (
          <Pill key={m.id} color={m.color_hex} active={selected.includes(m.id)} onClick={() => onToggle(m.id)}>
            {m.name}
            <span className="text-[11px] opacity-70">{m.short_code}</span>
          </Pill>
        ),
      )}
    </div>
  );
}

export function ModifierTags({ ids }: { ids: readonly string[] }) {
  const { modifierById } = useLookups();
  return (
    <>
      {ids.map((id) => {
        const m: Modifier | undefined = modifierById.get(id);
        return m ? (
          <Tag key={id} color={m.color_hex} title={m.name}>
            {m.short_code}
          </Tag>
        ) : null;
      })}
    </>
  );
}

/** Top-5 mapping history chips: one tap switches category + modifiers + name. */
export function MappingChips({ mappings, categoryId, modifierIds, onApply }: { mappings: readonly Mapping[]; categoryId: string | null; modifierIds: readonly string[]; onApply: (m: Mapping) => void }) {
  const { categoryById } = useLookups();
  if (mappings.length === 0) return null;
  const same = (m: Mapping) => m.category_id === categoryId && m.modifier_ids.length === modifierIds.length && m.modifier_ids.every((x) => modifierIds.includes(x));
  return (
    <div className="flex flex-wrap items-center gap-1.5" role="group" aria-label="Previous categories for this item">
      <History className="size-3.5 text-faint" aria-hidden />
      {mappings.slice(0, 5).map((m) => {
        const c = categoryById.get(m.category_id);
        const on = same(m);
        return (
          <button
            key={m.id}
            type="button"
            onClick={() => onApply(m)}
            aria-pressed={on}
            title={`Used ${m.use_count}×${m.merchant_match ? " at this shop" : ""}`}
            className={clsx("inline-flex h-6 items-center gap-1 rounded-full border px-2 text-[11px] font-medium transition-colors", on ? "border-transparent" : "border-hairline text-muted hover:text-fg")}
            style={on && c ? { backgroundColor: tint(c.effective_color, 0.18), color: c.effective_color } : undefined}
          >
            <span className="size-1.5 rounded-full" style={{ backgroundColor: c?.effective_color ?? "#888" }} aria-hidden />
            {m.display_name ? `${m.display_name} · ` : ""}
            {c?.name ?? "Archived"}
            <ModifierCodes ids={m.modifier_ids} />
          </button>
        );
      })}
    </div>
  );
}

function ModifierCodes({ ids }: { ids: readonly string[] }) {
  const { modifierById } = useLookups();
  const codes = ids.map((id) => modifierById.get(id)?.short_code).filter(Boolean);
  return codes.length ? <span className="opacity-70">{codes.join(" ")}</span> : null;
}
