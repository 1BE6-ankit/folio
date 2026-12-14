/**
 * @folio/shared — one implementation of Folio's client-side core for the web
 * app and the iOS/Android app:
 *   @folio/shared/math     exact minor-unit money math (Go parity-tested)
 *   @folio/shared/schemas  Zod schemas + types of every API DTO
 *   @folio/shared/tokens   design tokens
 *   @folio/shared/api      typed HTTP client + SSE scan subscriber
 *   @folio/shared/features view logic shared by web + mobile (bill editor, ledger tree, search)
 *   @folio/shared/query    TanStack Query hooks (React; import separately)
 * The root entry re-exports everything except the React-dependent hooks.
 */
export const FOLIO_SHARED_VERSION = "0.1.0" as const;

export * from "./api";
export * from "./features";
export * from "./math";
export * from "./schemas";
export * from "./tokens";
