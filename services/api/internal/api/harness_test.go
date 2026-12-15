package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/folio/folio/services/api/internal/api"
	"github.com/folio/folio/services/api/internal/auth"
	"github.com/folio/folio/services/api/internal/auth/authtest"
	"github.com/folio/folio/services/api/internal/db/dbtest"
	"github.com/folio/folio/services/api/internal/domain/money"
	"github.com/folio/folio/services/api/internal/fx"
	"github.com/folio/folio/services/api/internal/media"
	"github.com/folio/folio/services/api/internal/media/mediatest"
	"github.com/folio/folio/services/api/internal/ocrclient"
	"github.com/folio/folio/services/api/internal/service"
	"github.com/folio/folio/services/api/internal/storage"
)

// fakeFX serves fixed rates (no network in tests).
type fakeFX struct{ rates map[string]string }

func (f fakeFX) Rate(_ context.Context, from, to string, date time.Time) (fx.Quote, error) {
	if from == to {
		return fx.Quote{From: from, To: to, RequestedDate: date, Date: date, Rate: money.RateOne}, nil
	}
	s, ok := f.rates[from+to]
	if !ok {
		return fx.Quote{}, fx.ErrUnavailable
	}
	r, _ := money.ParseRate(s)
	return fx.Quote{From: from, To: to, RequestedDate: date, Date: date, Rate: r}, nil
}

// fakeIdP records Keycloak deletions.
type fakeIdP struct {
	mu      sync.Mutex
	deleted []string
}

func (f *fakeIdP) DeleteUser(_ context.Context, sub string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, sub)
	return nil
}

type harness struct {
	t      *testing.T
	srv    *httptest.Server
	svc    *service.Service
	store  *storage.Memory
	idp    *fakeIdP
	issuer *authtest.IssuerServer
	now    time.Time
	reg    *prometheus.Registry
}

// harnessOpts tunes the scan pipeline for a test.
type harnessOpts struct {
	ocr          http.Handler  // fake services/ocr (default: serves the contract fixture)
	noWorkers    bool          // do not start scan workers
	writeTimeout time.Duration // API server WriteTimeout (0 = none)
}

// newHarness starts the full API over a fresh, migrated PostgreSQL database.
// The service clock is the real clock (the DB stamps created_at with now()).
func newHarness(t *testing.T) *harness { return newHarnessWith(t, harnessOpts{}) }

func newHarnessWith(t *testing.T, o harnessOpts) *harness {
	t.Helper()
	pool := dbtest.New(t)
	is := authtest.New(t)
	h := &harness{t: t, store: storage.NewMemory(), idp: &fakeIdP{}, issuer: is,
		now: time.Now().UTC()}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h.svc = service.New(pool, h.store, media.New(media.Config{}),
		fakeFX{rates: map[string]string{"USDEUR": "0.92345678", "JPYEUR": "0.0061", "CHFEUR": "1.0625"}},
		h.idp, log, service.Config{SignedURLTTL: 5 * time.Minute, ScanRetryBackoff: 20 * time.Millisecond,
			ScanPollEvery: 50 * time.Millisecond, SSEPollEvery: 50 * time.Millisecond, SSEHeartbeat: 200 * time.Millisecond})
	if o.ocr == nil {
		o.ocr = fixtureOCR(t, 0)
	}
	ocrSrv := httptest.NewServer(o.ocr)
	t.Cleanup(ocrSrv.Close)
	h.svc.OCR = &ocrclient.Client{BaseURL: ocrSrv.URL, Timeout: 30 * time.Second}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() { cancel(); h.svc.Close() })
	if !o.noWorkers {
		h.svc.StartScanWorkers(ctx, 1)
	}
	verifier := auth.NewOIDCVerifier(context.Background(), authtest.Issuer, is.JWKSURL, authtest.Audience)
	h.reg = prometheus.NewRegistry()
	h.srv = httptest.NewUnstartedServer(api.NewRouter(api.Options{Service: h.svc, Verifier: verifier, Logger: log, Registry: h.reg,
		AllowedOrigins: []string{"http://localhost:5173"}, Ready: func(ctx context.Context) error { return pool.Ping(ctx) }}))
	h.srv.Config.WriteTimeout = o.writeTimeout
	h.srv.Start()
	t.Cleanup(h.srv.Close)
	return h
}

// fixtureOCR is a fake services/ocr serving the golden v1 contract fixture
// (the exact output of the real OCR service's mock provider).
func fixtureOCR(t *testing.T, delay time.Duration) http.Handler {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contract", "ocr-extract.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/v1/extract" {
			http.NotFound(w, r)
			return
		}
		if delay > 0 {
			select {
			case <-time.After(delay):
			case <-r.Context().Done():
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(raw)
	})
}

// user is an authenticated test client with its provisioned workspace.
type user struct {
	h     *harness
	sub   string
	token string
	ws    uuid.UUID
}

func (h *harness) newUser(name string) *user {
	h.t.Helper()
	sub := uuid.NewString()
	u := &user{h: h, sub: sub, token: h.issuer.Token(h.t, authtest.Claims{Subject: sub, Email: name + "@folio.local", Name: name})}
	var me struct {
		Workspaces []struct {
			ID uuid.UUID `json:"id"`
		} `json:"workspaces"`
	}
	u.mustJSON("GET", "/api/v1/me", nil, 200, &me)
	if len(me.Workspaces) != 1 {
		h.t.Fatalf("provisioning: %d workspaces", len(me.Workspaces))
	}
	u.ws = me.Workspaces[0].ID
	return u
}

type resp struct {
	status int
	body   []byte
	header http.Header
}

func (r resp) json(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.body, v); err != nil {
		t.Fatalf("decode %s: %v", r.body, err)
	}
}

func (r resp) errCode(t *testing.T) string {
	t.Helper()
	var e struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(r.body, &e)
	return e.Error.Code
}

func (h *harness) do(method, path, token, contentType string, body io.Reader) resp {
	h.t.Helper()
	req, err := http.NewRequest(method, h.srv.URL+path, body)
	if err != nil {
		h.t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return resp{status: res.StatusCode, body: b, header: res.Header}
}

func (u *user) req(method, path string, body any) resp {
	u.h.t.Helper()
	var r io.Reader
	ct := ""
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			u.h.t.Fatal(err)
		}
		r, ct = bytes.NewReader(b), "application/json"
	}
	return u.h.do(method, path, u.token, ct, r)
}

// w prefixes a workspace path.
func (u *user) w(format string, args ...any) string {
	return fmt.Sprintf("/api/v1/workspaces/%s", u.ws) + fmt.Sprintf(format, args...)
}

func (u *user) mustJSON(method, path string, body any, want int, out any) resp {
	u.h.t.Helper()
	r := u.req(method, path, body)
	if r.status != want {
		u.h.t.Fatalf("%s %s: status %d want %d: %s", method, path, r.status, want, r.body)
	}
	if out != nil {
		r.json(u.h.t, out)
	}
	return r
}

func (u *user) upload(files map[string][]byte, billID *uuid.UUID) resp {
	u.h.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for name, data := range files {
		fw, _ := mw.CreateFormFile("file", name)
		_, _ = fw.Write(data)
	}
	if billID != nil {
		_ = mw.WriteField("bill_id", billID.String())
	}
	_ = mw.Close()
	return u.h.do("POST", u.w("/attachments"), u.token, mw.FormDataContentType(), &buf)
}

// ---- shared fixtures ----

type category struct {
	ID             uuid.UUID  `json:"id"`
	ParentID       *uuid.UUID `json:"parent_id"`
	RootUmbrellaID uuid.UUID  `json:"root_umbrella_id"`
	Name           string     `json:"name"`
	ColorHex       *string    `json:"color_hex"`
	EffectiveColor string     `json:"effective_color"`
	Depth          int        `json:"depth"`
}

// tree seeds the starter hierarchy and returns categories by name.
func (u *user) seed() map[string]category {
	u.h.t.Helper()
	u.mustJSON("POST", u.w("/seed-starter"), nil, 200, nil)
	var cats struct {
		Categories []category `json:"categories"`
	}
	u.mustJSON("GET", u.w("/categories"), nil, 200, &cats)
	out := map[string]category{}
	for _, c := range cats.Categories {
		out[c.Name] = c
	}
	return out
}

func (u *user) modifiers() map[string]uuid.UUID {
	u.h.t.Helper()
	var m struct {
		Modifiers []struct {
			ID        uuid.UUID `json:"id"`
			ShortCode string    `json:"short_code"`
		} `json:"modifiers"`
	}
	u.mustJSON("GET", u.w("/modifiers"), nil, 200, &m)
	out := map[string]uuid.UUID{}
	for _, x := range m.Modifiers {
		out[x.ShortCode] = x.ID
	}
	return out
}

type bill struct {
	ID                       uuid.UUID  `json:"id"`
	BillNumber               int        `json:"bill_number"`
	AccountingMonth          string     `json:"accounting_month"`
	TransactionDate          string     `json:"transaction_date"`
	CurrencyCode             string     `json:"currency_code"`
	ExchangeRate             string     `json:"exchange_rate"`
	GrossAmountMinor         int64      `json:"gross_amount_minor"`
	BillDiscountMinor        int64      `json:"bill_discount_minor"`
	TotalDiscountMinor       int64      `json:"total_discount_minor"`
	NetAmountMinor           int64      `json:"net_amount_minor"`
	EffectiveAmountMinor     int64      `json:"effective_amount_minor"`
	EffectiveBaseAmountMinor int64      `json:"effective_base_amount_minor"`
	Status                   string     `json:"status"`
	IsReconciled             bool       `json:"is_reconciled"`
	RecurringTemplateID      *uuid.UUID `json:"recurring_template_id"`
	Note                     *string    `json:"note"`
	ItemCount                int        `json:"item_count"`
	Items                    []struct {
		ID                       uuid.UUID   `json:"id"`
		RawName                  string      `json:"raw_name"`
		CategoryID               uuid.UUID   `json:"category_id"`
		Quantity                 string      `json:"quantity"`
		EffectiveAmountMinor     int64       `json:"effective_amount_minor"`
		EffectiveBaseAmountMinor int64       `json:"effective_base_amount_minor"`
		ModifierIDs              []uuid.UUID `json:"modifier_ids"`
	} `json:"items"`
	Attachments []struct {
		ID          uuid.UUID `json:"id"`
		ContentType string    `json:"content_type"`
		PageOrder   int       `json:"page_order"`
	} `json:"attachments"`
}

func item(raw string, cat uuid.UUID, gross int64, extra ...map[string]any) map[string]any {
	m := map[string]any{"raw_name": raw, "category_id": cat, "gross_amount_minor": gross}
	for _, e := range extra {
		for k, v := range e {
			m[k] = v
		}
	}
	return m
}

func (u *user) createBill(body map[string]any) bill {
	u.h.t.Helper()
	var b bill
	u.mustJSON("POST", u.w("/bills"), body, 201, &b)
	return b
}

func contains(s, sub string) bool { return strings.Contains(s, sub) }

func pngBytes(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, mediatest.Image(64, 48)); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
