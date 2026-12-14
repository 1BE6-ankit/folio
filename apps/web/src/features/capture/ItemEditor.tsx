import type { EditorAction, EditorIssue, EditorItem } from "@folio/shared/features";
import type { ItemTotals } from "@folio/shared/math";
import { useMappingSuggestions } from "@folio/shared/query";
import type { Mapping } from "@folio/shared/schemas";
import clsx from "clsx";
import { ArrowDown, ArrowUp, Percent, Split, Trash2 } from "lucide-react";
import { useEffect, useState, type Dispatch } from "react";

import { useDebounced } from "../../app/useDebounced";
import { useWorkspace } from "../../app/workspace";
import { CategoryPicker } from "../../components/domain/CategoryPicker";
import { MappingChips, ModifierPills } from "../../components/domain/Modifiers";
import { AmountInput, Button, Input, Money, Segmented } from "../../components/ui";

export interface ItemEditorProps {
  item: EditorItem;
  index: number;
  count: number;
  merchant: string;
  currency: string;
  totals: ItemTotals | undefined;
  issues: EditorIssue[];
  dispatch: Dispatch<EditorAction>;
}

/** One bill line: name, category (+ history chips), quantity, amount, discount, split, modifiers. */
export function ItemEditor({ item, index, count, merchant, currency, totals, issues, dispatch }: ItemEditorProps) {
  const { wid } = useWorkspace();
  const key = item.key;
  const err = (f: EditorIssue["itemField"]) => issues.find((i) => i.itemField === f);
  const [showDiscount, setShowDiscount] = useState(item.discount !== "");
  const [showSplit, setShowSplit] = useState(item.splitMode !== "none");

  // Mapping history: a scan already delivered it; typed or renamed lines look it up.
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
  const lowConfidence = item.confidence !== undefined && item.confidence < 0.6;

  return (
    <div className={clsx("group/item relative rounded-2xl border p-3 sm:p-4", rowIssue ? "border-negative/50 bg-negative/[0.04]" : "border-hairline bg-card")} data-testid={`item-${index}`} aria-label={`Item ${index + 1}`} role="group">
      <div className="grid grid-cols-[minmax(0,1fr)_112px] items-start gap-2 md:grid-cols-[minmax(0,1fr)_minmax(180px,240px)_64px_112px]">
        <div className="min-w-0">
          <Input
            value={item.rawName}
            onChange={(e) => dispatch({ type: "renameItem", key, rawName: e.target.value })}
            placeholder="Item as printed"
            aria-label={`Item ${index + 1} name`}
            aria-invalid={!!err("rawName") || undefined}
            className="font-medium"
          />
          {lowConfidence && <p className="mt-1 text-[11px] text-warning">Low OCR confidence — check this line</p>}
        </div>
        <div className="md:order-last">
          <AmountInput
            value={item.gross}
            onChange={(e) => dispatch({ type: "updateItem", key, patch: { gross: e.target.value } })}
            placeholder="0,00"
            aria-label={`Item ${index + 1} amount`}
            invalid={!!err("gross")}
          />
        </div>
        <div className="min-w-0">
          <CategoryPicker value={item.categoryId} onChange={(id) => dispatch({ type: "setItemCategory", key, categoryId: id })} invalid={!!err("category")} compact label={`Item ${index + 1} category`} />
        </div>
        <Input
          value={item.quantity}
          onChange={(e) => dispatch({ type: "updateItem", key, patch: { quantity: e.target.value } })}
          aria-label={`Item ${index + 1} quantity`}
          aria-invalid={!!err("quantity") || undefined}
          inputMode="decimal"
          className="num text-right"
          title="Quantity"
        />
      </div>

      <div className="mt-2.5 flex flex-wrap items-center gap-x-3 gap-y-2">
        <MappingChips mappings={mappings} categoryId={item.categoryId} modifierIds={item.modifierIds} onApply={(m) => dispatch({ type: "applyMapping", key, mapping: m })} />
        <ModifierPills dense selected={item.modifierIds} onToggle={(id) => dispatch({ type: "toggleItemModifier", key, modifierId: id })} label={`Item ${index + 1} modifiers`} />
        <div className="ml-auto flex items-center gap-1">
          <Button size="iconSm" variant={showDiscount ? "secondary" : "ghost"} aria-label="Line discount" title="Line discount" aria-pressed={showDiscount} onClick={() => setShowDiscount(!showDiscount)} icon={<Percent className="size-3.5" />} />
          <Button size="iconSm" variant={showSplit ? "secondary" : "ghost"} aria-label="Split this line" title="Split this line" aria-pressed={showSplit} onClick={() => setShowSplit(!showSplit)} icon={<Split className="size-3.5" />} />
          <Button size="iconSm" variant="ghost" aria-label="Move up" disabled={index === 0} onClick={() => dispatch({ type: "moveItem", key, delta: -1 })} icon={<ArrowUp className="size-3.5" />} />
          <Button size="iconSm" variant="ghost" aria-label="Move down" disabled={index === count - 1} onClick={() => dispatch({ type: "moveItem", key, delta: 1 })} icon={<ArrowDown className="size-3.5" />} />
          <Button size="iconSm" variant="ghost" aria-label={`Remove item ${index + 1}`} onClick={() => dispatch({ type: "removeItem", key })} icon={<Trash2 className="size-3.5" />} className="hover:text-negative" />
        </div>
      </div>

      {(showDiscount || showSplit) && (
        <div className="mt-3 grid gap-3 border-t border-hairline pt-3 sm:grid-cols-2">
          {showDiscount && (
            <label className="flex items-center gap-2 text-[13px] text-muted">
              <span className="w-20 shrink-0">Discount</span>
              <AmountInput value={item.discount} onChange={(e) => dispatch({ type: "updateItem", key, patch: { discount: e.target.value } })} placeholder="0,00" aria-label={`Item ${index + 1} discount`} invalid={!!err("discount")} className="h-9" />
            </label>
          )}
          {showSplit && (
            <div className="flex flex-wrap items-center gap-2 text-[13px] text-muted">
              <Segmented
                size="sm"
                label={`Item ${index + 1} split`}
                value={item.splitMode}
                onChange={(v) => dispatch({ type: "updateItem", key, patch: { splitMode: v, split: v === "divisor" ? "2" : "" } })}
                options={[
                  { value: "none", label: "Mine" },
                  { value: "divisor", label: "Split ÷" },
                  { value: "share", label: "My share" },
                ]}
              />
              {item.splitMode !== "none" && (
                <AmountInput
                  value={item.split}
                  onChange={(e) => dispatch({ type: "updateItem", key, patch: { split: e.target.value } })}
                  aria-label={item.splitMode === "divisor" ? `Item ${index + 1} split between` : `Item ${index + 1} my share`}
                  invalid={!!err("split")}
                  className="h-9 w-24"
                  suffix={item.splitMode === "divisor" ? "ppl" : undefined}
                />
              )}
            </div>
          )}
        </div>
      )}

      <div className="mt-2 flex items-center justify-between gap-3 text-xs">
        <span className={clsx("min-h-4", rowIssue ? "text-negative" : "text-faint")} role={rowIssue ? "alert" : undefined}>
          {rowIssue?.message ?? (item.displayName ? `Shown as “${item.displayName}”` : "")}
        </span>
        {totals && (totals.effectiveMinor !== totals.netMinor || item.discount || item.splitMode !== "none") && (
          <span className="flex items-center gap-1.5 text-faint">
            counts as <Money minor={totals.effectiveMinor} currency={currency} size="xs" className="font-semibold text-fg" />
          </span>
        )}
      </div>
    </div>
  );
}
