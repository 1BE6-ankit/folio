import * as DocumentPicker from "expo-document-picker";
import * as ImagePicker from "expo-image-picker";

import type { PickedFile } from "../../lib/files";
import { captureHandoff } from "./handoff";

/** Photos from the library (multi-select); queued for the Capture screen. */
export async function pickFromLibrary(): Promise<PickedFile[]> {
  const r = await ImagePicker.launchImageLibraryAsync({ mediaTypes: ["images"], allowsMultipleSelection: true, selectionLimit: 20, quality: 1, orderedSelection: true });
  if (r.canceled) return [];
  const files = r.assets.map((a, i) => ({ uri: a.uri, name: a.fileName ?? `photo-${i + 1}.jpg`, type: a.mimeType ?? "image/jpeg", width: a.width, height: a.height }));
  captureHandoff.addShots(files);
  return files;
}

/** PDFs (and images) from Files. */
export async function pickDocuments(): Promise<PickedFile[]> {
  const r = await DocumentPicker.getDocumentAsync({ type: ["application/pdf", "image/*"], multiple: true, copyToCacheDirectory: true });
  if (r.canceled) return [];
  const files = r.assets.map((a) => ({ uri: a.uri, name: a.name, type: a.mimeType ?? "application/pdf" }));
  captureHandoff.addShots(files);
  return files;
}
