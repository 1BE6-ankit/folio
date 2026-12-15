# =============================================================================
# Folio — developer entrypoint
#   Full cluster:   make cluster-up && make dev        (k3d + Tilt hot reload)
#   Standalone:     make up-deps, then make run-api / run-ocr / run-web / run-mobile
#   Tests:          make test  (or test-api / test-ocr / test-shared / test-web / test-mobile)
#   Phase gate:     make verify
# =============================================================================
SHELL := /bin/bash
.SHELLFLAGS := -eu -o pipefail -c
.DEFAULT_GOAL := help

# Load .env (falls back to .env.example so a fresh clone still works).
ENV_FILE ?= $(if $(wildcard .env),.env,.env.example)
include $(ENV_FILE)
export

CLUSTER_NAME    := folio
K3D_CONFIG      := infra/k3d/cluster.yaml
OVERLAY_LOCAL   := infra/k8s/overlays/local-k3d
OVERLAY_GKE     := infra/k8s/overlays/gcp-gke
REALM_DEV       := infra/keycloak/folio-realm.json
REALM_PROD      := $(OVERLAY_GKE)/keycloak/folio-realm.json
COMPOSE         := docker compose -f infra/compose/deps.yaml --env-file $(ENV_FILE)
GO_MODULES      := services/api services/ocr
SQLC_VERSION    := v1.31.1
SQLC            := go run github.com/sqlc-dev/sqlc/cmd/sqlc@$(SQLC_VERSION)
TEST_PG         := folio-test-pg
TEST_PG_PORT    := 55432
TEST_DATABASE_URL := postgres://folio:folio-test@localhost:$(TEST_PG_PORT)/folio_test?sslmode=disable
TEST_MINIO      := folio-test-minio
TEST_MINIO_PORT := 59000

##@ Help
.PHONY: help check-tools
help: ## Show this help
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage: make \033[36m<target>\033[0m\n"} /^[a-zA-Z0-9_-]+:.*?##/ { printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) }' $(MAKEFILE_LIST)

check-tools: ## Report which local tools are installed
	@for t in go pnpm node docker kubectl k3d tilt jq; do \
	  if command -v $$t >/dev/null 2>&1; then printf "  \033[32mok\033[0m      %s\n" $$t; else printf "  \033[31mmissing\033[0m %s\n" $$t; fi; \
	done

##@ Setup
.PHONY: install env
install: ## Install pnpm workspace deps and download Go modules
	pnpm install
	@for m in $(GO_MODULES); do (cd $$m && go list -deps -test ./... >/dev/null) || exit 1; done

env: ## Create .env from .env.example (never overwrites)
	@if [ -f .env ]; then echo ".env already exists"; else cp .env.example .env && echo "created .env"; fi

##@ Full cluster (k3d + Tilt)
.PHONY: cluster-up cluster-down dev dev-mock dev-down
cluster-up: ## Create (or start) the local k3d cluster + registry
	@if k3d cluster get $(CLUSTER_NAME) >/dev/null 2>&1; then \
	  echo "k3d cluster '$(CLUSTER_NAME)' exists - starting it"; k3d cluster start $(CLUSTER_NAME); \
	else k3d cluster create --config $(K3D_CONFIG); fi
	@kubectl config use-context k3d-$(CLUSTER_NAME) >/dev/null
	@echo "Cluster ready. Next: make dev"

dev: ## Start Tilt (hot reload: api, ocr, web)
	tilt up

dev-mock: ## Start Tilt with the mock OCR provider (no Ollama needed)
	tilt up -- --ocr-provider=mock

dev-down: ## Remove Tilt-managed resources (cluster stays up)
	tilt down

cluster-down: ## Delete the k3d cluster and its registry
	k3d cluster delete $(CLUSTER_NAME)

##@ Standalone dependencies (Docker Compose)
.PHONY: up-deps down-deps logs-deps purge-deps smoke smoke-ocr-real smoke-images demo-data
up-deps: ## Start only PostgreSQL, MinIO and Keycloak for native dev
	$(COMPOSE) up -d --wait postgres minio keycloak
	$(COMPOSE) up minio-bootstrap
	@echo "Postgres :5432 | MinIO :9000 (console :9001) | Keycloak :8180"

down-deps: ## Stop standalone dependencies (keeps data volumes)
	$(COMPOSE) down

logs-deps: ## Tail standalone dependency logs
	$(COMPOSE) logs -f

purge-deps: ## Stop dependencies AND drop their data volumes
	$(COMPOSE) down --volumes

smoke: ## End-to-end: Keycloak PKCE login -> API -> Postgres/MinIO -> OCR (mock); needs `make up-deps`, :8080/:8090 free
	scripts/e2e-smoke.sh

demo-data: ## Seed a realistic demo month for dev@folio.local (needs up-deps + run-api)
	scripts/demo-data.sh

smoke-images: ## Smoke the PRODUCTION images (read-only rootfs, no capabilities, non-root) against up-deps
	scripts/smoke-images.sh

smoke-ocr-real: ## Like smoke, but scans with the Mac's Ollama (needs a vision model: ollama pull qwen2.5vl:7b)
	SMOKE_OCR_PROVIDER=ollama scripts/e2e-smoke.sh

##@ Run one component natively
.PHONY: run-api run-ocr run-ocr-mock run-web run-mobile
run-api: ## Run services/api on :8080
	cd services/api && go run ./cmd/api

run-ocr: ## Run services/ocr on :8090 (provider from OCR_PROVIDER)
	cd services/ocr && go run ./cmd/ocr

run-ocr-mock: ## Run services/ocr with the mock provider
	cd services/ocr && OCR_PROVIDER=mock go run ./cmd/ocr

run-web: ## Run apps/web (Vite dev server on :5173)
	pnpm --filter @folio/web dev

run-mobile: ## Run apps/mobile (Expo dev server)
	pnpm --filter @folio/mobile start

##@ Database (services/api)
.PHONY: sqlc sqlc-check migrate-up migrate-down migrate-version test-db-up test-db-down test-minio-up test-minio-down
sqlc: ## Regenerate the sqlc query layer (services/api/internal/db/gen)
	cd services/api && $(SQLC) generate

sqlc-check: ## Fail if generated sqlc code is out of date
	cd services/api && $(SQLC) diff

migrate-up: ## Apply migrations to DATABASE_URL
	cd services/api && go run ./cmd/migrate up

migrate-down: ## Roll back the last migration on DATABASE_URL
	cd services/api && go run ./cmd/migrate down 1

migrate-version: ## Print the schema version of DATABASE_URL
	cd services/api && go run ./cmd/migrate version

test-db-up: ## Start a throwaway PostgreSQL 16 for integration tests (:55432, tmpfs)
	@if docker ps --format '{{.Names}}' | grep -qx $(TEST_PG); then echo "$(TEST_PG) already running"; else \
	  docker run -d --rm --name $(TEST_PG) -p $(TEST_PG_PORT):5432 -e POSTGRES_USER=folio -e POSTGRES_PASSWORD=folio-test \
	    -e POSTGRES_DB=folio_test --tmpfs /var/lib/postgresql/data:rw postgres:16-alpine >/dev/null; fi
	@for i in $$(seq 1 60); do docker exec $(TEST_PG) pg_isready -U folio -d folio_test -q && exit 0; sleep 1; done; \
	  echo "$(TEST_PG) did not become ready"; exit 1

test-db-down: ## Stop the integration-test PostgreSQL (the container is auto-removed)
	docker stop $(TEST_PG)

test-minio-up: ## Start a throwaway MinIO for storage integration tests (:59000, tmpfs)
	@if docker ps --format '{{.Names}}' | grep -qx $(TEST_MINIO); then echo "$(TEST_MINIO) already running"; else \
	  docker run -d --rm --name $(TEST_MINIO) -p $(TEST_MINIO_PORT):9000 -e MINIO_ROOT_USER=folio-minio \
	    -e MINIO_ROOT_PASSWORD=folio-minio-test --tmpfs /data:rw,mode=1777 cgr.dev/chainguard/minio:latest \
	    server /data --address :9000 >/dev/null; fi
	@for i in $$(seq 1 60); do curl -sf http://localhost:$(TEST_MINIO_PORT)/minio/health/ready >/dev/null && exit 0; sleep 1; done; \
	  echo "$(TEST_MINIO) did not become ready"; exit 1

test-minio-down: ## Stop the integration-test MinIO (the container is auto-removed)
	docker stop $(TEST_MINIO)

##@ Tests & quality
.PHONY: test test-go test-api test-api-db test-ocr test-shared test-web test-mobile vet lint-go build-go typecheck
test: test-go test-shared test-web test-mobile ## Run every test suite

test-go: test-api test-ocr ## Run all Go tests

test-api: ## Test services/api (DB tests run only if FOLIO_TEST_DATABASE_URL is set)
	cd services/api && go test -race -count=1 ./...

test-api-db: test-db-up test-minio-up ## Test services/api incl. required PostgreSQL + MinIO integration tests
	cd services/api && FOLIO_TEST_DATABASE_URL='$(TEST_DATABASE_URL)' FOLIO_REQUIRE_DB=1 \
	  FOLIO_TEST_S3_ENDPOINT=http://localhost:$(TEST_MINIO_PORT) FOLIO_REQUIRE_S3=1 go test -race -count=1 ./...

test-ocr: ## Test services/ocr
	cd services/ocr && go test -race -count=1 ./...

test-shared: ## Typecheck + test packages/shared
	pnpm --filter @folio/shared run --if-present typecheck
	pnpm --filter @folio/shared run --if-present test

test-web: ## apps/web gate: typecheck, lint (0 warnings), component tests, strict build (0 warnings)
	pnpm --filter @folio/web run typecheck
	pnpm --filter @folio/web run lint
	pnpm --filter @folio/web run test
	pnpm --filter @folio/web run build

test-mobile: ## apps/mobile gate: typecheck, lint (0 warnings), Jest, Expo config + iOS/Android bundle export
	pnpm --filter @folio/mobile run typecheck
	pnpm --filter @folio/mobile run lint
	pnpm --filter @folio/mobile run test
	pnpm --filter @folio/mobile run bundle:check

vet: ## go vet every Go module
	@for m in $(GO_MODULES); do echo "go vet $$m"; (cd $$m && go vet ./...); done

lint-go: vet ## gofmt check + go vet
	@out=$$(gofmt -l $(GO_MODULES)); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

build-go: ## Build all Go binaries (workspace + module mode, exactly as the Dockerfiles build)
	go build ./services/api/... ./services/ocr/...
	@for svc in api ocr; do \
	  (cd services/$$svc && GOWORK=off go mod tidy -diff >/dev/null) || { echo "services/$$svc: go.mod/go.sum not tidy in module mode (run: cd services/$$svc && GOWORK=off go mod tidy)"; exit 1; }; \
	  (cd services/$$svc && GOWORK=off go build ./...) || exit 1; \
	done
	@echo "ok module-mode builds"

typecheck: ## Typecheck every TS workspace package
	pnpm -r --if-present typecheck

##@ Infrastructure validation
.PHONY: realm-prod realm-validate k8s-validate verify
realm-prod: ## Regenerate the production realm from the dev realm
	infra/keycloak/render-prod-realm.sh $(REALM_DEV) $(REALM_PROD)

realm-validate: ## Validate realm JSON; assert prod realm is in sync and has no dev user
	jq empty $(REALM_DEV)
	jq empty $(REALM_PROD)
	@diff <(infra/keycloak/render-prod-realm.sh $(REALM_DEV)) $(REALM_PROD) >/dev/null \
	  || { echo "$(REALM_PROD) is stale - run: make realm-prod"; exit 1; }
	@test "$$(jq '[.users[] | select(.username=="dev@folio.local")] | length' $(REALM_PROD))" = "0" \
	  || { echo "dev user leaked into prod realm"; exit 1; }
	@test "$$(jq '[.clients[] | select((.defaultClientScopes // []) | (index("basic") and index("email") and index("roles")) | not)] | length' $(REALM_DEV))" = "0" \
	  || { echo "every client needs defaultClientScopes incl. basic (sub claim), email and roles"; exit 1; }
	@echo "ok realm JSON valid, prod realm in sync, client scopes complete"

k8s-validate: realm-validate ## Render both Kustomize overlays and assert invariants
	@kubectl kustomize $(OVERLAY_LOCAL) > /dev/null && echo "ok $(OVERLAY_LOCAL) renders"
	@kubectl kustomize $(OVERLAY_GKE) > /dev/null && echo "ok $(OVERLAY_GKE) renders"
	@if kubectl kustomize $(OVERLAY_GKE) | grep -qE 'image: (postgres|cgr.dev/chainguard/minio)'; then \
	  echo "gcp-gke must not self-host postgres/minio"; exit 1; fi
	@if kubectl kustomize $(OVERLAY_GKE) | grep -qE '^kind: Secret$$'; then \
	  echo "gcp-gke must not contain inline Secrets"; exit 1; fi
	@node scripts/k8s-invariants.mjs
	@echo "ok overlay invariants hold"

verify: lint-go build-go test-go sqlc-check install typecheck test-shared test-web test-mobile k8s-validate ## Gate: every check that needs no Docker
	@echo "ok verify passed"

verify-db: test-api-db ## Gate: PostgreSQL integration tests (needs Docker)
	@echo "ok verify-db passed"
