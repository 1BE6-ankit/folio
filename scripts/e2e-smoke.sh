#!/usr/bin/env bash
# End-to-end smoke test against the standalone stack (`make up-deps`):
# real Keycloak Authorization Code + PKCE login as dev@folio.local -> folio-api
# (built and started here on :8080) -> PostgreSQL + MinIO. Also erases a
# throwaway Keycloak account through DELETE /api/v1/me, and runs a receipt scan
# through the real services/ocr (OCR_PROVIDER=${SMOKE_OCR_PROVIDER:-mock}; use
# `make smoke-ocr-real` once a vision model is pulled into Ollama).
# Requires: go, curl, jq, openssl, python3. Usage: make smoke
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
S="$(mktemp -d)"
mkdir -p "$S"; cd "$S"
ENV_FILE="$ROOT/.env"; [ -f "$ENV_FILE" ] || ENV_FILE="$ROOT/.env.example"
# Load defaults without overriding variables that are already set, so
# `make smoke-ocr-real OLLAMA_MODEL=qwen2.5vl:3b` works.
while IFS= read -r line || [ -n "$line" ]; do
  case "$line" in ''|\#*) continue ;; esac
  key=${line%%=*}
  [ -n "${!key+x}" ] || export "$line"
done < "$ENV_FILE"
API=http://localhost:8080
KC=http://localhost:8180

if [ "${SMOKE_USE_RUNNING:-0}" = 1 ]; then
  # Test services that are already running on :8080/:8090 (e.g. the production
  # images under `make smoke-images`, or the k3d cluster's port-forwards).
  echo "using the running folio-api / folio-ocr"
else
  for port in 8080 8090; do
    if lsof -nP -iTCP:$port -sTCP:LISTEN >/dev/null 2>&1; then echo "port $port is busy; stop whatever listens there first" >&2; exit 1; fi
  done
  (cd "$ROOT/services/api" && go build -o "$S/folio-api" ./cmd/api)
  (cd "$ROOT/services/ocr" && go build -o "$S/folio-ocr" ./cmd/ocr)
  OCR_PROVIDER="${SMOKE_OCR_PROVIDER:-mock}" "$S/folio-ocr" > "$S/ocr.log" 2>&1 &
  OCRPID=$!
  METRICS_PORT=0 "$S/folio-api" > "$S/api.log" 2>&1 &
  APIPID=$!
  trap 'kill $APIPID $OCRPID 2>/dev/null || true' EXIT
fi
for i in $(seq 1 30); do curl -sf http://localhost:8090/readyz >/dev/null && break; sleep 0.5; done
echo "ocr ready: $(curl -s http://localhost:8090/statusz | jq -c '{provider, backend}')"
for i in $(seq 1 30); do curl -sf $API/readyz >/dev/null && break; sleep 0.5; done
echo "api ready: $(curl -s $API/readyz)"

pkce_login() { # user pass -> access token
  local jar="$S/jar-$1"; : > "$jar"
  local verifier challenge action loc code
  verifier=$(openssl rand -hex 40)
  challenge=$(printf %s "$verifier" | openssl dgst -sha256 -binary | openssl base64 -A | tr '+/' '-_' | tr -d '=')
  curl -s -c "$jar" -b "$jar" "$KC/realms/folio/protocol/openid-connect/auth?client_id=folio-web&response_type=code&scope=openid&redirect_uri=http://localhost:5173/callback&code_challenge=$challenge&code_challenge_method=S256&state=e2e" > "$S/login.html"
  action=$(/usr/bin/grep -o 'action="[^"]*"' "$S/login.html" | head -1 | sed 's/^action="//; s/"$//; s/&amp;/\&/g')
  curl -s -c "$jar" -b "$jar" -D "$S/headers" -o /dev/null --data-urlencode "username=$1" --data-urlencode "password=$2" "$action"
  loc=$(/usr/bin/grep -i '^location:' "$S/headers" | tr -d '\r' | cut -d' ' -f2)
  code=$(printf %s "$loc" | sed -n 's/.*[?&]code=\([^&]*\).*/\1/p')
  curl -s -d grant_type=authorization_code -d client_id=folio-web -d "code=$code" -d redirect_uri=http://localhost:5173/callback \
       -d "code_verifier=$verifier" "$KC/realms/folio/protocol/openid-connect/token" | jq -r .access_token
}
claims() { cut -d. -f2 <<<"$1" | tr '_-' '/+' | awk '{l=length($0)%4; if(l==2)$0=$0"=="; else if(l==3)$0=$0"="; print}' | base64 -d 2>/dev/null; }

TOKEN=$(pkce_login dev@folio.local folio-dev-pass)
echo "token claims: $(claims "$TOKEN" | jq -c '{iss, aud, azp, typ, sub: (.sub|length>0), email}')"
H="Authorization: Bearer $TOKEN"

WS=$(curl -sf -H "$H" $API/api/v1/me | jq -r '.workspaces[0].id')
echo "workspace: $WS"
curl -sf -H "$H" -X POST $API/api/v1/workspaces/$WS/seed-starter | jq -c .
CAT=$(curl -sf -H "$H" $API/api/v1/workspaces/$WS/categories | jq -r '.categories[] | select(.name=="Vegetables") | .id')
# Upload a real JPEG through MinIO, then use it on a bill.
python3 - "$S/receipt.jpg" <<'PY'
import sys, struct, zlib
# tiny valid JPEG is awkward without PIL; write a PNG instead
w,h=640,480
raw=b''.join(b'\x00'+bytes([200,200,200])*w for _ in range(h))
def chunk(t,d): return struct.pack('>I',len(d))+t+d+struct.pack('>I',zlib.crc32(t+d)&0xffffffff)
open(sys.argv[1],'wb').write(b'\x89PNG\r\n\x1a\n'+chunk(b'IHDR',struct.pack('>IIBBBBB',w,h,8,2,0,0,0))+chunk(b'IDAT',zlib.compress(raw))+chunk(b'IEND',b''))
PY
ATT=$(curl -sf -H "$H" -F "file=@$S/receipt.jpg;filename=receipt.png" $API/api/v1/workspaces/$WS/attachments | jq -r '.attachments[0] | "\(.id) \(.content_type) \(.width)x\(.height)"')
echo "attachment: $ATT"
AID=${ATT%% *}
BILL=$(curl -sf -H "$H" -H 'Content-Type: application/json' -X POST $API/api/v1/workspaces/$WS/bills -d "{\"merchant_name\":\"Penny\",\"transaction_date\":\"$(date +%Y-%m-%d)\",\"bill_discount_minor\":20,\"attachment_ids\":[\"$AID\"],\"items\":[{\"raw_name\":\"Bio Blattspinat\",\"category_id\":\"$CAT\",\"gross_amount_minor\":199},{\"raw_name\":\"Pfand\",\"category_id\":\"$CAT\",\"gross_amount_minor\":-25}]}")
echo "bill: $(jq -c '{bill_number, gross_amount_minor, total_discount_minor, effective_amount_minor, attachments: (.attachments|length)}' <<<"$BILL")"
URL=$(curl -sf -H "$H" $API/api/v1/workspaces/$WS/attachments/$AID/url | jq -r .url)
echo "signed url host: $(sed -E 's#^(https?://[^/]+).*#\1#' <<<"$URL"), fetch status: $(curl -s -o "$S/dl" -w '%{http_code}' "$URL"), magic: $(head -c 12 "$S/dl" | tail -c 4)"
echo "ledger: $(curl -sf -H "$H" "$API/api/v1/workspaces/$WS/ledger" | jq -c '.totals')"

# Receipt scan: two overlapping photos of one long receipt (contract/fixtures)
# -> services/ocr -> enrichment, streamed over SSE.
FX="$ROOT/contract/fixtures"
P1=$(curl -sf -H "$H" -F "file=@$FX/penny-receipt-part1.jpg" $API/api/v1/workspaces/$WS/attachments | jq -r '.attachments[0].id')
P2=$(curl -sf -H "$H" -F "file=@$FX/penny-receipt-part2.jpg" $API/api/v1/workspaces/$WS/attachments | jq -r '.attachments[0].id')
SCAN=$(curl -sf -H "$H" -H 'Content-Type: application/json' -X POST $API/api/v1/workspaces/$WS/scans -d "{\"attachment_ids\":[\"$P1\",\"$P2\"]}" | jq -r .id)
curl -sN -m "${SMOKE_SCAN_TIMEOUT:-420}" -H "$H" $API/api/v1/workspaces/$WS/scans/$SCAN/events > "$S/sse.txt" || true
echo "scan events: $(/usr/bin/grep '^event:' "$S/sse.txt" | cut -d' ' -f2 | tr '\n' ' ')"
LAST=$(/usr/bin/grep '^data:' "$S/sse.txt" | tail -1 | cut -c7-)
echo "scan result: $(jq -c '{status, provider, error_message, merchant: .result.merchant_name, date: .result.transaction_date, items: (.result.items|length), raw_total: .result.raw_total_minor, computed: .result.computed_total_minor, total_matches: .result.total_matches, mapped: ([.result.items[]? | select(.category_source=="mapping")] | length), suggested: ([.result.items[]? | select(.category_source=="model_suggestion")] | length), warnings: .result.warnings}' <<<"$LAST")"
echo "scan lines: $(jq -r '[.result.items[]? | "\(.raw_name)=\(.gross_amount_minor)\(if .discount_amount_minor > 0 then "-\(.discount_amount_minor)" else "" end)"] | join(", ")' <<<"$LAST")"
echo "suggest: $(curl -sf -H "$H" "$API/api/v1/workspaces/$WS/mappings/suggest?merchant=Penny&raw_name=BIO%20BLATTSPINAT" | jq -c '{default: (.default_mapping.category_id != null)}')"

# Erasure through the real Keycloak admin API, on a throwaway account.
ADMIN=$(curl -s -d grant_type=password -d client_id=admin-cli -d "username=$KEYCLOAK_ADMIN_USER" -d "password=$KEYCLOAK_ADMIN_PASSWORD" $KC/realms/master/protocol/openid-connect/token | jq -r .access_token)
TMPUSER="erase-$(openssl rand -hex 4)@folio.local"
curl -sf -H "Authorization: Bearer $ADMIN" -H 'Content-Type: application/json' -X POST $KC/admin/realms/folio/users \
  -d "{\"username\":\"$TMPUSER\",\"email\":\"$TMPUSER\",\"enabled\":true,\"emailVerified\":true,\"firstName\":\"Erase\",\"lastName\":\"Me\",\"credentials\":[{\"type\":\"password\",\"value\":\"erase-me-pass\",\"temporary\":false}]}"
T2=$(pkce_login "$TMPUSER" erase-me-pass)
SUB2=$(claims "$T2" | jq -r .sub)
curl -sf -H "Authorization: Bearer $T2" $API/api/v1/me >/dev/null
echo "erase: $(curl -s -H "Authorization: Bearer $T2" -X DELETE $API/api/v1/me)"
echo "keycloak user after erase: HTTP $(curl -s -o /dev/null -w '%{http_code}' -H "Authorization: Bearer $ADMIN" $KC/admin/realms/folio/users/$SUB2)"
echo "me after erase: HTTP $(curl -s -o /dev/null -w '%{http_code}' -H "Authorization: Bearer $T2" $API/api/v1/me)"
if [ -f "$S/api.log" ]; then echo "api errors logged: $(/usr/bin/grep -c '"level":"ERROR"' "$S/api.log" || true)"; fi
