package api_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/folio/folio/services/api/internal/api"
	"github.com/folio/folio/services/api/internal/auth"
	"github.com/folio/folio/services/api/internal/auth/authtest"
)

func TestHealthReadyMetrics(t *testing.T) {
	h := newHarness(t)
	// /metrics must not be reachable through the public router (and so
	// through the Service/Ingress): it lives on the internal METRICS_PORT.
	for path, want := range map[string]int{"/healthz": 200, "/readyz": 200, "/metrics": 404} {
		if r := h.do("GET", path, "", "", nil); r.status != want {
			t.Fatalf("%s = %d, want %d", path, r.status, want)
		}
	}
	u := h.newUser("metrics")
	u.req("GET", "/api/v1/me", nil)
	rec := httptest.NewRecorder()
	api.MetricsHandler(h.reg).ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	if rec.Code != 200 || !contains(rec.Body.String(), `folio_http_requests_total{method="GET",route="/api/v1/me",status="200"}`) {
		t.Fatalf("internal metrics handler: %d, route-labelled request metrics missing", rec.Code)
	}
}

func TestAuthRejectsInvalidTokens(t *testing.T) {
	h := newHarness(t)
	sub := uuid.NewString()
	otherKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	b64 := func(v any) string { b, _ := json.Marshal(v); return base64.RawURLEncoding.EncodeToString(b) }
	algNone := b64(map[string]string{"alg": "none", "typ": "JWT"}) + "." +
		b64(map[string]any{"sub": sub, "iss": authtest.Issuer, "aud": "folio-api", "exp": time.Now().Add(time.Hour).Unix()}) + "."

	cases := map[string]string{
		"missing":         "",
		"garbage":         "not-a-jwt",
		"alg none":        algNone,
		"wrong issuer":    h.issuer.Token(t, authtest.Claims{Subject: sub, Issuer: "http://evil.example/realms/folio"}),
		"web-only aud":    h.issuer.Token(t, authtest.Claims{Subject: sub, Audience: []string{"folio-web"}}),
		"expired":         h.issuer.Token(t, authtest.Claims{Subject: sub, IssuedAt: time.Now().Add(-time.Hour), ExpiresIn: time.Minute}),
		"unknown key":     authtest.SignWith(t, otherKey, h.issuer.KeyID, authtest.Claims{Subject: sub}),
		"id token typ":    h.issuer.Token(t, authtest.Claims{Subject: sub, Typ: "ID"}),
		"missing subject": h.issuer.Token(t, authtest.Claims{}),
	}
	for name, tok := range cases {
		t.Run(name, func(t *testing.T) {
			r := h.do("GET", "/api/v1/me", tok, "", nil)
			if r.status != http.StatusUnauthorized || r.errCode(t) != "unauthorized" {
				t.Fatalf("status %d body %s", r.status, r.body)
			}
			if !strings.HasPrefix(r.header.Get("WWW-Authenticate"), "Bearer") {
				t.Fatal("missing WWW-Authenticate")
			}
		})
	}
	ok := h.do("GET", "/api/v1/me", h.issuer.Token(t, authtest.Claims{Subject: sub, Email: "ok@folio.local"}), "", nil)
	if ok.status != 200 {
		t.Fatalf("valid token rejected: %d %s", ok.status, ok.body)
	}
}

func TestMeProvisioningIsIdempotentUnderConcurrency(t *testing.T) {
	h := newHarness(t)
	sub := uuid.NewString()
	tok := h.issuer.Token(t, authtest.Claims{Subject: sub, Email: "race@folio.local", Name: "Race Condition"})
	var wg sync.WaitGroup
	ids := make(chan string, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := h.do("GET", "/api/v1/me", tok, "", nil)
			if r.status != 200 {
				t.Errorf("status %d: %s", r.status, r.body)
				return
			}
			var me struct {
				Workspaces []struct{ ID string } `json:"workspaces"`
			}
			_ = json.Unmarshal(r.body, &me)
			if len(me.Workspaces) == 1 {
				ids <- me.Workspaces[0].ID
			} else {
				t.Errorf("workspaces = %d", len(me.Workspaces))
			}
		}()
	}
	wg.Wait()
	close(ids)
	first := ""
	for id := range ids {
		if first == "" {
			first = id
		} else if id != first {
			t.Fatal("concurrent first logins created more than one workspace")
		}
	}
	var n int
	if err := h.svc.Pool.QueryRow(context.Background(), "SELECT count(*) FROM users WHERE keycloak_sub = $1", sub).Scan(&n); err != nil || n != 1 {
		t.Fatalf("users = %d (%v)", n, err)
	}
	// Missing email claim (Apple private relay) still provisions.
	apple := h.do("GET", "/api/v1/me", h.issuer.Token(t, authtest.Claims{Subject: uuid.NewString()}), "", nil)
	if apple.status != 200 || !contains(string(apple.body), `"email_missing":true`) {
		t.Fatalf("missing email: %d %s", apple.status, apple.body)
	}
	// Profile update.
	u := &user{h: h, sub: sub, token: tok}
	var me struct {
		User struct {
			DisplayName string `json:"display_name"`
			Locale      string `json:"locale"`
		} `json:"user"`
	}
	u.mustJSON("PATCH", "/api/v1/me", map[string]any{"display_name": "Ada", "locale": "de-DE"}, 200, &me)
	if me.User.DisplayName != "Ada" || me.User.Locale != "de-DE" {
		t.Fatalf("profile = %+v", me.User)
	}
	if r := u.req("PATCH", "/api/v1/me", map[string]any{"locale": "german"}); r.status != 422 {
		t.Fatalf("bad locale: %d", r.status)
	}
}

// TestTenantIsolation_EveryWorkspaceRouteIsGuarded walks the router and
// calls every /workspaces/{wid} route as a non-member: all must be 404.
func TestTenantIsolation_EveryWorkspaceRouteIsGuarded(t *testing.T) {
	h := newHarness(t)
	alice, bob := h.newUser("alice"), h.newUser("bob")
	verifier := auth.NewOIDCVerifier(context.Background(), authtest.Issuer, h.issuer.JWKSURL, authtest.Audience)
	routes := api.NewRouter(api.Options{Service: h.svc, Verifier: verifier}).(chi.Routes)
	param := regexp.MustCompile(`\{[a-z]+\}`)
	checked := 0
	err := chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if !strings.Contains(route, "{wid}") {
			return nil
		}
		path := strings.Replace(route, "{wid}", alice.ws.String(), 1)
		path = param.ReplaceAllStringFunc(path, func(string) string { return uuid.NewString() })
		path = strings.TrimSuffix(strings.ReplaceAll(path, "/*", ""), "/")
		r := h.do(method, path, bob.token, "application/json", strings.NewReader("{}"))
		if r.status != http.StatusNotFound || !contains(string(r.body), "workspace not found") {
			t.Errorf("%s %s as non-member: %d %s", method, route, r.status, r.body)
		}
		checked++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 30 {
		t.Fatalf("only %d workspace routes walked", checked)
	}
	if r := h.do("GET", "/api/v1/workspaces/not-a-uuid/bills", bob.token, "", nil); r.status != 404 {
		t.Fatalf("malformed wid: %d", r.status)
	}
}

func TestTenantIsolation_CrossTenantReferencesAreRejected(t *testing.T) {
	h := newHarness(t)
	alice, bob := h.newUser("alice"), h.newUser("bob")
	ac := alice.seed()
	bc := bob.seed()
	am := alice.modifiers()

	// Bob cannot use Alice's category / modifier ids in his bill.
	r := bob.req("POST", bob.w("/bills"), map[string]any{"merchant_name": "Lidl", "transaction_date": "2026-11-03",
		"items": []any{item("Brot", ac["Bakery"].ID, 249)}})
	if r.status != 422 {
		t.Fatalf("foreign category: %d %s", r.status, r.body)
	}
	r = bob.req("POST", bob.w("/bills"), map[string]any{"merchant_name": "Lidl", "transaction_date": "2026-11-03",
		"items": []any{item("Brot", bc["Bakery"].ID, 249, map[string]any{"modifier_ids": []any{am["+"]}})}})
	if r.status != 422 {
		t.Fatalf("foreign modifier: %d %s", r.status, r.body)
	}
	// Alice's bill and attachment are invisible to Bob, even by id in his own workspace.
	b := alice.createBill(map[string]any{"merchant_name": "Penny", "transaction_date": "2026-11-03", "items": []any{item("Milch", ac["Dairy"].ID, 119)}})
	if r := bob.req("GET", bob.w("/bills/%s", b.ID), nil); r.status != 404 {
		t.Fatalf("foreign bill by id: %d", r.status)
	}
	up := alice.upload(map[string][]byte{"r.png": pngBytes(t)}, nil)
	var att struct {
		Attachments []struct{ ID uuid.UUID } `json:"attachments"`
	}
	up.json(t, &att)
	if r := bob.req("GET", bob.w("/attachments/%s/url", att.Attachments[0].ID), nil); r.status != 404 {
		t.Fatalf("foreign attachment url: %d", r.status)
	}
	r = bob.req("POST", bob.w("/bills"), map[string]any{"merchant_name": "Lidl", "transaction_date": "2026-11-03",
		"attachment_ids": []any{att.Attachments[0].ID}, "items": []any{item("Brot", bc["Bakery"].ID, 249)}})
	if r.status != 422 {
		t.Fatalf("foreign attachment link: %d %s", r.status, r.body)
	}
	var page struct {
		Bills []bill `json:"bills"`
	}
	bob.mustJSON("GET", bob.w("/bills"), nil, 200, &page)
	if len(page.Bills) != 0 {
		t.Fatalf("bob sees %d bills", len(page.Bills))
	}
	// Moving into another tenant's tree is impossible.
	if r := alice.req("POST", alice.w("/categories/%s/move", ac["Food"].ID), map[string]any{"parent_id": bc["Misc"].ID}); r.status != 404 {
		t.Fatalf("cross-tenant move: %d %s", r.status, r.body)
	}
}

func TestWorkspaceSettings(t *testing.T) {
	h := newHarness(t)
	u := h.newUser("settings")
	var ws struct {
		Name         string `json:"name"`
		BaseCurrency string `json:"base_currency"`
	}
	u.mustJSON("PATCH", u.w(""), map[string]any{"name": "  Household  ", "base_currency": "chf"}, 200, &ws)
	if ws.Name != "Household" || ws.BaseCurrency != "CHF" {
		t.Fatalf("%+v", ws)
	}
	c := u.seed()
	u.createBill(map[string]any{"merchant_name": "Coop", "transaction_date": "2026-11-03", "items": []any{item("Milch", c["Dairy"].ID, 165)}})
	if r := u.req("PATCH", u.w(""), map[string]any{"base_currency": "EUR"}); r.status != 409 || r.errCode(t) != "base_currency_locked" {
		t.Fatalf("currency change with bills: %d %s", r.status, r.body)
	}
	var created struct {
		ID   uuid.UUID `json:"id"`
		Role string    `json:"role"`
	}
	u.mustJSON("POST", "/api/v1/workspaces", map[string]any{"name": "Business"}, 201, &created)
	if created.Role != "owner" {
		t.Fatal(created.Role)
	}
	var list struct {
		Workspaces []any `json:"workspaces"`
	}
	u.mustJSON("GET", "/api/v1/workspaces", nil, 200, &list)
	if len(list.Workspaces) != 2 {
		t.Fatalf("workspaces = %d", len(list.Workspaces))
	}
	if r := u.req("POST", u.w("/bills"), map[string]any{"merchant_name": "x", "unknown_field": 1}); r.status != 422 {
		t.Fatalf("unknown fields must be rejected: %d", r.status)
	}
}

// TestTenantIsolation_ForeignIDsInOwnWorkspace walks EVERY route that takes a
// resource id and calls it as Bob, in Bob's own workspace, with the real id of
// Alice's resource of that kind. Each call must be a 404 (never 2xx / 5xx), and
// afterwards every one of Alice's resources must be untouched.
func TestTenantIsolation_ForeignIDsInOwnWorkspace(t *testing.T) {
	h := newHarness(t)
	alice, bob := h.newUser("alice"), h.newUser("bob")
	ac := alice.seed()
	bc := bob.seed()
	am := alice.modifiers()

	b := alice.createBill(map[string]any{"merchant_name": "Penny", "transaction_date": "2026-11-03", "items": []any{item("Milch", ac["Dairy"].ID, 119)}})
	var att struct {
		Attachments []struct{ ID uuid.UUID } `json:"attachments"`
	}
	alice.upload(map[string][]byte{"r.png": pngBytes(t)}, nil).json(t, &att)
	var scan, export, tpl struct{ ID uuid.UUID }
	alice.mustJSON("POST", alice.w("/scans"), map[string]any{"attachment_ids": []any{att.Attachments[0].ID}}, 202, &scan)
	alice.mustJSON("POST", alice.w("/exports"), nil, 202, &export)
	alice.mustJSON("POST", alice.w("/recurring"), map[string]any{"name": "Rent", "category_id": ac["Rent"].ID, "default_amount_minor": 100000, "day_of_month": 1}, 201, &tpl)

	ids := map[string]string{
		"{cid}": ac["Food"].ID.String(), "{mid}": am["+"].String(), "{bid}": b.ID.String(), "{aid}": att.Attachments[0].ID.String(),
		"{sid}": scan.ID.String(), "{eid}": export.ID.String(), "{tid}": tpl.ID.String(),
	}
	// Bodies valid in BOB's workspace: only the path id is foreign, so a missing
	// ownership check could not hide behind a validation error.
	bodies := map[string]any{
		"PATCH /categories/{cid}": map[string]any{"name": "pwned"}, "POST /categories/{cid}/move": map[string]any{"parent_id": bc["Misc"].ID},
		"PATCH /modifiers/{mid}": map[string]any{"name": "pwned"}, "POST /bills/{bid}/reconcile": map[string]any{"reconciled": true},
		"PATCH /bills/{bid}":            map[string]any{"merchant_name": "pwned", "transaction_date": "2026-11-03", "gross_amount_minor": 1, "overview_category_id": bc["Food"].ID},
		"PATCH /recurring/{tid}":        map[string]any{"name": "pwned", "category_id": bc["Rent"].ID, "default_amount_minor": 1, "day_of_month": 1},
		"POST /recurring/{tid}/confirm": map[string]any{},
	}

	verifier := auth.NewOIDCVerifier(context.Background(), authtest.Issuer, h.issuer.JWKSURL, authtest.Audience)
	routes := api.NewRouter(api.Options{Service: h.svc, Verifier: verifier}).(chi.Routes)
	prefix := "/api/v1/workspaces/{wid}"
	checked := map[string]bool{}
	err := chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		rel, ok := strings.CutPrefix(route, prefix)
		if !ok {
			return nil
		}
		path := strings.Replace(route, "{wid}", bob.ws.String(), 1)
		hasID := false
		for p, id := range ids {
			if strings.Contains(path, p) {
				path, hasID = strings.ReplaceAll(path, p, id), true
				checked[p] = true
			}
		}
		if !hasID {
			return nil
		}
		r := bob.req(method, path, bodies[method+" "+rel])
		if r.status != http.StatusNotFound {
			t.Errorf("%s %s with Alice's id as Bob: %d %s", method, rel, r.status, r.body)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for p := range ids {
		if !checked[p] {
			t.Errorf("no route exercised %s", p)
		}
	}

	// Nothing of Alice's changed.
	var got struct {
		MerchantName string `json:"merchant_name"`
		IsReconciled bool   `json:"is_reconciled"`
	}
	alice.mustJSON("GET", alice.w("/bills/%s", b.ID), nil, 200, &got)
	if got.MerchantName != "Penny" || got.IsReconciled {
		t.Fatalf("alice's bill was modified: %+v", got)
	}
	alice.mustJSON("GET", alice.w("/attachments/%s/url", att.Attachments[0].ID), nil, 200, nil)
	alice.mustJSON("GET", alice.w("/scans/%s", scan.ID), nil, 200, nil)
	alice.mustJSON("GET", alice.w("/exports/%s", export.ID), nil, 200, nil)
	cats := alice.seed()
	if cats["Food"].Name != "Food" || cats["Food"].ParentID == nil {
		t.Fatalf("alice's category was renamed or moved: %+v", cats["Food"])
	}
	var mods struct {
		Modifiers []struct {
			ID   uuid.UUID
			Name string
		} `json:"modifiers"`
	}
	alice.mustJSON("GET", alice.w("/modifiers"), nil, 200, &mods)
	for _, m := range mods.Modifiers {
		if m.Name == "pwned" {
			t.Fatal("alice's modifier was renamed")
		}
	}
	var tpls struct {
		Templates []struct{ Name string } `json:"templates"`
	}
	alice.mustJSON("GET", alice.w("/recurring?include_inactive=true"), nil, 200, &tpls)
	if len(tpls.Templates) != 1 || tpls.Templates[0].Name != "Rent" {
		t.Fatalf("alice's template changed: %+v", tpls)
	}
}

// TestTenantIsolation_ForeignIDsInBodiesAndQueries is the second half of the
// id audit: every request field and query parameter that carries a resource id.
// Writes naming another tenant's id are rejected (404/422) and change nothing;
// reads filtered by another tenant's id never return that tenant's data.
func TestTenantIsolation_ForeignIDsInBodiesAndQueries(t *testing.T) {
	h := newHarness(t)
	alice, bob := h.newUser("alice"), h.newUser("bob")
	ac, bc := alice.seed(), bob.seed()
	am, bm := alice.modifiers(), bob.modifiers()

	// Alice's distinctive data: what must never surface for Bob.
	const secretMerchant, secretAmount = "Zeta Feinkost", 424242
	ab := alice.createBill(map[string]any{"merchant_name": secretMerchant, "transaction_date": "2026-11-03",
		"modifier_ids": []any{am["+"]}, "items": []any{item("Trüffelquark", ac["Dairy"].ID, secretAmount, map[string]any{"modifier_ids": []any{am["+"]}})}})
	var att struct {
		Attachments []struct{ ID uuid.UUID } `json:"attachments"`
	}
	alice.upload(map[string][]byte{"r.png": pngBytes(t)}, nil).json(t, &att)
	aliceAtt := att.Attachments[0].ID

	bb := bob.createBill(map[string]any{"merchant_name": "Lidl", "transaction_date": "2026-11-04",
		"items": []any{item("Brot", bc["Bakery"].ID, 249, map[string]any{"modifier_ids": []any{bm["+"]}})}})
	billBody := func(extra map[string]any, items ...any) map[string]any {
		if len(items) == 0 {
			items = []any{item("Brot", bc["Bakery"].ID, 249)}
		}
		m := map[string]any{"merchant_name": "Lidl", "transaction_date": "2026-11-04", "items": items}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}

	writes := []struct {
		name         string
		method, path string
		body         any
	}{
		{"category parent_id", "POST", bob.w("/categories"), map[string]any{"name": "Leak", "parent_id": ac["Food"].ID}},
		{"category delete reassign_to", "DELETE", bob.w("/categories/%s?mode=delete&reassign_to=%s", bc["Bakery"].ID, ac["Bakery"].ID), nil},
		{"bill overview_category_id", "POST", bob.w("/bills"), billBody(map[string]any{"overview_category_id": ac["Food"].ID})},
		{"bill-level modifier_ids", "POST", bob.w("/bills"), billBody(map[string]any{"modifier_ids": []any{am["+"]}})},
		{"bill attachment_ids", "POST", bob.w("/bills"), billBody(map[string]any{"attachment_ids": []any{aliceAtt}})},
		{"patch item category_id", "PATCH", bob.w("/bills/%s", bb.ID), billBody(nil, item("Brot", ac["Bakery"].ID, 249))},
		{"patch item modifier_ids", "PATCH", bob.w("/bills/%s", bb.ID), billBody(nil, item("Brot", bc["Bakery"].ID, 249, map[string]any{"modifier_ids": []any{am["-L"]}}))},
		{"patch overview_category_id", "PATCH", bob.w("/bills/%s", bb.ID), billBody(map[string]any{"overview_category_id": ac["Food"].ID})},
		{"patch attachment_ids", "PATCH", bob.w("/bills/%s", bb.ID), billBody(map[string]any{"attachment_ids": []any{aliceAtt}})},
		{"scan attachment_ids", "POST", bob.w("/scans"), map[string]any{"attachment_ids": []any{aliceAtt}}},
		{"recurring category_id", "POST", bob.w("/recurring"), map[string]any{"name": "Leak", "category_id": ac["Rent"].ID, "default_amount_minor": 100, "day_of_month": 1}},
	}
	for _, w := range writes {
		if r := bob.req(w.method, w.path, w.body); r.status != 404 && r.status != 422 {
			t.Errorf("%s: %d %s (want 404/422)", w.name, r.status, r.body)
		}
	}
	if r := bob.upload(map[string][]byte{"r.png": pngBytes(t)}, &ab.ID); r.status != 404 && r.status != 422 {
		t.Errorf("upload bill_id: %d %s (want 404/422)", r.status, r.body)
	}

	// Nothing changed on either side.
	var bobBill struct {
		Items []struct {
			CategoryID  uuid.UUID   `json:"category_id"`
			ModifierIDs []uuid.UUID `json:"modifier_ids"`
		} `json:"items"`
		OverviewCategoryID *uuid.UUID `json:"overview_category_id"`
		Attachments        []any      `json:"attachments"`
	}
	bob.mustJSON("GET", bob.w("/bills/%s", bb.ID), nil, 200, &bobBill)
	if len(bobBill.Items) != 1 || bobBill.Items[0].CategoryID != bc["Bakery"].ID || len(bobBill.Items[0].ModifierIDs) != 1 ||
		bobBill.Items[0].ModifierIDs[0] != bm["+"] || len(bobBill.Attachments) != 0 {
		t.Fatalf("bob's bill changed: %+v", bobBill)
	}
	if cats := bob.seed(); cats["Bakery"].ID != bc["Bakery"].ID || cats["Leak"].ID != uuid.Nil {
		t.Fatal("bob's category tree changed")
	}
	var aliceBill struct {
		Attachments []any `json:"attachments"`
	}
	alice.mustJSON("GET", alice.w("/bills/%s", ab.ID), nil, 200, &aliceBill)
	if len(aliceBill.Attachments) != 0 {
		t.Fatal("bob attached an upload to alice's bill")
	}
	alice.mustJSON("GET", alice.w("/attachments/%s/url", aliceAtt), nil, 200, nil)

	// Reads filtered by Alice's ids return none of Alice's data.
	umb := ac["Dairy"].RootUmbrellaID
	reads := []string{
		bob.w("/bills?category_id=%s", ac["Dairy"].ID),
		bob.w("/ledger?month=2026-11&umbrella_ids=%s", umb),
		bob.w("/analytics/overview?from=2026-11&to=2026-11&umbrella_ids=%s", umb),
		bob.w("/analytics/modifiers?from=2026-11&to=2026-11&umbrella_ids=%s", umb),
		bob.w("/analytics/item-inflation?category_id=%s&raw_name=Tr%%C3%%BCffelquark&months=2&to=2026-11", ac["Dairy"].ID),
		bob.w("/mappings/suggest?merchant=Zeta%%20Feinkost&raw_name=Tr%%C3%%BCffelquark"),
	}
	for _, p := range reads {
		r := bob.req("GET", p, nil)
		body := string(r.body)
		if r.status >= 500 {
			t.Errorf("GET %s: %d %s", p, r.status, body)
		}
		// No read below echoes Dairy (umbrella filters echo the umbrella id), so
		// Alice's leaf category or modifier ids appearing at all is a leak.
		for _, secret := range []string{secretMerchant, "Trüffelquark", "424242", "4242.42", ab.ID.String(),
			ac["Dairy"].ID.String(), am["+"].String(), am["-L"].String()} {
			if strings.Contains(body, secret) {
				t.Errorf("GET %s leaks %q: %s", p, secret, body)
			}
		}
	}
}
