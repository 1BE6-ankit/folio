import { ScrollView } from "react-native";

import { useLookups } from "../lib/workspace";
import { Pill } from "../ui/core";

/** "All · Essentials · Fixed …": empty selection = all umbrellas. */
export function UmbrellaFilter({ selected, onChange }: { selected: readonly string[]; onChange: (ids: string[]) => void }) {
  const { umbrellas } = useLookups();
  if (umbrellas.length === 0) return null;
  const toggle = (id: string) => onChange(selected.includes(id) ? selected.filter((x) => x !== id) : [...selected, id]);
  return (
    <ScrollView horizontal showsHorizontalScrollIndicator={false} accessibilityLabel="Filter by umbrella" contentContainerStyle={{ gap: 8, paddingRight: 16 }} className="-mx-4 px-4">
      <Pill label="All" active={selected.length === 0} onPress={() => onChange([])} />
      {umbrellas.map((u) => (
        <Pill key={u.id} label={u.name} color={u.effective_color} active={selected.includes(u.id)} onPress={() => toggle(u.id)} />
      ))}
    </ScrollView>
  );
}
