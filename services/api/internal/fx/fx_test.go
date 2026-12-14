package fx

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/folio/folio/services/api/internal/domain/money"
)

func TestFrankfurterParsesExactlyAndFollowsPublicationDate(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/v1/2026-08-08" || r.URL.Query().Get("base") != "USD" || r.URL.Query().Get("symbols") != "EUR" {
			http.Error(w, "unexpected "+r.URL.String(), 400)
			return
		}
		// Saturday request -> Friday's ECB rate; 10 decimals must be rounded.
		_, _ = w.Write([]byte(`{"amount":1.0,"base":"USD","date":"2026-08-07","rates":{"EUR":0.9234567891}}`))
	}))
	defer srv.Close()
	c := NewCached(&Frankfurter{BaseURL: srv.URL + "/v1"})
	sat := time.Date(2026, 8, 8, 0, 0, 0, 0, time.UTC)
	q, err := c.Rate(context.Background(), "USD", "EUR", sat)
	if err != nil {
		t.Fatal(err)
	}
	if q.Rate != 92_345_679 || q.Date.Format(time.DateOnly) != "2026-08-07" || !q.RequestedDate.Equal(sat) {
		t.Fatalf("quote = %+v", q)
	}
	if _, err := c.Rate(context.Background(), "USD", "EUR", sat); err != nil || calls.Load() != 1 {
		t.Fatalf("historical rates must be cached (calls=%d, err=%v)", calls.Load(), err)
	}
	if q, _ := c.Rate(context.Background(), "EUR", "EUR", sat); q.Rate != money.RateOne || calls.Load() != 1 {
		t.Fatal("same currency must not call upstream")
	}
}

func TestFrankfurterErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("symbols") {
		case "XXX":
			_, _ = w.Write([]byte(`{"base":"USD","date":"2026-08-07","rates":{}}`))
		default:
			http.Error(w, "boom", 500)
		}
	}))
	defer srv.Close()
	f := &Frankfurter{BaseURL: srv.URL}
	for _, to := range []string{"XXX", "GBP"} {
		if _, err := f.Rate(context.Background(), "USD", to, time.Now()); !errors.Is(err, ErrUnavailable) {
			t.Errorf("%s: %v", to, err)
		}
	}
}

func TestParseRateRounded(t *testing.T) {
	for in, want := range map[string]money.Rate{"1": money.RateOne, "0.123456785": 12_345_679, "1.5e-3": 150_000, "163.93": 16_393_000_000} {
		got, err := ParseRateRounded(in)
		if err != nil || got != want {
			t.Errorf("%s -> %d %v want %d", in, got, err, want)
		}
	}
	if _, err := ParseRateRounded("abc"); err == nil {
		t.Error("expected error")
	}
}
