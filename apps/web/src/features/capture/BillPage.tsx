import { editorFromBill } from "@folio/shared/features";
import { useBill } from "@folio/shared/query";
import { useNavigate, useParams } from "react-router";

import { errorMessage } from "../../app/errors";
import { dateLabel } from "../../app/format";
import { useWorkspace } from "../../app/workspace";
import { ErrorNote, PageHeader, Skeleton } from "../../components/ui";
import { BillEditor } from "./BillEditor";

export default function BillPage() {
  const { billId = "" } = useParams();
  const { wid, locale } = useWorkspace();
  const navigate = useNavigate();
  const bill = useBill(wid, billId);
  if (bill.isLoading) return <Skeleton className="h-96" />;
  if (bill.error || !bill.data) return <ErrorNote error={bill.error ? errorMessage(bill.error) : "Bill not found"} onRetry={() => void bill.refetch()} />;
  const b = bill.data;
  return (
    <div>
      <PageHeader title={b.overview_display_name || b.merchant_name} subtitle={`Bill #${b.bill_number} · ${dateLabel(b.transaction_date, locale)}`} />
      <BillEditor
        key={`${b.id}-${b.updated_at}`}
        initial={editorFromBill(b, locale)}
        attachments={b.attachments}
        bill={b}
        onSaved={() => navigate(-1)}
        onDeleted={() => navigate(`/w/${wid}/ledger?month=${b.accounting_month}`, { replace: true })}
        onCancel={() => navigate(-1)}
      />
    </div>
  );
}
