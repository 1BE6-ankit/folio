import { editorFromScan, emptyEditor, errorMessage } from "@folio/shared/features";
import { todayLocal } from "@folio/shared/math";
import { useCreateScan, useScanJob, useUploadAttachments } from "@folio/shared/query";
import type { Attachment, ScanResult } from "@folio/shared/schemas";
import { useFocusEffect, useLocalSearchParams, useRouter } from "expo-router";
import { Camera, Check, FileText, FileUp, Keyboard, RotateCcw, ScanLine, X } from "lucide-react-native";
import { useCallback, useEffect, useRef, useState } from "react";
import { Image, Pressable, Text, View } from "react-native";

import { asUploadFile, toUploadable, type PickedFile } from "../../lib/files";
import { haptic } from "../../lib/haptics";
import { useTheme } from "../../lib/theme";
import { mobileScanTransports } from "../../lib/transports";
import { useWorkspace } from "../../lib/workspace";
import { Button, Card, ErrorNote, PageHeader } from "../../ui/core";
import { Screen } from "../../ui/Screen";
import { captureHandoff } from "./handoff";
import { pickDocuments, pickFromLibrary } from "./pickers";

type Stage = { kind: "pick" } | { kind: "scanning"; scanId: string; attachments: Attachment[] };

export default function Capture() {
  const { wid, workspace, locale } = useWorkspace();
  const { colors } = useTheme();
  const router = useRouter();
  const params = useLocalSearchParams<{ autoscan?: string }>();
  const [files, setFiles] = useState<PickedFile[]>([]);
  const [stage, setStage] = useState<Stage>({ kind: "pick" });
  const [error, setError] = useState<string | null>(null);
  const [preparing, setPreparing] = useState(false);
  const upload = useUploadAttachments(wid);
  const createScan = useCreateScan(wid);
  const opts = { baseCurrency: workspace.base_currency, locale, today: todayLocal() };
  const autoscan = useRef(false);

  // Pages from the camera / pickers arrive through the hand-over queue.
  useFocusEffect(
    useCallback(() => {
      const shots = captureHandoff.takeShots();
      if (shots.length > 0) setFiles((f) => [...f, ...shots].slice(0, 20));
      if (params.autoscan === "1" && shots.length > 0) autoscan.current = true;
      if (params.autoscan) router.setParams({ autoscan: undefined });
    }, [params.autoscan, router]),
  );

  const start = useCallback(
    async (scan: boolean, list: PickedFile[]) => {
      setError(null);
      if (list.length === 0) return;
      try {
        setPreparing(true);
        const prepared = await Promise.all(list.map(toUploadable)); // HEIC → JPEG, ≤ 2400 px
        const { attachments } = await upload.mutateAsync({ files: prepared.map(asUploadFile) });
        if (!scan) {
          captureHandoff.setDraft({ state: { ...emptyEditor(opts), attachmentIds: attachments.map((a) => a.id) }, attachments });
          setFiles([]);
          router.push(`/w/${wid}/bills/new`);
          return;
        }
        const job = await createScan.mutateAsync(attachments.map((a) => a.id));
        setStage({ kind: "scanning", scanId: job.id, attachments });
      } catch (e) {
        setError(errorMessage(e));
      } finally {
        setPreparing(false);
      }
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [upload, createScan, router, wid],
  );

  useEffect(() => {
    if (autoscan.current && files.length > 0 && stage.kind === "pick") {
      autoscan.current = false;
      void Promise.resolve().then(() => start(true, files));
    }
  }, [files, stage.kind, start]);

  const toEditor = (result: ScanResult | null, attachments: Attachment[]) => {
    captureHandoff.setDraft({ state: result ? editorFromScan(result, opts) : { ...emptyEditor(opts), attachmentIds: attachments.map((a) => a.id) }, attachments });
    setStage({ kind: "pick" });
    setFiles([]);
    router.push(`/w/${wid}/bills/new`);
  };

  if (stage.kind === "scanning")
    return (
      <Screen refresh={false}>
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
        {error ? <View className="mt-4"><ErrorNote error={error} /></View> : null}
      </Screen>
    );

  const busy = preparing || upload.isPending || createScan.isPending;
  return (
    <Screen refresh={false}>
      <PageHeader title="Capture" subtitle="Photograph or upload a receipt — Folio reads every line." />
      <Card className="items-center p-6">
        <View className="h-14 w-14 items-center justify-center rounded-full bg-surface">
          <ScanLine size={26} color={colors.textSecondary} />
        </View>
        <Text className="mt-3 text-center text-[15px] font-medium text-fg">Long receipt? Snap every segment in order.</Text>
        <View className="mt-5 w-full flex-row gap-2">
          <Button className="flex-1" variant="primary" title="Camera" icon={<Camera size={16} color={colors.background} />} onPress={() => router.push(`/w/${wid}/camera`)} disabled={busy} />
          <Button className="flex-1" title="Photos" icon={<FileUp size={16} color={colors.textPrimary} />} disabled={busy} onPress={() => void pickFromLibrary().then(() => setFiles((f) => [...f, ...captureHandoff.takeShots()].slice(0, 20)))} />
          <Button className="flex-1" title="PDF" icon={<FileText size={16} color={colors.textPrimary} />} disabled={busy} onPress={() => void pickDocuments().then(() => setFiles((f) => [...f, ...captureHandoff.takeShots()].slice(0, 20)))} />
        </View>
      </Card>

      {files.length > 0 ? (
        <View accessibilityLabel="Selected pages" className="mt-4 flex-row flex-wrap gap-3">
          {files.map((f, i) => (
            <View key={`${f.uri}-${i}`}>
              <View className="h-28 w-20 overflow-hidden rounded-xl border border-hairline bg-surface">
                {f.type.startsWith("image/") ? <Image source={{ uri: f.uri }} style={{ width: 80, height: 112 }} accessibilityLabel={`Page ${i + 1}`} /> : <View className="flex-1 items-center justify-center"><FileText size={22} color={colors.textSecondary} /></View>}
              </View>
              <Pressable accessibilityRole="button" accessibilityLabel={`Remove page ${i + 1}`} disabled={busy} onPress={() => setFiles(files.filter((_, j) => j !== i))} className="absolute right-1 top-1 h-6 w-6 items-center justify-center rounded-full bg-black/60">
                <X size={14} color="#fff" />
              </Pressable>
              <Text className="mt-1 text-[11px] text-faint">{i + 1}.</Text>
            </View>
          ))}
        </View>
      ) : null}

      {error ? <View className="mt-4"><ErrorNote error={error} /></View> : null}
      <Button className="mt-5" size="lg" variant="positive" title={`Scan ${files.length > 1 ? `${files.length} pages` : "receipt"}`} icon={<ScanLine size={18} color="#000" />} disabled={files.length === 0} loading={busy} onPress={() => void start(true, files)} />
      <Button className="mt-2" title="Attach without scanning" disabled={files.length === 0 || busy} onPress={() => void start(false, files)} />
      <View className="mt-8 items-center line-t pt-6">
        <Button variant="ghost" title="No receipt? Type the bill in" icon={<Keyboard size={16} color={colors.textSecondary} />} onPress={() => router.push(`/w/${wid}/bills/new`)} />
      </View>
    </Screen>
  );
}

const STEPS = ["Uploaded", "Queued", "Reading every line", "Ready to review"];

/** Live scan progress (SSE via expo/fetch → XHR → polling), with elapsed time. */
function ScanProgress({ scanId, onDone, onManual, onRetry }: { scanId: string; onDone: (r: ScanResult) => void; onManual: () => void; onRetry: () => void }) {
  const { wid } = useWorkspace();
  const { colors } = useTheme();
  const job = useScanJob(wid, scanId, { transports: mobileScanTransports });
  const [start] = useState(() => Date.now());
  const [now, setNow] = useState(start);
  const status = job.data?.status ?? "pending";
  const doneRef = useRef(onDone);
  useEffect(() => {
    doneRef.current = onDone;
  });
  useEffect(() => {
    if (status === "completed" || status === "failed") return;
    const t = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(t);
  }, [status]);
  useEffect(() => {
    if (status === "completed" && job.data?.result) {
      haptic.success();
      doneRef.current(job.data.result);
    }
    if (status === "failed") haptic.warning();
  }, [status, job.data]);
  const failed = status === "failed" || !!job.streamError || !!job.error;
  const active = status === "pending" ? 1 : status === "processing" ? 2 : 3;
  const secs = Math.floor((now - start) / 1000);
  return (
    <Card className="p-5" accessibilityLiveRegion="polite">
      {STEPS.map((label, i) => {
        const done = i < active || status === "completed";
        const current = i === active && !failed && status !== "completed";
        return (
          <View key={label} className="flex-row items-center py-2.5">
            <View className="h-7 w-7 items-center justify-center rounded-full border" style={done ? { backgroundColor: colors.positive, borderColor: colors.positive } : { borderColor: current ? colors.textPrimary : colors.hairline }}>
              {done ? <Check size={15} color="#000" strokeWidth={3} /> : <Text className="text-[12px] text-faint">{i + 1}</Text>}
            </View>
            <Text className={`ml-3 flex-1 text-[15px] ${done || current ? "font-medium text-fg" : "text-faint"}`}>{label}</Text>
            {current ? <Text className="text-[12px] text-faint" style={{ fontVariant: ["tabular-nums"] }}>{secs}s</Text> : null}
          </View>
        );
      })}
      {status === "processing" && secs > 20 ? <Text className="mt-3 text-[12px] text-faint">The vision model reads receipts line by line; long receipts can take a minute or two.</Text> : null}
      {failed ? (
        <View className="mt-4 gap-3">
          <ErrorNote error={job.data?.error_message ?? (job.streamError ? errorMessage(job.streamError) : job.error ? errorMessage(job.error) : "The scan failed.")} />
          <View className="flex-row gap-2">
            <Button title="Try again" icon={<RotateCcw size={16} color={colors.textPrimary} />} onPress={onRetry} />
            <Button variant="primary" title="Enter manually" onPress={onManual} />
          </View>
        </View>
      ) : (
        <View className="mt-3 items-end">
          <Button size="sm" variant="ghost" title="Skip — enter manually" onPress={onManual} />
        </View>
      )}
    </Card>
  );
}
