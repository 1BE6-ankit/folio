import clsx from "clsx";
import { CheckCircle2, CircleAlert } from "lucide-react";
import { useCallback, useMemo, useRef, useState, type ReactNode } from "react";

import { ToastContext as Ctx, type ToastApi, type ToastTone as Tone } from "./toast-context";

interface ToastItem {
  id: number;
  tone: Tone;
  message: string;
  action?: { label: string; run: () => void } | undefined;
}

export function ToastProvider({ children }: { children: ReactNode }) {
  const [items, setItems] = useState<ToastItem[]>([]);
  const seq = useRef(0);
  const show = useCallback<ToastApi["show"]>((message, o) => {
    const id = ++seq.current;
    setItems((xs) => [...xs.slice(-2), { id, message, tone: o?.tone ?? "success", action: o?.action }]);
    window.setTimeout(() => setItems((xs) => xs.filter((x) => x.id !== id)), o?.tone === "error" ? 7000 : 3500);
  }, []);
  const api = useMemo(() => ({ show }), [show]);
  return (
    <Ctx.Provider value={api}>
      {children}
      <div aria-live="polite" className="pointer-events-none fixed inset-x-0 bottom-24 z-[60] flex flex-col items-center gap-2 px-4 lg:bottom-6">
        {items.map((t) => (
          <div
            key={t.id}
            role={t.tone === "error" ? "alert" : "status"}
            className={clsx("pointer-events-auto flex max-w-md items-center gap-3 rounded-2xl border border-hairline bg-surface px-4 py-3 text-sm shadow-2xl shadow-black/40")}
          >
            {t.tone === "error" ? <CircleAlert className="size-4 shrink-0 text-negative" /> : <CheckCircle2 className="size-4 shrink-0 text-positive" />}
            <span>{t.message}</span>
            {t.action && (
              <button
                className="ml-1 font-semibold text-fg underline-offset-2 hover:underline"
                onClick={() => {
                  t.action!.run();
                  setItems((xs) => xs.filter((x) => x.id !== t.id));
                }}
              >
                {t.action.label}
              </button>
            )}
          </div>
        ))}
      </div>
    </Ctx.Provider>
  );
}
