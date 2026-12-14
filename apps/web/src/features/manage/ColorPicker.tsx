import { UMBRELLA_PALETTE } from "@folio/shared/tokens";
import clsx from "clsx";
import { Check } from "lucide-react";

const EXTRA = ["#22C55E", "#EAB308", "#F97316", "#EC4899", "#14B8A6", "#8E95A2"];

export function ColorPicker({ value, onChange, allowInherit, label = "Color" }: { value: string | null; onChange: (v: string | null) => void; allowInherit?: boolean; label?: string }) {
  const swatches = [...UMBRELLA_PALETTE.map((p) => p.hex), ...EXTRA];
  return (
    <div role="radiogroup" aria-label={label} className="flex flex-wrap items-center gap-2">
      {allowInherit && (
        <button
          type="button"
          role="radio"
          aria-checked={value === null}
          onClick={() => onChange(null)}
          className={clsx("h-8 rounded-full border px-3 text-xs", value === null ? "border-fg text-fg" : "border-hairline text-muted")}
        >
          Inherit
        </button>
      )}
      {swatches.map((c) => (
        <button
          key={c}
          type="button"
          role="radio"
          aria-checked={value?.toUpperCase() === c.toUpperCase()}
          aria-label={c}
          onClick={() => onChange(c)}
          className="grid size-8 place-items-center rounded-full ring-offset-2 ring-offset-card"
          style={{ backgroundColor: c }}
        >
          {value?.toUpperCase() === c.toUpperCase() && <Check className="size-4 text-white" strokeWidth={3} />}
        </button>
      ))}
      <label className="relative grid size-8 cursor-pointer place-items-center overflow-hidden rounded-full border border-hairline text-[10px] text-muted" title="Custom color">
        +
        <input type="color" aria-label="Custom color" value={value ?? "#8E95A2"} onChange={(e) => onChange(e.target.value.toUpperCase())} className="absolute inset-0 cursor-pointer opacity-0" />
      </label>
    </div>
  );
}
