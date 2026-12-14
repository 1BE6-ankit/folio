import type { EditorState } from "@folio/shared/features";
import type { Attachment } from "@folio/shared/schemas";

import type { PickedFile } from "../../lib/files";

/**
 * In-memory hand-overs between screens (objects that do not belong in route
 * params): camera shots → Capture, and a prepared editor draft → New bill.
 */
let shots: PickedFile[] = [];
let draft: { state: EditorState; attachments: Attachment[] } | null = null;

export const captureHandoff = {
  addShots(files: PickedFile[]) {
    shots = [...shots, ...files];
  },
  takeShots(): PickedFile[] {
    const s = shots;
    shots = [];
    return s;
  },
  setDraft(d: { state: EditorState; attachments: Attachment[] }) {
    draft = d;
  },
  peekDraft() {
    return draft;
  },
  clearDraft() {
    draft = null;
  },
};
