package api_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"net/http"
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
	for path, want := range map[string]int{"/healthz": 200, "/readyz": 200, "/metrics": 200} {
		if r := h.do("GET", path, "", "", nil); r.status != want {
			t.Fatalf("%s = %d", path, r.status)
		}
	}
	u := h.newUser("metrics")
	u.req("GET", "/api/v1/me", nil)
	m := h.do("GET", "/metrics", "", "", nil)
	if !contains(string(m.body), `folio_http_requests_total{method="GET",route="/api/v1/me",status="200"}`) {
		t.Fatal("route-labelled request metrics missing")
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
