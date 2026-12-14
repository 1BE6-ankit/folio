import type { UploadFile } from "@folio/shared/api";
import { File } from "expo-file-system";
import { ImageManipulator, SaveFormat } from "expo-image-manipulator";

export interface PickedFile {
  uri: string;
  name: string;
  type: string;
  width?: number | undefined;
  height?: number | undefined;
}

const MAX_EDGE = 2400;

/**
 * Photos from the iOS library are often HEIC, which the API rejects (415).
 * Every picked image is re-encoded to JPEG (and capped at 2400 px, plenty for
 * OCR) before upload; PDFs pass through untouched.
 */
export async function toUploadable(f: PickedFile): Promise<PickedFile> {
  if (f.type === "application/pdf") return f;
  const ctx = ImageManipulator.manipulate(f.uri);
  const long = Math.max(f.width ?? 0, f.height ?? 0);
  if (long > MAX_EDGE) ctx.resize((f.width ?? 0) >= (f.height ?? 0) ? { width: MAX_EDGE } : { height: MAX_EDGE });
  const img = await ctx.renderAsync();
  const out = await img.saveAsync({ format: SaveFormat.JPEG, compress: 0.85 });
  return { uri: out.uri, name: f.name.replace(/\.(heic|heif|png|webp|jpe?g)$/i, "") + ".jpg", type: "image/jpeg", width: out.width, height: out.height };
}

/**
 * Expo's global fetch (expo/fetch) builds multipart bodies from Blob-like parts
 * (anything with bytes()); React Native's legacy {uri, name, type} parts are
 * not supported, so uploads use expo-file-system File objects.
 */
export const asUploadFile = (f: PickedFile): UploadFile => new File(f.uri) as unknown as UploadFile;
