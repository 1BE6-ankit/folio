package provider

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/folio/folio/services/ocr/internal/receipt"
)

func pngPage(t *testing.T) ImageInput {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 60))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	img.Set(1, 1, color.RGBA{255, 0, 0, 128})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return ImageInput{Data: b.Bytes(), ContentType: "image/png"}
}

type fakeOllama struct {
	caps      []string
	missing   bool
	chatCode  int
	content   string
	delay     time.Duration
	chatCalls atomic.Int32
	lastReq   chatRequest
}

func (f *fakeOllama) server(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/show":
			if f.missing {
				http.Error(w, `{"error":"model not found"}`, 404)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"capabilities": f.caps})
		case "/api/chat":
			f.chatCalls.Add(1)
			_ = json.NewDecoder(r.Body).Decode(&f.lastReq)
			if f.delay > 0 {
				select {
				case <-time.After(f.delay):
				case <-r.Context().Done():
					return
				}
			}
			if f.chatCode != 0 {
				http.Error(w, "boom", f.chatCode)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"message": map[string]string{"role": "assistant", "content": f.content}, "done": true})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

const modelReply = "Here is the receipt:\n```json\n" + `{"merchant_name":"Lidl","transaction_date":"14.12.26","currency":"EUR",
 "lines":[{"text":"Brot","amount":"1,29","kind":"item","page":1,"suggested_category":"Bakery","confidence":0.91},
          {"text":"Rabatt","amount":"0,30-","kind":"discount","page":1},
          {"text":"Leergut","amount":"0,25","kind":"deposit_return","page":2}],
 "total":"0,74"}` + "\n```\nDone."

func TestOllamaRequestShapeAndNormalization(t *testing.T) {
	f := &fakeOllama{caps: []string{"completion", "vision"}, content: modelReply}
	o := NewOllama(OllamaConfig{BaseURL: f.server(t).URL + "/", Model: "qwen2.5vl:7b", Structured: true})
	r, err := o.Extract(context.Background(), []ImageInput{pngPage(t), pngPage(t)}, []string{"Essentials > Food > Bakery"})
	if err != nil {
		t.Fatal(err)
	}
	req := f.lastReq
	if req.Model != "qwen2.5vl:7b" || req.Stream || req.Options["temperature"] != float64(0) || req.KeepAlive == "" {
		t.Fatalf("request: %+v", req)
	}
	if schema, ok := req.Format.(map[string]any); !ok || schema["type"] != "object" {
		t.Fatalf("format must be the JSON schema, got %T", req.Format)
	}
	user := req.Messages[1]
	if len(user.Images) != 2 || !strings.Contains(user.Content, "2 image(s)") || !strings.Contains(user.Content, "Essentials > Food > Bakery") {
		t.Fatalf("user message: %d images, %q", len(user.Images), user.Content)
	}
	jpg, _ := base64.StdEncoding.DecodeString(user.Images[0])
	if !bytes.HasPrefix(jpg, []byte{0xFF, 0xD8, 0xFF}) {
		t.Fatal("pages must be sent to Ollama as JPEG")
	}
	if r.MerchantName != "Lidl" || r.TransactionDate != "2026-12-14" || len(r.Items) != 2 ||
		r.Items[0].DiscountMinor != 30 || r.Items[1].GrossAmountMinor != -25 || r.RawTotalMinor != 74 || len(r.Warnings) != 0 {
		t.Fatalf("normalized: %+v", r)
	}
	if r.Items[0].Confidence != 0.91 || r.Items[1].Confidence != 0.8 || o.Name() != "ollama:qwen2.5vl:7b" {
		t.Fatal("confidence / name")
	}
	// Plain "json" format when structured outputs are disabled.
	o2 := NewOllama(OllamaConfig{BaseURL: f.server(t).URL, Model: "m"})
	if _, err := o2.Extract(context.Background(), []ImageInput{pngPage(t)}, nil); err != nil || f.lastReq.Format != "json" {
		t.Fatalf("json format: %v %v", err, f.lastReq.Format)
	}
}

func TestOllamaVisionGuard(t *testing.T) {
	text := &fakeOllama{caps: []string{"completion", "tools"}, content: modelReply}
	o := NewOllama(OllamaConfig{BaseURL: text.server(t).URL, Model: "qwen2.5:7b"})
	if _, err := o.Extract(context.Background(), []ImageInput{pngPage(t)}, nil); !errors.Is(err, ErrNotVisionModel) {
		t.Fatalf("text-only model: %v", err)
	}
	if text.chatCalls.Load() != 0 {
		t.Fatal("a text-only model must never be asked to read images")
	}
	missing := &fakeOllama{missing: true}
	o = NewOllama(OllamaConfig{BaseURL: missing.server(t).URL, Model: "qwen2.5vl:7b"})
	_, err := o.Extract(context.Background(), []ImageInput{pngPage(t)}, nil)
	if !errors.Is(err, ErrModelMissing) || !strings.Contains(err.Error(), "ollama pull qwen2.5vl:7b") {
		t.Fatalf("missing model: %v", err)
	}
	st := o.Status(context.Background())
	if !st.Reachable || st.Installed || st.Vision {
		t.Fatalf("status: %+v", st)
	}
	legacy := &fakeOllama{caps: nil, content: modelReply}
	o = NewOllama(OllamaConfig{BaseURL: legacy.server(t).URL, Model: "llava"})
	if _, err := o.Extract(context.Background(), []ImageInput{pngPage(t)}, nil); err != nil {
		t.Fatalf("older Ollama without capabilities: %v", err)
	}
}

func TestOllamaErrors(t *testing.T) {
	cases := map[string]struct {
		f    *fakeOllama
		want error
	}{
		"server error":  {&fakeOllama{caps: []string{"vision"}, chatCode: 500}, ErrUnavailable},
		"bad request":   {&fakeOllama{caps: []string{"vision"}, chatCode: 400}, ErrBadOutput},
		"garbage reply": {&fakeOllama{caps: []string{"vision"}, content: "I cannot read this receipt."}, ErrBadOutput},
		"timeout":       {&fakeOllama{caps: []string{"vision"}, content: modelReply, delay: 2 * time.Second}, ErrTimeout},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			o := NewOllama(OllamaConfig{BaseURL: c.f.server(t).URL, Model: "m", Timeout: 500 * time.Millisecond})
			if _, err := o.Extract(context.Background(), []ImageInput{pngPage(t)}, nil); !errors.Is(err, c.want) {
				t.Fatalf("got %v want %v", err, c.want)
			}
		})
	}
	down := httptest.NewServer(http.NotFoundHandler())
	url := down.URL
	down.Close()
	o := NewOllama(OllamaConfig{BaseURL: url, Model: "m"})
	if _, err := o.Extract(context.Background(), []ImageInput{pngPage(t)}, nil); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unreachable: %v", err)
	}
	ok := &fakeOllama{caps: []string{"vision"}, content: modelReply}
	o = NewOllama(OllamaConfig{BaseURL: ok.server(t).URL, Model: "m"})
	pdf := ImageInput{Data: []byte("%PDF-1.7 ..."), ContentType: "application/pdf"}
	if _, err := o.Extract(context.Background(), []ImageInput{pdf}, nil); !errors.Is(err, ErrUnsupportedInput) {
		t.Fatalf("pdf: %v", err)
	}
	if _, err := o.Extract(context.Background(), []ImageInput{{Data: []byte("not an image")}}, nil); !errors.Is(err, ErrUnsupportedInput) {
		t.Fatalf("garbage image: %v", err)
	}
}

func TestMockIsDeterministicAndReconciles(t *testing.T) {
	m := &Mock{Date: time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)}
	a, err := m.Extract(context.Background(), []ImageInput{pngPage(t)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := m.Extract(context.Background(), []ImageInput{pngPage(t), pngPage(t)}, []string{"x"})
	if !reflect.DeepEqual(a, b) {
		t.Fatal("mock must be deterministic")
	}
	if len(a.Warnings) != 0 || a.RawTotalMinor != 1231 || receipt.Computed(*a) != 1231 || len(a.Items) != 7 || a.TransactionDate != "2026-11-03" {
		t.Fatalf("mock receipt: %+v", a)
	}
	if a.Items[1].DiscountMinor != 50 || a.Items[2].Quantity != 0.455 || a.Items[6].GrossAmountMinor != -75 || a.Items[4].RawName != "Milch 1,5%" {
		t.Fatalf("mock items: %+v", a.Items)
	}
	if _, err := (CloudStub{}).Extract(context.Background(), nil, nil); !errors.Is(err, ErrNotImplemented) {
		t.Fatal("cloud stub must be not-implemented")
	}
}

// TestRealOllamaStructuredOutput talks to a real local Ollama with a TEXT
// model and a receipt transcription (no images): it verifies the structured
// output schema and parser against genuine model output. Opt-in:
//
//	FOLIO_TEST_OLLAMA_URL=http://localhost:11434 FOLIO_TEST_OLLAMA_TEXT_MODEL=qwen2.5:7b
func TestRealOllamaStructuredOutput(t *testing.T) {
	url, model := os.Getenv("FOLIO_TEST_OLLAMA_URL"), os.Getenv("FOLIO_TEST_OLLAMA_TEXT_MODEL")
	if url == "" || model == "" {
		t.Skip("set FOLIO_TEST_OLLAMA_URL and FOLIO_TEST_OLLAMA_TEXT_MODEL")
	}
	o := NewOllama(OllamaConfig{BaseURL: url, Model: model, Structured: true, Timeout: 3 * time.Minute})
	receiptText := "PENNY Markt GmbH\nDatum 03.11.26\nBio Blattspinat 1,99 A\nWassermelone 4,49 A\nPreisvorteil -0,50\nPfand 0,25 B\nSUMME EUR 6,23\nEC-Karte 6,23"
	body, _ := json.Marshal(chatRequest{Model: model, Stream: false, Format: responseSchema, KeepAlive: "1m",
		Options:  map[string]any{"temperature": 0},
		Messages: []chatMessage{{Role: "system", Content: systemPrompt}, {Role: "user", Content: "Transcribe this receipt text:\n" + receiptText}}})
	var resp chatResponse
	if err := o.post(context.Background(), "/api/chat", body, &resp); err != nil {
		t.Fatal(err)
	}
	raw, err := ParseModelJSON(resp.Message.Content)
	if err != nil {
		t.Fatalf("real model output did not parse: %v\n%s", err, resp.Message.Content)
	}
	r := receipt.Normalize(raw, 0.8)
	t.Logf("real %s output normalized: merchant=%q date=%s items=%d total=%d computed=%d warnings=%v",
		model, r.MerchantName, r.TransactionDate, len(r.Items), r.RawTotalMinor, receipt.Computed(r), r.Warnings)
	if r.RawTotalMinor != 623 || len(r.Items) < 2 || r.TransactionDate != "2026-11-03" {
		t.Fatalf("unexpected normalization of real model output: %+v", r)
	}
}
