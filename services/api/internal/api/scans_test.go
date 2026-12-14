package api_test

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/folio/folio/services/api/internal/db/gen"
)

type sseEvent struct {
	Event string
	Data  json.RawMessage
}

// readSSE consumes /scans/{id}/events until the server ends the stream.
func (u *user) readSSE(scanID uuid.UUID) []sseEvent {
	u.h.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", u.h.srv.URL+u.w("/scans/%s/events", scanID), nil)
	req.Header.Set("Authorization", "Bearer "+u.token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		u.h.t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		u.h.t.Fatalf("sse: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	var events []sseEvent
	var cur sseEvent
	sc := bufio.NewScanner(res.Body)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "event: "):
			cur.Event = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			cur.Data = json.RawMessage(strings.TrimPrefix(line, "data: "))
		case line == "" && cur.Event != "":
			events = append(events, cur)
			cur = sseEvent{}
		}
	}
	if ctx.Err() != nil {
		u.h.t.Fatal("SSE stream did not terminate")
	}
	return events
}

type scanJob struct {
	ID           uuid.UUID `json:"id"`
	Status       string    `json:"status"`
	Attempts     int       `json:"attempts"`
	Provider     string    `json:"provider"`
	ErrorMessage *string   `json:"error_message"`
	Result       *struct {
		MerchantName       string `json:"merchant_name"`
		NormalizedMerchant string `json:"normalized_merchant"`
		TransactionDate    string `json:"transaction_date"`
		CurrencyCode       string `json:"currency_code"`
		CurrencyDetected   bool   `json:"currency_detected"`
		RawTotalMinor      int64  `json:"raw_total_minor"`
		ComputedTotalMinor int64  `json:"computed_total_minor"`
		TotalMatches       bool   `json:"total_matches"`
		Warnings           []string
		Items              []struct {
			RawName             string     `json:"raw_name"`
			Quantity            string     `json:"quantity"`
			GrossAmountMinor    int64      `json:"gross_amount_minor"`
			DiscountAmountMinor int64      `json:"discount_amount_minor"`
			CategoryID          *uuid.UUID `json:"category_id"`
			CategorySource      string     `json:"category_source"`
			SuggestedCategoryID *uuid.UUID `json:"suggested_category_id"`
			DefaultMapping      *struct {
				CategoryID    uuid.UUID `json:"category_id"`
				MerchantMatch bool      `json:"merchant_match"`
			} `json:"default_mapping"`
			AlternativeMappings []struct {
				CategoryID uuid.UUID `json:"category_id"`
			} `json:"alternative_mappings"`
		} `json:"items"`
		AttachmentIDs []uuid.UUID     `json:"attachment_ids"`
		BillDraft     json.RawMessage `json:"bill_draft"`
	} `json:"result"`
}

func (u *user) uploadPages(n int) []uuid.UUID {
	u.h.t.Helper()
	var ids []uuid.UUID
	for i := 0; i < n; i++ {
		r := u.upload(map[string][]byte{"page.png": pngBytes(u.h.t)}, nil)
		var l attachmentList
		r.json(u.h.t, &l)
		ids = append(ids, l.Attachments[0].ID)
	}
	return ids
}

// TestScanEndToEndEnrichment: upload -> scan -> SSE -> enriched result with
// top-5 mapping history -> the bill draft posts as a real bill.
func TestScanEndToEndEnrichment(t *testing.T) {
	h := newHarness(t)
	u := h.newUser("scanner")
	c := u.seed()
	// History: "Bio Blattspinat" at Penny mapped to six categories over time.
	for i, name := range []string{"Dairy", "Bakery", "Snacks", "Drinks", "Fruits", "Vegetables"} {
		u.createBill(map[string]any{"merchant_name": "Penny Markt", "transaction_date": "2026-10-0" + string(rune('1'+i)),
			"items": []any{item("BIO Blattspinat", c[name].ID, 199)}})
	}
	pages := u.uploadPages(2)
	var job scanJob
	u.mustJSON("POST", u.w("/scans"), map[string]any{"attachment_ids": pages}, 202, &job)
	if job.Status != "pending" || job.Provider != "pending" {
		t.Fatalf("new job: %+v", job)
	}
	events := u.readSSE(job.ID)
	if len(events) < 2 || events[0].Event != "status" || events[len(events)-1].Event != "completed" {
		var names []string
		for _, e := range events {
			names = append(names, e.Event)
		}
		t.Fatalf("event sequence: %v", names)
	}
	if err := json.Unmarshal(events[len(events)-1].Data, &job); err != nil {
		t.Fatal(err)
	}
	r := job.Result
	if job.Status != "completed" || job.Provider != "mock" || r == nil {
		t.Fatalf("completed job: %+v", job)
	}
	if r.NormalizedMerchant != "penny markt" || r.CurrencyCode != "EUR" || !r.CurrencyDetected || r.TransactionDate != "2026-11-03" ||
		r.RawTotalMinor != 1231 || r.ComputedTotalMinor != 1231 || !r.TotalMatches || len(r.AttachmentIDs) != 2 {
		t.Fatalf("result header: %+v", r)
	}
	spinat := r.Items[0]
	if spinat.CategorySource != "mapping" || spinat.DefaultMapping == nil || spinat.DefaultMapping.CategoryID != c["Vegetables"].ID ||
		!spinat.DefaultMapping.MerchantMatch || len(spinat.AlternativeMappings) != 4 || *spinat.CategoryID != c["Vegetables"].ID {
		t.Fatalf("spinat enrichment: %+v", spinat)
	}
	if spinat.AlternativeMappings[0].CategoryID != c["Fruits"].ID || spinat.AlternativeMappings[3].CategoryID != c["Bakery"].ID {
		t.Fatal("alternatives must be most-recent first")
	}
	melon, toipa, leergut := r.Items[1], r.Items[3], r.Items[6]
	if melon.CategorySource != "model_suggestion" || *melon.CategoryID != c["Fruits"].ID || melon.DiscountAmountMinor != 50 {
		t.Fatalf("melon: %+v", melon)
	}
	if *toipa.SuggestedCategoryID != c["Household"].ID || leergut.GrossAmountMinor != -75 || r.Items[2].Quantity != "0.455" {
		t.Fatalf("toipa/leergut/bananen: %+v %+v %+v", toipa, leergut, r.Items[2])
	}
	// GET returns the same result.
	var again scanJob
	u.mustJSON("GET", u.w("/scans/%s", job.ID), nil, 200, &again)
	if again.Status != "completed" || again.Result == nil || len(again.Result.Items) != 7 {
		t.Fatalf("GET scan: %+v", again)
	}
	// The draft is POST-able as-is (every line resolved a category here).
	var draft map[string]any
	_ = json.Unmarshal(r.BillDraft, &draft)
	b := u.createBill(draft)
	if b.EffectiveAmountMinor != 1231 || b.ItemCount != 7 || len(b.Attachments) != 2 {
		t.Fatalf("bill from draft: %+v", b)
	}
	// SSE on a finished job: one terminal event, then the stream ends.
	if ev := u.readSSE(job.ID); len(ev) != 1 || ev[0].Event != "completed" {
		t.Fatalf("replay on completed job: %v", ev)
	}
}

func TestScanFailuresAreUserSafe(t *testing.T) {
	var calls atomic.Int32
	code := atomic.Value{}
	code.Store("provider_unavailable")
	ocr := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		c := code.Load().(string)
		status := 503
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"error":{"code":"` + c + `","message":"ollama: dial tcp 10.0.0.7:11434: connection refused"}}`))
	})
	h := newHarnessWith(t, harnessOpts{ocr: ocr})
	u := h.newUser("unlucky")
	var job scanJob
	u.mustJSON("POST", u.w("/scans"), map[string]any{"attachment_ids": u.uploadPages(1)}, 202, &job)
	events := u.readSSE(job.ID)
	if last := events[len(events)-1]; last.Event != "failed" {
		t.Fatalf("expected failed event, got %v", last.Event)
	}
	_ = json.Unmarshal(events[len(events)-1].Data, &job)
	if calls.Load() != 3 {
		t.Fatalf("transient failures must be retried 3 times, got %d", calls.Load())
	}
	if job.ErrorMessage == nil || !strings.Contains(*job.ErrorMessage, "temporarily unavailable") || strings.Contains(*job.ErrorMessage, "10.0.0.7") {
		t.Fatalf("user-facing message leaks internals or is wrong: %v", job.ErrorMessage)
	}

	// Missing vision model: permanent, no retries, explains the cause.
	calls.Store(0)
	code.Store("model_unavailable")
	u.mustJSON("POST", u.w("/scans"), map[string]any{"attachment_ids": u.uploadPages(1)}, 202, &job)
	events = u.readSSE(job.ID)
	_ = json.Unmarshal(events[len(events)-1].Data, &job)
	if calls.Load() != 1 || job.Status != "failed" || !strings.Contains(*job.ErrorMessage, "missing or cannot read images") {
		t.Fatalf("model missing: calls=%d %+v", calls.Load(), job)
	}

	// PDF-only scans fail without calling OCR.
	calls.Store(0)
	pdf := []byte("%PDF-1.7\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n")
	r := u.upload(map[string][]byte{"invoice.pdf": pdf}, nil)
	var l attachmentList
	r.json(t, &l)
	u.mustJSON("POST", u.w("/scans"), map[string]any{"attachment_ids": []any{l.Attachments[0].ID}}, 202, &job)
	events = u.readSSE(job.ID)
	_ = json.Unmarshal(events[len(events)-1].Data, &job)
	if calls.Load() != 0 || job.Status != "failed" || !strings.Contains(*job.ErrorMessage, "PDF") {
		t.Fatalf("pdf-only: calls=%d %+v", calls.Load(), job)
	}

	// Validation.
	for _, body := range []map[string]any{{"attachment_ids": []any{}}, {"attachment_ids": []any{uuid.New()}},
		{"attachment_ids": []any{l.Attachments[0].ID, l.Attachments[0].ID}}} {
		if r := u.req("POST", u.w("/scans"), body); r.status != 422 {
			t.Fatalf("bad scan request %v: %d", body, r.status)
		}
	}
}

// TestScanSSESurvivesServerWriteTimeout: the stream lifts the server's write
// deadline, so slow vision models do not cut the connection.
func TestScanSSESurvivesServerWriteTimeout(t *testing.T) {
	h := newHarnessWith(t, harnessOpts{ocr: fixtureOCR(t, 2500*time.Millisecond), writeTimeout: time.Second})
	u := h.newUser("patient")
	u.seed()
	var job scanJob
	u.mustJSON("POST", u.w("/scans"), map[string]any{"attachment_ids": u.uploadPages(1)}, 202, &job)
	start := time.Now()
	events := u.readSSE(job.ID)
	if time.Since(start) < 2*time.Second {
		t.Fatal("test did not outlast the write timeout")
	}
	if events[len(events)-1].Event != "completed" {
		t.Fatalf("stream cut before completion: %v", events)
	}
	statuses := map[string]bool{}
	for _, e := range events {
		var j scanJob
		_ = json.Unmarshal(e.Data, &j)
		statuses[j.Status] = true
	}
	if !statuses["processing"] {
		t.Fatal("expected a processing status event during the slow scan")
	}
}

func TestScanTenantIsolationAndStaleRequeue(t *testing.T) {
	h := newHarnessWith(t, harnessOpts{noWorkers: true})
	alice, bob := h.newUser("alice"), h.newUser("bob")
	pages := alice.uploadPages(1)
	if r := bob.req("POST", bob.w("/scans"), map[string]any{"attachment_ids": pages}); r.status != 422 {
		t.Fatalf("scan of foreign attachment: %d", r.status)
	}
	var job scanJob
	alice.mustJSON("POST", alice.w("/scans"), map[string]any{"attachment_ids": pages}, 202, &job)
	if r := bob.req("GET", bob.w("/scans/%s", job.ID), nil); r.status != 404 {
		t.Fatalf("foreign scan visible: %d", r.status)
	}
	// A worker claims the job and dies.
	if _, err := h.svc.Q.ClaimNextScanJob(context.Background()); err != nil {
		t.Fatal(err)
	}
	h.svc.Cfg.ScanStaleAfter = time.Millisecond
	time.Sleep(20 * time.Millisecond)
	n, err := h.svc.RequeueStaleScans(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("requeue: %d %v", n, err)
	}
	alice.mustJSON("GET", alice.w("/scans/%s", job.ID), nil, 200, &job)
	if job.Status != "pending" || job.Attempts != 1 {
		t.Fatalf("requeued job: %+v", job)
	}
	// The dead worker's heartbeat now finds nothing to refresh, so it would
	// abandon its attempt instead of writing a result over the requeued job.
	if n, err := h.svc.Q.TouchScanJob(context.Background(), gen.TouchScanJobParams{WorkspaceID: alice.ws, ID: job.ID}); err != nil || n != 0 {
		t.Fatalf("heartbeat on a requeued job: %d %v", n, err)
	}
	// A live worker's heartbeat keeps a long job from being treated as stale.
	claimed, err := h.svc.Q.ClaimNextScanJob(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	h.svc.Cfg.ScanStaleAfter = 300 * time.Millisecond
	time.Sleep(200 * time.Millisecond)
	if n, _ := h.svc.Q.TouchScanJob(context.Background(), gen.TouchScanJobParams{WorkspaceID: alice.ws, ID: claimed.ID}); n != 1 {
		t.Fatal("heartbeat on a processing job must succeed")
	}
	time.Sleep(200 * time.Millisecond) // 400ms since claim, 200ms since heartbeat
	if n, _ := h.svc.RequeueStaleScans(context.Background()); n != 0 {
		t.Fatal("a heartbeating job must not be requeued")
	}
}
