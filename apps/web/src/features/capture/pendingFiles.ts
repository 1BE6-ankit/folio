/**
 * Hands files picked on the dashboard's Quick Capture dock to the Capture
 * view (File objects do not survive router state on every browser).
 * Peek during render (idempotent under StrictMode), clear in an effect.
 */
let pending: File[] = [];

export function setPendingCaptureFiles(files: File[]) {
  pending = files;
}

export function peekPendingCaptureFiles(): File[] {
  return pending;
}

export function clearPendingCaptureFiles() {
  pending = [];
}
