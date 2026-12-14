package config

import (
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	for _, k := range []string{"API_PORT", "SIGNED_URL_TTL", "S3_USE_PATH_STYLE", "CORS_ALLOWED_ORIGINS"} {
		t.Setenv(k, "")
	}
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Port != 8080 {
		t.Errorf("Port = %d, want 8080", cfg.Port)
	}
	if cfg.SignedURLTTL != 5*time.Minute {
		t.Errorf("SignedURLTTL = %v, want 5m", cfg.SignedURLTTL)
	}
	if !cfg.S3UsePathStyle {
		t.Error("S3UsePathStyle = false, want true")
	}
}

func TestLoadOverrides(t *testing.T) {
	t.Setenv("API_PORT", "9999")
	t.Setenv("CORS_ALLOWED_ORIGINS", " http://a.test , ,http://b.test ")
	t.Setenv("KEYCLOAK_ISSUER_URL", "http://localhost:8180/realms/folio")
	t.Setenv("KEYCLOAK_JWKS_URL", "http://keycloak:8080/realms/folio/protocol/openid-connect/certs")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Port != 9999 {
		t.Errorf("Port = %d, want 9999", cfg.Port)
	}
	if got := cfg.CORSAllowedOrigins; len(got) != 2 || got[0] != "http://a.test" || got[1] != "http://b.test" {
		t.Errorf("CORSAllowedOrigins = %q", got)
	}
	if cfg.KeycloakIssuerURL == cfg.KeycloakJWKSURL {
		t.Error("issuer and JWKS URLs must be independently configurable")
	}
}

func TestLoadRejectsInvalid(t *testing.T) {
	cases := map[string]string{"API_PORT": "abc", "SIGNED_URL_TTL": "5 minutes", "S3_USE_PATH_STYLE": "maybe"}
	for k, v := range cases {
		t.Run(k, func(t *testing.T) {
			t.Setenv(k, v)
			if _, err := Load(); err == nil {
				t.Errorf("expected error for %s=%q", k, v)
			}
		})
	}
}
