import { fetchTransport, StreamingUnsupportedError, xhrTransport, type SSETransport } from "@folio/shared/api";
import { fetch as expoFetch } from "expo/fetch";

/** Which transport actually delivered the last scan stream (shown in Diagnostics). */
export const scanTransportLog: { last: string | null } = { last: null };

function named(name: string, t: SSETransport): SSETransport {
  return async (url, headers, signal, onChunk) => {
    let first = true;
    try {
      await t(url, headers, signal, (chunk) => {
        if (first) {
          scanTransportLog.last = name;
          first = false;
        }
        onChunk(chunk);
      });
    } catch (e) {
      if (e instanceof StreamingUnsupportedError) throw e;
      throw e;
    }
  };
}

/**
 * React Native: expo/fetch streams response bodies (WinterCG fetch), so SSE
 * works natively; XHR progress events are the fallback and polling the last
 * resort (inside subscribeScan).
 */
export const mobileScanTransports: SSETransport[] = [named("expo-fetch-stream", fetchTransport(expoFetch as unknown as typeof fetch)), named("xhr", xhrTransport())];
