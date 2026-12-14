// Package authtest is a fake Keycloak for tests: it holds an RSA signing key,
// serves the JWKS over httptest and mints access tokens.
package authtest

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

// Default values matching the local realm.
const (
	Issuer   = "http://localhost:8180/realms/folio"
	Audience = "folio-api"
)

// Issuer mints tokens signed with Key and publishes them at JWKSURL.
type IssuerServer struct {
	Key     *rsa.PrivateKey
	KeyID   string
	JWKSURL string
	server  *httptest.Server
}

// New starts a JWKS server (closed at test cleanup).
func New(t testing.TB) *IssuerServer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	is := &IssuerServer{Key: key, KeyID: "test-key-1"}
	jwks := jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: is.KeyID, Algorithm: "RS256", Use: "sig"}}}
	is.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jwks)
	}))
	t.Cleanup(is.server.Close)
	is.JWKSURL = is.server.URL
	return is
}

// Claims for a token; zero values get sensible defaults.
type Claims struct {
	Subject   string
	Email     string
	Name      string
	Issuer    string
	Audience  []string
	Typ       string
	IssuedAt  time.Time
	ExpiresIn time.Duration
}

// Token signs claims with the issuer key.
func (is *IssuerServer) Token(t testing.TB, c Claims) string {
	t.Helper()
	return SignWith(t, is.Key, is.KeyID, c)
}

// SignWith signs claims with an arbitrary key (for negative tests).
func SignWith(t testing.TB, key *rsa.PrivateKey, kid string, c Claims) string {
	t.Helper()
	if c.Issuer == "" {
		c.Issuer = Issuer
	}
	if c.Audience == nil {
		c.Audience = []string{Audience, "account"}
	}
	if c.Typ == "" {
		c.Typ = "Bearer"
	}
	if c.IssuedAt.IsZero() {
		c.IssuedAt = time.Now()
	}
	if c.ExpiresIn == 0 {
		c.ExpiresIn = 5 * time.Minute
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", kid))
	if err != nil {
		t.Fatal(err)
	}
	std := jwt.Claims{
		Subject:  c.Subject,
		Issuer:   c.Issuer,
		Audience: jwt.Audience(c.Audience),
		IssuedAt: jwt.NewNumericDate(c.IssuedAt),
		Expiry:   jwt.NewNumericDate(c.IssuedAt.Add(c.ExpiresIn)),
	}
	extra := map[string]any{"typ": c.Typ, "email": c.Email, "name": c.Name, "email_verified": c.Email != "", "azp": "folio-web"}
	raw, err := jwt.Signed(signer).Claims(std).Claims(extra).Serialize()
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
