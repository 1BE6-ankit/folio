import { editorFromScan, emptyEditor, type EditorState } from "@folio/shared/features";
import { todayLocal } from "@folio/shared/math";
import { useCreateScan, useScanJob, useUploadAttachments } from "@folio/shared/query";
import type { Attachment, ScanResult } from "@folio/shared/schemas";
import clsx from "clsx";
import { Camera, Check, FileText, FileUp, Keyboard, RotateCcw, ScanLine, X } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { useNavigate, useSearchParams } from "react-router";

import { errorMessage } from "../../app/errors";
import { bytesLabel } from "../../app/format";
import { useWorkspace } from "../../app/workspace";
import { Button, Card, ErrorNote, PageHeader } from "../../components/ui";
import { BillEditor } from "./BillEditor";
import { clearPendingCaptureFiles, peekPendingCaptureFiles } from "./pendingFiles";

type Stage =
  | { kind: "pick" }
  | { kind: "scanning"; scanId: string; attachments: Attachment[] }
  | { kind: "editing"; state: EditorState; attachments: Attachment[]; key: number };

const ACCEPT = "image/jpeg,image/png,image/webp,application/pdf,image/heic,image/heif";

export default function Capture() {
  const { wid, workspace, locale } = useWorkspace();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const opts = { baseCurrency: workspace.base_currency, locale, today: todayLocal() };
  const [files, setFiles] = useState<File[]>(peekPendingCaptureFiles);
  const [stage, setStage] = useState<Stage>(() =>
    params.get("mode") === "manual" ? { kind: "editing", state: emptyEditor(opts), attachments: [], key: 1 } : { kind: "pick" },
  );
  const upload = useUploadAttachments(wid);
  const createScan = useCreateScan(wid);
  const [error, setError] = useState<string | null>(null);
  const autoStarted = useRef(false);

  async function start(scan: boolean, list = files) {
    setError(null);
    if (list.length === 0) return;
    try {
      const { attachments } = await upload.mutateAsync({ files: list });
      if (!scan) {
        setStage({ kind: "editing", state: { ...emptyEditor(opts), attachmentIds: attachments.map((a) => a.id) }, attachments, key: Date.now() });
        return;
      }
      const job = await createScan.mutateAsync(attachments.map((a) => a.id));
      setStage({ kind: "scanning", scanId: job.id, attachments });
    } catch (e) {
      setError(errorMessage(e));
    }
  }

  // Files handed over from the dashboard's camera / upload buttons start scanning at once.
  useEffect(() => {
    if (autoStarted.current) return;
    autoStarted.current = true;
    const handed = peekPendingCaptureFiles();
    clearPendingCaptureFiles();
    // The hand-over store is external; kick off the upload after this commit.
    if (handed.length > 0) void Promise.resolve().then(() => start(true, handed));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const toEditor = (result: ScanResult | null, attachments: Attachment[]) =>
    setStage({
      kind: "editing",
      state: result ? editorFromScan(result, opts) : { ...emptyEditor(opts), attachmentIds: attachments.map((a) => a.id) },
      attachments,
      key: Date.now(),
    });

  if (stage.kind === "editing")
    return (
      <div>
        <PageHeader title={stage.state.scan ? "Check the scan" : "New bill"} subtitle={stage.state.scan ? "Everything is editable. Categories you pick are remembered for next time." : "Type in a bill; add items to split it across categories."} />
        <BillEditor key={stage.key} initial={stage.state} attachments={stage.attachments} onSaved={(b) => navigate(`/w/${wid}/ledger?month=${b.accounting_month}`)} onCancel={() => navigate(-1)} />
      </div>
    );

  if (stage.kind === "scanning")
    return (
      <div>
        <PageHeader title="Reading your receipt" />
        <ScanProgress
          scanId={stage.scanId}
          onDone={(r) => toEditor(r, stage.attachments)}
          onManual={() => toEditor(null, stage.attachments)}
          onRetry={async () => {
            try {
              const job = await createScan.mutateAsync(stage.attachments.map((a) => a.id));
              setStage({ ...stage, scanId: job.id });
            } catch (e) {
              setError(errorMessage(e));
            }
          }}
        />
        {error && <div className="mt-4"><ErrorNote error={error} /></div>}
      </div>
    );

  const busy = upload.isPending || createScan.isPending;
  return (
    <div className="mx-auto max-w-2xl">
      <PageHeader title="Capture" subtitle="Photograph or upload a receipt — Folio reads every line for you." />
      <FilePicker files={files} onChange={setFiles} disabled={busy} />
      {error && <div className="mt-4"><ErrorNote error={error} /></div>}
      <div className="mt-5 flex flex-col gap-2 sm:flex-row">
        <Button variant="positive" size="lg" className="flex-1 justify-center" disabled={files.length === 0} loading={busy} icon={<ScanLine className="size-5" />} onClick={() => void start(true)}>
          Scan {files.length > 1 ? `${files.length} pages` : "receipt"}
        </Button>
        <Button size="lg" className="justify-center" disabled={files.length === 0 || busy} onClick={() => void start(false)}>
          Attach without scanning
        </Button>
      </div>
      <div className="mt-8 border-t border-hairline pt-6 text-center">
        <Button variant="ghost" icon={<Keyboard className="size-4" />} onClick={() => setStage({ kind: "editing", state: emptyEditor(opts), attachments: [], key: Date.now() })}>
          No receipt? Type the bill in
        </Button>
      </div>
    </div>
  );
}

function FilePicker({ files, onChange, disabled }: { files: File[]; onChange: (f: File[]) => void; disabled: boolean }) {
  const camera = useRef<HTMLInputElement>(null);
  const picker = useRef<HTMLInputElement>(null);
  const [drag, setDrag] = useState(false);
  const urls = files.map(previewUrl);
  const add = (list: FileList | null) => list && onChange([...files, ...Array.from(list)].slice(0, 20));
  return (
    <div>
      <div
        onDragOver={(e) => {
          e.preventDefault();
          setDrag(true);
        }}
        onDragLeave={() => setDrag(false)}
        onDrop={(e) => {
          e.preventDefault();
          setDrag(false);
          add(e.dataTransfer.files);
        }}
        className={clsx("rounded-3xl border-2 border-dashed p-8 text-center transition-colors", drag ? "border-positive bg-positive/5" : "border-hairline")}
      >
        <div className="mx-auto grid size-14 place-items-center rounded-full bg-surface text-muted">
          <FileUp className="size-6" />
        </div>
        <p className="mt-4 font-medium">Drop receipt photos or PDFs here</p>
        <p className="mt-1 text-sm text-muted">Multi-page receipts: add every page in order. JPEG, PNG, WebP or PDF.</p>
        <div className="mt-5 flex flex-wrap justify-center gap-2">
          <Button variant="primary" icon={<Camera className="size-4" />} onClick={() => camera.current?.click()} disabled={disabled}>
            Take photo
          </Button>
          <Button icon={<FileUp className="size-4" />} onClick={() => picker.current?.click()} disabled={disabled}>
            Choose files
          </Button>
        </div>
        <input ref={camera} type="file" accept="image/*" capture="environment" multiple hidden onChange={(e) => add(e.target.files)} />
        <input ref={picker} type="file" accept={ACCEPT} multiple hidden onChange={(e) => add(e.target.files)} data-testid="capture-files" />
      </div>
      {files.length > 0 && (
        <ol className="mt-4 grid grid-cols-3 gap-3 sm:grid-cols-4" aria-label="Selected pages">
          {files.map((f, i) => (
            <li key={`${f.name}-${i}`} className="relative">
              <div className="aspect-[3/4] overflow-hidden rounded-xl border border-hairline bg-surface">
                {urls[i] ? <img src={urls[i]} alt={`Page ${i + 1}`} className="size-full object-cover" /> : <div className="grid size-full place-items-center text-muted"><FileText className="size-6" /></div>}
              </div>
              <p className="mt-1 truncate text-[11px] text-faint">
                {i + 1}. {bytesLabel(f.size)}
              </p>
              <button
                type="button"
                aria-label={`Remove page ${i + 1}`}
                disabled={disabled}
                onClick={() => {
                  releasePreview(f);
                  onChange(files.filter((_, j) => j !== i));
                }}
                className="absolute top-1.5 right-1.5 grid size-6 place-items-center rounded-full bg-black/60 text-white"
              >
                <X className="size-3.5" />
              </button>
            </li>
          ))}
        </ol>
      )}
    </div>
  );
}

// One object URL per File for the page's lifetime (StrictMode-safe), released on removal.
const previews = new WeakMap<File, string>();
function previewUrl(f: File): string {
  if (!f.type.startsWith("image/") || typeof URL.createObjectURL !== "function") return "";
  let u = previews.get(f);
  if (!u) {
    u = URL.createObjectURL(f);
    previews.set(f, u);
  }
  return u;
}
function releasePreview(f: File) {
  const u = previews.get(f);
  if (u) URL.revokeObjectURL(u);
  previews.delete(f);
}

const STEPS = [
  { key: "upload", label: "Uploaded" },
  { key: "pending", label: "Queued" },
  { key: "processing", label: "Reading every line" },
  { key: "completed", label: "Ready to review" },
] as const;

/** Live scan progress over SSE (polling fallback), with elapsed time. */
function ScanProgress({ scanId, onDone, onManual, onRetry }: { scanId: string; onDone: (r: ScanResult) => void; onManual: () => void; onRetry: () => void }) {
  const { wid } = useWorkspace();
  const job = useScanJob(wid, scanId);
  const [start] = useState(() => Date.now());
  const [now, setNow] = useState(start);
  const status = job.data?.status ?? "pending";
  const doneRef = useRef(onDone);
  useEffect(() => {
    doneRef.current = onDone;
  });
  useEffect(() => {
    if (status === "completed" || status === "failed") return;
    const t = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(t);
  }, [status]);
  useEffect(() => {
    if (status === "completed" && job.data?.result) doneRef.current(job.data.result);
  }, [status, job.data]);

  const failed = status === "failed" || !!job.streamError || !!job.error;
  const active = status === "pending" ? 1 : status === "processing" ? 2 : 3;
  const secs = Math.floor((now - start) / 1000);
  return (
    <Card className="mx-auto max-w-lg p-6" aria-live="polite">
      <ol className="space-y-4">
        {STEPS.map((s, i) => {
          const done = i < active || status === "completed";
          const current = i === active && !failed && status !== "completed";
          return (
            <li key={s.key} className="flex items-center gap-3">
              <span className={clsx("grid size-7 place-items-center rounded-full border", done ? "border-positive bg-positive text-black" : current ? "border-fg" : "border-hairline text-faint")}>
                {done ? <Check className="size-4" strokeWidth={3} /> : current ? <span className="size-3 animate-spin rounded-full border-2 border-current border-t-transparent" /> : <span className="num text-xs">{i + 1}</span>}
              </span>
              <span className={clsx("text-sm", done || current ? "font-medium" : "text-faint")}>{s.label}</span>
              {current && <span className="num ml-auto text-xs text-faint">{secs}s</span>}
            </li>
          );
        })}
      </ol>
      {status === "processing" && secs > 20 && <p className="mt-5 text-xs text-faint">The on-device vision model reads receipts line by line; long receipts can take a minute or two.</p>}
      {failed && (
        <div className="mt-6 space-y-3">
          <ErrorNote error={job.data?.error_message ?? (job.streamError ? errorMessage(job.streamError) : job.error ? errorMessage(job.error) : "The scan failed.")} />
          <div className="flex gap-2">
            <Button icon={<RotateCcw className="size-4" />} onClick={onRetry}>
              Try again
            </Button>
            <Button variant="primary" onClick={onManual}>
              Enter manually
            </Button>
          </div>
        </div>
      )}
      {!failed && (
        <div className="mt-6 text-right">
          <Button variant="ghost" size="sm" onClick={onManual}>
            Skip — enter manually
          </Button>
        </div>
      )}
    </Card>
  );
}
