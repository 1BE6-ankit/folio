// NativeWind 4 runs on Tailwind CSS 3. Colors come from CSS variables that
// src/theme sets at the root with nativewind's vars() (OLED dark / light),
// generated from @folio/shared/tokens — the same source as apps/web.
const c = (name) => `rgb(var(--folio-${name}) / <alpha-value>)`;

/** @type {import('tailwindcss').Config} */
module.exports = {
  content: ["./app/**/*.{ts,tsx}", "./src/**/*.{ts,tsx}"],
  presets: [require("nativewind/preset")],
  theme: {
    extend: {
      colors: {
        bg: c("bg"),
        card: c("card"),
        surface: c("surface"),
        fg: c("text"),
        muted: c("text-secondary"),
        faint: c("text-tertiary"),
        accent: c("accent"),
        positive: c("positive"),
        negative: c("negative"),
        warning: c("warning"),
        hairline: "var(--folio-hairline)",
        overlay: "var(--folio-overlay)",
      },
      borderRadius: { card: "14px" },
    },
  },
  plugins: [
    // Explicit one-sided hairline dividers (all other widths forced to 0).
    ({ addUtilities }) =>
      addUtilities({
        ".line-t": { borderTopWidth: "1px", borderRightWidth: "0px", borderBottomWidth: "0px", borderLeftWidth: "0px", borderTopColor: "var(--folio-hairline)" },
        ".line-b": { borderBottomWidth: "1px", borderTopWidth: "0px", borderRightWidth: "0px", borderLeftWidth: "0px", borderBottomColor: "var(--folio-hairline)" },
      }),
  ],
};
