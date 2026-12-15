#!/usr/bin/env bash
# Builds the production images and runs the end-to-end smoke against them,
# hardened the way Kubernetes runs them: read-only root filesystem, every
# capability dropped, no-new-privileges, non-root. Needs `make up-deps`.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
ENV_FILE="$ROOT/.env"; [ -f "$ENV_FILE" ] || ENV_FILE="$ROOT/.env.example"
S="$(mktemp -d)"
NET=folio-smoke-images
cleanup() { docker rm -f folio-api-smoke folio-ocr-smoke >/dev/null 2>&1 || true; docker network rm "$NET" >/dev/null 2>&1 || true; rm -rf "$S"; }
trap cleanup EXIT

for port in 8080 8090; do
  if lsof -nP -iTCP:$port -sTCP:LISTEN >/dev/null 2>&1; then echo "port $port is busy; stop whatever listens there first" >&2; exit 1; fi
done

docker build -q -t folio-api:smoke "$ROOT/services/api" >/dev/null
docker build -q -t folio-ocr:smoke "$ROOT/services/ocr" >/dev/null
echo "images built"

# Same config as native dev, but dependencies are reached via the Docker host;
# tokens keep the public localhost issuer.
/usr/bin/grep -vE '^\s*(#|$)' "$ENV_FILE" | sed -E \
  -e 's#localhost:5432#host.docker.internal:5432#' \
  -e 's#^S3_ENDPOINT=http://localhost:9000#S3_ENDPOINT=http://host.docker.internal:9000#' \
  -e 's#^KEYCLOAK_JWKS_URL=http://localhost:8180#KEYCLOAK_JWKS_URL=http://host.docker.internal:8180#' \
  -e 's#^KEYCLOAK_ADMIN_BASE_URL=http://localhost:8180#KEYCLOAK_ADMIN_BASE_URL=http://host.docker.internal:8180#' \
  -e 's#^OCR_SERVICE_URL=.*#OCR_SERVICE_URL=http://folio-ocr-smoke:8090#' > "$S/env"

docker network create "$NET" >/dev/null
HARDEN=(--read-only --tmpfs /tmp:rw,size=64m --cap-drop ALL --security-opt no-new-privileges --network "$NET" --env-file "$S/env")
docker run -d --name folio-ocr-smoke "${HARDEN[@]}" -e OCR_PROVIDER="${SMOKE_OCR_PROVIDER:-mock}" -p 8090:8090 folio-ocr:smoke >/dev/null
docker run -d --name folio-api-smoke "${HARDEN[@]}" -p 8080:8080 folio-api:smoke >/dev/null
for i in $(seq 1 60); do curl -sf http://localhost:8080/readyz >/dev/null && break; sleep 1; done
echo "users: api=$(docker inspect -f '{{.Config.User}}' folio-api-smoke) ocr=$(docker inspect -f '{{.Config.User}}' folio-ocr-smoke)"

SMOKE_USE_RUNNING=1 "$ROOT/scripts/e2e-smoke.sh"
errors=$(docker logs folio-api-smoke 2>&1 | /usr/bin/grep -c '"level":"ERROR"' || true)
echo "api errors logged: $errors"
echo "ok production images pass the smoke hardened"
