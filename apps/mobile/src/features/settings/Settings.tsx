import { isFolioApiError } from "@folio/shared/api";
import { bytesLabel, dateTimeLabel, errorMessage } from "@folio/shared/features";
import { SUPPORTED_CURRENCIES, formatMinor } from "@folio/shared/math";
import { useCreateExport, useEraseAccount, useExportJob, useUpdateMe, useUpdateWorkspace } from "@folio/shared/query";
import { useRouter } from "expo-router";
import * as WebBrowser from "expo-web-browser";
import { Download, ExternalLink, Stethoscope } from "lucide-react-native";
import { useState, type ReactNode } from "react";
import { Pressable, ScrollView, Text, View } from "react-native";

import { useAuth } from "../../lib/auth";
import { config } from "../../lib/config";
import { haptic } from "../../lib/haptics";
import { useTheme, type ThemePreference } from "../../lib/theme";
import { useWorkspace } from "../../lib/workspace";
import { EditorScaffold } from "../editor/EditorScaffold";
import { Button, Card, ErrorNote } from "../../ui/core";
import { Field, Input, Segmented } from "../../ui/fields";
import { Sheet } from "../../ui/Sheet";
import { useToast } from "../../ui/Toast";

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
  const router = useRouter();
  return (
    <EditorScaffold title="Settings" onClose={() => router.back()}>
      <ScrollView contentContainerStyle={{ padding: 16, paddingBottom: 64, gap: 16 }} keyboardShouldPersistTaps="handled">
        <Appearance />
        <Profile />
        <WorkspaceSettings />
        <Privacy />
        <Account />
      </ScrollView>
    </EditorScaffold>
  );
}

function Section({ title, description, children }: { title: string; description?: string; children: ReactNode }) {
  return (
    <Card className="p-5">
      <Text accessibilityRole="header" className="text-[16px] font-semibold text-fg">{title}</Text>
      {description ? <Text className="mt-1 text-[13px] text-muted">{description}</Text> : null}
      <View className="mt-4 gap-4">{children}</View>
    </Card>
  );
}

function Appearance() {
  const { preference, setPreference } = useTheme();
  return (
    <Section title="Appearance">
      <Segmented<ThemePreference> label="Theme" value={preference} onChange={setPreference} options={[{ value: "system", label: "System" }, { value: "dark", label: "OLED Dark" }, { value: "light", label: "Light" }]} />
    </Section>
  );
}

function Profile() {
  const { user, workspace } = useWorkspace();
  const { colors } = useTheme();
  const update = useUpdateMe();
  const toast = useToast();
  const [name, setName] = useState(user.display_name ?? "");
  const [localeOpen, setLocaleOpen] = useState(false);
  const fail = (e: unknown) => toast.show(errorMessage(e), { tone: "error" });
  const current = NUMBER_LOCALES.find((l) => l.value === user.locale)?.label ?? user.locale;
  return (
    <Section title="Profile" description={user.email_missing ? "Your sign-in did not share an e-mail address." : user.email}>
      <Field label="Display name">
        <View className="flex-row gap-2">
          <Input className="flex-1" value={name} onChangeText={setName} accessibilityLabel="Display name" maxLength={120} />
          <Button title="Save" disabled={!name.trim() || name.trim() === user.display_name} loading={update.isPending} onPress={() => update.mutate({ display_name: name.trim() }, { onSuccess: () => toast.show("Saved"), onError: fail })} />
        </View>
      </Field>
      <Field label="Number format" hint={`Amounts look like ${formatMinor(123456, workspace.base_currency, { locale: user.locale })}; type them the same way.`}>
        <Pressable accessibilityRole="button" accessibilityLabel={`Number format: ${current}`} onPress={() => setLocaleOpen(true)} className="h-11 justify-center rounded-xl border border-hairline bg-surface px-3">
          <Text className="text-[15px] text-fg">{current} — {formatMinor(123456, workspace.base_currency, { locale: user.locale })}</Text>
        </Pressable>
      </Field>
      <Pressable accessibilityRole="link" accessibilityLabel="Password, sign-in methods and sessions" onPress={() => void WebBrowser.openBrowserAsync(`${config.keycloakUrl}/realms/${config.realm}/account`)} className="flex-row items-center">
        <Text className="mr-1.5 text-[14px] font-medium text-muted">Password, sign-in methods and sessions</Text>
        <ExternalLink size={14} color={colors.textSecondary} />
      </Pressable>
      <Sheet open={localeOpen} onClose={() => setLocaleOpen(false)} title="Number format">
        {NUMBER_LOCALES.map((l) => (
          <Pressable key={l.value} accessibilityRole="radio" accessibilityLabel={l.label} accessibilityState={{ checked: l.value === user.locale }} onPress={() => update.mutate({ locale: l.value }, { onSuccess: () => (haptic.success(), toast.show("Number format updated"), setLocaleOpen(false)), onError: fail })} className="flex-row items-center justify-between line-b py-3">
            <Text className={`text-[15px] ${l.value === user.locale ? "font-semibold text-fg" : "text-fg"}`}>{l.label}</Text>
            <Text className="text-[14px] text-muted" style={{ fontVariant: ["tabular-nums"] }}>{formatMinor(123456, workspace.base_currency, { locale: l.value })}</Text>
          </Pressable>
        ))}
      </Sheet>
    </Section>
  );
}

function WorkspaceSwitcher() {
  const { wid, workspaces } = useWorkspace();
  const router = useRouter();
  if (workspaces.length < 2) return null;
  return (
    <Field label="Switch workspace">
      <View className="flex-row flex-wrap gap-2">
        {workspaces.map((w) => (
          <Pressable key={w.id} accessibilityRole="radio" accessibilityLabel={w.name} accessibilityState={{ checked: w.id === wid }} onPress={() => w.id !== wid && router.replace(`/w/${w.id}`)} className={`h-9 justify-center rounded-full px-3.5 ${w.id === wid ? "bg-fg" : "bg-surface"}`}>
            <Text className={w.id === wid ? "text-[13px] font-semibold text-bg" : "text-[13px] text-fg"}>{w.name}</Text>
          </Pressable>
        ))}
      </View>
    </Field>
  );
}

function WorkspaceSettings() {
  const { wid, workspace } = useWorkspace();
  const { colors } = useTheme();
  const update = useUpdateWorkspace(wid);
  const toast = useToast();
  const [name, setName] = useState(workspace.name);
  const [locked, setLocked] = useState(false);
  const canEdit = workspace.role !== "member";
  return (
    <Section title="Workspace" description="Bills, categories and recurring templates belong to the workspace.">
      <WorkspaceSwitcher />
      <Field label="Name">
        <View className="flex-row gap-2">
          <Input className="flex-1" value={name} onChangeText={setName} accessibilityLabel="Workspace name" editable={canEdit} maxLength={120} />
          <Button title="Save" disabled={!canEdit || !name.trim() || name.trim() === workspace.name} loading={update.isPending} onPress={() => update.mutate({ name: name.trim() }, { onSuccess: () => toast.show("Saved"), onError: (e) => toast.show(errorMessage(e), { tone: "error" }) })} />
        </View>
      </Field>
      <Field label="Base currency" error={locked ? "The base currency is fixed once the workspace has bills, so past totals keep their meaning." : undefined} hint={locked ? undefined : "Totals, the ledger and insights are reported in this currency."}>
        <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={{ gap: 6 }}>
          {[workspace.base_currency, ...SUPPORTED_CURRENCIES.filter((c) => c !== workspace.base_currency)].slice(0, 30).map((c) => (
            <Pressable
              key={c}
              accessibilityRole="radio"
              accessibilityLabel={c}
              accessibilityState={{ checked: c === workspace.base_currency }}
              disabled={!canEdit || update.isPending}
              onPress={() => c !== workspace.base_currency && update.mutate({ base_currency: c }, { onSuccess: () => toast.show("Base currency updated"), onError: (e) => (isFolioApiError(e) && e.code === "base_currency_locked" ? setLocked(true) : toast.show(errorMessage(e), { tone: "error" })) })}
              className={`h-9 w-14 items-center justify-center rounded-lg ${c === workspace.base_currency ? "bg-fg" : "bg-surface"}`}
            >
              <Text style={{ color: c === workspace.base_currency ? colors.background : colors.textPrimary, fontSize: 13 }}>{c}</Text>
            </Pressable>
          ))}
        </ScrollView>
      </Field>
    </Section>
  );
}

function Privacy() {
  const { wid, locale } = useWorkspace();
  const { colors } = useTheme();
  const createExport = useCreateExport(wid);
  const [jobId, setJobId] = useState<string | undefined>();
  const job = useExportJob(wid, jobId);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const toast = useToast();
  const status = job.data?.status;
  return (
    <Section title="Privacy & data" description="Your data, your call (GDPR Art. 15, 17 & 20).">
      <View>
        <Text className="text-[15px] font-medium text-fg">Export everything</Text>
        <Text className="mt-0.5 text-[13px] text-muted">A ZIP with all bills (JSON + CSV), categories, mappings and receipt images.</Text>
        <Button className="mt-3" title={status === "pending" || status === "processing" ? "Preparing…" : "Request export"} icon={<Download size={15} color={colors.textPrimary} />} loading={createExport.isPending || status === "pending" || status === "processing"} onPress={() => createExport.mutate(undefined, { onSuccess: (j) => setJobId(j.id), onError: (e) => toast.show(errorMessage(e), { tone: "error" }) })} />
      </View>
      {status === "completed" && job.data?.download_url ? (
        <View className="rounded-xl bg-positive/10 p-3">
          <Text className="text-[13px] text-fg">
            Ready{job.data.size_bytes ? ` · ${bytesLabel(job.data.size_bytes)}` : ""}
            {job.data.expires_at ? ` · available until ${dateTimeLabel(job.data.expires_at, locale)}` : ""}
          </Text>
          <Button
            className="mt-2 self-start"
            size="sm"
            variant="positive"
            title="Download ZIP"
            icon={<Download size={14} color="#000" />}
            onPress={async () => {
              // Signed links live minutes: always fetch a fresh one.
              const fresh = await job.refetch();
              if (fresh.data?.download_url) await WebBrowser.openBrowserAsync(fresh.data.download_url);
              else toast.show(fresh.error ? errorMessage(fresh.error) : "This export has expired. Request a new one.", { tone: "error" });
            }}
          />
        </View>
      ) : null}
      {status === "failed" ? <ErrorNote error={job.data?.error_message ?? "The export failed."} /> : null}
      <View className="line-t pt-4">
        <Text className="text-[15px] font-medium text-negative">Delete account</Text>
        <Text className="mt-0.5 text-[13px] text-muted">Erases your workspaces, bills, receipts and sign-in. This cannot be undone.</Text>
        <Button className="mt-3 self-start" variant="danger" title="Delete account…" onPress={() => setConfirmOpen(true)} />
      </View>
      <DeleteAccountSheet open={confirmOpen} onClose={() => setConfirmOpen(false)} />
    </Section>
  );
}

function DeleteAccountSheet({ open, onClose }: { open: boolean; onClose: () => void }) {
  const erase = useEraseAccount();
  const { forget } = useAuth();
  const router = useRouter();
  const [text, setText] = useState("");
  const [error, setError] = useState<string | null>(null);
  return (
    <Sheet
      open={open}
      onClose={onClose}
      title="Delete your account?"
      footer={
        <>
          <Button variant="ghost" title="Cancel" onPress={onClose} />
          <Button
            variant="danger"
            title="Delete forever"
            disabled={text.trim() !== "DELETE"}
            loading={erase.isPending}
            onPress={() =>
              erase.mutate(undefined, {
                onSuccess: async () => {
                  await forget();
                  router.replace("/sign-in");
                },
                onError: (e) => setError(errorMessage(e)),
              })
            }
          />
        </>
      }
    >
      <View className="gap-4">
        <Text className="text-[14px] text-muted">All workspaces you own, every bill, receipt image, category and export will be permanently erased, and your Folio sign-in removed. Download an export first if you want a copy.</Text>
        <Field label="Type DELETE to confirm">
          <Input value={text} onChangeText={setText} accessibilityLabel="Type DELETE to confirm" autoCapitalize="characters" autoCorrect={false} />
        </Field>
        {error ? <ErrorNote error={error} /> : null}
      </View>
    </Sheet>
  );
}

function Account() {
  const { signOut } = useAuth();
  const { wid } = useWorkspace();
  const { colors } = useTheme();
  const router = useRouter();
  return (
    <Section title="Account">
      <Button title="Sign out" onPress={() => void signOut()} />
      {__DEV__ ? <Button variant="ghost" title="Diagnostics" icon={<Stethoscope size={15} color={colors.textSecondary} />} onPress={() => router.push(`/w/${wid}/diagnostics`)} /> : null}
    </Section>
  );
}
