import { useSearchParams } from "react-router";

import { PageHeader, Segmented } from "../../components/ui";
import { CategoriesManager } from "./CategoriesManager";
import { ModifiersManager } from "./ModifiersManager";
import { RecurringManager } from "./RecurringManager";

type Tab = "categories" | "modifiers" | "recurring";

export default function Manage() {
  const [params, setParams] = useSearchParams();
  const t = params.get("tab");
  const tab: Tab = t === "modifiers" || t === "recurring" ? t : "categories";
  return (
    <div>
      <PageHeader
        title="Manage"
        subtitle="Your category tree, modifiers and recurring bills."
        actions={
          <Segmented
            label="Section"
            value={tab}
            onChange={(v) => setParams(v === "categories" ? {} : { tab: v }, { replace: true })}
            options={[
              { value: "categories", label: "Categories" },
              { value: "modifiers", label: "Modifiers" },
              { value: "recurring", label: "Recurring" },
            ]}
          />
        }
      />
      {tab === "categories" && <CategoriesManager />}
      {tab === "modifiers" && <ModifiersManager />}
      {tab === "recurring" && <RecurringManager />}
    </div>
  );
}
