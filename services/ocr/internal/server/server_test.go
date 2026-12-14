package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/folio/folio/services/ocr/internal/provider"
)

type stub struct{ err error }

func (s stub) Name() string { return "stub" }
func (s stub) Extract(context.Context, []provider.ImageInput, []string) (*provider.ExtractedReceipt, error) {
	return nil, s.err
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func post(t *testing.T, h http.Handler, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/internal/v1/extract", bytes.NewReader(b))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func img(data string) map[string]any {
	return map[string]any{"data_base64": base64.StdEncoding.EncodeToString([]byte(data)), "content_type": "image/webp", "page_order": 0}
}

func TestExtractWithMock(t *testing.T) {
	h := New(Options{Provider: &provider.Mock{Date: time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)}, InternalToken: "s3cret", Logger: quiet(),
		Status: func(context.Context) any { return map[string]bool{"reachable": true} }})
	if rec := post(t, h, "", map[string]any{"images": []any{img("x")}}); rec.Code != 401 {
		t.Fatalf("missing token: %d", rec.Code)
	}
	if rec := post(t, h, "wrong", map[string]any{"images": []any{img("x")}}); rec.Code != 401 {
		t.Fatalf("wrong token: %d", rec.Code)
	}
	rec := post(t, h, "s3cret", map[string]any{"images": []any{img("page1"), img("page2")}, "category_hints": []string{"Essentials > Food"}})
	if rec.Code != 200 {
		t.Fatalf("extract: %d %s", rec.Code, rec.Body)
	}
	var res ExtractResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || res.Provider != "mock" || len(res.Receipt.Items) != 7 {
		t.Fatalf("response: %+v %v", res, err)
	}
	for path, want := range map[string]int{"/healthz": 200, "/readyz": 200, "/statusz": 200} {
		r := httptest.NewRecorder()
		h.ServeHTTP(r, httptest.NewRequest("GET", path, nil))
		hasBackend := strings.Contains(r.Body.String(), `"backend"`)
		if r.Code != want || (path == "/statusz") != hasBackend {
			t.Fatalf("%s: %d %s (liveness must not probe the backend)", path, r.Code, r.Body)
		}
	}
}

func TestExtractValidationAndErrorMapping(t *testing.T) {
	h := New(Options{Provider: &provider.Mock{}, Logger: quiet(), MaxRequestBytes: 1 << 20})
	bad := map[string]any{
		"no images":   map[string]any{"images": []any{}},
		"bad base64":  map[string]any{"images": []any{map[string]any{"data_base64": "%%%"}}},
		"unknown key": map[string]any{"images": []any{img("x")}, "extra": 1},
	}
	for name, body := range bad {
		if rec := post(t, h, "", body); rec.Code != 400 {
			t.Errorf("%s: %d", name, rec.Code)
		}
	}
	tooMany := make([]any, MaxImages+1)
	for i := range tooMany {
		tooMany[i] = img("x")
	}
	if rec := post(t, h, "", map[string]any{"images": tooMany}); rec.Code != 400 {
		t.Errorf("too many images: %d", rec.Code)
	}
	if rec := post(t, h, "", map[string]any{"images": []any{img(strings.Repeat("x", 2<<20))}}); rec.Code != 413 {
		t.Errorf("oversized body: %d", rec.Code)
	}
	for err, want := range map[error]int{
		fmt.Errorf("%w: pdf", provider.ErrUnsupportedInput): 415,
		fmt.Errorf("%w: stub", provider.ErrNotImplemented):  501,
		fmt.Errorf("%w: pull it", provider.ErrModelMissing): 503,
		fmt.Errorf("%w: text", provider.ErrNotVisionModel):  503,
		fmt.Errorf("%w: down", provider.ErrUnavailable):     503,
		fmt.Errorf("%w: slow", provider.ErrTimeout):         504,
		fmt.Errorf("%w: junk", provider.ErrBadOutput):       502,
		fmt.Errorf("boom"): 500,
	} {
		rec := post(t, New(Options{Provider: stub{err}, Logger: quiet()}), "", map[string]any{"images": []any{img("x")}})
		if rec.Code != want {
			t.Errorf("%v -> %d want %d", err, rec.Code, want)
		}
	}
}

// TestContractFixture pins the v1 wire contract shared with services/api:
// contract/ocr-extract.v1.json must equal the mock's output exactly.
func TestContractFixture(t *testing.T) {
	h := New(Options{Provider: &provider.Mock{Date: time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)}, Logger: quiet()})
	rec := post(t, h, "", map[string]any{"images": []any{img("page")}})
	var got map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	delete(got, "duration_ms")
	path := filepath.Join("..", "..", "..", "..", "contract", "ocr-extract.v1.json")
	if os.Getenv("UPDATE_CONTRACT") == "1" {
		b, _ := json.MarshalIndent(got, "", "  ")
		if err := os.WriteFile(path, append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture (regenerate with UPDATE_CONTRACT=1): %v", err)
	}
	var want map[string]any
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	gb, _ := json.Marshal(got)
	wb, _ := json.Marshal(want)
	if !bytes.Equal(gb, wb) {
		t.Fatalf("OCR wire contract changed; review and regenerate with UPDATE_CONTRACT=1\n got: %s\nwant: %s", gb, wb)
	}
}
