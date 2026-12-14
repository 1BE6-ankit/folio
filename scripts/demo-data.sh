#!/usr/bin/env bash
# Seeds a realistic demo month into dev@folio.local's workspace for UI work and
# screenshots (`make demo-data`, with `make up-deps` + `make run-api` running).
# Idempotent: categories/templates are reused by name; bills are created only
# when no bill carrying the "[demo]" note marker exists yet.
#   - Rent (recurring, confirmed for 3 months) + a pending Netflix subscription
#   - Penny receipt: Pfand/Leergut, a line discount, a coupon, deep categories
#     (Essentials › Food › Fruits › Melons), modifiers, a very long item name
#   - TK Maxx haul as one overview line (3 items), 3 laundry bills, a USD bill
#   - October/November history for month-over-month deltas and trends
#   - One 100-billion-euro stress bill in May (outside the default 6M range)
# Requires: curl, jq, openssl, python3.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
S="$(mktemp -d)"
trap 'rm -rf "$S"' EXIT
API=${API:-http://localhost:8080}
KC=${KC:-http://localhost:8180}
DEMO_USER=${DEMO_USER:-dev@folio.local}
# The seeded dev user's password lives in infra/keycloak/folio-realm.json.
DEMO_PASS=${DEMO_PASS:-$(jq -r --arg u "$DEMO_USER" '.users[] | select(.email == $u or .username == $u) | .credentials[0].value' "$ROOT/infra/keycloak/folio-realm.json")}

curl -sf "$API/readyz" >/dev/null || { echo "folio-api is not running on $API (make run-api)" >&2; exit 1; }

jar="$S/jar"; : > "$jar"
verifier=$(openssl rand -hex 40)
challenge=$(printf %s "$verifier" | openssl dgst -sha256 -binary | openssl base64 -A | tr '+/' '-_' | tr -d '=')
curl -s -c "$jar" -b "$jar" "$KC/realms/folio/protocol/openid-connect/auth?client_id=folio-web&response_type=code&scope=openid&redirect_uri=http://localhost:5173/callback&code_challenge=$challenge&code_challenge_method=S256&state=demo" > "$S/login.html"
action=$(/usr/bin/grep -o 'action="[^"]*"' "$S/login.html" | head -1 | sed 's/^action="//; s/"$//; s/&amp;/\&/g')
curl -s -c "$jar" -b "$jar" -D "$S/headers" -o /dev/null --data-urlencode "username=$DEMO_USER" --data-urlencode "password=$DEMO_PASS" "$action"
code=$(/usr/bin/grep -i '^location:' "$S/headers" | tr -d '\r' | cut -d' ' -f2 | sed -n 's/.*[?&]code=\([^&]*\).*/\1/p')
TOKEN=$(curl -s -d grant_type=authorization_code -d client_id=folio-web -d "code=$code" -d redirect_uri=http://localhost:5173/callback \
  -d "code_verifier=$verifier" "$KC/realms/folio/protocol/openid-connect/token" | jq -r .access_token)
[ -n "$TOKEN" ] && [ "$TOKEN" != null ] || { echo "Keycloak login failed for $DEMO_USER" >&2; exit 1; }

API="$API" TOKEN="$TOKEN" python3 -I - <<'PY'
import datetime, json, os, urllib.error, urllib.request

API, TOKEN = os.environ["API"], os.environ["TOKEN"]
MARK = "[demo]"

def call(method, path, body=None):
    req = urllib.request.Request(API + path, method=method, headers={"Authorization": "Bearer " + TOKEN, "Content-Type": "application/json"},
                                 data=None if body is None else json.dumps(body).encode())
    try:
        with urllib.request.urlopen(req) as r:
            raw = r.read()
            return json.loads(raw) if raw else None
    except urllib.error.HTTPError as e:
        raise SystemExit(f"{method} {path} -> {e.code}: {e.read().decode()}")

me = call("GET", "/api/v1/me")
ws = me["workspaces"][0]["id"]
W = f"/api/v1/workspaces/{ws}"
call("POST", f"{W}/seed-starter")

def cats():
    return call("GET", f"{W}/categories")["categories"]

def cat(path):
    """Find (or create) a category by its path, e.g. 'Essentials/Food/Fruits/Melons'."""
    parent = None
    for name in path.split("/"):
        found = [c for c in cats() if c["parent_id"] == parent and c["name"] == name and not c["archived"]]
        if found:
            parent = found[0]["id"]
        else:
            body = {"parent_id": parent, "name": name}
            if parent is None:
                body["color_hex"] = "#0EA5E9"
            parent = call("POST", f"{W}/categories", body)["id"]
    return parent

mods = {m["short_code"]: m["id"] for m in call("GET", f"{W}/modifiers")["modifiers"]}
today = datetime.date.today()
month = today.strftime("%Y-%m")

def mdate(months_back, day):
    y, m = today.year, today.month - months_back
    while m <= 0:
        y, m = y - 1, m + 12
    return datetime.date(y, m, min(day, 28)).isoformat()

def day(d):
    return mdate(0, min(d, today.day))

# ---- recurring templates (by name)
templates = {t["name"]: t for t in call("GET", f"{W}/recurring?include_inactive=true")["templates"]}
def template(name, **body):
    if name in templates:
        return templates[name]["id"]
    t = call("POST", f"{W}/recurring", {"name": name, **body})
    return t["id"]

rent = template("Rent", merchant_name="Vonovia", category_id=cat("Fixed/Rent"), default_amount_minor=105000, day_of_month=1)
template("Netflix", merchant_name="Netflix", category_id=cat("Fixed/Subscriptions"), default_amount_minor=1399, day_of_month=15)
template("Phone", merchant_name="Telekom", category_id=cat("Fixed/Phone & Internet"), default_amount_minor=2999, day_of_month=5)

existing = call("GET", f"{W}/bills?accounting_month={mdate(7, 1)[:7]}&limit=200")["bills"]
if any(MARK in (b["note"] or "") for b in existing):
    print("demo data already present; nothing to do")
    raise SystemExit(0)

# Rent confirmed for this and the two previous months; Netflix + Phone stay pending this month.
for back in (2, 1, 0):
    m = mdate(back, 1)[:7]
    call("GET", f"{W}/recurring/pending?month={m}")
    try:
        call("POST", f"{W}/recurring/{rent}/confirm", {"month": m, "note": MARK})
    except SystemExit as e:
        if "already_confirmed" not in str(e):
            raise

def bill(**b):
    b.setdefault("note", MARK)
    if MARK not in (b["note"] or ""):
        b["note"] = f"{b['note']} {MARK}"
    return call("POST", f"{W}/bills", b)

fruits, veg, dairy, drinks = cat("Essentials/Food/Fruits"), cat("Essentials/Food/Vegetables"), cat("Essentials/Food/Dairy"), cat("Essentials/Food/Drinks")
melons = cat("Essentials/Food/Fruits/Melons")
household, drug = cat("Essentials/Household"), cat("Essentials/Drugstore")

bill(merchant_name="Penny", transaction_date=day(3), bill_discount_minor=50, note="Weekly shop", items=[
    {"raw_name": "Bio Blattspinat", "category_id": veg, "gross_amount_minor": 199, "modifier_ids": [mods["+"]]},
    {"raw_name": "Wassermelone", "category_id": melons, "quantity": "1.5", "gross_amount_minor": 449, "discount_amount_minor": 50},
    {"raw_name": "Bananen", "category_id": fruits, "quantity": "0.455", "gross_amount_minor": 100, "modifier_ids": [mods["+"]]},
    {"raw_name": "Bio Hafer Barista Edition Haferdrink ungesüßt 1L Tetrapak Mehrweg", "category_id": drinks, "gross_amount_minor": 229, "modifier_ids": [mods["-LV"]]},
    {"raw_name": "Milch 1,5%", "category_id": dairy, "gross_amount_minor": 119},
    {"raw_name": "ToiPa 8x150Bl", "category_id": household, "gross_amount_minor": 345},
    {"raw_name": "Pfand", "category_id": drinks, "gross_amount_minor": 25},
    {"raw_name": "Leergut", "category_id": drinks, "gross_amount_minor": -75},
])
bill(merchant_name="dm", transaction_date=day(6), items=[
    {"raw_name": "Zahnpasta", "category_id": drug, "gross_amount_minor": 195},
    {"raw_name": "Schokolade", "category_id": cat("Essentials/Food/Snacks"), "gross_amount_minor": 149, "modifier_ids": [mods["-X"]]},
])
clothes = cat("Misc/Clothes")
bill(merchant_name="TK Maxx", transaction_date=day(8), overview_display_name="TK-Maxx haul", overview_category_id=clothes, items=[
    {"raw_name": "Jeans", "category_id": clothes, "gross_amount_minor": 3999},
    {"raw_name": "Shirt 2er Pack", "category_id": clothes, "gross_amount_minor": 1499, "discount_amount_minor": 300},
    {"raw_name": "Duftkerze", "category_id": household, "gross_amount_minor": 799, "modifier_ids": [mods["-X"]]},
])
laundry = cat("Misc/Laundry")
for d in (2, 9, 13):
    bill(merchant_name="Laundry", transaction_date=day(d), overview_category_id=laundry, gross_amount_minor=300)
bill(merchant_name="Pizzeria Da Mario", transaction_date=day(10), overview_category_id=cat("Misc/Eating Out"), gross_amount_minor=4260,
     split_divisor="2", modifier_ids=[mods["-L"]], note="Dinner with Sam")
bill(merchant_name="Amazon US", transaction_date=day(11), currency_code="USD", exchange_rate="0.92345678",
     overview_category_id=cat("Investments/Electronics"), gross_amount_minor=4999)

# History: October and November.
for back, scale in ((2, 90), (1, 110)):
    bill(merchant_name="Penny", transaction_date=mdate(back, 7), items=[
        {"raw_name": "Wassermelone", "category_id": melons, "gross_amount_minor": 399 * scale // 100},
        {"raw_name": "Milch 1,5%", "category_id": dairy, "gross_amount_minor": 109 if back == 2 else 115},
        {"raw_name": "Bio Blattspinat", "category_id": veg, "gross_amount_minor": 189},
    ])
    bill(merchant_name="Rewe", transaction_date=mdate(back, 18), overview_category_id=cat("Essentials/Food"), gross_amount_minor=6420 * scale // 100)
    bill(merchant_name="Zara", transaction_date=mdate(back, 21), overview_category_id=clothes, gross_amount_minor=5990 * scale // 100)

# Layout stress test: a 100-billion-euro purchase, safely outside the default range.
bill(merchant_name="Shipyard Monaco", transaction_date=mdate(7, 12), overview_category_id=cat("Investments/Savings Plan"),
     gross_amount_minor=10_000_000_000_000, note="Layout stress test")
print(f"demo data created in workspace {ws} for {month}")
PY
