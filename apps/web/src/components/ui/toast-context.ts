import { createContext, useContext } from "react";

export type ToastTone = "success" | "error" | "info";

export interface ToastApi {
  show: (message: string, o?: { tone?: ToastTone; action?: { label: string; run: () => void } }) => void;
}

export const ToastContext = createContext<ToastApi>({ show: () => {} });
export const useToast = () => useContext(ToastContext);
