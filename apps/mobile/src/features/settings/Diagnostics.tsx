import { compactLabel, dateLabel, monthLabel, percentLabel } from "@folio/shared/features";
import { formatMinor } from "@folio/shared/math";
import { runParityContract, type ParityReport } from "@folio/shared/diagnostics";
import { useRouter } from "expo-router";
import { useState } from "react";
import { ScrollView, Text, View } from "react-native";

import { redirectUri } from "../../lib/auth";
import { config } from "../../lib/config";
import { scanTransportLog } from "../../lib/transports";
import { EditorScaffold } from "../editor/EditorScaffold";
import { Button, Card, Row } from "../../ui/core";

// Dev builds only: the Go-generated contract is required behind __DEV__ so
// release bundles never include it.
// A static require behind __DEV__ is what lets Metro drop the JSON from release builds.
// eslint-disable-next-line @typescript-eslint/no-require-imports
const contract: Record<string, unknown> | null = __DEV__ ? require("../../../../../contract/accounting-parity.v1.json") : null;

/** Runs the Go parity contract on THIS JS engine (Hermes on device) + Intl samples. */
export default function Diagnostics() {
  const router = useRouter();
  const [report, setReport] = useState<ParityReport | null>(null);
  const hermes = !!(globalThis as { HermesInternal?: unknown }).HermesInternal;
  return (
    <EditorScaffold title="Diagnostics" onClose={() => router.back()}>
      <ScrollView contentContainerStyle={{ padding: 16, gap: 16, paddingBottom: 64 }}>
        <Card className="p-4">
          <Text className="mb-2 text-[16px] font-semibold text-fg">Money math parity (Go ⇄ TS)</Text>
          <Row label="JS engine"><Text className="text-fg">{hermes ? "Hermes" : "other"}</Text></Row>
          {report ? (
            <>
              <Row label="Cases passed"><Text testID="parity-result" className={report.failures.length ? "font-semibold text-negative" : "font-semibold text-positive"}>{report.passed} / {report.total}</Text></Row>
              <Row label="Time"><Text className="text-fg">{report.millis} ms</Text></Row>
              {report.failures.slice(0, 10).map((f, i) => (
                <Text key={i} className="mt-1 text-[12px] text-negative">{f.section} · {f.name}: {f.detail}</Text>
              ))}
            </>
          ) : null}
          <Button className="mt-3" variant="primary" title="Run parity contract" disabled={!contract} onPress={() => contract && setReport(runParityContract(contract))} />
        </Card>
        <Card className="p-4">
          <Text className="mb-2 text-[16px] font-semibold text-fg">Intl on this engine</Text>
          <Row label="monthLabel de-DE"><Text className="text-fg">{monthLabel("2026-12", "de-DE")}</Text></Row>
          <Row label="dateLabel en-DE"><Text className="text-fg">{dateLabel("2026-12-03", "en-DE")}</Text></Row>
          <Row label="percent de-DE"><Text className="text-fg">{percentLabel(1.6, "de-DE", true)}</Text></Row>
          <Row label="compact en-DE"><Text className="text-fg">{compactLabel(1400, "en-DE")}</Text></Row>
          <Row label="money en-DE"><Text className="text-fg">{formatMinor(123456, "EUR", { locale: "en-DE" })}</Text></Row>
        </Card>
        <Card className="p-4">
          <Text className="mb-2 text-[16px] font-semibold text-fg">Connection</Text>
          <Row label="API"><Text className="text-fg">{config.apiBaseUrl}</Text></Row>
          <Row label="Keycloak"><Text className="text-fg">{config.keycloakUrl}</Text></Row>
          <View className="py-1"><Text className="text-[14px] text-muted">Redirect URI</Text><Text className="text-[12px] text-fg">{redirectUri()}</Text></View>
          <Row label="Last scan stream"><Text testID="scan-transport" className="text-fg">{scanTransportLog.last ?? "none yet (polling or no scan)"}</Text></Row>
        </Card>
      </ScrollView>
    </EditorScaffold>
  );
}
