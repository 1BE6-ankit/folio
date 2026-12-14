package api_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// TestAPIContractFixtures records real API responses into contract/api/*.json
// for packages/shared, whose Zod schemas must parse them (and cover every
// key). Values contain ids and timestamps, so drift is detected on the JSON
// key shape: a DTO field added / removed / renamed in Go fails here until the
// fixtures are regenerated with UPDATE_CONTRACT=1 (and then the TS schemas
// must follow).
func TestAPIContractFixtures(t *testing.T) {
	h := newHarness(t)
	u := h.newUser("contract")
	out := map[string]json.RawMessage{}
	grab := func(name string, r resp, want int) resp {
		t.Helper()
		if r.status != want {
			t.Fatalf("%s: status %d want %d: %s", name, r.status, want, r.body)
		}
		out[name] = json.RawMessage(r.body)
		return r
	}

	grab("seed_report", u.req("POST", u.w("/seed-starter"), nil), 200)
	grab("me", u.req("GET", "/api/v1/me", nil), 200)
	grab("workspaces", u.req("GET", "/api/v1/workspaces", nil), 200)
	cr := grab("categories", u.req("GET", u.w("/categories?include_archived=true"), nil), 200)
	var cats struct {
		Categories []category `json:"categories"`
	}
	cr.json(t, &cats)
	c := map[string]category{}
	for _, x := range cats.Categories {
		c[x.Name] = x
	}
	grab("category_created", u.req("POST", u.w("/categories"), map[string]any{"parent_id": c["Fruits"].ID, "name": "W-Melon", "icon": "citrus"}), 201)
	grab("modifiers", u.req("GET", u.w("/modifiers"), nil), 200)
	m := u.modifiers()

	up := grab("attachments", u.upload(map[string][]byte{"receipt.png": pngBytes(t)}, nil), 201)
	var att attachmentList
	up.json(t, &att)
	grab("signed_url", u.req("GET", u.w("/attachments/%s/url", att.Attachments[0].ID), nil), 200)

	// Every nullable bill field populated (bill-level split + overview + note).
	grab("bill_overview_split", u.req("POST", u.w("/bills"), map[string]any{
		"merchant_name": "TK Maxx", "transaction_date": "2026-10-05", "overview_display_name": "TK-Maxx Clothes",
		"overview_category_id": c["Clothes"].ID, "note": "with Alex", "split_divisor": "2", "modifier_ids": []any{m["-X"]},
		"attachment_ids": []any{att.Attachments[0].ID},
		"items":          []any{item("Jacke", c["Clothes"].ID, 4999, map[string]any{"display_name": "Winter jacket", "modifier_ids": []any{m["-X"]}})},
	}), 201)
	// Per-item split / share / quantity, foreign currency.
	grab("bill_items_split", u.req("POST", u.w("/bills"), map[string]any{
		"merchant_name": "Penny", "transaction_date": "2026-10-03", "bill_discount_minor": 30, "currency_code": "USD",
		"items": []any{
			item("Bio Blattspinat", c["Vegetables"].ID, 199, map[string]any{"my_share_amount_minor": 100}),
			item("Wassermelone", c["Fruits"].ID, 449, map[string]any{"discount_amount_minor": 50, "split_divisor": "2.5", "quantity": "1.5"}),
		},
	}), 201)
	for _, d := range []string{"2026-10-02", "2026-10-09"} {
		u.createBill(map[string]any{"merchant_name": "Laundry", "transaction_date": d, "overview_category_id": c["Laundry"].ID, "gross_amount_minor": 300})
	}
	grab("bill_page", u.req("GET", u.w("/bills?accounting_month=2026-10&limit=2"), nil), 200)
	grab("suggestions", u.req("GET", u.w("/mappings/suggest?merchant=Penny&raw_name=Bio%%20Blattspinat"), nil), 200)

	month := time.Now().UTC().Format("2006-01")
	tr := grab("recurring_template", u.req("POST", u.w("/recurring"), map[string]any{"name": "Rent", "merchant_name": "Vonovia",
		"overview_display_name": "Rent", "category_id": c["Rent"].ID, "default_amount_minor": 105000, "day_of_month": 1, "note": "flat"}), 201)
	var tpl struct {
		ID uuid.UUID `json:"id"`
	}
	tr.json(t, &tpl)
	grab("recurring_templates", u.req("GET", u.w("/recurring"), nil), 200)
	grab("recurring_pending", u.req("GET", u.w("/recurring/pending?month=%s", month), nil), 200)
	grab("ledger", u.req("GET", u.w("/ledger?month=2026-10"), nil), 200)
	grab("recurring_confirmed", u.req("POST", u.w("/recurring/%s/confirm", tpl.ID), map[string]any{"month": month, "amount_minor": 107500}), 200)
	grab("analytics_overview", u.req("GET", u.w("/analytics/overview?from=2026-09&to=2026-10"), nil), 200)
	grab("analytics_modifiers", u.req("GET", u.w("/analytics/modifiers?from=2026-10&to=2026-10"), nil), 200)
	grab("analytics_inflation", u.req("GET", u.w("/analytics/item-inflation?raw_name=Wassermelone&months=2&to=2026-10"), nil), 200)
	grab("fx_rate", u.req("GET", "/api/v1/fx/rate?from=USD&to=EUR&date=2026-10-03", nil), 200)

	pages := u.uploadPages(1)
	sj := grab("scan_created", u.req("POST", u.w("/scans"), map[string]any{"attachment_ids": pages}), 202)
	var job scanJob
	sj.json(t, &job)
	events := u.readSSE(job.ID)
	out["scan_completed"] = events[len(events)-1].Data
	pdf := []byte("%PDF-1.7\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n")
	var l attachmentList
	u.upload(map[string][]byte{"x.pdf": pdf}, nil).json(t, &l)
	u.req("POST", u.w("/scans"), map[string]any{"attachment_ids": []any{l.Attachments[0].ID}}).json(t, &job)
	events = u.readSSE(job.ID)
	out["scan_failed"] = events[len(events)-1].Data

	ex := grab("export_created", u.req("POST", u.w("/exports"), nil), 202)
	var exp struct {
		ID uuid.UUID `json:"id"`
	}
	ex.json(t, &exp)
	h.svc.WaitBackground()
	grab("export_completed", u.req("GET", u.w("/exports/%s", exp.ID), nil), 200)
	grab("error_validation", u.req("POST", u.w("/bills"), map[string]any{"merchant_name": "X", "transaction_date": "2026-10-03",
		"items": []any{item("a", c["Fruits"].ID, 100, map[string]any{"discount_amount_minor": 150})}}), 422)
	grab("erasure_report", u.req("DELETE", "/api/v1/me", nil), 200)

	dir := filepath.Join("..", "..", "..", "..", "contract", "api")
	if os.Getenv("UPDATE_CONTRACT") == "1" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, raw := range out {
			var v any
			_ = json.Unmarshal(raw, &v)
			b, _ := json.MarshalIndent(v, "", "  ")
			if err := os.WriteFile(filepath.Join(dir, name+".json"), append(b, '\n'), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, raw := range out {
		committed, err := os.ReadFile(filepath.Join(dir, name+".json"))
		if err != nil {
			t.Fatalf("missing fixture %s (regenerate with UPDATE_CONTRACT=1): %v", name, err)
		}
		got, want := shape(t, raw), shape(t, committed)
		if got != want {
			t.Errorf("API contract drift in %s.json; review the DTO change, regenerate with UPDATE_CONTRACT=1 and update packages/shared schemas.\n got: %s\nwant: %s", name, got, want)
		}
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != len(out) {
		t.Errorf("contract/api has %d files, test produced %d (remove stale fixtures)", len(entries), len(out))
	}
}

// shape returns the sorted set of key paths with JSON kinds, e.g.
// "items[].quantity:string". Array elements are merged.
func shape(t *testing.T, raw []byte) string {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	set := map[string]bool{}
	var walk func(path string, v any)
	walk = func(path string, v any) {
		switch x := v.(type) {
		case map[string]any:
			set[path+":object"] = true
			for k, child := range x {
				walk(strings.TrimPrefix(path+"."+k, "."), child)
			}
		case []any:
			set[path+":array"] = true
			for _, child := range x {
				walk(path+"[]", child)
			}
		case string:
			set[path+":string"] = true
		case float64:
			set[path+":number"] = true
		case bool:
			set[path+":bool"] = true
		case nil:
			set[path+":null"] = true
		default:
			set[fmt.Sprintf("%s:%T", path, x)] = true
		}
	}
	walk("", v)
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return strings.Join(keys, " ")
}
