import { useAttachmentUrl } from "@folio/shared/query";
import type { Attachment } from "@folio/shared/schemas";
import { ChevronLeft, ChevronRight, ExternalLink, FileText, X } from "lucide-react";
import { useEffect, useState } from "react";
import { createPortal } from "react-dom";

import { useWorkspace } from "../../app/workspace";
import { Button, Spinner } from "../ui";

/** Signed-URL thumbnail of a stored receipt page. */
export function AttachmentThumb({ attachment, onOpen, className }: { attachment: Pick<Attachment, "id" | "content_type">; onOpen?: () => void; className?: string }) {
  const { wid } = useWorkspace();
  const url = useAttachmentUrl(wid, attachment.content_type === "application/pdf" ? undefined : attachment.id);
  return (
    <button type="button" onClick={onOpen} aria-label="Open receipt" className={className ?? "relative size-20 shrink-0 overflow-hidden rounded-xl border border-hairline bg-surface"}>
      {attachment.content_type === "application/pdf" ? (
        <span className="grid size-full place-items-center text-muted">
          <FileText className="size-6" />
        </span>
      ) : url.data ? (
        <img src={url.data.url} alt="" className="size-full object-cover" loading="lazy" />
      ) : (
        <span className="grid size-full place-items-center text-faint">
          <Spinner className="size-4" />
        </span>
      )}
    </button>
  );
}

/** Full-screen receipt viewer with keyboard navigation. */
export function Lightbox({ attachments, index, onClose }: { attachments: readonly Pick<Attachment, "id" | "content_type">[]; index: number | null; onClose: () => void }) {
  const [i, setI] = useState(index ?? 0);
  const [prevIndex, setPrevIndex] = useState(index);
  if (index !== prevIndex) {
    setPrevIndex(index);
    if (index !== null) setI(index);
  }
  const open = index !== null && attachments.length > 0;
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
      if (e.key === "ArrowRight") setI((x) => Math.min(x + 1, attachments.length - 1));
      if (e.key === "ArrowLeft") setI((x) => Math.max(x - 1, 0));
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [open, attachments.length, onClose]);
  if (!open) return null;
  const a = attachments[Math.min(i, attachments.length - 1)]!;
  return createPortal(
    <div role="dialog" aria-modal="true" aria-label="Receipt viewer" className="fixed inset-0 z-[80] flex flex-col bg-black/95">
      <div className="flex items-center justify-between p-3 text-white">
        <span className="num text-sm opacity-80">
          {i + 1} / {attachments.length}
        </span>
        <Button size="icon" variant="ghost" className="text-white hover:bg-white/10" aria-label="Close viewer" onClick={onClose} icon={<X className="size-5" />} />
      </div>
      <div className="relative flex min-h-0 flex-1 items-center justify-center px-2 pb-6">
        <LightboxImage key={a.id} attachment={a} />
        {i > 0 && (
          <Button size="icon" variant="ghost" className="absolute left-3 bg-black/40 text-white hover:bg-white/10" aria-label="Previous page" onClick={() => setI(i - 1)} icon={<ChevronLeft className="size-5" />} />
        )}
        {i < attachments.length - 1 && (
          <Button size="icon" variant="ghost" className="absolute right-3 bg-black/40 text-white hover:bg-white/10" aria-label="Next page" onClick={() => setI(i + 1)} icon={<ChevronRight className="size-5" />} />
        )}
      </div>
    </div>,
    document.body,
  );
}

function LightboxImage({ attachment }: { attachment: Pick<Attachment, "id" | "content_type"> }) {
  const { wid } = useWorkspace();
  const url = useAttachmentUrl(wid, attachment.id);
  if (!url.data) return <Spinner className="text-white" label="Loading receipt" />;
  if (attachment.content_type === "application/pdf")
    return (
      <a href={url.data.url} target="_blank" rel="noreferrer noopener" className="inline-flex items-center gap-2 rounded-full bg-white/10 px-4 py-2 text-sm text-white">
        <ExternalLink className="size-4" /> Open PDF
      </a>
    );
  return <img src={url.data.url} alt="Receipt page" className="max-h-full max-w-full rounded-lg object-contain" />;
}
