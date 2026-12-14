package storage_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/folio/folio/services/api/internal/storage"
)

// newS3 connects to the MinIO started by `make test-minio-up`.
func newS3(t *testing.T) *storage.S3 {
	t.Helper()
	ep := os.Getenv("FOLIO_TEST_S3_ENDPOINT")
	if ep == "" {
		if os.Getenv("FOLIO_REQUIRE_S3") == "1" {
			t.Fatal("FOLIO_TEST_S3_ENDPOINT is required (FOLIO_REQUIRE_S3=1)")
		}
		t.Skip("FOLIO_TEST_S3_ENDPOINT not set; run `make test-minio-up`")
	}
	s, err := storage.NewS3(storage.S3Config{
		Endpoint: ep, PublicEndpoint: ep, Region: "us-east-1", Bucket: "folio-test-" + uuid.NewString()[:8],
		AccessKey: "folio-minio", SecretKey: "folio-minio-test", UsePathStyle: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureBucket(context.Background()); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestS3RoundTripSignedURLAndExpiry(t *testing.T) {
	s := newS3(t)
	ctx := context.Background()
	ws := uuid.New()
	key := storage.ReceiptKey(ws, uuid.New(), "webp")
	body := []byte("RIFF....WEBPVP8 fake receipt")
	if err := s.Put(ctx, key, bytes.NewReader(body), int64(len(body)), "image/webp"); err != nil {
		t.Fatal(err)
	}
	// Unknown size streams through a multipart upload.
	big := bytes.Repeat([]byte("x"), 9<<20)
	if err := s.Put(ctx, storage.ExportKey(ws, uuid.New()), io.NopCloser(bytes.NewReader(big)), -1, "application/zip"); err != nil {
		t.Fatalf("streamed put: %v", err)
	}
	rc, err := s.Get(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(rc)
	rc.Close()
	if !bytes.Equal(got, body) {
		t.Fatal("round trip mismatch")
	}
	if _, err := s.Get(ctx, key+"-missing"); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("missing object: %v", err)
	}

	u, err := s.SignedURL(ctx, key, time.Minute, `receipt "1".webp`)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !bytes.Equal(b, body) {
		t.Fatalf("signed GET: %d %q", resp.StatusCode, b)
	}
	if cd := resp.Header.Get("Content-Disposition"); !strings.Contains(cd, `receipt _1_.webp`) {
		t.Fatalf("content-disposition = %q", cd)
	}
	// Tampering with the key invalidates the signature.
	resp, err = http.Get(strings.Replace(u, "receipts/", "receipts/x", 1))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("tampered URL status %d", resp.StatusCode)
	}

	short, err := s.SignedURL(ctx, key, time.Second, "")
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(2500 * time.Millisecond)
	resp, err = http.Get(short)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expired signed URL status %d, want 403", resp.StatusCode)
	}

	n, err := s.DeletePrefix(ctx, storage.WorkspacePrefix(ws))
	if err != nil || n != 2 {
		t.Fatalf("DeletePrefix: %d %v", n, err)
	}
	if err := s.Delete(ctx, key); err != nil {
		t.Fatalf("delete must be idempotent: %v", err)
	}
	if _, err := s.DeletePrefix(ctx, ""); err == nil {
		t.Fatal("empty prefix must be refused")
	}
}
