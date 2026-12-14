// `vite build` that fails when the build prints any warning (zero-warning gate).
import { spawnSync } from "node:child_process";

const r = spawnSync("npx", ["vite", "build"], { encoding: "utf8", shell: false });
const out = `${r.stdout ?? ""}${r.stderr ?? ""}`;
process.stdout.write(out);
if (r.status !== 0) process.exit(r.status ?? 1);
const warnings = out.split("\n").filter((l) => /warn|\(!\)/i.test(l));
if (warnings.length > 0) {
  console.error(`\nbuild-strict: ${warnings.length} warning line(s) — failing the build:\n${warnings.join("\n")}`);
  process.exit(1);
}
