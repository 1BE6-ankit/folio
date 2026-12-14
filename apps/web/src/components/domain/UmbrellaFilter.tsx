import { useLookups } from "../../app/workspace";
import { Pill } from "../ui";

/** "All · Essentials · Fixed · Misc …" — empty selection means all umbrellas. */
export function UmbrellaFilter({ selected, onChange }: { selected: readonly string[]; onChange: (ids: string[]) => void }) {
  const { umbrellas } = useLookups();
  if (umbrellas.length === 0) return null;
  const toggle = (id: string) => onChange(selected.includes(id) ? selected.filter((x) => x !== id) : [...selected, id]);
  return (
    <div className="scrollbar-none -mx-1 flex gap-2 overflow-x-auto px-1 pb-1" role="group" aria-label="Filter by umbrella">
      <Pill active={selected.length === 0} onClick={() => onChange([])}>
        All
      </Pill>
      {umbrellas.map((u) => (
        <Pill key={u.id} color={u.effective_color} active={selected.includes(u.id)} onClick={() => toggle(u.id)}>
          {u.name}
        </Pill>
      ))}
    </div>
  );
}
