package ocrclient

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestContractFixtureDecodes reads the golden v1 response written by
// services/ocr's TestContractFixture: if the OCR wire format drifts, this
// fails on the API side too.
func TestContractFixtureDecodes(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contract", "ocr-extract.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var r Result
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		t.Fatalf("contract fixture does not decode strictly: %v", err)
	}
	if r.Provider != "mock" || r.Receipt.CurrencyCode != "EUR" || len(r.Receipt.Items) != 7 || r.Receipt.Items[1].DiscountMinor != 50 ||
		r.Receipt.Items[2].Quantity != 0.455 || r.Receipt.RawTotalMinor != 1231 {
		t.Fatalf("fixture content: %+v", r.Receipt)
	}
}

func TestExtractRequestAndErrors(t *testing.T) {
	var seen map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, `{"error":{"code":"unauthorized","message":"no"}}`, 401)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&seen)
		w.Write([]byte(`{"provider":"mock","duration_ms":3,"receipt":{"merchant_name":"Penny","items":[]}}`))
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, Token: "tok"}
	res, err := c.Extract(context.Background(), []Page{{Data: []byte("img"), ContentType: "image/webp", PageOrder: 1}}, []string{"Food"})
	if err != nil || res.Receipt.MerchantName != "Penny" {
		t.Fatalf("%+v %v", res, err)
	}
	img := seen["images"].([]any)[0].(map[string]any)
	if d, _ := base64.StdEncoding.DecodeString(img["data_base64"].(string)); string(d) != "img" || img["page_order"].(float64) != 1 {
		t.Fatalf("request: %v", seen)
	}
	bad := &Client{BaseURL: srv.URL, Token: "wrong"}
	_, err = bad.Extract(context.Background(), []Page{{Data: []byte("x")}}, nil)
	var e *Error
	if !errors.As(err, &e) || e.Status != 401 || e.Transient() {
		t.Fatalf("auth error: %v", err)
	}
}

func TestErrorClassification(t *testing.T) {
	for code, transient := range map[string]bool{"provider_unavailable": true, "timeout": false, "bad_model_output": true,
		"model_unavailable": false, "not_implemented": false, "unsupported_input": false} {
		status := 503
		if code == "unsupported_input" {
			status = 415
		}
		if (&Error{Status: status, Code: code}).Transient() != transient {
			t.Errorf("%s transient != %v", code, transient)
		}
	}
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
		case <-r.Context().Done():
		}
	}))
	defer slow.Close()
	_, err := (&Client{BaseURL: slow.URL, Timeout: 200 * time.Millisecond}).Extract(context.Background(), []Page{{Data: []byte("x")}}, nil)
	var e *Error
	if !errors.As(err, &e) || e.Code != "timeout" || e.Transient() {
		t.Fatalf("timeout: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (&Client{BaseURL: slow.URL}).Extract(ctx, []Page{{Data: []byte("x")}}, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation must surface as context.Canceled: %v", err)
	}
}
