package storage

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net/url"
	"testing"
	"time"

	gcs "cloud.google.com/go/storage"
)

// TestGCSSignedURLExpiry signs offline with a throwaway service-account key:
// the URL must be V4, GET-only and expire after exactly the configured TTL.
func TestGCSSignedURLExpiry(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pemKey := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})

	opts := gcsSignedURLOptions(5*time.Minute, "receipt.webp")
	if opts.Method != "GET" || opts.Scheme != gcs.SigningSchemeV4 {
		t.Fatalf("options: method %q scheme %v", opts.Method, opts.Scheme)
	}
	opts.GoogleAccessID, opts.PrivateKey = "folio-api@example.iam.gserviceaccount.com", pemKey
	raw, err := gcs.SignedURL("folio-receipts", "ws/attachments/x.webp", opts)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	// Expires is "now + ttl" measured again at signing, then truncated.
	if got := q.Get("X-Goog-Expires"); got != "300" && got != "299" {
		t.Errorf("X-Goog-Expires = %q, want 300s (5m TTL)", got)
	}
	if q.Get("X-Goog-Algorithm") != "GOOG4-RSA-SHA256" || q.Get("X-Goog-Signature") == "" {
		t.Errorf("not a V4 signature: %s", raw)
	}
	if cd := q.Get("response-content-disposition"); cd == "" {
		t.Error("download name not carried as response-content-disposition")
	}
}
