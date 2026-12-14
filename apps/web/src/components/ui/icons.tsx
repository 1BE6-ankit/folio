import { Shapes } from "lucide-react";

import { CATEGORY_ICONS } from "./icon-map";

export function CategoryIcon({ name, className }: { name: string | null | undefined; className?: string }) {
  const Icon = (name && CATEGORY_ICONS[name as keyof typeof CATEGORY_ICONS]) || Shapes;
  return <Icon className={className ?? "size-4"} aria-hidden />;
}
