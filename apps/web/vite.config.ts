/// <reference types="vitest/config" />
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  // VITE_* defaults live in the repo-root .env (see .env.example).
  envDir: "../..",
  server: {
    port: 5173,
    strictPort: false,
    // Same-origin API in the Tilt dev container (apiBaseUrl ""); native dev uses VITE_API_BASE_URL.
    proxy: { "/api": { target: process.env.FOLIO_API_PROXY ?? "http://localhost:8080", changeOrigin: true } },
  },
  preview: { port: 4173 },
  build: {
    sourcemap: true,
    target: "es2022",
    rolldownOptions: {
      output: {
        // Long-lived vendor chunks (cache well across app deploys).
        codeSplitting: {
          groups: [
            { name: "react", test: /node_modules[\\/](react|react-dom|scheduler)[\\/]/ },
            { name: "router", test: /node_modules[\\/]react-router[\\/]/ },
            { name: "data", test: /node_modules[\\/](@tanstack|zod)[\\/]/ },
            { name: "auth", test: /node_modules[\\/](oidc-client-ts|jwt-decode)[\\/]/ },
            { name: "motion", test: /node_modules[\\/](motion|framer-motion|motion-dom|motion-utils)[\\/]/ },
            { name: "charts", test: /node_modules[\\/](recharts|d3-[a-z-]+|victory-vendor|es-toolkit|@reduxjs|redux|immer|reselect|decimal\.js-light)[\\/]/ },
          ],
        },
      },
    },
  },
  test: {
    environment: "happy-dom",
    setupFiles: ["./test/setup.ts"],
    include: ["test/**/*.test.{ts,tsx}"],
    css: false,
  },
});
