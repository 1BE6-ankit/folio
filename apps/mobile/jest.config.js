// jest-expo (React Native preset) for a pnpm monorepo: transform RN/Expo
// packages (nested under node_modules/.pnpm) and @folio/shared's TS sources.
const fs = require("node:fs");
const path = require("node:path");

const transformed = [
  "react-native",
  "@react-native",
  "@react-native-community",
  "expo",
  "@expo",
  "expo-[a-z-]+",
  "@expo-google-fonts",
  "react-navigation",
  "@react-navigation",
  "nativewind",
  "react-native-css-interop",
  "lucide-react-native",
  "@folio",
].join("|");

module.exports = {
  preset: "jest-expo/ios",
  setupFiles: ["./test/jest.env.js", "react-native-gesture-handler/jestSetup.js"],
  setupFilesAfterEnv: ["./test/setup.ts"],
  testMatch: ["<rootDir>/test/**/*.test.{ts,tsx}"],
  transformIgnorePatterns: [`node_modules/(?!(?:\\.pnpm/[^/]+/node_modules/)?(?:${transformed}))`],
  moduleNameMapper: {
    // One React for the app and @folio/shared (apps/web pins another patch).
    "^react$": path.join(__dirname, "node_modules/react"),
    "^react/(.*)$": path.join(__dirname, "node_modules/react/$1"),
    "^@tanstack/react-query$": path.join(__dirname, "node_modules/@tanstack/react-query"),
    // Jest picks lucide's "react-native" (ESM .mjs) export; use its CommonJS build.
    "^lucide-react-native$": path.join(fs.realpathSync(path.join(__dirname, "node_modules/lucide-react-native")), "dist/cjs/lucide-react-native.js"),
  },
  testTimeout: 15000,
};
