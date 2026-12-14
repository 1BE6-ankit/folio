package keycloak

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDeleteUserUsesClientCredentials(t *testing.T) {
	var deleted string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/realms/folio/protocol/openid-connect/token":
			_ = r.ParseForm()
			if r.Form.Get("grant_type") != "client_credentials" || r.Form.Get("client_id") != "folio-api-admin" || r.Form.Get("client_secret") != "s3cret" {
				http.Error(w, "bad client", 401)
				return
			}
			_, _ = w.Write([]byte(`{"access_token":"admin-token","token_type":"Bearer"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/admin/realms/folio/users/user-1":
			if r.Header.Get("Authorization") != "Bearer admin-token" {
				http.Error(w, "no auth", 401)
				return
			}
			deleted = "user-1"
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodDelete:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	a := &Admin{BaseURL: srv.URL, Realm: "folio", ClientID: "folio-api-admin", ClientSecret: "s3cret"}
	if err := a.DeleteUser(context.Background(), "user-1"); err != nil || deleted != "user-1" {
		t.Fatalf("delete: %v (%q)", err, deleted)
	}
	if err := a.DeleteUser(context.Background(), "already-gone"); err != nil {
		t.Fatalf("404 must count as success: %v", err)
	}
	bad := &Admin{BaseURL: srv.URL, Realm: "folio", ClientID: "folio-api-admin", ClientSecret: "wrong"}
	if err := bad.DeleteUser(context.Background(), "user-1"); err == nil {
		t.Fatal("bad credentials must fail")
	}
}
