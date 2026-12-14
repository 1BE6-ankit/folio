import { SUPPORTED_CURRENCIES, formatMinorForInput, parseUserAmount } from "@folio/shared/math";
import { useDeleteRecurring, useRecurringTemplates, useSaveRecurring } from "@folio/shared/query";
import type { RecurringTemplate } from "@folio/shared/schemas";
import { Plus, Repeat } from "lucide-react";
import { useState } from "react";

import { errorMessage } from "../../app/errors";
import { useLookups, useWorkspace } from "../../app/workspace";
import { CategoryPicker } from "../../components/domain/CategoryPicker";
import { AmountInput, Button, Card, Dialog, EmptyState, ErrorNote, Field, Input, Money, Select, Skeleton, Switch, Tag, Textarea, useToast } from "../../components/ui";

export function RecurringManager() {
  const { wid } = useWorkspace();
  const { categoryById } = useLookups();
  const list = useRecurringTemplates(wid, { includeInactive: true });
  const [editing, setEditing] = useState<RecurringTemplate | "new" | null>(null);
  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-3">
        <p className="text-sm text-muted">Each month Folio drafts these bills for one-tap confirmation on Home.</p>
        <Button variant="primary" icon={<Plus className="size-4" />} onClick={() => setEditing("new")}>
          New recurring
        </Button>
      </div>
      {list.isLoading && <Skeleton className="h-40" />}
      {list.error && <ErrorNote error={errorMessage(list.error)} onRetry={() => void list.refetch()} />}
      {list.data && (
        <Card className="divide-y divide-hairline overflow-hidden">
          {list.data.templates.length === 0 && <EmptyState icon={<Repeat className="size-5" />} title="No recurring bills" body="Rent, subscriptions and insurance belong here." />}
          {list.data.templates.map((t) => {
            const c = categoryById.get(t.category_id);
            return (
              <button key={t.id} type="button" onClick={() => setEditing(t)} className="flex w-full items-center gap-3 px-4 py-3 text-left hover:bg-surface/40">
                <span className="size-2.5 shrink-0 rounded-full" style={{ backgroundColor: c?.effective_color }} aria-hidden />
                <div className="min-w-0 flex-1">
                  <p className="truncate text-sm font-medium">{t.name}</p>
                  <p className="truncate text-xs text-faint">
                    Day {t.day_of_month} · {c?.name ?? "—"}
                    {t.merchant_name && t.merchant_name !== t.name ? ` · ${t.merchant_name}` : ""}
                  </p>
                </div>
                {!t.is_active && <Tag>Paused</Tag>}
                <Money minor={t.default_amount_minor} currency={t.currency_code} className="font-medium" />
              </button>
            );
          })}
        </Card>
      )}
      {editing && <RecurringDialog template={editing === "new" ? null : editing} onClose={() => setEditing(null)} />}
    </div>
  );
}

function RecurringDialog({ template, onClose }: { template: RecurringTemplate | null; onClose: () => void }) {
  const { wid, workspace, locale } = useWorkspace();
  const save = useSaveRecurring(wid);
  const remove = useDeleteRecurring(wid);
  const toast = useToast();
  const [name, setName] = useState(template?.name ?? "");
  const [merchant, setMerchant] = useState(template?.merchant_name ?? "");
  const [categoryId, setCategoryId] = useState<string | null>(template?.category_id ?? null);
  const [currency, setCurrency] = useState(template?.currency_code ?? workspace.base_currency);
  const [amount, setAmount] = useState(template ? formatMinorForInput(template.default_amount_minor, template.currency_code, locale) : "");
  const [day, setDay] = useState(String(template?.day_of_month ?? 1));
  const [note, setNote] = useState(template?.note ?? "");
  const [active, setActive] = useState(template?.is_active ?? true);
  const [tried, setTried] = useState(false);
  let minor: number | null = null;
  try {
    minor = parseUserAmount(amount, currency, locale);
  } catch {
    minor = null;
  }
  const dayN = Number(day);
  const dayOk = Number.isInteger(dayN) && dayN >= 1 && dayN <= 31;
  const ok = name.trim() && categoryId && minor !== null && dayOk;
  const fail = (e: unknown) => toast.show(errorMessage(e), { tone: "error" });
  const submit = () => {
    setTried(true);
    if (!ok) return;
    save.mutate(
      {
        ...(template ? { id: template.id } : {}),
        body: { name: name.trim(), merchant_name: merchant.trim() || name.trim(), category_id: categoryId!, default_amount_minor: minor!, currency_code: currency, day_of_month: dayN, note: note.trim() || null, is_active: active },
      },
      {
        onSuccess: () => {
          toast.show("Saved");
          onClose();
        },
        onError: fail,
      },
    );
  };
  return (
    <Dialog
      open
      onClose={onClose}
      title={template ? `Edit ${template.name}` : "New recurring bill"}
      footer={
        <>
          {template && (
            <Button
              variant="danger"
              loading={remove.isPending}
              onClick={() =>
                remove.mutate(template.id, {
                  onSuccess: () => {
                    toast.show("Deleted");
                    onClose();
                  },
                  onError: fail,
                })
              }
            >
              Delete
            </Button>
          )}
          <Button variant="primary" loading={save.isPending} onClick={submit}>
            Save
          </Button>
        </>
      }
    >
      <div className="grid gap-4 sm:grid-cols-2">
        <Field label="Name" error={tried && !name.trim() ? "Required" : undefined}>
          {(id) => <Input id={id} value={name} onChange={(e) => setName(e.target.value)} placeholder="Rent" maxLength={120} />}
        </Field>
        <Field label="Merchant / payee">{(id) => <Input id={id} value={merchant} onChange={(e) => setMerchant(e.target.value)} placeholder="Landlord GmbH" maxLength={200} />}</Field>
        <Field label="Category" error={tried && !categoryId ? "Choose a category" : undefined} className="sm:col-span-2">
          {() => <CategoryPicker value={categoryId} onChange={setCategoryId} invalid={tried && !categoryId} />}
        </Field>
        <Field label="Amount" error={tried && minor === null ? "Enter a valid amount" : undefined}>
          {(id) => <AmountInput id={id} value={amount} onChange={(e) => setAmount(e.target.value)} invalid={tried && minor === null} placeholder="0,00" />}
        </Field>
        <div className="grid grid-cols-2 gap-3">
          <Field label="Currency">
            {(id) => (
              <Select id={id} value={currency} onChange={(e) => setCurrency(e.target.value)}>
                {SUPPORTED_CURRENCIES.map((c) => (
                  <option key={c}>{c}</option>
                ))}
              </Select>
            )}
          </Field>
          <Field label="Day" error={!dayOk ? "1–31" : undefined} hint={dayOk && dayN > 28 ? "Shorter months use their last day" : undefined}>
            {(id) => <Input id={id} value={day} onChange={(e) => setDay(e.target.value)} inputMode="numeric" className="num" />}
          </Field>
        </div>
        <Field label="Note" className="sm:col-span-2">
          {(id) => <Textarea id={id} value={note} onChange={(e) => setNote(e.target.value)} rows={2} maxLength={2000} />}
        </Field>
        <label className="flex items-center justify-between text-sm sm:col-span-2">
          Active
          <Switch checked={active} onChange={setActive} label="Active" />
        </label>
      </div>
    </Dialog>
  );
}
