import "@testing-library/jest-dom/vitest";

import { cleanup } from "@testing-library/react";
import { afterEach, beforeEach, expect, vi } from "vitest";

// Zero-warning gate: any console.error / console.warn (act(), keys, router,
// recharts sizing…) fails the test that produced it.
let logs: string[] = [];
beforeEach(() => {
  logs = [];
  for (const kind of ["error", "warn"] as const) {
    vi.spyOn(console, kind).mockImplementation((...args: unknown[]) => {
      logs.push(`console.${kind}: ${args.map((a) => (a instanceof Error ? a.message : String(a))).join(" ")}`);
    });
  }
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  localStorage.clear();
  sessionStorage.clear();
  document.documentElement.removeAttribute("data-theme");
  expect(logs, "test logged errors/warnings").toEqual([]);
});

// The pending-files hand-over and object URLs need these in happy-dom.
if (typeof URL.createObjectURL !== "function") {
  URL.createObjectURL = () => "blob:test";
  URL.revokeObjectURL = () => {};
}
