import { useState } from "react";
import { View } from "react-native";

import { PageHeader } from "../../ui/core";
import { Segmented } from "../../ui/fields";
import { Screen } from "../../ui/Screen";
import { CategoriesManager } from "./CategoriesManager";
import { ModifiersManager } from "./ModifiersManager";
import { RecurringManager } from "./RecurringManager";

type Tab = "categories" | "modifiers" | "recurring";

export default function Manage() {
  const [tab, setTab] = useState<Tab>("categories");
  return (
    <Screen>
      <PageHeader title="Manage" subtitle="Your category tree, modifiers and recurring bills." />
      <View className="mb-4">
        <Segmented label="Section" value={tab} onChange={setTab} options={[{ value: "categories", label: "Categories" }, { value: "modifiers", label: "Modifiers" }, { value: "recurring", label: "Recurring" }]} />
      </View>
      {tab === "categories" ? <CategoriesManager /> : null}
      {tab === "modifiers" ? <ModifiersManager /> : null}
      {tab === "recurring" ? <RecurringManager /> : null}
    </Screen>
  );
}
