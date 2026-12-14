/** A failed API call (problem+json from services/api, or a transport failure). */
export class FolioApiError extends Error {
  readonly status: number; // 0 for network failures
  readonly code: string; // e.g. validation_failed, not_found, network_error, invalid_response
  readonly details: Record<string, unknown> | undefined;
  readonly requestId: string | undefined;

  constructor(status: number, code: string, message: string, details?: Record<string, unknown>, requestId?: string) {
    super(message);
    this.name = "FolioApiError";
    this.status = status;
    this.code = code;
    this.details = details;
    this.requestId = requestId;
  }

  /** Index of the offending bill line, when the server reported one. */
  get itemIndex(): number | undefined {
    const v = this.details?.["item_index"];
    return typeof v === "number" ? v : undefined;
  }

  get isUnauthorized(): boolean {
    return this.status === 401;
  }

  get isNotFound(): boolean {
    return this.status === 404;
  }

  get isValidation(): boolean {
    return this.status === 422;
  }
}

export function isFolioApiError(e: unknown): e is FolioApiError {
  return e instanceof FolioApiError;
}
