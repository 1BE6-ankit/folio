// Package fx looks up historical ECB reference rates (via Frankfurter) with an
// in-process cache. Historical rates are immutable, so cached entries for past
// dates never expire; today's rate is cached briefly (it is not final).
package fx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/folio/folio/services/api/internal/domain/money"
)

// ErrUnavailable is returned when no rate can be obtained.
var ErrUnavailable = errors.New("fx: rate unavailable")

// Quote is a rate for one unit of From in To.
type Quote struct {
	From          string
	To            string
	RequestedDate time.Time
	Date          time.Time // ECB publication date actually used (weekends/holidays fall back)
	Rate          money.Rate
}

// Provider returns the rate valid on date.
type Provider interface {
	Rate(ctx context.Context, from, to string, date time.Time) (Quote, error)
}

// Frankfurter calls the Frankfurter v1 API (https://api.frankfurter.dev/v1).
type Frankfurter struct {
	BaseURL string
	Client  *http.Client
}

type frankfurterResp struct {
	Base  string                 `json:"base"`
	Date  string                 `json:"date"`
	Rates map[string]json.Number `json:"rates"`
}

// Rate implements Provider.
func (f *Frankfurter) Rate(ctx context.Context, from, to string, date time.Time) (Quote, error) {
	q := Quote{From: from, To: to, RequestedDate: date, Date: date}
	if from == to {
		q.Rate = money.RateOne
		return q, nil
	}
	url := fmt.Sprintf("%s/%s?base=%s&symbols=%s", strings.TrimRight(f.BaseURL, "/"), date.Format(time.DateOnly), from, to)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Quote{}, err
	}
	req.Header.Set("Accept", "application/json")
	client := f.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return Quote{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Quote{}, fmt.Errorf("%w: upstream status %d", ErrUnavailable, resp.StatusCode)
	}
	var body frankfurterResp
	dec := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 1<<16))
	dec.UseNumber()
	if err := dec.Decode(&body); err != nil {
		return Quote{}, fmt.Errorf("%w: decode: %v", ErrUnavailable, err)
	}
	num, ok := body.Rates[to]
	if !ok {
		return Quote{}, fmt.Errorf("%w: %s not quoted", ErrUnavailable, to)
	}
	rate, err := ParseRateRounded(num.String())
	if err != nil || rate <= 0 {
		return Quote{}, fmt.Errorf("%w: bad rate %q", ErrUnavailable, num)
	}
	q.Rate = rate
	if d, err := time.Parse(time.DateOnly, body.Date); err == nil {
		q.Date = d
	}
	return q, nil
}

// ParseRateRounded parses a decimal (possibly in exponent form or with more
// than 8 decimals) and rounds half away from zero to the Rate scale.
func ParseRateRounded(s string) (money.Rate, error) {
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return 0, fmt.Errorf("fx: invalid decimal %q", s)
	}
	r.Mul(r, new(big.Rat).SetInt64(int64(money.RateOne)))
	num, den := r.Num(), r.Denom()
	q, rem := new(big.Int).QuoRem(new(big.Int).Abs(num), den, new(big.Int))
	if new(big.Int).Lsh(rem, 1).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if num.Sign() < 0 {
		q.Neg(q)
	}
	if !q.IsInt64() {
		return 0, fmt.Errorf("fx: rate out of range %q", s)
	}
	return money.Rate(q.Int64()), nil
}

// Cached wraps a Provider with an in-memory cache keyed by (from, to, date).
type Cached struct {
	Inner    Provider
	Now      func() time.Time
	TodayTTL time.Duration

	mu      sync.Mutex
	entries map[string]cacheEntry
}

type cacheEntry struct {
	quote   Quote
	fetched time.Time
}

// NewCached returns a caching provider (max ~50k entries, then reset).
func NewCached(inner Provider) *Cached {
	return &Cached{Inner: inner, Now: time.Now, TodayTTL: time.Hour, entries: map[string]cacheEntry{}}
}

// Rate implements Provider.
func (c *Cached) Rate(ctx context.Context, from, to string, date time.Time) (Quote, error) {
	key := from + "/" + to + "/" + date.Format(time.DateOnly)
	now := c.Now()
	c.mu.Lock()
	e, ok := c.entries[key]
	c.mu.Unlock()
	isRecent := !date.Before(now.UTC().Truncate(24*time.Hour).AddDate(0, 0, -1))
	if ok && (!isRecent || now.Sub(e.fetched) < c.TodayTTL) {
		return e.quote, nil
	}
	q, err := c.Inner.Rate(ctx, from, to, date)
	if err != nil {
		return Quote{}, err
	}
	c.mu.Lock()
	if len(c.entries) > 50_000 {
		c.entries = map[string]cacheEntry{}
	}
	c.entries[key] = cacheEntry{quote: q, fetched: now}
	c.mu.Unlock()
	return q, nil
}
