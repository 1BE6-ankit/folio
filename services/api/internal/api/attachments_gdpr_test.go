package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"image"
	"io"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/folio/folio/services/api/internal/db/gen"
	"github.com/folio/folio/services/api/internal/media/mediatest"
	"github.com/folio/folio/services/api/internal/storage"

	_ "golang.org/x/image/webp"
)

type attachmentList struct {
	Attachments []struct {
		ID          uuid.UUID `json:"id"`
		ContentType string    `json:"content_type"`
		Width       int       `json:"width"`
		Height      int       `json:"height"`
		PageOrder   int       `json:"page_order"`
	} `json:"attachments"`
}

// TestAttachmentsStripEXIFAndSignURLs uploads a GPS-tagged, rotated JPEG.
func TestAttachmentsStripEXIFAndSignURLs(t *testing.T) {
	h := newHarness(t)
	u := h.newUser("camera")
	c := u.seed()
	photo := mediatest.JPEGWithEXIF(mediatest.Image(2400, 1200), mediatest.EXIF(6))
	r := u.upload(map[string][]byte{"IMG_0001.jpg": photo}, nil)
	if r.status != 201 {
		t.Fatalf("upload: %d %s", r.status, r.body)
	}
	var list attachmentList
	r.json(t, &list)
	a := list.Attachments[0]
	if a.ContentType != "image/webp" || a.Width != 800 || a.Height != 1600 {
		t.Fatalf("processed attachment: %+v", a)
	}
	var stored []byte
	for _, k := range h.store.Keys() {
		if strings.Contains(k, a.ID.String()) {
			o, _ := h.store.Object(k)
			stored = o.Data
			if !strings.HasPrefix(k, "workspaces/"+u.ws.String()+"/receipts/") {
				t.Fatalf("key not tenant-scoped: %s", k)
			}
		}
	}
	if bytes.Contains(stored, []byte(mediatest.GPSMarker)) || bytes.Contains(stored, []byte("Exif")) {
		t.Fatal("stored image still carries EXIF/GPS")
	}
	img, _, err := image.Decode(bytes.NewReader(stored))
	if err != nil || img.Bounds().Dx() != 800 {
		t.Fatalf("stored image: %v", err)
	}

	var signed struct {
		URL string `json:"url"`
	}
	u.mustJSON("GET", u.w("/attachments/%s/url", a.ID), nil, 200, &signed)
	if !strings.Contains(signed.URL, a.ID.String()) || !strings.Contains(signed.URL, "IMG_0001.webp") {
		t.Fatalf("signed url: %s", signed.URL)
	}

	// Rejections: HEIC (415), random bytes (415), not multipart (415).
	heic := append([]byte{0, 0, 0, 24}, []byte("ftypheic\x00\x00\x00\x00mif1heic")...)
	if r := u.upload(map[string][]byte{"IMG.HEIC": heic}, nil); r.status != 415 {
		t.Fatalf("heic: %d %s", r.status, r.body)
	}
	if r := u.upload(map[string][]byte{"x.gif": []byte("GIF89a")}, nil); r.status != 415 {
		t.Fatalf("gif: %d", r.status)
	}
	if r := u.req("POST", u.w("/attachments"), map[string]any{}); r.status != 415 {
		t.Fatalf("json upload: %d", r.status)
	}

	// Multi-page receipt linked in the client's order, then appended to.
	r2 := u.upload(map[string][]byte{"page2.png": pngBytes(t)}, nil)
	var l2 attachmentList
	r2.json(t, &l2)
	b := u.createBill(map[string]any{"merchant_name": "Penny", "transaction_date": "2026-11-03",
		"attachment_ids": []any{l2.Attachments[0].ID, a.ID}, "items": []any{item("Milch", c["Dairy"].ID, 119)}})
	if len(b.Attachments) != 2 || b.Attachments[0].ID != l2.Attachments[0].ID || b.Attachments[1].PageOrder != 1 {
		t.Fatalf("bill attachments: %+v", b.Attachments)
	}
	r3 := u.upload(map[string][]byte{"page3.png": pngBytes(t)}, &b.ID)
	var l3 attachmentList
	r3.json(t, &l3)
	if l3.Attachments[0].PageOrder != 2 {
		t.Fatalf("appended page order %d", l3.Attachments[0].PageOrder)
	}
	// Removing a page during edit deletes its object; deleting the bill deletes the rest.
	before := len(h.store.Keys())
	u.mustJSON("PATCH", u.w("/bills/%s", b.ID), map[string]any{"merchant_name": "Penny", "transaction_date": "2026-11-03",
		"attachment_ids": []any{a.ID, l3.Attachments[0].ID}, "items": []any{item("Milch", c["Dairy"].ID, 119)}}, 200, nil)
	if len(h.store.Keys()) != before-1 {
		t.Fatalf("removed page object not deleted: %d -> %d", before, len(h.store.Keys()))
	}
	if r := u.req("DELETE", u.w("/bills/%s", b.ID), nil); r.status != 204 {
		t.Fatal(r.status)
	}
	if len(h.store.Keys()) != 0 {
		t.Fatalf("objects left after bill delete: %v", h.store.Keys())
	}
}

func TestCategoriesInlineCreateMoveAndDelete(t *testing.T) {
	h := newHarness(t)
	u := h.newUser("trees")
	c := u.seed()
	// Inline creation while tagging is idempotent (201 then 200, same id).
	var a, b category
	u.mustJSON("POST", u.w("/categories"), map[string]any{"parent_id": c["Fruits"].ID, "name": "W-Melon"}, 201, &a)
	u.mustJSON("POST", u.w("/categories"), map[string]any{"parent_id": c["Fruits"].ID, "name": "  w-melon "}, 200, &b)
	if a.ID != b.ID || a.EffectiveColor != "#10B981" || a.Depth != 3 {
		t.Fatalf("inline create: %+v %+v", a, b)
	}
	// New roots get the next unused palette color.
	var travel category
	u.mustJSON("POST", u.w("/categories"), map[string]any{"name": "Travel"}, 201, &travel)
	if travel.ColorHex == nil || *travel.ColorHex != "#0EA5E9" {
		t.Fatalf("palette color: %v", travel.ColorHex)
	}
	// Moves: cycle -> 409; valid move re-roots the subtree.
	if r := u.req("POST", u.w("/categories/%s/move", c["Food"].ID), map[string]any{"parent_id": a.ID}); r.status != 409 || r.errCode(t) != "category_cycle" {
		t.Fatalf("cycle: %d %s", r.status, r.body)
	}
	var moved category
	u.mustJSON("POST", u.w("/categories/%s/move", c["Fruits"].ID), map[string]any{"parent_id": travel.ID}, 200, &moved)
	if moved.RootUmbrellaID != travel.ID || moved.EffectiveColor != "#0EA5E9" {
		t.Fatalf("moved: %+v", moved)
	}
	var cats struct {
		Categories []category `json:"categories"`
	}
	u.mustJSON("GET", u.w("/categories"), nil, 200, &cats)
	for _, x := range cats.Categories {
		if x.ID == a.ID && (x.RootUmbrellaID != travel.ID || x.Depth != 2) {
			t.Fatalf("descendant not re-rooted: %+v", x)
		}
	}
	// Promote to umbrella keeps the inherited color.
	var promoted category
	u.mustJSON("POST", u.w("/categories/%s/move", c["Snacks"].ID), map[string]any{"parent_id": nil}, 200, &promoted)
	if promoted.ParentID != nil || promoted.ColorHex == nil || *promoted.ColorHex != "#10B981" {
		t.Fatalf("promoted: %+v", promoted)
	}
	// Delete in-use subtree -> 409 with counts, then reassign.
	u.createBill(map[string]any{"merchant_name": "Edeka", "transaction_date": "2026-11-03", "items": []any{item("Melone", a.ID, 300)}})
	r := u.req("DELETE", u.w("/categories/%s?mode=delete", travel.ID), nil)
	if r.status != 409 || r.errCode(t) != "category_in_use" || !contains(string(r.body), `"item_count":1`) {
		t.Fatalf("delete in use: %d %s", r.status, r.body)
	}
	if r := u.req("DELETE", u.w("/categories/%s?mode=delete&reassign_to=%s", travel.ID, a.ID), nil); r.status != 422 {
		t.Fatalf("reassign into deleted subtree: %d", r.status)
	}
	if r := u.req("DELETE", u.w("/categories/%s?mode=delete&reassign_to=%s", travel.ID, c["Food"].ID), nil); r.status != 204 {
		t.Fatalf("reassign+delete: %d %s", r.status, r.body)
	}
	// Archive (default delete) hides the subtree; archived categories reject new bills.
	if r := u.req("DELETE", u.w("/categories/%s", c["Drinks"].ID), nil); r.status != 204 {
		t.Fatal(r.status)
	}
	if r := u.req("POST", u.w("/bills"), map[string]any{"merchant_name": "x", "transaction_date": "2026-11-03", "items": []any{item("Cola", c["Drinks"].ID, 100)}}); r.status != 422 {
		t.Fatalf("archived category accepted: %d", r.status)
	}
	var upd category
	u.mustJSON("PATCH", u.w("/categories/%s", c["Drinks"].ID), map[string]any{"archived": false, "name": "Beverages"}, 200, &upd)
	if upd.Name != "Beverages" {
		t.Fatal(upd.Name)
	}
	if r := u.req("PATCH", u.w("/categories/%s", c["Fixed"].ID), map[string]any{"clear_color": true}); r.status != 422 {
		t.Fatalf("root without color: %d", r.status)
	}
	// Modifiers CRUD.
	var mod struct {
		ID uuid.UUID `json:"id"`
	}
	u.mustJSON("POST", u.w("/modifiers"), map[string]any{"name": "Organic", "short_code": "+B", "color_hex": "#22c55e"}, 201, &mod)
	if r := u.req("POST", u.w("/modifiers"), map[string]any{"name": "organic", "short_code": "+O"}); r.status != 409 {
		t.Fatalf("duplicate modifier: %d", r.status)
	}
	if r := u.req("DELETE", u.w("/modifiers/%s?mode=delete", mod.ID), nil); r.status != 204 {
		t.Fatal(r.status)
	}
	// Seeding twice is a no-op.
	var rep struct {
		CategoriesCreated int `json:"categories_created"`
		ModifiersCreated  int `json:"modifiers_created"`
	}
	u.mustJSON("POST", u.w("/seed-starter"), nil, 200, &rep)
	if rep.ModifiersCreated != 0 {
		t.Fatalf("second seed created modifiers: %+v", rep)
	}
}

// TestGDPRExportAndErasure: ZIP export with JSON + CSV + receipts, then
// full erasure (DB, storage, IdP) and tombstoned re-provisioning.
func TestGDPRExportAndErasure(t *testing.T) {
	h := newHarness(t)
	u := h.newUser("gdpr")
	other := h.newUser("bystander")
	c := u.seed()
	m := u.modifiers()
	up := u.upload(map[string][]byte{"receipt.png": pngBytes(t)}, nil)
	var att attachmentList
	up.json(t, &att)
	u.createBill(map[string]any{"merchant_name": "=HYPERLINK(\"http://evil\")", "transaction_date": "2026-11-03", "note": "@SUM(A1)",
		"attachment_ids": []any{att.Attachments[0].ID},
		"items": []any{item("Pizza", c["Snacks"].ID, 399, map[string]any{"modifier_ids": []any{m["-L"]}}),
			item("Pfand", c["Drinks"].ID, -25)}})

	var job struct {
		ID          uuid.UUID `json:"id"`
		Status      string    `json:"status"`
		DownloadURL *string   `json:"download_url"`
	}
	u.mustJSON("POST", u.w("/exports"), nil, 202, &job)
	h.svc.WaitBackground()
	u.mustJSON("GET", u.w("/exports/%s", job.ID), nil, 200, &job)
	if job.Status != "completed" || job.DownloadURL == nil {
		t.Fatalf("export job: %+v", job)
	}
	var zipData []byte
	for _, k := range h.store.Keys() {
		if strings.Contains(k, "/exports/") {
			o, _ := h.store.Object(k)
			zipData = o.Data
		}
	}
	zr, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[f.Name] = f
	}
	for _, want := range []string{"README.txt", "workspace.json", "csv/bills.csv", "csv/bill_items.csv", "csv/categories.csv",
		"csv/modifiers.csv", "csv/recurring_templates.csv", "csv/item_mappings.csv"} {
		if files[want] == nil {
			t.Fatalf("export missing %s (have %v)", want, keysOf(files))
		}
	}
	receipts := 0
	for name := range files {
		if strings.HasPrefix(name, "receipts/2026-11/001-") && strings.HasSuffix(name, ".webp") {
			receipts++
		}
	}
	if receipts != 1 {
		t.Fatalf("receipt images in export: %d (%v)", receipts, keysOf(files))
	}
	rows := readCSV(t, files["csv/bills.csv"])
	if rows[1][3] != `'=HYPERLINK("http://evil")` || rows[1][6] != "'@SUM(A1)" {
		t.Fatalf("formula injection not neutralized: %q %q", rows[1][3], rows[1][6])
	}
	if rows[1][18] != "374" { // effective_base_amount_minor
		t.Fatalf("bill amount not numeric: %q", rows[1][18])
	}
	itemRows := readCSV(t, files["csv/bill_items.csv"])
	foundPfand := false
	for _, r := range itemRows[1:] {
		if r[3] == "Pfand" {
			foundPfand = r[7] == "-25" && r[11] == "-25"
		}
	}
	if !foundPfand {
		t.Fatalf("negative amounts must stay numeric in CSV: %v", itemRows)
	}
	mods := readCSV(t, files["csv/modifiers.csv"])
	foundL := false
	for _, r := range mods[1:] {
		if r[2] == "'-L" {
			foundL = true
		}
	}
	if !foundL {
		t.Fatal("modifier code -L must be escaped in CSV")
	}
	if r := other.req("GET", other.w("/exports/%s", job.ID), nil); r.status != 404 {
		t.Fatal("export visible to another workspace")
	}

	// Erasure.
	var rep struct {
		WorkspacesDeleted int  `json:"workspaces_deleted"`
		ObjectsDeleted    int  `json:"objects_deleted"`
		IdentityDeleted   bool `json:"identity_deleted"`
	}
	u.mustJSON("DELETE", "/api/v1/me", nil, 200, &rep)
	if rep.WorkspacesDeleted != 1 || rep.ObjectsDeleted < 2 || !rep.IdentityDeleted {
		t.Fatalf("erasure report: %+v", rep)
	}
	if len(h.idp.deleted) != 1 || h.idp.deleted[0] != u.sub {
		t.Fatalf("keycloak deletions: %v", h.idp.deleted)
	}
	for _, k := range h.store.Keys() {
		if strings.Contains(k, u.ws.String()) {
			t.Fatalf("object survived erasure: %s", k)
		}
	}
	ctx := context.Background()
	for _, table := range []string{"bills", "bill_items", "categories", "modifiers", "bill_attachments", "item_mapping_history", "data_export_jobs"} {
		var n int
		if err := h.svc.Pool.QueryRow(ctx, "SELECT count(*) FROM "+table+" WHERE workspace_id = $1", u.ws).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%s: %d rows survived (%v)", table, n, err)
		}
	}
	// The still-valid token cannot silently re-provision the erased account.
	if r := u.req("GET", "/api/v1/me", nil); r.status != 410 || r.errCode(t) != "account_erased" {
		t.Fatalf("re-provisioning after erasure: %d %s", r.status, r.body)
	}
	// The bystander is untouched.
	other.mustJSON("GET", "/api/v1/me", nil, 200, nil)
}

func readCSV(t *testing.T, f *zip.File) [][]string {
	t.Helper()
	rc, err := f.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	b, _ := io.ReadAll(rc)
	rows, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(b, []byte("\xEF\xBB\xBF")))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func keysOf(m map[string]*zip.File) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestFXEndpoint(t *testing.T) {
	h := newHarness(t)
	u := h.newUser("fx")
	var q struct {
		From, To, Rate, Date string
	}
	u.mustJSON("GET", "/api/v1/fx/rate?from=usd&to=EUR&date=2026-11-06", nil, 200, &q)
	if q.Rate != "0.92345678" || q.From != "USD" || q.Date != "2026-11-06" {
		t.Fatalf("%+v", q)
	}
	if r := u.req("GET", "/api/v1/fx/rate?from=GBP&to=EUR&date=2026-11-06", nil); r.status != 502 {
		t.Fatalf("unavailable rate: %d", r.status)
	}
	if r := u.req("GET", "/api/v1/fx/rate?from=USD&date=2999-01-01", nil); r.status != 422 {
		t.Fatalf("future date: %d", r.status)
	}
}

// TestJanitor_FailsStaleExportsAndPurgesFinishedScans covers the two GDPR
// retention duties the Janitor owns besides expiring finished exports:
//   - exports orphaned by a restart (built in-process) are failed and any
//     partial archive is deleted, while fresh in-flight exports are left alone;
//   - finished scan jobs (raw OCR output) are deleted after ScanRetention,
//     while recent and still-running scans are kept.
func TestJanitor_FailsStaleExportsAndPurgesFinishedScans(t *testing.T) {
	h := newHarnessWith(t, harnessOpts{noWorkers: true})
	u := h.newUser("janitor")
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := h.svc.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}

	stale, err := h.svc.Q.CreateExportJob(ctx, gen.CreateExportJobParams{WorkspaceID: u.ws})
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := h.svc.Q.CreateExportJob(ctx, gen.CreateExportJobParams{WorkspaceID: u.ws})
	if err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE data_export_jobs SET status = 'processing', created_at = now() - interval '2 hours' WHERE id = $1`, stale.ID)
	partial := storage.ExportKey(u.ws, stale.ID)
	if err := h.store.Put(ctx, partial, strings.NewReader("PK partial"), -1, "application/zip"); err != nil {
		t.Fatal(err)
	}

	scan := func(status string, completedAgo string) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		completed := "NULL"
		if completedAgo != "" {
			completed = "now() - interval '" + completedAgo + "'"
		}
		raw := "NULL"
		if status == "completed" {
			raw = `'{"merchant":"x"}'`
		}
		err := h.svc.Pool.QueryRow(ctx, `INSERT INTO ocr_scan_jobs (workspace_id, attachment_ids, provider_used, status, raw_result_json, completed_at)
			VALUES ($1, ARRAY[gen_random_uuid()], 'mock', $2, `+raw+`, `+completed+`) RETURNING id`, u.ws, status).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	oldDone, oldFailed := scan("completed", "31 days"), scan("failed", "40 days")
	recentDone, running := scan("completed", "1 day"), scan("pending", "")

	if err := h.svc.Janitor(ctx, 24*time.Hour); err != nil {
		t.Fatalf("janitor: %v", err)
	}

	var got struct {
		Status       string  `json:"status"`
		ErrorMessage *string `json:"error_message"`
	}
	u.mustJSON("GET", u.w("/exports/%s", stale.ID), nil, 200, &got)
	if got.Status != "failed" || got.ErrorMessage == nil {
		t.Fatalf("stale export: %+v, want failed with a message", got)
	}
	if _, ok := h.store.Object(partial); ok {
		t.Fatal("partial archive of the stale export was not deleted")
	}
	u.mustJSON("GET", u.w("/exports/%s", fresh.ID), nil, 200, &got)
	if got.Status != "pending" {
		t.Fatalf("fresh export: status %q, want pending (not yet stale)", got.Status)
	}

	for id, want := range map[uuid.UUID]bool{oldDone: false, oldFailed: false, recentDone: true, running: true} {
		var n int
		if err := h.svc.Pool.QueryRow(ctx, "SELECT count(*) FROM ocr_scan_jobs WHERE id = $1", id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if (n == 1) != want {
			t.Errorf("scan %s: present=%v, want %v", id, n == 1, want)
		}
	}
}

// TestSignedURLsCarryTheConfiguredTTL: every signed URL the API hands out
// (receipt image, GDPR export download) is short-lived: SIGNED_URL_TTL (5m in
// the harness), stated in the response and baked into the URL itself. The S3
// provider's real-expiry behaviour is covered in storage/s3_test.go, GCS's in
// storage/gcs_internal_test.go.
func TestSignedURLsCarryTheConfiguredTTL(t *testing.T) {
	h := newHarness(t)
	u := h.newUser("ttl")
	const ttl = 5 * time.Minute
	within := func(what string, got time.Time) {
		t.Helper()
		if d := time.Until(got); d < ttl-30*time.Second || d > ttl+5*time.Second {
			t.Errorf("%s expires in %v, want ~%v", what, d.Round(time.Second), ttl)
		}
	}
	urlExpiry := func(raw string) time.Time {
		t.Helper()
		p, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		e, err := time.Parse(time.RFC3339, p.Query().Get("expires"))
		if err != nil {
			t.Fatalf("no expiry in signed URL %q: %v", raw, err)
		}
		return e
	}

	var att struct {
		Attachments []struct{ ID uuid.UUID } `json:"attachments"`
	}
	u.upload(map[string][]byte{"r.png": pngBytes(t)}, nil).json(t, &att)
	var signed struct {
		URL       string    `json:"url"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	u.mustJSON("GET", u.w("/attachments/%s/url", att.Attachments[0].ID), nil, 200, &signed)
	within("attachment expires_at", signed.ExpiresAt)
	within("attachment URL", urlExpiry(signed.URL))

	var job struct {
		ID          uuid.UUID `json:"id"`
		DownloadURL *string   `json:"download_url"`
	}
	u.mustJSON("POST", u.w("/exports"), nil, 202, &job)
	h.svc.WaitBackground()
	u.mustJSON("GET", u.w("/exports/%s", job.ID), nil, 200, &job)
	if job.DownloadURL == nil {
		t.Fatal("export has no download URL")
	}
	within("export download URL", urlExpiry(*job.DownloadURL))
}
