# Folio

A multi-tenant expense and receipt intelligence platform. It covers web (React), iOS/Android (Expo), Go microservices, Keycloak and Kubernetes.

The product and architecture source of truth is
[`folio_prd_system_architecture_specification.md`](folio_prd_system_architecture_specification.md).

> **Status:** Phases 1–7 are done: monorepo scaffold, local k3d, Keycloak and the infra base; the
> PostgreSQL schema, migrations, sqlc layer and domain math; the full core REST API; the OCR
> microservice with the async scan pipeline; `packages/shared`, the TypeScript core; the web app
> (`apps/web`); and the iOS/Android app (`apps/mobile`). Phase 8 (end-to-end audit) is next.

## Prerequisites

| Tool | Needed for |
| --- | --- |
| Go ≥ 1.26, pnpm ≥ 10, Node ≥ 22, jq, kubectl | `make verify` (no cluster required) |
| Docker Desktop (or OrbStack/Colima) | `make verify-db`, `make up-deps`, `make cluster-up` |
| [k3d](https://k3d.io) ≥ 5.7, [Tilt](https://tilt.dev) | `make cluster-up`, `make dev` |
| [Ollama](https://ollama.com) with `qwen2.5vl:7b` | real OCR (otherwise use `make dev-mock` / `OCR_PROVIDER=mock`) |

```bash
brew install go pnpm jq kubectl k3d tilt-dev/tap/tilt
```

## Quick start

```bash
make env          # creates .env from .env.example
make verify       # gofmt/vet, Go build+tests, pnpm install, typecheck, realm + Kustomize validation
```

### Full local cluster (k3d + Tilt)

```bash
OLLAMA_HOST=0.0.0.0:11434 ollama serve   # separate terminal; pods reach it at host.k3d.internal:11434
make cluster-up
make dev          # or: make dev-mock (no Ollama)
```

| Endpoint | URL |
| --- | --- |
| Web app | http://localhost:5173 |
| Core API | http://localhost:8080 (`/healthz`, `/readyz`) |
| Keycloak | http://localhost:8180 (admin `admin` / `admin-dev-pass`) |
| MinIO S3 / console | http://localhost:9000 / http://localhost:9001 |
| PostgreSQL | `localhost:5432` (`folio` / `folio-dev-db-pass`) |
| Ingress (Traefik) | http://localhost:8088 (`/api` → API, `/` → web) |

Dev login: **`dev@folio.local` / `folio-dev-pass`**. This user exists only in the local realm.

### Standalone (no Kubernetes)

```bash
make up-deps      # Postgres + MinIO + Keycloak via Docker Compose
make run-api      # :8080
make run-ocr      # :8090   (make run-ocr-mock for offline)
make run-web      # :5173
make demo-data    # optional: a realistic demo month for dev@folio.local
make run-mobile   # Expo dev server (:8081); press i for the iOS Simulator
```

### Database (services/api)

```bash
make test-db-up     # throwaway PostgreSQL 16 on :55432 (tmpfs); make test-minio-up: MinIO on :59000
make verify-db      # all Go tests incl. required PostgreSQL + MinIO integration tests
make smoke          # after `make up-deps`: real Keycloak PKCE login -> API -> Postgres/MinIO -> OCR (mock)
make smoke-ocr-real # same, scanning with the Mac's Ollama (needs a vision model, see below)
make sqlc           # regenerate internal/db/gen after editing internal/db/queries
make migrate-up     # apply migrations to DATABASE_URL (also: migrate-down, migrate-version)
```

Run `make help` to list every target.

## Repository layout

```text
services/api   Go core API          services/ocr   Go OCR microservice
apps/web       React + Vite         apps/mobile    Expo (iOS/Android)
packages/shared  shared TS (types, schemas, math, tokens, API client)
infra/k3d      local cluster        infra/keycloak realm (dev) + prod renderer
infra/compose  standalone deps      infra/k8s      Kustomize base + overlays (local-k3d, gcp-gke)
```

## Receipt OCR (services/ocr)

- Providers via `OCR_PROVIDER`: `ollama` (default locally), `mock` (deterministic, offline/CI),
  `cloud_stub` (extension point; every scan fails with "not enabled" until implemented).
- Ollama needs a **vision** model; text-only models are refused by a capability check:
  `ollama pull qwen2.5vl:7b` (or the smaller `qwen2.5vl:3b`, then set `OLLAMA_MODEL`).
- For the k3d cluster, Ollama must listen on all interfaces: `OLLAMA_HOST=0.0.0.0:11434 ollama serve`
  (pods reach it at `host.k3d.internal:11434`).
- `GET :8090/statusz` shows whether Ollama is reachable and the model is pulled and vision-capable
  (`/healthz` stays constant-time for the liveness probe).
- PDFs are stored and exported but not scanned (vision models read images only).
- The model only transcribes; amounts are parsed into exact minor units by Go code
  (`services/ocr/internal/receipt`). The API↔OCR wire contract is pinned by
  `contract/ocr-extract.v1.json` (regenerate: `UPDATE_CONTRACT=1 go test ./internal/server` in services/ocr).
- Scan progress streams over SSE (`GET .../scans/{id}/events`) with Bearer auth: browsers must use
  fetch streaming (native `EventSource` cannot send headers).

## Shared TypeScript core (`packages/shared`)

| Import | Contents |
| --- | --- |
| `@folio/shared/math` | exact minor-unit money math (BigInt inside), live bill previews, periods, formatting |
| `@folio/shared/schemas` | Zod schemas + derived types for every API DTO and request body |
| `@folio/shared/tokens` | design tokens (OLED dark / light, umbrella palette, typography, motion) |
| `@folio/shared/api` | typed HTTP client, problem+json errors, SSE scan subscriber (fetch / XHR / polling) |
| `@folio/shared/query` | TanStack Query hooks + `FolioApiProvider` (React; peer dependency) |
| `@folio/shared/features` | platform-neutral view logic: bill editor state, ledger tree, category search, display labels |
| `@folio/shared/diagnostics` | runtime self-check of the money math against the Go parity contract (any JS engine) |

Two Go-generated contracts keep TypeScript and Go in lockstep:

- `contract/accounting-parity.v1.json`: rounding, decimals, FX, apportionment and ~400 full bill
  computations. Vitest must reproduce every result and error code.
- `contract/api/*.json`: real API responses. Zod must parse them without dropping a field.

After an intentional Go change, regenerate them and update the TS side until `make test-shared` passes:

```bash
cd services/api && UPDATE_CONTRACT=1 go test ./internal/service -run TestAccountingParityContract
make test-db-up test-minio-up && cd services/api && UPDATE_CONTRACT=1 FOLIO_TEST_DATABASE_URL='postgres://folio:folio-test@localhost:55432/folio_test?sslmode=disable' go test ./internal/api -run TestAPIContractFixtures
```

## Web app (`apps/web`)

React 19 + Vite 8 + Tailwind CSS v4, served by unprivileged nginx in production.

- **Sign-in:** Keycloak authorization code + PKCE (S256) through `oidc-client-ts`, with the
  public `folio-web` client. Tokens live in `sessionStorage` and renew with the refresh token
  (no iframe). On a 401 the app redirects to sign-in at most once every 30 s, so a misconfigured
  issuer cannot loop.
- **Local quick login:** run `make up-deps run-api run-ocr-mock run-web`, open
  http://localhost:5173 and sign in as `dev@folio.local` (password in
  `infra/keycloak/folio-realm.json`). `make demo-data` fills the current month idempotently.
- **Runtime config:** the SPA reads `/config.json` at startup (`apiBaseUrl`, `keycloakUrl`,
  `realm`, `clientId`) and falls back to the `VITE_*` variables in development. In Kubernetes it
  is the `folio-web-config` ConfigMap: same-origin on k3d (`apiBaseUrl: ""`; the ingress routes
  `/api`), and the API/auth hosts on GKE. One image serves every environment.
- **Number format:** amounts follow the profile locale's region, not only its language. The
  default `en-DE` shows `1.234,56 €` and accepts a typed `1,99`. Settings › Number format changes it
  (`PATCH /me`).
- **Routes:** `/w/:workspaceId` (Pulse), `/ledger?month=`, `/capture` (`?mode=manual`),
  `/bills/:billId`, `/analytics`, `/manage?tab=categories|modifiers|recurring`, `/settings`.
- **Shared view logic** lives in `@folio/shared/features`, for reuse by mobile: the bill editor
  reducer, preview and validation, ledger tree flattening, category path search and quick
  accumulators.
- **Gate:** `make test-web` runs typecheck, ESLint (`--max-warnings 0`), Vitest component tests and a
  strict `vite build`. Any test that logs `console.error`/`warn` fails, and so does any build
  warning. `make verify` includes it.

## Mobile app (`apps/mobile`)

Expo SDK 58 (React Native 0.88, Hermes), Expo Router, NativeWind 4 (on Tailwind CSS 3, which
NativeWind 4 requires; web stays on Tailwind 4), Reanimated 4, Gesture Handler 3. It covers the
same six views as web, built on the same `@folio/shared` logic.

- **Run it:** `make up-deps run-api run-ocr-mock`, then `make run-mobile` and press `i`. Expo Go
  for SDK 58 is installed into the simulator on first run. Sign in as `dev@folio.local`.
  - Android emulator: run `adb reverse tcp:8080 tcp:8080 && adb reverse tcp:8180 tcp:8180` so
    `localhost`, and with it the token issuer, stays the same.
- **Auth:** `expo-auth-session` with PKCE (S256) against the public `folio-mobile` client, in the
  system browser session. The `offline_access` scope keeps a device signed in (30 days idle).
  Only that refresh token is stored, in the keychain; access tokens stay in memory. It is dropped
  only when Keycloak rejects it (`invalid_grant`): being offline or Keycloak being unreachable
  keeps the session. A 401 discards only the access token, so the next call refreshes. Sign-out
  revokes the token. Google/Apple go through Keycloak (`EXPO_PUBLIC_KEYCLOAK_IDPS=google,apple`
  adds the buttons).
- **Native bits:**
  - Capture: multi-shot receipt camera (`expo-camera`), photo-library and PDF pickers
    (photos are re-encoded to JPEG because iOS HEIC is rejected), and uploads as
    `expo-file-system` `File` blobs (Expo's `fetch` does not accept `{ uri }` parts).
  - The scan streams over SSE via `expo/fetch`, falling back to XHR and then polling.
  - Interaction: swipe-to-reconcile (Ledger) and swipe-to-confirm (Home), haptics, a
    pinch-to-zoom receipt viewer, and the native date picker.
- **Numbers:** the decimal keypad types the device's separator; it is mapped to the profile's
  number format (a US iPhone with the `en-DE` profile types `1.99` → `1,99`).
- **Diagnostics** (dev builds, Settings › Diagnostics): runs the Go parity contract on the device's
  JS engine. On Hermes in the iOS Simulator: 1339/1339 cases pass. It also shows Intl output and
  which transport carried the last scan stream. Release bundles leave the contract out.
- **Gate:** `make test-mobile` runs typecheck, ESLint (0 warnings), Jest with `jest-expo` and
  Testing Library (console errors/warnings fail tests), and `expo config` plus an iOS/Android
  bundle export.

## Configuration notes

- **Token issuer vs. JWKS URL:** tokens always carry the public issuer
  (`KEYCLOAK_ISSUER_URL`, e.g. `http://localhost:8180/realms/folio`). In-cluster, the API
  fetches keys from the internal `KEYCLOAK_JWKS_URL` (`http://keycloak:8080/...`).
- **Production realm:** `infra/k8s/overlays/gcp-gke/keycloak/folio-realm.json` is generated
  from the dev realm. Regenerate it with `make realm-prod`. `make k8s-validate` fails if it drifts.
- **MinIO image:** the upstream `minio/minio` image is no longer published, so local clusters
  use `cgr.dev/chainguard/minio`.
