import { emptyEditor } from "@folio/shared/features";
import { todayLocal } from "@folio/shared/math";
import { useRouter } from "expo-router";
import { useState } from "react";

import { captureHandoff } from "../../../../src/features/capture/handoff";
import { BillEditor } from "../../../../src/features/editor/BillEditor";
import { EditorScaffold } from "../../../../src/features/editor/EditorScaffold";
import { useWorkspace } from "../../../../src/lib/workspace";

/** New bill: from a scan / attached pages (hand-over), or empty for manual entry. */
export default function NewBill() {
  const { wid, workspace, locale } = useWorkspace();
  const router = useRouter();
  const [draft] = useState(() => captureHandoff.peekDraft() ?? { state: emptyEditor({ baseCurrency: workspace.base_currency, locale, today: todayLocal() }), attachments: [] });
  const close = () => {
    captureHandoff.clearDraft();
    router.back();
  };
  return (
    <EditorScaffold title={draft.state.scan ? "Check the scan" : "New bill"} subtitle={draft.state.scan ? "Everything is editable. Categories you pick are remembered." : undefined} onClose={close}>
      <BillEditor
        initial={draft.state}
        attachments={draft.attachments}
        onSaved={(b) => {
          captureHandoff.clearDraft();
          router.dismissTo(`/w/${wid}/ledger?month=${b.accounting_month}`);
        }}
      />
    </EditorScaffold>
  );
}
