// Package auth verifies Keycloak-issued access tokens (OIDC JWTs) and carries
// the authenticated principal through the request context.
//
// Discovery is deliberately not used: the public issuer (e.g.
// http://localhost:8180/realms/folio) is not reachable from inside the
// cluster. Keys come from the internal JWKS URL; the `iss` claim is still
// checked against the public issuer string.
package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"

	"github.com/folio/folio/services/api/internal/httpx"
)

// Principal is the authenticated caller.
type Principal struct {
	Subject       string // Keycloak user id (`sub`)
	Email         string // may be empty (e.g. Apple private relay without email scope)
	EmailVerified bool
	Name          string
	IssuedAt      time.Time
}

// Verifier validates a raw bearer token.
type Verifier interface {
	Verify(ctx context.Context, rawToken string) (Principal, error)
}

// ErrInvalidToken is returned for any token that fails validation.
var ErrInvalidToken = errors.New("auth: invalid token")

// OIDCVerifier validates RS256/ES256 JWTs against a remote JWKS. Unknown key
// ids trigger a refetch, so Keycloak key rotation needs no restart.
type OIDCVerifier struct {
	verifier *oidc.IDTokenVerifier
}

// NewOIDCVerifier builds a verifier. ctx must outlive the verifier: the remote
// key set uses it for background key refreshes.
func NewOIDCVerifier(ctx context.Context, issuer, jwksURL, audience string) *OIDCVerifier {
	ks := oidc.NewRemoteKeySet(ctx, jwksURL)
	v := oidc.NewVerifier(issuer, ks, &oidc.Config{
		ClientID:             audience,
		SupportedSigningAlgs: []string{oidc.RS256, oidc.ES256},
	})
	return &OIDCVerifier{verifier: v}
}

type claims struct {
	Sub               string `json:"sub"`
	Email             string `json:"email"`
	EmailVerified     bool   `json:"email_verified"`
	Name              string `json:"name"`
	PreferredUsername string `json:"preferred_username"`
	Typ               string `json:"typ"`
}

// Verify checks signature, issuer, audience (`aud` must contain the API
// audience), expiry and that the token is a Keycloak access token.
func (v *OIDCVerifier) Verify(ctx context.Context, raw string) (Principal, error) {
	tok, err := v.verifier.Verify(ctx, raw)
	if err != nil {
		return Principal{}, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}
	var c claims
	if err := tok.Claims(&c); err != nil {
		return Principal{}, fmt.Errorf("%w: claims: %v", ErrInvalidToken, err)
	}
	if c.Sub == "" {
		return Principal{}, fmt.Errorf("%w: missing sub", ErrInvalidToken)
	}
	// Keycloak marks access tokens typ=Bearer; refuse ID / refresh tokens.
	if c.Typ != "" && !strings.EqualFold(c.Typ, "Bearer") {
		return Principal{}, fmt.Errorf("%w: token type %q", ErrInvalidToken, c.Typ)
	}
	name := c.Name
	if name == "" {
		name = c.PreferredUsername
	}
	return Principal{Subject: c.Sub, Email: c.Email, EmailVerified: c.EmailVerified, Name: name, IssuedAt: tok.IssuedAt}, nil
}

type ctxKey int

const principalKey ctxKey = iota

// WithPrincipal stores p in ctx.
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey, p)
}

// FromContext returns the authenticated principal.
func FromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey).(Principal)
	return p, ok
}

// Middleware rejects requests without a valid `Authorization: Bearer` token.
func Middleware(v Verifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := r.Header.Get("Authorization")
			scheme, raw, ok := strings.Cut(h, " ")
			if !ok || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(raw) == "" {
				w.Header().Set("WWW-Authenticate", `Bearer realm="folio"`)
				httpx.WriteError(w, r, httpx.Unauthorized("missing bearer token"))
				return
			}
			p, err := v.Verify(r.Context(), strings.TrimSpace(raw))
			if err != nil {
				w.Header().Set("WWW-Authenticate", `Bearer realm="folio", error="invalid_token"`)
				httpx.WriteError(w, r, httpx.Unauthorized("invalid or expired token"))
				return
			}
			next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), p)))
		})
	}
}
