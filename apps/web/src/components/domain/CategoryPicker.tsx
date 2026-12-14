import { searchCategories, type CategoryOption } from "@folio/shared/features";
import { useCreateCategory } from "@folio/shared/query";
import { UMBRELLA_PALETTE } from "@folio/shared/tokens";
import clsx from "clsx";
import { Check, ChevronDown, Plus, Search } from "lucide-react";
import { useEffect, useId, useLayoutEffect, useMemo, useRef, useState, type KeyboardEvent } from "react";
import { createPortal } from "react-dom";

import { errorMessage } from "../../app/errors";
import { useLookups, useWorkspace } from "../../app/workspace";
import { useToast } from "../ui";

export interface CategoryPickerProps {
  value: string | null;
  onChange: (id: string) => void;
  invalid?: boolean;
  placeholder?: string;
  label?: string;
  /** Hide the full path in the trigger (dense tables). */
  compact?: boolean;
  className?: string;
}

type Pos = { top: number; left: number; width: number; maxHeight: number; sheet: boolean };

/**
 * Searchable, unlimited-depth category picker with on-the-fly creation: every
 * row has a “+” that adds a sub-category right there; a footer adds a new umbrella.
 */
export function CategoryPicker({ value, onChange, invalid, placeholder = "Choose category", label = "Category", compact, className }: CategoryPickerProps) {
  const { wid } = useWorkspace();
  const { options, categoryById, umbrellas } = useLookups();
  const create = useCreateCategory(wid);
  const toast = useToast();
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [active, setActive] = useState(0);
  const [creatingUnder, setCreatingUnder] = useState<string | null | undefined>(undefined); // undefined = not creating; null = umbrella
  const [newName, setNewName] = useState("");
  const [pos, setPos] = useState<Pos | null>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  const listId = useId();

  const results = useMemo(() => (query.trim() ? searchCategories(options, query, 50) : options), [options, query]);
  const selected = value ? categoryById.get(value) : undefined;
  const selectedOpt = value ? options.find((o) => o.id === value) : undefined;

  useLayoutEffect(() => {
    if (!open || !trigger.current) return;
    const place = () => {
      const r = trigger.current!.getBoundingClientRect();
      const vw = window.innerWidth;
      const vh = window.innerHeight;
      if (vw < 640) return setPos({ top: 0, left: 0, width: vw, maxHeight: Math.round(vh * 0.7), sheet: true });
      const width = Math.max(300, Math.min(380, r.width));
      const below = vh - r.bottom - 12;
      const above = r.top - 12;
      const up = below < 300 && above > below;
      const maxHeight = Math.min(420, up ? above : below);
      setPos({ top: up ? r.top - 6 - maxHeight : r.bottom + 6, left: Math.min(r.left, vw - width - 8), width, maxHeight, sheet: false });
    };
    place();
    window.addEventListener("resize", place);
    window.addEventListener("scroll", place, true);
    return () => {
      window.removeEventListener("resize", place);
      window.removeEventListener("scroll", place, true);
    };
  }, [open]);

  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      const t = e.target as Node;
      if (!panel.current?.contains(t) && !trigger.current?.contains(t)) close();
    };
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, [open]);

  function close(focusTrigger = false) {
    setOpen(false);
    setQuery("");
    setCreatingUnder(undefined);
    setNewName("");
    if (focusTrigger) trigger.current?.focus();
  }

  function pick(o: CategoryOption) {
    onChange(o.id);
    close(true);
  }

  async function submitNew() {
    const name = newName.trim();
    if (!name || creatingUnder === undefined) return;
    try {
      const color = creatingUnder === null ? UMBRELLA_PALETTE[umbrellas.length % UMBRELLA_PALETTE.length]!.hex : undefined;
      const c = await create.mutateAsync({ parent_id: creatingUnder, name, ...(color ? { color_hex: color } : {}) });
      onChange(c.id);
      toast.show(`Created “${c.name}”`);
      close(true);
    } catch (e) {
      toast.show(errorMessage(e), { tone: "error" });
    }
  }

  function onKey(e: KeyboardEvent) {
    if (e.key === "ArrowDown") {
      e.preventDefault();
      setActive((a) => Math.min(a + 1, results.length - 1));
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      setActive((a) => Math.max(a - 1, 0));
    } else if (e.key === "Enter") {
      e.preventDefault();
      const o = results[active];
      if (o) pick(o);
    } else if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      close(true);
    }
  }

  useEffect(() => {
    document.getElementById(`${listId}-${active}`)?.scrollIntoView({ block: "nearest" });
  }, [active, listId]);

  const searching = query.trim().length > 0;

  return (
    <>
      <button
        ref={trigger}
        type="button"
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-label={selected ? `${label}: ${selectedOpt?.label ?? selected.name}` : label}
        aria-invalid={invalid || undefined}
        onClick={() => (open ? close() : (setOpen(true), setActive(Math.max(0, value ? options.findIndex((o) => o.id === value) : 0))))}
        className={clsx(
          "flex h-10 w-full min-w-0 items-center gap-2 rounded-xl border bg-surface px-3 text-left text-sm transition-colors",
          invalid ? "border-negative/70" : "border-hairline hover:border-[color-mix(in_srgb,var(--folio-text)_25%,transparent)]",
          className,
        )}
      >
        {selected ? (
          <>
            <span className="size-2.5 shrink-0 rounded-full" style={{ backgroundColor: selected.effective_color }} aria-hidden />
            <span className="min-w-0 flex-1 truncate">
              {!compact && selectedOpt && selectedOpt.path.length > 1 && <span className="text-faint">{selectedOpt.path.slice(0, -1).join(" › ")} › </span>}
              <span className="font-medium">{selected.name}</span>
            </span>
          </>
        ) : (
          <span className="flex-1 truncate text-faint">{placeholder}</span>
        )}
        <ChevronDown className="size-4 shrink-0 text-faint" aria-hidden />
      </button>
      {open &&
        pos &&
        createPortal(
          <>
            {pos.sheet && <div className="fixed inset-0 z-[70] bg-overlay" onClick={() => close()} />}
            <div
              ref={panel}
              className={clsx("fixed z-[71] flex flex-col overflow-hidden border border-hairline bg-card shadow-2xl shadow-black/50", pos.sheet ? "inset-x-0 bottom-0 rounded-t-3xl" : "rounded-2xl")}
              style={pos.sheet ? { maxHeight: pos.maxHeight } : { top: pos.top, left: pos.left, width: pos.width, maxHeight: pos.maxHeight }}
            >
              <div className="flex items-center gap-2 border-b border-hairline px-3">
                <Search className="size-4 text-faint" aria-hidden />
                <input
                  autoFocus
                  value={query}
                  onChange={(e) => {
                    setQuery(e.target.value);
                    setActive(0);
                  }}
                  onKeyDown={onKey}
                  placeholder="Search categories…"
                  aria-label="Search categories"
                  role="combobox"
                  aria-expanded="true"
                  aria-controls={listId}
                  aria-activedescendant={results[active] ? `${listId}-${active}` : undefined}
                  className="h-11 flex-1 bg-transparent text-sm outline-none placeholder:text-faint"
                />
              </div>
              <ul id={listId} role="listbox" aria-label={label} className="min-h-0 flex-1 overflow-y-auto py-1">
                {results.length === 0 && <li className="px-4 py-6 text-center text-sm text-muted">No category matches “{query}”. Use + on a category to add it there.</li>}
                {results.map((o, i) => (
                  <li key={o.id}>
                    <div
                      id={`${listId}-${i}`}
                      role="option"
                      aria-selected={o.id === value}
                      onMouseEnter={() => setActive(i)}
                      onClick={() => pick(o)}
                      className={clsx("group flex cursor-pointer items-center gap-2 py-2 pr-2 text-sm", i === active && "bg-surface")}
                      style={{ paddingLeft: 12 + (searching ? 0 : Math.min(o.depth, 6) * 14) }}
                    >
                      <span className="size-2 shrink-0 rounded-full" style={{ backgroundColor: o.color }} aria-hidden />
                      <span className="min-w-0 flex-1 truncate">
                        <span className={clsx(o.depth === 0 && "font-semibold")}>{o.name}</span>
                        {searching && o.path.length > 1 && <span className="ml-1.5 text-xs text-faint">{o.path.slice(0, -1).join(" › ")}</span>}
                      </span>
                      {o.id === value && <Check className="size-4 text-positive" aria-hidden />}
                      <button
                        type="button"
                        aria-label={`New sub-category in ${o.name}`}
                        title={`New sub-category in ${o.name}`}
                        onClick={(e) => {
                          e.stopPropagation();
                          setCreatingUnder(o.id);
                          setNewName(searching && !results.some((r) => r.name.toLowerCase() === query.trim().toLowerCase()) ? query.trim() : "");
                        }}
                        className="grid size-6 place-items-center rounded-md text-faint opacity-60 hover:bg-card hover:text-fg group-hover:opacity-100"
                      >
                        <Plus className="size-3.5" />
                      </button>
                    </div>
                    {creatingUnder === o.id && <NewRow value={newName} onChange={setNewName} onSubmit={submitNew} onCancel={() => setCreatingUnder(undefined)} busy={create.isPending} indent={12 + (Math.min(o.depth, 6) + 1) * 14} parent={o.name} />}
                  </li>
                ))}
              </ul>
              <div className="border-t border-hairline p-1.5">
                {creatingUnder === null ? (
                  <NewRow value={newName} onChange={setNewName} onSubmit={submitNew} onCancel={() => setCreatingUnder(undefined)} busy={create.isPending} indent={10} parent={null} />
                ) : (
                  <button
                    type="button"
                    onClick={() => {
                      setCreatingUnder(null);
                      setNewName(query.trim());
                    }}
                    className="flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-sm text-muted hover:bg-surface hover:text-fg"
                  >
                    <Plus className="size-4" /> New umbrella{query.trim() ? ` “${query.trim()}”` : ""}
                  </button>
                )}
              </div>
            </div>
          </>,
          document.body,
        )}
    </>
  );
}

function NewRow({ value, onChange, onSubmit, onCancel, busy, indent, parent }: { value: string; onChange: (v: string) => void; onSubmit: () => void; onCancel: () => void; busy: boolean; indent: number; parent: string | null }) {
  return (
    <form
      className="flex items-center gap-2 py-1.5 pr-2"
      style={{ paddingLeft: indent }}
      onSubmit={(e) => {
        e.preventDefault();
        onSubmit();
      }}
    >
      <Plus className="size-3.5 shrink-0 text-positive" aria-hidden />
      <input
        autoFocus
        value={value}
        onChange={(e) => onChange(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Escape") {
            e.preventDefault();
            e.stopPropagation();
            onCancel();
          }
        }}
        placeholder={parent ? `New in ${parent}` : "New umbrella name"}
        aria-label={parent ? `New category name in ${parent}` : "New umbrella name"}
        className="h-8 min-w-0 flex-1 rounded-lg border border-hairline bg-surface px-2 text-sm outline-none"
        maxLength={80}
      />
      <button type="submit" disabled={!value.trim() || busy} className="h-8 rounded-lg bg-fg px-3 text-xs font-semibold text-bg disabled:opacity-40">
        Add
      </button>
    </form>
  );
}
