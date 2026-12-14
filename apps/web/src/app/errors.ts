import { isFolioApiError } from "@folio/shared/api";

/** A human sentence for any error thrown by the API client. */
export function errorMessage(e: unknown): string {
  if (isFolioApiError(e)) {
    if (e.status === 0) return "You appear to be offline. Check your connection and try again.";
    if (e.code === "category_cycle") return "A category cannot be moved inside one of its own sub-categories.";
    if (e.code === "unsupported_media_type") return "That file type is not supported. Use JPEG, PNG, WebP or PDF (on iPhone, set Camera › Formats to “Most Compatible” for JPEG).";
    if (e.status >= 500) return `Something went wrong on our side${e.requestId ? ` (ref ${e.requestId.slice(0, 8)})` : ""}. Please try again.`;
    return e.message.charAt(0).toUpperCase() + e.message.slice(1);
  }
  return e instanceof Error ? e.message : String(e);
}
