// Package keycloak talks to the Keycloak Admin REST API with the confidential
// folio-api-admin service account (client credentials). Folio only needs to
// delete users for GDPR erasure.
package keycloak

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// UserDeleter removes an identity from the IdP.
type UserDeleter interface {
	DeleteUser(ctx context.Context, subject string) error
}

// Admin is a minimal Admin API client.
type Admin struct {
	BaseURL      string // e.g. http://keycloak:8080
	Realm        string
	ClientID     string
	ClientSecret string
	HTTP         *http.Client
}

func (a *Admin) client() *http.Client {
	if a.HTTP != nil {
		return a.HTTP
	}
	return &http.Client{Timeout: 10 * time.Second}
}

func (a *Admin) token(ctx context.Context) (string, error) {
	form := url.Values{"grant_type": {"client_credentials"}, "client_id": {a.ClientID}, "client_secret": {a.ClientSecret}}
	u := fmt.Sprintf("%s/realms/%s/protocol/openid-connect/token", strings.TrimRight(a.BaseURL, "/"), url.PathEscape(a.Realm))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := a.client().Do(req)
	if err != nil {
		return "", fmt.Errorf("keycloak: token: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("keycloak: token: status %d", resp.StatusCode)
	}
	var body struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || body.AccessToken == "" {
		return "", errors.New("keycloak: token: malformed response")
	}
	return body.AccessToken, nil
}

// DeleteUser deletes the Keycloak user whose id is subject. A user that is
// already gone counts as success.
func (a *Admin) DeleteUser(ctx context.Context, subject string) error {
	tok, err := a.token(ctx)
	if err != nil {
		return err
	}
	u := fmt.Sprintf("%s/admin/realms/%s/users/%s", strings.TrimRight(a.BaseURL, "/"), url.PathEscape(a.Realm), url.PathEscape(subject))
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := a.client().Do(req)
	if err != nil {
		return fmt.Errorf("keycloak: delete user: %w", err)
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusNotFound {
		return nil
	}
	return fmt.Errorf("keycloak: delete user: status %d", resp.StatusCode)
}
