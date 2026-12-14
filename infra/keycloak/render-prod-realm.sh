#!/usr/bin/env bash
# Derives the production realm from the local dev realm (single source of truth):
#   - removes the local dev user (dev@folio.local)
#   - replaces localhost redirect URIs/origins with ${FOLIO_WEB_URL} placeholders
#     (resolved by Keycloak from its environment at import time)
#   - drops Expo Go / Expo web redirect URIs from the mobile client
#   - enforces TLS for all requests and email verification on registration
# Usage: render-prod-realm.sh [input] [output]   (default output: stdout)
set -euo pipefail
in="${1:-$(dirname "$0")/folio-realm.json}"
out="${2:-/dev/stdout}"

jq --indent 2 '
  .sslRequired = "all"
  | .verifyEmail = true
  | .users |= map(select(.username != "dev@folio.local"))
  | .clients |= map(
      if .clientId == "folio-web" then
        .rootUrl = "${FOLIO_WEB_URL}"
        | .redirectUris = ["${FOLIO_WEB_URL}/*"]
        | .webOrigins = ["${FOLIO_WEB_URL}"]
        | .attributes["post.logout.redirect.uris"] = "${FOLIO_WEB_URL}/*"
      elif .clientId == "folio-mobile" then
        .redirectUris = ["folio://*"]
        | .webOrigins = []
        | .attributes["post.logout.redirect.uris"] = "folio://*"
      else . end)
' "$in" > "$out"
