import { isFolioApiError } from "@folio/shared/api";
import { SUPPORTED_CURRENCIES, formatMinor } from "@folio/shared/math";
import { useCreateExport, useEraseAccount, useExportJob, useUpdateMe, useUpdateWorkspace } from "@folio/shared/query";
import { Download, ExternalLink, Monitor, Moon, Sun } from "lucide-react";
import { useState, type ReactNode } from "react";

import { useAuth } from "../../app/auth";
import { useConfig } from "../../app/configContext";
import { errorMessage } from "../../app/errors";
import { bytesLabel, dateTimeLabel } from "../../app/format";
import { useTheme } from "../../app/theme";
import { useWorkspace } from "../../app/workspace";
import { Button, Card, Dialog, ErrorNote, Field, Input, PageHeader, Segmented, Select, useToast } from "../../components/ui";

/** Number formats offered (the API accepts any ll or ll-RR tag). */
const NUMBER_LOCALES = [
  { value: "en-DE", label: "English · Germany" },
  { value: "de-DE", label: "Deutsch · Deutschland" },
  { value: "de-AT", label: "Deutsch · Österreich" },
  { value: "de-CH", label: "Deutsch · Schweiz" },
  { value: "en-GB", label: "English · United Kingdom" },
  { value: "en-US", label: "English · United States" },
  { value: "fr-FR", label: "Français · France" },
  { value: "nl-NL", label: "Nederlands · Nederland" },
  { value: "it-IT", label: "Italiano · Italia" },
  { value: "es-ES", label: "Español · España" },
  { value: "pl-PL", label: "Polski · Polska" },
];

export default function Settings() {
  return (
    <div className="mx-auto max-w-3xl space-y-6">
      <PageHeader title="Settings" />
      <Appearance />
      <Profile />
      <WorkspaceSettings />
      <Privacy />
    </div>
  );
}

function Section({ title, description, children }: { title: string; description?: ReactNode; children: ReactNode }) {
  return (
    <Card className="p-5 sm:p-6">
      <h2 className="text-base font-semibold">{title}</h2>
      {description && <p className="mt-1 text-sm text-muted">{description}</p>}
      <div className="mt-5 space-y-5">{children}</div>
    </Card>
  );
}

function Appearance() {
  const { preference, setPreference } = useTheme();
  return (
    <Section title="Appearance">
      <Segmented
        label="Theme"
        value={preference}
        onChange={setPreference}
        options={[
          { value: "system", label: <><Monitor className="size-3.5" /> System</> },
          { value: "dark", label: <><Moon className="size-3.5" /> OLED Dark</> },
          { value: "light", label: <><Sun className="size-3.5" /> Light</> },
        ]}
      />
    </Section>
  );
}

function Profile() {
  const { user, workspace } = useWorkspace();
  const update = useUpdateMe();
  const toast = useToast();
  const config = useConfig();
  const [name, setName] = useState(user.display_name ?? "");
  const known = NUMBER_LOCALES.some((l) => l.value === user.locale);
  const fail = (e: unknown) => toast.show(errorMessage(e), { tone: "error" });
  return (
    <Section title="Profile" description={user.email_missing ? "Your sign-in did not share an e-mail address." : user.email}>
      <div className="grid gap-4 sm:grid-cols-[1fr_auto] sm:items-end">
        <Field label="Display name">{(id) => <Input id={id} value={name} onChange={(e) => setName(e.target.value)} maxLength={120} />}</Field>
        <Button disabled={!name.trim() || name.trim() === user.display_name} loading={update.isPending} onClick={() => update.mutate({ display_name: name.trim() }, { onSuccess: () => toast.show("Saved"), onError: fail })}>
          Save
        </Button>
      </div>
      <Field label="Number format" hint={`Amounts look like ${formatMinor(123456, workspace.base_currency, { locale: user.locale })}; type them the same way.`}>
        {(id, d) => (
          <Select id={id} aria-describedby={d} value={user.locale} onChange={(e) => update.mutate({ locale: e.target.value }, { onSuccess: () => toast.show("Number format updated"), onError: fail })}>
            {!known && <option value={user.locale}>{user.locale}</option>}
            {NUMBER_LOCALES.map((l) => (
              <option key={l.value} value={l.value}>
                {l.label} — {formatMinor(123456, workspace.base_currency, { locale: l.value })}
              </option>
            ))}
          </Select>
        )}
      </Field>
      <a href={`${config.keycloakUrl}/realms/${config.realm}/account`} target="_blank" rel="noreferrer noopener" className="inline-flex items-center gap-1.5 text-sm font-medium text-muted hover:text-fg">
        Password, sign-in methods and sessions <ExternalLink className="size-3.5" />
      </a>
    </Section>
  );
}

function WorkspaceSettings() {
  const { wid, workspace } = useWorkspace();
  const update = useUpdateWorkspace(wid);
  const toast = useToast();
  const [name, setName] = useState(workspace.name);
  const [locked, setLocked] = useState(false);
  const canEdit = workspace.role !== "member";
  return (
    <Section title="Workspace" description="Bills, categories and recurring templates belong to the workspace.">
      <div className="grid gap-4 sm:grid-cols-[1fr_auto] sm:items-end">
        <Field label="Name">{(id) => <Input id={id} value={name} onChange={(e) => setName(e.target.value)} maxLength={120} disabled={!canEdit} />}</Field>
        <Button disabled={!canEdit || !name.trim() || name.trim() === workspace.name} loading={update.isPending} onClick={() => update.mutate({ name: name.trim() }, { onSuccess: () => toast.show("Saved"), onError: (e) => toast.show(errorMessage(e), { tone: "error" }) })}>
          Save
        </Button>
      </div>
      <Field label="Base currency" hint={locked ? undefined : "Totals, the ledger and insights are reported in this currency."} error={locked ? "The base currency is fixed once the workspace has bills, so past totals keep their meaning." : undefined}>
        {(id, d) => (
          <Select
            id={id}
            aria-describedby={d}
            value={workspace.base_currency}
            disabled={!canEdit || update.isPending}
            onChange={(e) =>
              update.mutate(
                { base_currency: e.target.value },
                {
                  onSuccess: () => toast.show("Base currency updated"),
                  onError: (err) => (isFolioApiError(err) && err.code === "base_currency_locked" ? setLocked(true) : toast.show(errorMessage(err), { tone: "error" })),
                },
              )
            }
          >
            {SUPPORTED_CURRENCIES.map((c) => (
              <option key={c}>{c}</option>
            ))}
          </Select>
        )}
      </Field>
    </Section>
  );
}

function Privacy() {
  const { wid, locale } = useWorkspace();
  const createExport = useCreateExport(wid);
  const [jobId, setJobId] = useState<string | undefined>();
  const job = useExportJob(wid, jobId);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const toast = useToast();
  const status = job.data?.status;
  return (
    <Section title="Privacy & data" description="Your data, your call (GDPR Art. 15, 17 & 20).">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <p className="text-sm font-medium">Export everything</p>
          <p className="text-[13px] text-muted">A ZIP with all bills (JSON + CSV), categories, mappings and receipt images.</p>
        </div>
        <Button
          icon={<Download className="size-4" />}
          loading={createExport.isPending || status === "pending" || status === "processing"}
          onClick={() => createExport.mutate(undefined, { onSuccess: (j) => setJobId(j.id), onError: (e) => toast.show(errorMessage(e), { tone: "error" }) })}
        >
          {status === "pending" || status === "processing" ? "Preparing…" : "Request export"}
        </Button>
      </div>
      {job.data?.status === "completed" && job.data.download_url && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl bg-positive/10 p-3 text-sm">
          <span>
            Ready{job.data.size_bytes ? ` · ${bytesLabel(job.data.size_bytes)}` : ""}
            {job.data.expires_at && <span className="text-muted"> · available until {dateTimeLabel(job.data.expires_at, locale)}</span>}
          </span>
          <button
            type="button"
            className="inline-flex items-center gap-1.5 font-semibold text-positive"
            onClick={async () => {
              // The signed link itself lives only minutes: always fetch a fresh one.
              const fresh = await job.refetch();
              if (fresh.data?.download_url) window.location.assign(fresh.data.download_url);
              else toast.show(fresh.error ? errorMessage(fresh.error) : "This export has expired. Request a new one.", { tone: "error" });
            }}
          >
            <Download className="size-4" /> Download ZIP
          </button>
        </div>
      )}
      {job.data?.status === "failed" && <ErrorNote error={job.data.error_message ?? "The export failed."} />}
      <div className="flex flex-wrap items-center justify-between gap-4 border-t border-hairline pt-5">
        <div>
          <p className="text-sm font-medium text-negative">Delete account</p>
          <p className="text-[13px] text-muted">Erases your workspaces, bills, receipts and sign-in. This cannot be undone.</p>
        </div>
        <Button variant="danger" onClick={() => setConfirmOpen(true)}>
          Delete account…
        </Button>
      </div>
      <DeleteAccountDialog open={confirmOpen} onClose={() => setConfirmOpen(false)} />
    </Section>
  );
}

function DeleteAccountDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const erase = useEraseAccount();
  const { forget } = useAuth();
  const [text, setText] = useState("");
  const [error, setError] = useState<string | null>(null);
  const ok = text.trim() === "DELETE";
  return (
    <Dialog
      open={open}
      onClose={onClose}
      title="Delete your account?"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button
            variant="danger"
            disabled={!ok}
            loading={erase.isPending}
            onClick={() =>
              erase.mutate(undefined, {
                onSuccess: async () => {
                  await forget();
                  window.location.assign("/");
                },
                onError: (e) => setError(errorMessage(e)),
              })
            }
          >
            Delete forever
          </Button>
        </>
      }
    >
      <div className="space-y-4 text-sm">
        <p className="text-muted">All workspaces you own, every bill, receipt image, category and export will be permanently erased, and your Folio sign-in removed. Download an export first if you want a copy.</p>
        <Field label="Type DELETE to confirm">{(id) => <Input id={id} value={text} onChange={(e) => setText(e.target.value)} autoComplete="off" data-autofocus />}</Field>
        {error && <ErrorNote error={error} />}
      </div>
    </Dialog>
  );
}
