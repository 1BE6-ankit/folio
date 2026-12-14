`folio-realm.json` here is **generated** from `infra/keycloak/folio-realm.json`
by `infra/keycloak/render-prod-realm.sh` (`make realm-prod`). Do not edit by
hand — `make k8s-validate` fails if it drifts from the source realm.

Differences from the local realm: no `dev@folio.local` user, `sslRequired=all`,
email verification on, and `${FOLIO_WEB_URL}` redirect placeholders (resolved
by Keycloak from its environment at import time).
