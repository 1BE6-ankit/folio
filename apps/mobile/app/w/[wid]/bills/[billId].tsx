import { dateLabel, editorFromBill, errorMessage } from "@folio/shared/features";
import { useBill } from "@folio/shared/query";
import { useLocalSearchParams, useRouter } from "expo-router";
import { View } from "react-native";

import { BillEditor } from "../../../../src/features/editor/BillEditor";
import { EditorScaffold } from "../../../../src/features/editor/EditorScaffold";
import { useWorkspace } from "../../../../src/lib/workspace";
import { ErrorNote, Skeleton } from "../../../../src/ui/core";

export default function BillScreen() {
  const { billId = "" } = useLocalSearchParams<{ billId: string }>();
  const { wid, locale } = useWorkspace();
  const router = useRouter();
  const bill = useBill(wid, billId);
  const b = bill.data;
  return (
    <EditorScaffold title={b ? b.overview_display_name || b.merchant_name : "Bill"} subtitle={b ? `Bill #${b.bill_number} · ${dateLabel(b.transaction_date, locale)}` : undefined} onClose={() => router.back()}>
      {bill.isLoading ? <View className="p-4"><Skeleton className="h-96" /></View> : null}
      {bill.error ? <View className="p-4"><ErrorNote error={errorMessage(bill.error)} onRetry={() => void bill.refetch()} /></View> : null}
      {b ? <BillEditor key={`${b.id}-${b.updated_at}`} initial={editorFromBill(b, locale)} attachments={b.attachments} bill={b} onSaved={() => router.back()} onDeleted={() => router.back()} /> : null}
    </EditorScaffold>
  );
}
