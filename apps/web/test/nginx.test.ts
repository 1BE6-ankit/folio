import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

import { describe, expect, it } from "vitest";

const read = (f: string) => readFileSync(resolve(__dirname, "..", f), "utf8");

describe("nginx production config", () => {
  const conf = read("nginx.conf");
  const headers = read("nginx-security-headers.conf");

  it("pins the inline theme script of index.html in the CSP", () => {
    const scripts = [...read("index.html").matchAll(/<script>([\s\S]*?)<\/script>/g)].map((m) => m[1]!);
    expect(scripts).toHaveLength(1);
    const hash = createHash("sha256").update(scripts[0]!).digest("base64");
    expect(headers).toContain(`'sha256-${hash}'`);
  });

  it("re-includes the security headers in every location that sets add_header", () => {
    const blocks = conf.split(/\n\s*location\s/).slice(1);
    for (const b of blocks) {
      const body = b.slice(0, b.indexOf("\n    }"));
      if (/add_header/.test(body)) expect(body).toContain("include /etc/nginx/snippets/security-headers.conf;");
    }
    expect(headers).toMatch(/frame-ancestors 'none'/);
  });
});
