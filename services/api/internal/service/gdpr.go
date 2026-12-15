package service

import (
	"archive/zip"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/folio/folio/services/api/internal/db"
	"github.com/folio/folio/services/api/internal/db/gen"
	"github.com/folio/folio/services/api/internal/httpx"
	"github.com/folio/folio/services/api/internal/storage"
)

func exportDTO(j gen.DataExportJob) ExportJobDTO {
	return ExportJobDTO{ID: j.ID, Status: j.Status, SizeBytes: j.SizeBytes, ErrorMessage: j.ErrorMessage,
		CreatedAt: j.CreatedAt, CompletedAt: j.CompletedAt, ExpiresAt: j.ExpiresAt}
}

// exportBuildTimeout bounds one in-process export build. A job still pending
// or processing well past it was orphaned by a restart: the Janitor fails it.
const (
	exportBuildTimeout = 30 * time.Minute
	exportStaleAfter   = exportBuildTimeout + 15*time.Minute
)

// CreateExport queues a full-workspace GDPR export (Art. 15 / 20) and builds
// it in the background. Poll GetExport for the download link.
func (s *Service) CreateExport(ctx context.Context, t Tenant) (ExportJobDTO, error) {
	job, err := s.Q.CreateExportJob(ctx, gen.CreateExportJobParams{WorkspaceID: t.WorkspaceID, RequestedBy: &t.UserID})
	if err != nil {
		return ExportJobDTO{}, err
	}
	s.bg.Add(1)
	go func() {
		defer s.bg.Done()
		ctx, cancel := context.WithTimeout(s.bgCtx, exportBuildTimeout)
		defer cancel()
		if err := s.runExport(ctx, t, job.ID); err != nil {
			s.Log.Error("gdpr export failed", "job", job.ID, "err", err)
			msg := "export failed"
			_ = s.Q.FailExportJob(context.WithoutCancel(ctx), gen.FailExportJobParams{WorkspaceID: t.WorkspaceID, ID: job.ID, ErrorMessage: &msg})
		}
	}()
	return exportDTO(job), nil
}

// GetExport returns an export job, with a signed download URL once ready.
func (s *Service) GetExport(ctx context.Context, t Tenant, id uuid.UUID) (ExportJobDTO, error) {
	job, err := s.Q.GetExportJob(ctx, gen.GetExportJobParams{WorkspaceID: t.WorkspaceID, ID: id})
	if err != nil {
		return ExportJobDTO{}, mapDBError(err, "export")
	}
	d := exportDTO(job)
	if job.Status == "completed" && job.ObjectKey != nil && job.ExpiresAt != nil && job.ExpiresAt.After(s.Now()) {
		name := fmt.Sprintf("folio-export-%s.zip", job.CreatedAt.UTC().Format("2006-01-02"))
		u, err := s.Store.SignedURL(ctx, *job.ObjectKey, s.Cfg.SignedURLTTL, name)
		if err != nil {
			return ExportJobDTO{}, httpx.Upstream("storage_unavailable", "could not sign the download URL", err)
		}
		d.DownloadURL = &u
	}
	return d, nil
}

type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

func (s *Service) runExport(ctx context.Context, t Tenant, jobID uuid.UUID) error {
	if _, err := s.Q.MarkExportProcessing(ctx, gen.MarkExportProcessingParams{WorkspaceID: t.WorkspaceID, ID: jobID}); err != nil {
		return err
	}
	key := storage.ExportKey(t.WorkspaceID, jobID)
	pr, pw := io.Pipe()
	cw := &countingWriter{w: pw}
	go func() {
		err := s.writeArchive(ctx, t, cw)
		_ = pw.CloseWithError(err)
	}()
	if err := s.Store.Put(ctx, key, pr, -1, "application/zip"); err != nil {
		_ = pr.CloseWithError(err)
		return err
	}
	expires := s.Now().Add(s.Cfg.ExportTTL)
	_, err := s.Q.CompleteExportJob(ctx, gen.CompleteExportJobParams{WorkspaceID: t.WorkspaceID, ID: jobID, ObjectKey: &key, SizeBytes: &cw.n, ExpiresAt: &expires})
	return err
}

// exportDocument is workspace.json.
type exportDocument struct {
	Format             string                 `json:"format"`
	ExportedAt         time.Time              `json:"exported_at"`
	Workspace          gen.Workspace          `json:"workspace"`
	RequestedBy        *UserDTO               `json:"requested_by"`
	Categories         []CategoryDTO          `json:"categories"`
	Modifiers          []ModifierDTO          `json:"modifiers"`
	Bills              []BillDTO              `json:"bills"`
	UnlinkedUploads    []AttachmentDTO        `json:"unlinked_uploads"`
	RecurringTemplates []RecurringTemplateDTO `json:"recurring_templates"`
	ItemMappings       []MappingDTO           `json:"item_mapping_history"`
	ScanJobs           []ScanJobDTO           `json:"ocr_scan_jobs"`
}

func (s *Service) collectExport(ctx context.Context, t Tenant) (exportDocument, []gen.BillAttachment, error) {
	doc := exportDocument{Format: "folio-export/v1", ExportedAt: s.Now().UTC()}
	var err error
	if doc.Workspace, err = s.Q.GetWorkspace(ctx, t.WorkspaceID); err != nil {
		return doc, nil, err
	}
	if u, err := s.Q.GetUserByID(ctx, t.UserID); err == nil {
		d := userDTO(u)
		doc.RequestedBy = &d
	} else if !db.IsNotFound(err) {
		return doc, nil, err
	}
	cats, err := s.ListCategories(ctx, t, true)
	if err != nil {
		return doc, nil, err
	}
	doc.Categories = cats.Categories
	if doc.Modifiers, err = s.ListModifiers(ctx, t, true); err != nil {
		return doc, nil, err
	}
	bills, err := s.Q.ListWorkspaceBills(ctx, t.WorkspaceID)
	if err != nil {
		return doc, nil, err
	}
	for i := 0; i < len(bills); i += 500 {
		chunk, err := s.billDTOs(ctx, s.Q, t, bills[i:min(i+500, len(bills))])
		if err != nil {
			return doc, nil, err
		}
		doc.Bills = append(doc.Bills, chunk...)
	}
	doc.Bills = nonNil(doc.Bills)
	if doc.RecurringTemplates, err = s.ListRecurring(ctx, t, true); err != nil {
		return doc, nil, err
	}
	maps, err := s.Q.ListWorkspaceMappings(ctx, t.WorkspaceID)
	if err != nil {
		return doc, nil, err
	}
	doc.ItemMappings = []MappingDTO{}
	for _, m := range maps {
		doc.ItemMappings = append(doc.ItemMappings, mappingDTO(m, m.NormalizedMerchant))
	}
	scans, err := s.Q.ListWorkspaceScanJobs(ctx, t.WorkspaceID)
	if err != nil {
		return doc, nil, err
	}
	doc.ScanJobs = []ScanJobDTO{}
	for _, j := range scans {
		doc.ScanJobs = append(doc.ScanJobs, scanJobDTO(j))
	}
	atts, err := s.Q.ListWorkspaceAttachments(ctx, t.WorkspaceID)
	if err != nil {
		return doc, nil, err
	}
	doc.UnlinkedUploads = []AttachmentDTO{}
	for _, a := range atts {
		if a.BillID == nil {
			doc.UnlinkedUploads = append(doc.UnlinkedUploads, attachmentDTO(a))
		}
	}
	return doc, atts, nil
}

const exportReadme = `Folio data export
=================

workspace.json   Everything in machine-readable form (format folio-export/v1),
                 including OCR scan results (receipt text read from photos).
csv/*.csv        The same data as spreadsheets. Amounts are integer minor
                 units (cents); *_base_* columns are in the workspace base
                 currency. Text cells starting with = + - @ are prefixed
                 with ' so spreadsheet apps do not run them as formulas;
                 numbers (including negative refunds) are left numeric.
receipts/        Receipt images / PDFs, by accounting month and bill number.
                 Images were compressed and stripped of metadata on upload.
`

func (s *Service) writeArchive(ctx context.Context, t Tenant, w io.Writer) error {
	doc, atts, err := s.collectExport(ctx, t)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(w)
	add := func(name string) (io.Writer, error) {
		return zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: doc.ExportedAt})
	}
	if f, err := add("README.txt"); err != nil {
		return err
	} else if _, err := io.WriteString(f, exportReadme); err != nil {
		return err
	}
	if f, err := add("workspace.json"); err != nil {
		return err
	} else {
		enc := json.NewEncoder(f)
		enc.SetIndent("", "  ")
		if err := enc.Encode(doc); err != nil {
			return err
		}
	}
	if err := writeCSVs(add, doc); err != nil {
		return err
	}
	billByID := map[uuid.UUID]BillDTO{}
	for _, b := range doc.Bills {
		billByID[b.ID] = b
	}
	for _, a := range atts {
		dir := "receipts/unlinked"
		if a.BillID != nil {
			b := billByID[*a.BillID]
			dir = fmt.Sprintf("receipts/%s/%03d-%s", b.AccountingMonth, b.BillNumber, b.ID)
		}
		name := fmt.Sprintf("%s/page-%02d-%s%s", dir, a.PageOrder+1, a.ID, path.Ext(a.ObjectKey))
		rc, err := s.Store.Get(ctx, a.ObjectKey)
		if err != nil {
			return fmt.Errorf("export: read %s: %w", a.ObjectKey, err)
		}
		f, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store, Modified: a.CreatedAt})
		if err == nil {
			_, err = io.Copy(f, rc)
		}
		rc.Close()
		if err != nil {
			return err
		}
	}
	return zw.Close()
}

var plainNumber = regexp.MustCompile(`^-?\d+(\.\d+)?$`)

// csvSafe neutralizes spreadsheet formula injection (CWE-1236) in text
// cells. Plain numbers (e.g. -25 for a Pfand return) stay numeric so
// spreadsheet SUMs match the app.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) && !plainNumber.MatchString(s) {
		return "'" + s
	}
	return s
}

func optStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func optID(p *uuid.UUID) string {
	if p == nil {
		return ""
	}
	return p.String()
}

func optInt(p *int64) string {
	if p == nil {
		return ""
	}
	return strconv.FormatInt(*p, 10)
}

func ids(list []uuid.UUID) string {
	parts := make([]string, len(list))
	for i, id := range list {
		parts[i] = id.String()
	}
	return strings.Join(parts, " ")
}

func writeCSVs(add func(string) (io.Writer, error), doc exportDocument) error {
	write := func(name string, header []string, rows [][]string) error {
		f, err := add("csv/" + name)
		if err != nil {
			return err
		}
		if _, err := f.Write([]byte("\xEF\xBB\xBF")); err != nil { // UTF-8 BOM for Excel
			return err
		}
		cw := csv.NewWriter(f)
		if err := cw.Write(header); err != nil {
			return err
		}
		for _, r := range rows {
			for i := range r {
				r[i] = csvSafe(r[i])
			}
			if err := cw.Write(r); err != nil {
				return err
			}
		}
		cw.Flush()
		return cw.Error()
	}
	var cats [][]string
	for _, c := range doc.Categories {
		cats = append(cats, []string{c.ID.String(), optID(c.ParentID), c.RootUmbrellaID.String(), strconv.Itoa(c.Depth), c.Name,
			optStr(c.ColorHex), c.EffectiveColor, strconv.FormatBool(c.IncludeInBaseline), strconv.FormatBool(c.Archived)})
	}
	if err := write("categories.csv", []string{"id", "parent_id", "root_umbrella_id", "depth", "name", "color_hex", "effective_color", "include_in_baseline", "archived"}, cats); err != nil {
		return err
	}
	var mods [][]string
	for _, m := range doc.Modifiers {
		mods = append(mods, []string{m.ID.String(), m.Name, m.ShortCode, m.ColorHex, strconv.FormatBool(m.Archived)})
	}
	if err := write("modifiers.csv", []string{"id", "name", "short_code", "color_hex", "archived"}, mods); err != nil {
		return err
	}
	var bills, items [][]string
	for _, b := range doc.Bills {
		div := ""
		if b.SplitDivisor != nil {
			div = b.SplitDivisor.String()
		}
		bills = append(bills, []string{b.ID.String(), b.AccountingMonth, strconv.Itoa(b.BillNumber), b.MerchantName, optStr(b.OverviewDisplayName),
			optID(b.OverviewCategoryID), optStr(b.Note), b.TransactionDate.String(), b.AccountingDate.String(), b.CurrencyCode, b.ExchangeRate.String(),
			strconv.FormatInt(b.GrossAmountMinor, 10), strconv.FormatInt(b.BillDiscountMinor, 10), strconv.FormatInt(b.TotalDiscountMinor, 10),
			strconv.FormatInt(b.NetAmountMinor, 10), div, optInt(b.MyShareAmountMinor), strconv.FormatInt(b.EffectiveAmountMinor, 10),
			strconv.FormatInt(b.EffectiveBaseAmountMinor, 10), b.Status, strconv.FormatBool(b.IsReconciled), ids(b.ModifierIDs)})
		for _, it := range b.Items {
			idiv := ""
			if it.SplitDivisor != nil {
				idiv = it.SplitDivisor.String()
			}
			items = append(items, []string{it.ID.String(), b.ID.String(), strconv.Itoa(it.SortOrder), it.RawName, optStr(it.DisplayName),
				it.CategoryID.String(), it.Quantity.String(), strconv.FormatInt(it.GrossAmountMinor, 10), strconv.FormatInt(it.DiscountAmountMinor, 10),
				idiv, optInt(it.MyShareAmountMinor), strconv.FormatInt(it.EffectiveAmountMinor, 10), strconv.FormatInt(it.EffectiveBaseAmountMinor, 10), ids(it.ModifierIDs)})
		}
	}
	if err := write("bills.csv", []string{"id", "accounting_month", "bill_number", "merchant_name", "overview_display_name", "overview_category_id", "note",
		"transaction_date", "accounting_date", "currency_code", "exchange_rate", "gross_amount_minor", "bill_discount_minor", "total_discount_minor",
		"net_amount_minor", "split_divisor", "my_share_amount_minor", "effective_amount_minor", "effective_base_amount_minor", "status", "is_reconciled", "modifier_ids"}, bills); err != nil {
		return err
	}
	if err := write("bill_items.csv", []string{"id", "bill_id", "sort_order", "raw_name", "display_name", "category_id", "quantity", "gross_amount_minor",
		"discount_amount_minor", "split_divisor", "my_share_amount_minor", "effective_amount_minor", "effective_base_amount_minor", "modifier_ids"}, items); err != nil {
		return err
	}
	var tpls [][]string
	for _, r := range doc.RecurringTemplates {
		tpls = append(tpls, []string{r.ID.String(), r.Name, r.MerchantName, optStr(r.OverviewDisplayName), r.CategoryID.String(),
			strconv.FormatInt(r.DefaultAmountMinor, 10), r.CurrencyCode, strconv.Itoa(r.DayOfMonth), optStr(r.Note), strconv.FormatBool(r.IsActive)})
	}
	if err := write("recurring_templates.csv", []string{"id", "name", "merchant_name", "overview_display_name", "category_id", "default_amount_minor", "currency_code", "day_of_month", "note", "is_active"}, tpls); err != nil {
		return err
	}
	var maps [][]string
	for _, m := range doc.ItemMappings {
		maps = append(maps, []string{m.ID.String(), m.NormalizedMerchant, m.CategoryID.String(), ids(m.ModifierIDs), optStr(m.DisplayName),
			strconv.Itoa(m.UseCount), m.LastUsedAt.UTC().Format(time.RFC3339)})
	}
	return write("item_mappings.csv", []string{"id", "normalized_merchant", "category_id", "modifier_ids", "display_name", "use_count", "last_used_at"}, maps)
}

// Janitor removes expired exports and abandoned uploads (never linked to a
// bill, no open scan) older than orphanAge. Run it periodically.
func (s *Service) Janitor(ctx context.Context, orphanAge time.Duration) error {
	expired, err := s.Q.ExpireExportJobs(ctx, s.Now())
	if err != nil {
		return err
	}
	for _, e := range expired {
		if e.ObjectKey != nil {
			s.deleteObjects(ctx, []string{*e.ObjectKey})
		}
	}
	stale, err := s.Q.FailStaleExportJobs(ctx, s.Now().Add(-exportStaleAfter))
	if err != nil {
		return err
	}
	for _, e := range stale {
		// A build interrupted mid-upload may have left a partial archive.
		s.deleteObjects(ctx, []string{storage.ExportKey(e.WorkspaceID, e.ID)})
	}
	if _, err := s.RequeueStaleScans(ctx); err != nil {
		return err
	}
	purgedScans, err := s.Q.DeleteFinishedScanJobs(ctx, s.Now().Add(-s.Cfg.ScanRetention))
	if err != nil {
		return err
	}
	orphans, err := s.Q.DeleteOrphanAttachments(ctx, s.Now().Add(-orphanAge))
	if err != nil {
		return err
	}
	for _, o := range orphans {
		s.deleteObjects(ctx, []string{o.ObjectKey})
	}
	if len(expired)+len(stale)+len(orphans) > 0 || purgedScans > 0 {
		s.Log.Info("janitor cleanup", "expired_exports", len(expired), "stale_exports", len(stale),
			"orphan_uploads", len(orphans), "purged_scan_jobs", purgedScans)
	}
	return nil
}
