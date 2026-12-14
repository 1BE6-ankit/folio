// Generates src/styles/tokens.css from @folio/shared/tokens (single source of
// truth). test/tokens.test.ts fails if the committed file drifts.
import { writeFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { cssBlock, toCssVariables } from "../../../packages/shared/src/tokens/index.ts";

export function renderTokensCss(): string {
  return [
    "/* Generated from @folio/shared/tokens by `pnpm --filter @folio/web tokens`. Do not edit. */",
    cssBlock(':root,\n[data-theme="dark"]', toCssVariables("dark")),
    cssBlock('[data-theme="light"]', toCssVariables("light")),
    "",
  ].join("\n\n");
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const out = resolve(dirname(fileURLToPath(import.meta.url)), "../src/styles/tokens.css");
  writeFileSync(out, renderTokensCss());
  console.log(`wrote ${out}`);
}
