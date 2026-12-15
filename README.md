# Folio

A multi-tenant expense and receipt intelligence platform. It covers web (React), iOS/Android (Expo), Go microservices, Keycloak and Kubernetes.

The product and architecture source of truth is
[`folio_prd_system_architecture_specification.md`](folio_prd_system_architecture_specification.md).

> **Status:** Phases 1–8 are done: monorepo scaffold, local k3d, Keycloak and the infra base; the
> PostgreSQL schema, migrations, sqlc layer and domain math; the full core REST API; the OCR
> microservice with the async scan pipeline; `packages/shared`, the TypeScript core; the web app
> (`apps/web`); the iOS/Android app (`apps/mobile`); and the end-to-end security and GDPR audit with
> the four runbooks below.

## Prerequisites

| Tool | Needed for |
| --- | --- |
| Go ≥ 1.26, pnpm ≥ 10, Node ≥ 22, jq, kubectl | `make verify` (no cluster required) |
| Docker Desktop (8 GB memory or more for the full cluster) | `make verify-db`, `make up-deps`, `make cluster-up`, `make smoke-images` |
| [k3d](https://k3d.io) ≥ 5.7, [Tilt](https://tilt.dev) (tested with k3d 5.9, Tilt 0.38) | `make cluster-up`, `make dev` |
| [Ollama](https://ollama.com) with `qwen2.5vl:7b` | real OCR (otherwise use the `mock` provider) |

```bash
brew install go pnpm jq kubectl k3d tilt
make env          # creates .env from .env.example (never overwrites)
make check-tools  # reports what is missing
```

## Runbook 1: the full cluster on macOS (k3d + Tilt + Ollama)

The local cluster runs the same Kustomize base as production. The `local-k3d` overlay adds
in-cluster PostgreSQL, MinIO and dev secrets. Tilt builds dev images, hot-reloads the Go services
(Air) and the web app (Vite), and port-forwards everything to `localhost`.

1. **Ollama (real OCR).** Pull the vision model once: `ollama pull qwen2.5vl:7b` (about 6 GB; the
   smaller `qwen2.5vl:3b` works too, set `OLLAMA_MODEL` in
   `infra/k8s/overlays/local-k3d/patches/ocr-config.yaml`). Pods call the Mac at
   `host.k3d.internal:11434`.
   - **Docker Desktop:** the Ollama menu-bar app's default setting (listening on `127.0.0.1`) is
     enough, because Docker Desktop delivers `host.k3d.internal` traffic to the Mac as local
     connections. This setup was verified.
   - **Colima / OrbStack / Rancher Desktop:** you may need Ollama on all interfaces. Run
     `launchctl setenv OLLAMA_HOST 0.0.0.0:11434` and restart the Ollama app, or quit the app and
     run `OLLAMA_HOST=0.0.0.0:11434 ollama serve`. This path was not verified here.
2. **Create the cluster:** `make cluster-up`. It creates k3d cluster `folio` (Traefik ingress on
   `:8088`) and a registry at `folio-registry.localhost:5050`. Rerunning it is safe.
3. **Start the stack:** `make dev` (this is `tilt up`). The Tilt UI is at http://localhost:10350.
   The first run builds three images and pulls Keycloak, PostgreSQL and MinIO, which takes a few
   minutes. Every service turns green when ready; to block until then:
   `tilt wait --for=condition=Ready uiresource/folio-api uiresource/folio-ocr uiresource/folio-web`.
4. **Check it:**
   ```bash
   curl -s localhost:8090/statusz   # provider, and whether Ollama is reachable with the model pulled
   curl -s localhost:8080/readyz    # API + database
   SMOKE_USE_RUNNING=1 bash scripts/e2e-smoke.sh   # PKCE login -> upload -> bill -> scan (SSE) -> GDPR erase
   ```
   Then open http://localhost:5173 and sign in as **`dev@folio.local` / `folio-dev-pass`**. This
   user exists only in the local realm.

**Offline / no Ollama (mock OCR).** The `mock` provider returns a fixed, realistic receipt.
- Start with it: `make dev-mock` (`tilt up -- --ocr-provider=mock`).
- Switch a running Tilt: `tilt args -- --ocr-provider=mock`. Tilt rolls the OCR pod;
  `curl localhost:8090/statusz` then reports `"provider":"mock"`.
- Switch back to the overlay's default (Ollama): `tilt args --clear`.

| Endpoint | URL |
| --- | --- |
| Web app (Vite dev server) | http://localhost:5173 |
| Core API | http://localhost:8080 (`/healthz`, `/readyz`) |
| OCR service | http://localhost:8090 (`/healthz`, `/statusz`) |
| Keycloak | http://localhost:8180 (admin `admin` / `admin-dev-pass`) |
| MinIO S3 / console | http://localhost:9000 / http://localhost:9001 |
| PostgreSQL | `localhost:5432` (`folio` / `folio-dev-db-pass`) |
| Ingress (Traefik) | http://localhost:8088 (`/api` → API, everything else → web) |
| Prometheus metrics | internal only: `kubectl -n folio port-forward deploy/folio-api 9090` then http://localhost:9090/metrics |

**Stop:** press Ctrl-C in Tilt, or run `make dev-down` to remove the workloads but keep the
cluster. `make cluster-down` deletes the cluster and its registry.

**Troubleshooting**
- *Pods `OOMKilled` or slow to start:* the dev containers compile Go and run Vite inside the
  cluster. Give Docker Desktop at least 8 GB (Settings › Resources).
- *Scans fail with "OCR backend unreachable":* check `curl localhost:8090/statusz`. Make sure
  `backend.reachable` and `installed` are `true`. From inside the cluster:
  `kubectl -n folio exec deploy/folio-ocr -- wget -qO- http://host.k3d.internal:11434/api/version`.
- *A 7B model on a laptop needs about 1–2 minutes per photo.* The scan screen streams progress the
  whole time; `OLLAMA_TIMEOUT` is 300 s.

## Runbook 2: running and testing each component standalone

No Kubernetes: Docker Compose runs only the stateful dependencies, and each service runs natively.

```bash
make up-deps      # PostgreSQL :5432, MinIO :9000/:9001, Keycloak :8180 (data kept in volumes)
make run-api      # services/api on :8080 (runs migrations on start); metrics on :9090
make run-ocr      # services/ocr on :8090 with OCR_PROVIDER from .env; make run-ocr-mock for offline
make run-web      # apps/web on :5173
make run-mobile   # apps/mobile Expo dev server; press i for the iOS Simulator
make demo-data    # optional: a realistic demo month for dev@folio.local
make down-deps    # stop (make purge-deps also drops the data volumes)
```

| Component | Unit/integration tests | End-to-end |
| --- | --- | --- |
| `services/api` | `make test-api`. `make verify-db` adds the required PostgreSQL and MinIO tests on throwaway containers (`:55432`, `:59000`): tenant isolation, GDPR export/erasure, EXIF stripping, signed-URL expiry, the Janitor | `make smoke` (needs `up-deps`, and `:8080`/`:8090` free) |
| `services/ocr` | `make test-ocr` | `make smoke-ocr-real` (real Ollama) |
| `packages/shared` | `make test-shared` (includes the Go parity and API contracts) | — |
| `apps/web` | `make test-web` (typecheck, ESLint 0 warnings, Vitest, strict build, nginx CSP) | sign in at :5173 |
| `apps/mobile` | `make test-mobile` (typecheck, ESLint, Jest, Expo export for iOS/Android) | iOS Simulator via `make run-mobile` |
| Production images | — | `make smoke-images`: builds all three, runs API and OCR read-only, with no capabilities and as non-root, then runs the full smoke against them |
| Kubernetes manifests | `make k8s-validate`: both overlays render, and security invariants hold (`scripts/k8s-invariants.mjs`) | Runbook 1 |

Database workflow (`services/api`):

```bash
make sqlc           # regenerate internal/db/gen after editing internal/db/queries
make sqlc-check     # fail if generated code is stale (part of make verify)
make migrate-up     # apply migrations to DATABASE_URL (also: migrate-down, migrate-version)
make test-db-up test-minio-up   # the throwaway test containers that make verify-db uses
```

The gates are `make verify` (everything that needs no Docker) and `make verify-db` (the database
and storage integration tests). Run `make help` to list every target.

Notable runtime settings (`.env.example` lists them all):

| Variable | Default | Meaning |
| --- | --- | --- |
| `METRICS_PORT` | `9090` | Prometheus `/metrics` on a separate listener, never via the public port or ingress. `0` disables it. |
| `SIGNED_URL_TTL` | `5m` | Lifetime of every receipt-image and export download URL |
| `EXPORT_TTL` | `168h` | GDPR export archives are deleted after this |
| `SCAN_RETENTION` | `720h` | Finished scan jobs (raw OCR output) are deleted after this |
| `ORPHAN_UPLOAD_AGE` | `24h` | Uploads never attached to a bill are deleted after this |
| `JANITOR_INTERVAL` | `15m` | How often those retention rules run; exports stuck for more than 45 min (orphaned by a restart) are also failed here |
| `OCR_PROVIDER` | `ollama` | `ollama`, `mock` or `cloud_stub` |

## Runbook 3: Google and Apple sign-in through Keycloak

Folio's apps only ever talk OIDC to Keycloak. Google and Apple are brokered *identity providers*
inside the `folio` realm. Both are already defined in `infra/keycloak/folio-realm.json` (Apple
as a generic OIDC provider), **imported disabled**, with `${GOOGLE_CLIENT_ID}`-style placeholders
that Keycloak fills from its environment at import.

> **Import happens once.** `--import-realm` skips a realm that already exists. On a running
> Keycloak, edit the providers in the admin console (steps below); changing `.env` or Secret Manager
> afterwards does nothing. Those values matter only for a fresh realm (first deploy). If you edit
> the realm JSON itself, run `make realm-prod`; otherwise `make k8s-validate` fails on drift.

The broker callback (the "redirect URI" both providers need) is
`<keycloak>/realms/folio/broker/<alias>/endpoint`:

| Environment | Google | Apple |
| --- | --- | --- |
| Local | `http://localhost:8180/realms/folio/broker/google/endpoint` | not possible: Apple requires HTTPS and a real domain |
| Production | `https://auth.folio.example/realms/folio/broker/google/endpoint` | `https://auth.folio.example/realms/folio/broker/apple/endpoint` |

**Google**
1. In [Google Cloud console](https://console.cloud.google.com/) › APIs & Services, set up the
   **OAuth consent screen** (External; scopes `openid`, `email`, `profile`). Add test users while
   the app is in testing mode.
2. Under **Credentials › Create credentials › OAuth client ID**, choose *Web application*.
   Add the redirect URI(s) from the table, then copy the client ID and secret.
3. In the Keycloak admin console (local: http://localhost:8180/admin, realm `folio`), go to
   **Identity providers › google**. Paste the client ID and secret, switch **Enabled** on, and save.
   For a *fresh* production realm, store them instead as `keycloak-google-client-id` and
   `keycloak-google-client-secret` in Secret Manager (Runbook 4), then enable the provider in the
   console.

**Apple** (needs a paid Apple Developer account)
1. In [Certificates, IDs & Profiles](https://developer.apple.com/account/resources/), go to
   **Identifiers**. Enable *Sign in with Apple* on your app's App ID. Then create a
   **Services ID** (for example `com.example.folio.signin`); this is the OAuth client ID. Configure
   it with domain `auth.folio.example` and return URL
   `https://auth.folio.example/realms/folio/broker/apple/endpoint`.
2. Under **Keys**, create a key with *Sign in with Apple* and download the `.p8` file (Apple offers
   it only once). Note its Key ID and your Team ID.
3. Generate the client secret. It is an ES256 JWT that Apple accepts for at most 6 months, so set a
   reminder to renew it:
   ```bash
   APPLE_TEAM_ID=ABCDE12345 APPLE_KEY_ID=XYZ987ABCD APPLE_SERVICES_ID=com.example.folio.signin \
     node scripts/apple-client-secret.mjs ~/Downloads/AuthKey_XYZ987ABCD.p8
   ```
4. In Keycloak, go to **Identity providers › apple**. Set the Services ID as client ID and the JWT
   as client secret, switch **Enabled** on, and save. Renew means repeating steps 3–4.

The Apple provider requests scope `openid` only. Apple then returns a stable `sub` but may not
return an email, in which case Keycloak asks for one at first sign-in. For that reason the realm
does **not** trust emails from Apple (`trustEmail: false`), so they are not marked verified. To
receive Apple's email and name, use a dedicated Apple identity-provider extension for Keycloak; it
handles Apple's `form_post` response.

**In the apps**
- **Web:** once a provider is enabled, the Keycloak sign-in page shows its button. No app change
  is needed.
- **Mobile:** set `EXPO_PUBLIC_KEYCLOAK_IDPS=google,apple` to add one-tap buttons. They send
  `kc_idp_hint` and skip the Keycloak form. Apple's App Review guidelines require offering Sign in
  with Apple wherever Google sign-in is offered.

*Not verified in this repository:* neither flow has been run against real Google or Apple
credentials. The realm definitions and redirect URIs are validated (`make realm-validate`).

## Runbook 4: deploying to Google Cloud (GKE, `europe-west3`)

The `gcp-gke` overlay keeps every byte in Frankfurt.
- **Data:** Cloud SQL for PostgreSQL 16 on a private IP, and GCS for receipts and exports. Nothing
  stateful runs in the cluster.
- **Access:** Workload Identity instead of keys; Secret Manager via External Secrets Operator.
- **Traffic:** a Google L7 load balancer with managed TLS, plus a BackendConfig per backend (health
  checks, and a 1-hour timeout so scan progress can stream over SSE).
- **Validation:** `make k8s-validate` enforces that the overlay has no inline Secrets, no
  self-hosted Postgres/MinIO, read-only root filesystems and non-root pods.

*Not verified end-to-end:* this overlay renders and passes the invariants, and its images
cross-build for `linux/amd64`. It has not been applied to a real project from this repository.

**0. Variables**
```bash
export PROJECT_ID=my-folio-prod REGION=europe-west3 CLUSTER=folio-prod DOMAIN=folio.example
gcloud config set project $PROJECT_ID
gcloud services enable container.googleapis.com sqladmin.googleapis.com artifactregistry.googleapis.com \
  secretmanager.googleapis.com iamcredentials.googleapis.com servicenetworking.googleapis.com compute.googleapis.com
```

**1. Images.** GKE nodes are `amd64`. The Dockerfiles cross-compile natively, so this is fast on
Apple silicon too.
```bash
gcloud artifacts repositories create folio --repository-format=docker --location=$REGION
gcloud auth configure-docker $REGION-docker.pkg.dev
REG=$REGION-docker.pkg.dev/$PROJECT_ID/folio TAG=0.1.0
docker buildx build --platform linux/amd64 -t $REG/folio-api:$TAG --push services/api
docker buildx build --platform linux/amd64 -t $REG/folio-ocr:$TAG --push services/ocr
docker buildx build --platform linux/amd64 -t $REG/folio-web:$TAG -f apps/web/Dockerfile --push .
```

**2. Cluster.** Autopilot includes Workload Identity and VPC-native networking, which
container-native load balancing needs.
```bash
gcloud container clusters create-auto $CLUSTER --region $REGION
gcloud container clusters get-credentials $CLUSTER --region $REGION
```

**3. Cloud SQL (private IP), one instance with two databases.**
```bash
gcloud compute addresses create google-managed-services-default --global --purpose=VPC_PEERING --prefix-length=16 --network=default
gcloud services vpc-peerings connect --service=servicenetworking.googleapis.com --ranges=google-managed-services-default --network=default
gcloud sql instances create folio-pg --database-version=POSTGRES_16 --region=$REGION --network=default \
  --no-assign-ip --tier=db-custom-2-7680 --availability-type=REGIONAL --ssl-mode=ENCRYPTED_ONLY
gcloud sql databases create folio --instance=folio-pg && gcloud sql databases create keycloak --instance=folio-pg
gcloud sql users create folio --instance=folio-pg --password="$(openssl rand -hex 24 | tee /dev/stderr)"
gcloud sql users create keycloak --instance=folio-pg --password="$(openssl rand -hex 24 | tee /dev/stderr)"
gcloud sql instances describe folio-pg --format='value(ipAddresses[0].ipAddress)'   # the private IP
```
The API runs migrations on start, including `CREATE EXTENSION ltree`, which Cloud SQL supports.

**4. Bucket.** The bucket name must match `S3_BUCKET` in `patches/api-config.yaml`.
```bash
gcloud storage buckets create gs://folio-receipts-euw3 --location=$REGION \
  --uniform-bucket-level-access --public-access-prevention
```

**5. Service accounts and Workload Identity.** The API signs V4 URLs through the IAM Credentials
API, so its GSA needs *Token Creator* on itself.
```bash
gcloud iam service-accounts create folio-api
gcloud iam service-accounts create folio-external-secrets
SA_API=folio-api@$PROJECT_ID.iam.gserviceaccount.com SA_ESO=folio-external-secrets@$PROJECT_ID.iam.gserviceaccount.com
gcloud storage buckets add-iam-policy-binding gs://folio-receipts-euw3 --member=serviceAccount:$SA_API --role=roles/storage.objectAdmin
gcloud iam service-accounts add-iam-policy-binding $SA_API --member=serviceAccount:$SA_API --role=roles/iam.serviceAccountTokenCreator
gcloud iam service-accounts add-iam-policy-binding $SA_API --role=roles/iam.workloadIdentityUser --member="serviceAccount:$PROJECT_ID.svc.id.goog[folio/folio-api]"
gcloud projects add-iam-policy-binding $PROJECT_ID --member=serviceAccount:$SA_ESO --role=roles/secretmanager.secretAccessor
gcloud iam service-accounts add-iam-policy-binding $SA_ESO --role=roles/iam.workloadIdentityUser --member="serviceAccount:$PROJECT_ID.svc.id.goog[folio/external-secrets]"
```

**6. Secrets.** These names come from `infra/k8s/overlays/gcp-gke/external-secrets.yaml`. Store
each one in the EU only:
```bash
put() { printf %s "$2" | gcloud secrets create "$1" --data-file=- --replication-policy=user-managed --locations=$REGION; }
SQL_IP=10.x.y.z   # from step 3
put folio-api-database-url "postgres://folio:<folio password>@$SQL_IP:5432/folio?sslmode=require"
put folio-api-admin-client-secret "$(openssl rand -hex 32)"   # shared by the API and the realm's folio-api-admin client
put folio-ocr-internal-token "$(openssl rand -hex 32)"
put keycloak-db-host "$SQL_IP"; put keycloak-db-username keycloak; put keycloak-db-password '<keycloak password>'
put keycloak-bootstrap-admin-username admin; put keycloak-bootstrap-admin-password "$(openssl rand -base64 24)"
put keycloak-google-client-id '<from Runbook 3 or a placeholder>'; put keycloak-google-client-secret '<…>'
put keycloak-apple-client-id '<…>'; put keycloak-apple-client-secret '<…>'
```

**7. External Secrets Operator, static IP, TLS policy, DNS.**
```bash
helm repo add external-secrets https://charts.external-secrets.io
helm install external-secrets external-secrets/external-secrets -n external-secrets --create-namespace
gcloud compute addresses create folio-ip --global
gcloud compute ssl-policies create folio-modern-tls --profile=MODERN --min-tls-version=1.2
gcloud compute addresses describe folio-ip --global --format='value(address)'
```
Point the `A` records for `app.`, `api.` and `auth.` at that IP.

**8. Fill in the placeholders.** Copy the overlay for your environment, or edit it in place.
`PROJECT_ID` appears in `kustomization.yaml` (images), `secret-store.yaml` and
`patches/workload-identity.yaml`. `folio.example` appears in `ingress.yaml`, `patches/keycloak.yaml`,
`patches/api-config.yaml` and `web/config.json`. List them with
`grep -rn 'PROJECT_ID\|folio\.example' infra/k8s/overlays/gcp-gke`. The production realm uses
`${FOLIO_WEB_URL}`, which comes from `patches/keycloak.yaml`.

**9. Deploy and check.**
```bash
make k8s-validate
kubectl apply -k infra/k8s/overlays/gcp-gke
kubectl -n folio get externalsecrets           # all SecretSynced=True
kubectl -n folio get pods                      # api, ocr, web, keycloak Running
kubectl -n folio describe managedcertificate folio-cert   # Active once DNS resolves (can take up to an hour)
kubectl -n folio get ingress folio -o jsonpath='{.metadata.annotations.ingress\.kubernetes\.io/backends}'   # all HEALTHY
curl -s https://api.$DOMAIN/readyz
```
Then build the mobile app with `EXPO_PUBLIC_API_BASE_URL=https://api.$DOMAIN` and
`EXPO_PUBLIC_KEYCLOAK_URL=https://auth.$DOMAIN`.

**Before real users**
- **OCR:** the overlay sets `OCR_PROVIDER=cloud_stub`, so **every scan fails** ("not enabled")
  until you implement a cloud vision provider, or point `OCR_PROVIDER=ollama` at an Ollama
  Deployment on a GPU node pool. Manual entry, uploads and everything else work.
- **Keycloak health:** if its backend shows `UNHEALTHY`, check that firewall rules let Google's
  health-check ranges (`35.191.0.0/16`, `130.211.0.0/22`) reach tcp:9000. The load balancer checks
  Keycloak on its management port.
- **Metrics:** nothing scrapes `:9090` yet. With Google Cloud Managed Service for Prometheus, add a
  `PodMonitoring` for `app.kubernetes.io/name: folio-api`, port `metrics`.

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

## Security and GDPR controls

| Control | Where | Proven by |
| --- | --- | --- |
| Tenant isolation | Every query is scoped by `workspace_id`; membership is checked per route | `TestTenantIsolation_*` (`services/api/internal/api/auth_tenancy_test.go`): non-members get 404 on every route, other tenants' ids are rejected in paths, bodies and query filters on every route, and nothing leaks |
| EXIF stripping | Uploads are re-encoded to WebP with orientation applied and all metadata dropped | `TestEXIFStrippedOrientedAndResized`, `TestMalformedEXIFIsIgnored` |
| Short-lived signed URLs | `SIGNED_URL_TTL` (5 min) on S3/MinIO and GCS (V4) | `TestSignedURLsCarryTheConfiguredTTL`, `TestS3RoundTripSignedURLAndExpiry` (expired URL → 403), `TestGCSSignedURLExpiry` |
| Right of access / portability | `POST /exports`: ZIP with JSON, CSV and receipts; deleted after `EXPORT_TTL` | GDPR export tests; the Janitor fails exports orphaned by a restart |
| Right to erasure | `DELETE /me`: workspace data, objects and the Keycloak identity | GDPR tests and `make smoke` (Keycloak user 404, `/me` 410 afterwards) |
| Data minimisation | Scan jobs purged after `SCAN_RETENTION`; orphan uploads after `ORPHAN_UPLOAD_AGE` | `TestJanitor_FailsStaleExportsAndPurgesFinishedScans` |
| Non-root, minimal images | distroless static (uid 65532) for the Go services; nginx-unprivileged (uid 101) for web; static binaries checked at build | `make smoke-images` (read-only rootfs, `--cap-drop ALL`, `no-new-privileges`) |
| Pod hardening and probes | non-root, no capabilities, seccomp, no SA token, memory limits, probes, read-only root in production (Keycloak excepted) | `make k8s-validate` (`scripts/k8s-invariants.mjs`) |
| Web headers | CSP (hash-pinned inline script), `nosniff`, `frame-ancestors 'none'`, referrer and permissions policies on every route | `apps/web/test/nginx.test.ts` |
| Metrics not public | `/metrics` only on internal `METRICS_PORT`; no Service exposes it | `TestHealthReadyMetrics`, `make k8s-validate` |

## Configuration notes

- **Token issuer vs. JWKS URL:** tokens always carry the public issuer
  (`KEYCLOAK_ISSUER_URL`, e.g. `http://localhost:8180/realms/folio`). In-cluster, the API
  fetches keys from the internal `KEYCLOAK_JWKS_URL` (`http://keycloak:8080/...`).
- **Production realm:** `infra/k8s/overlays/gcp-gke/keycloak/folio-realm.json` is generated
  from the dev realm. Regenerate it with `make realm-prod`. `make k8s-validate` fails if it drifts.
- **MinIO image:** the upstream `minio/minio` image is no longer published, so local clusters
  use `cgr.dev/chainguard/minio`.
