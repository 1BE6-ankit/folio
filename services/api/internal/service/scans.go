package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/folio/folio/services/api/internal/db"
	"github.com/folio/folio/services/api/internal/db/gen"
	"github.com/folio/folio/services/api/internal/domain/categorytree"
	"github.com/folio/folio/services/api/internal/domain/mapping"
	"github.com/folio/folio/services/api/internal/domain/money"
	"github.com/folio/folio/services/api/internal/httpx"
	"github.com/folio/folio/services/api/internal/ocrclient"
)

// ScanItemDTO is one extracted line enriched with mapping history.
type ScanItemDTO struct {
	RawName             string         `json:"raw_name"`
	NormalizedRawName   string         `json:"normalized_raw_name"`
	Quantity            money.Quantity `json:"quantity"`
	GrossAmountMinor    int64          `json:"gross_amount_minor"`
	DiscountAmountMinor int64          `json:"discount_amount_minor"`
	Confidence          float64        `json:"confidence"`
	Page                int            `json:"page"`
	SuggestedCategory   string         `json:"suggested_category"`
	SuggestedCategoryID *uuid.UUID     `json:"suggested_category_id"`
	// CategoryID is the pre-selected category: the default mapping, else the
	// model's suggestion, else null. CategorySource says which.
	CategoryID          *uuid.UUID   `json:"category_id"`
	CategorySource      string       `json:"category_source"` // mapping | model_suggestion | none
	ModifierIDs         []uuid.UUID  `json:"modifier_ids"`
	DisplayName         *string      `json:"display_name"`
	DefaultMapping      *MappingDTO  `json:"default_mapping"`
	AlternativeMappings []MappingDTO `json:"alternative_mappings"`
}

// ScanBillDraftItem is a ready-to-edit bill line (BillItemInput shape).
type ScanBillDraftItem struct {
	RawName             string         `json:"raw_name"`
	DisplayName         *string        `json:"display_name"`
	CategoryID          *uuid.UUID     `json:"category_id"`
	Quantity            money.Quantity `json:"quantity"`
	GrossAmountMinor    int64          `json:"gross_amount_minor"`
	DiscountAmountMinor int64          `json:"discount_amount_minor"`
	ModifierIDs         []uuid.UUID    `json:"modifier_ids"`
}

// ScanBillDraft has the BillInput shape: once every category_id is filled it
// can be POSTed to /bills unchanged.
type ScanBillDraft struct {
	MerchantName      string              `json:"merchant_name"`
	TransactionDate   *string             `json:"transaction_date"`
	CurrencyCode      string              `json:"currency_code"`
	BillDiscountMinor int64               `json:"bill_discount_minor"`
	AttachmentIDs     []uuid.UUID         `json:"attachment_ids"`
	Items             []ScanBillDraftItem `json:"items"`
}

// ScanResultDTO is the enriched extraction stored on the job.
type ScanResultDTO struct {
	Provider             string        `json:"provider"`
	DurationMS           int64         `json:"duration_ms"`
	MerchantName         string        `json:"merchant_name"`
	NormalizedMerchant   string        `json:"normalized_merchant"`
	TransactionDate      *string       `json:"transaction_date"`
	CurrencyCode         string        `json:"currency_code"`
	CurrencyDetected     bool          `json:"currency_detected"`
	BillDiscountMinor    int64         `json:"bill_discount_minor"`
	RawTotalMinor        int64         `json:"raw_total_minor"`
	ComputedTotalMinor   int64         `json:"computed_total_minor"`
	TotalMatches         bool          `json:"total_matches"`
	Warnings             []string      `json:"warnings"`
	Items                []ScanItemDTO `json:"items"`
	AttachmentIDs        []uuid.UUID   `json:"attachment_ids"`
	SkippedAttachmentIDs []uuid.UUID   `json:"skipped_attachment_ids"`
	BillDraft            ScanBillDraft `json:"bill_draft"`
}

// ScanJobDTO is GET /scans/{id}.
type ScanJobDTO struct {
	ID            uuid.UUID      `json:"id"`
	Status        string         `json:"status"`
	Attempts      int            `json:"attempts"`
	Provider      string         `json:"provider"`
	ErrorMessage  *string        `json:"error_message"`
	AttachmentIDs []uuid.UUID    `json:"attachment_ids"`
	CreatedAt     time.Time      `json:"created_at"`
	StartedAt     *time.Time     `json:"started_at"`
	CompletedAt   *time.Time     `json:"completed_at"`
	Result        *ScanResultDTO `json:"result"`
}

// Terminal reports whether the job will not change any more.
func (j ScanJobDTO) Terminal() bool { return j.Status == "completed" || j.Status == "failed" }

const providerPending = "pending"

func scanJobDTO(j gen.OcrScanJob) ScanJobDTO {
	d := ScanJobDTO{ID: j.ID, Status: j.Status, Attempts: int(j.Attempts), Provider: j.ProviderUsed, ErrorMessage: j.ErrorMessage,
		AttachmentIDs: nonNil(j.AttachmentIds), CreatedAt: j.CreatedAt, StartedAt: j.StartedAt, CompletedAt: j.CompletedAt}
	if j.Status == "completed" && len(j.RawResultJson) > 0 {
		var r ScanResultDTO
		if json.Unmarshal(j.RawResultJson, &r) == nil {
			d.Result = &r
		}
	}
	return d
}

// ScanInput is the POST /scans body.
type ScanInput struct {
	AttachmentIDs []uuid.UUID `json:"attachment_ids"`
}

// CreateScan queues an OCR scan of uploaded attachments (in page order).
func (s *Service) CreateScan(ctx context.Context, t Tenant, in ScanInput) (ScanJobDTO, error) {
	if len(in.AttachmentIDs) == 0 || len(in.AttachmentIDs) > 20 {
		return ScanJobDTO{}, httpx.Validation("attachment_ids must contain 1-20 uploaded attachments")
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range in.AttachmentIDs {
		if seen[id] {
			return ScanJobDTO{}, httpx.Validation("attachment_ids contains duplicates")
		}
		seen[id] = true
	}
	atts, err := s.Q.ListAttachmentsByIDs(ctx, gen.ListAttachmentsByIDsParams{WorkspaceID: t.WorkspaceID, Ids: in.AttachmentIDs})
	if err != nil {
		return ScanJobDTO{}, err
	}
	if len(atts) != len(in.AttachmentIDs) {
		return ScanJobDTO{}, httpx.Validation("one or more attachment_ids are unknown in this workspace")
	}
	job, err := s.Q.CreateScanJob(ctx, gen.CreateScanJobParams{WorkspaceID: t.WorkspaceID, CreatedBy: &t.UserID,
		AttachmentIds: in.AttachmentIDs, ProviderUsed: providerPending})
	if err != nil {
		return ScanJobDTO{}, err
	}
	s.wakeScanWorkers()
	return scanJobDTO(job), nil
}

// GetScan returns a scan job (with its result once completed).
func (s *Service) GetScan(ctx context.Context, t Tenant, id uuid.UUID) (ScanJobDTO, error) {
	j, err := s.Q.GetScanJob(ctx, gen.GetScanJobParams{WorkspaceID: t.WorkspaceID, ID: id})
	if err != nil {
		return ScanJobDTO{}, mapDBError(err, "scan")
	}
	return scanJobDTO(j), nil
}

func (s *Service) wakeScanWorkers() {
	if s.scanWake == nil {
		return
	}
	select {
	case s.scanWake <- struct{}{}:
	default:
	}
}

// StartScanWorkers runs n in-process workers until ctx is cancelled. They
// wake on new jobs and poll (jobs may be created on other replicas).
func (s *Service) StartScanWorkers(ctx context.Context, n int) {
	if s.OCR == nil || n <= 0 {
		return
	}
	for i := 0; i < n; i++ {
		s.workers.Add(1)
		go func() {
			defer s.workers.Done()
			ticker := time.NewTicker(s.Cfg.ScanPollEvery)
			defer ticker.Stop()
			for {
				for s.processNextScan(ctx) {
				}
				select {
				case <-ctx.Done():
					return
				case <-s.scanWake:
				case <-ticker.C:
				}
			}
		}()
	}
}

// processNextScan claims and processes one job; false when none is pending.
func (s *Service) processNextScan(ctx context.Context) bool {
	if ctx.Err() != nil {
		return false
	}
	job, err := s.Q.ClaimNextScanJob(ctx)
	if err != nil {
		if !db.IsNotFound(err) && ctx.Err() == nil {
			s.Log.Warn("claim scan job", "err", err)
		}
		return false
	}
	s.runScan(ctx, job)
	return true
}

// User-facing failure messages per OCR error code (no upstream internals).
var scanFailureMessages = map[string]string{
	"unsupported_input":    "This file cannot be scanned. Please attach photos (JPEG, PNG or WebP) of the receipt.",
	"model_unavailable":    "Receipt scanning is not available right now: the server's OCR model is missing or cannot read images.",
	"not_implemented":      "Receipt scanning is not enabled on this server.",
	"provider_unavailable": "The receipt reader is temporarily unavailable. Please try again in a moment.",
	"network":              "The receipt reader is temporarily unavailable. Please try again in a moment.",
	"timeout":              "Reading the receipt took too long. Try fewer or sharper photos.",
	"bad_model_output":     "The receipt could not be read. Try a sharper, well-lit photo.",
}

func failureMessage(code string) string {
	if m, ok := scanFailureMessages[code]; ok {
		return m
	}
	return "Receipt scanning failed. Please try again or enter the bill manually."
}

func (s *Service) failScan(ctx context.Context, job gen.OcrScanJob, msg string, provider *string) {
	if _, err := s.Q.FailScanJob(context.WithoutCancel(ctx), gen.FailScanJobParams{WorkspaceID: job.WorkspaceID, ID: job.ID,
		ErrorMessage: &msg, ProviderUsed: provider}); err != nil && !db.IsNotFound(err) {
		s.Log.Warn("fail scan job", "job", job.ID, "err", err)
	}
}

func (s *Service) runScan(ctx context.Context, job gen.OcrScanJob) {
	ws, err := s.Q.GetWorkspace(ctx, job.WorkspaceID)
	if err != nil {
		if !db.IsNotFound(err) { // workspace erased mid-scan: drop silently
			s.Log.Warn("scan: load workspace", "job", job.ID, "err", err)
		}
		return
	}
	t := Tenant{WorkspaceID: ws.ID, BaseCurrency: ws.BaseCurrency}
	atts, err := s.Q.ListAttachmentsByIDs(ctx, gen.ListAttachmentsByIDsParams{WorkspaceID: ws.ID, Ids: job.AttachmentIds})
	if err != nil {
		s.Log.Warn("scan: load attachments", "job", job.ID, "err", err)
		return // stays processing; stale requeue retries it
	}
	var pages []ocrclient.Page
	var used, skipped []uuid.UUID
	for _, a := range atts {
		if !strings.HasPrefix(a.ContentType, "image/") {
			skipped = append(skipped, a.ID)
			continue
		}
		rc, err := s.Store.Get(ctx, a.ObjectKey)
		if err != nil {
			s.failScan(ctx, job, "A receipt image could not be loaded. Please upload it again.", nil)
			return
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			s.failScan(ctx, job, "A receipt image could not be loaded. Please upload it again.", nil)
			return
		}
		pages = append(pages, ocrclient.Page{Data: data, ContentType: a.ContentType, PageOrder: len(pages)})
		used = append(used, a.ID)
	}
	if len(pages) == 0 {
		s.failScan(ctx, job, "PDF receipts cannot be scanned yet. Please attach photos of the receipt, or enter the bill manually.", nil)
		return
	}
	nodes, idx, err := s.loadNodes(ctx, s.Q, ws.ID)
	if err != nil {
		s.Log.Warn("scan: load categories", "job", job.ID, "err", err)
		return
	}
	hints, byHint := categoryHints(nodes, idx)

	var res *ocrclient.Result
	backoff := s.Cfg.ScanRetryBackoff
	for attempt := 1; ; attempt++ {
		// Heartbeat: a retrying job must never look stale to another replica.
		if n, err := s.Q.TouchScanJob(ctx, gen.TouchScanJobParams{WorkspaceID: ws.ID, ID: job.ID}); err != nil || n == 0 {
			if err != nil && ctx.Err() == nil {
				s.Log.Warn("scan heartbeat", "job", job.ID, "err", err)
			}
			return // requeued or failed elsewhere: abandon this attempt
		}
		res, err = s.OCR.Extract(ctx, pages, hints)
		if err == nil {
			break
		}
		if ctx.Err() != nil {
			return // shutting down: leave the job processing for stale requeue
		}
		var oe *ocrclient.Error
		code := "internal"
		if errors.As(err, &oe) {
			code = oe.Code
		}
		if errors.As(err, &oe) && oe.Transient() && attempt < s.Cfg.ScanMaxAttempts {
			s.Log.Warn("scan: transient OCR failure, retrying", "job", job.ID, "attempt", attempt, "code", code)
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				return
			}
			backoff *= 2
			continue
		}
		s.Log.Warn("scan failed", "job", job.ID, "code", code, "err", err)
		s.failScan(ctx, job, failureMessage(code), nil)
		return
	}

	result, err := s.enrichScan(ctx, t, res, idx, byHint)
	if err != nil {
		s.Log.Warn("scan: enrich", "job", job.ID, "err", err)
		s.failScan(ctx, job, failureMessage("internal"), &res.Provider)
		return
	}
	result.AttachmentIDs, result.SkippedAttachmentIDs = used, nonNil(skipped)
	result.BillDraft.AttachmentIDs = used
	if len(skipped) > 0 {
		result.Warnings = append(result.Warnings, "PDF attachments were not scanned (photos only); they stay attached to the bill.")
		result.BillDraft.AttachmentIDs = append(append([]uuid.UUID{}, used...), skipped...)
	}
	raw, _ := json.Marshal(result)
	if _, err := s.Q.CompleteScanJob(context.WithoutCancel(ctx), gen.CompleteScanJobParams{WorkspaceID: ws.ID, ID: job.ID,
		RawResultJson: raw, ProviderUsed: res.Provider}); err != nil && !db.IsNotFound(err) {
		s.Log.Warn("complete scan job", "job", job.ID, "err", err)
	}
}

// categoryHints lists active categories as "Umbrella > ... > Leaf" paths
// (max 150) and indexes paths and unique leaf names for resolving the
// model's suggestion back to an id.
func categoryHints(nodes []categorytree.Node, idx *categorytree.Index) ([]string, map[string]uuid.UUID) {
	byKey := map[string]uuid.UUID{}
	nameCount := map[string]int{}
	var hints []string
	for _, n := range nodes {
		if n.Archived {
			continue
		}
		ids, err := categorytree.ParsePath(n.Path)
		if err != nil {
			continue
		}
		parts := make([]string, 0, len(ids))
		for _, id := range ids {
			c, _ := idx.Get(id)
			parts = append(parts, c.Name)
		}
		path := strings.Join(parts, " > ")
		byKey[strings.ToLower(path)] = n.ID
		nameCount[strings.ToLower(n.Name)]++
		if len(hints) < 150 {
			hints = append(hints, path)
		}
	}
	for _, n := range nodes {
		if !n.Archived && nameCount[strings.ToLower(n.Name)] == 1 {
			byKey[strings.ToLower(n.Name)] = n.ID
		}
	}
	return hints, byKey
}

func (s *Service) enrichScan(ctx context.Context, t Tenant, res *ocrclient.Result, idx *categorytree.Index, byHint map[string]uuid.UUID) (ScanResultDTO, error) {
	r := res.Receipt
	out := ScanResultDTO{Provider: res.Provider, DurationMS: res.DurationMS, MerchantName: r.MerchantName,
		NormalizedMerchant: mapping.NormalizeMerchant(r.MerchantName), BillDiscountMinor: r.BillDiscountMinor,
		RawTotalMinor: r.RawTotalMinor, Warnings: nonNil(r.Warnings), Items: []ScanItemDTO{}}
	if r.TransactionDate != "" {
		if _, err := httpx.ParseDate(r.TransactionDate); err == nil {
			d := r.TransactionDate
			out.TransactionDate = &d
		}
	}
	out.CurrencyCode = t.BaseCurrency
	if money.ValidateCurrency(r.CurrencyCode) == nil {
		out.CurrencyCode, out.CurrencyDetected = r.CurrencyCode, true
	}
	names := make([]string, len(r.Items))
	for i, it := range r.Items {
		names[i] = it.RawName
	}
	sugg, err := s.EnrichItems(ctx, t, r.MerchantName, names)
	if err != nil {
		return out, err
	}
	var computed int64
	for _, it := range r.Items {
		computed += it.GrossAmountMinor - it.DiscountMinor
		qty := money.Quantity(math.Round(it.Quantity * 1000))
		if qty <= 0 {
			qty = money.QuantityOne
		}
		item := ScanItemDTO{RawName: it.RawName, NormalizedRawName: mapping.NormalizeName(it.RawName), Quantity: qty,
			GrossAmountMinor: it.GrossAmountMinor, DiscountAmountMinor: it.DiscountMinor, Confidence: it.Confidence, Page: it.Page,
			SuggestedCategory: it.SuggestedCategory, CategorySource: "none", ModifierIDs: []uuid.UUID{}, AlternativeMappings: []MappingDTO{}}
		if id, ok := byHint[strings.ToLower(strings.TrimSpace(it.SuggestedCategory))]; ok {
			if c, found := idx.Get(id); found && !c.Archived {
				item.SuggestedCategoryID = &id
			}
		}
		if sg, ok := sugg[item.NormalizedRawName]; ok {
			item.DefaultMapping, item.AlternativeMappings = sg.DefaultMapping, sg.AlternativeMappings
		}
		switch {
		case item.DefaultMapping != nil:
			id := item.DefaultMapping.CategoryID
			item.CategoryID, item.CategorySource = &id, "mapping"
			item.ModifierIDs, item.DisplayName = item.DefaultMapping.ModifierIDs, item.DefaultMapping.DisplayName
		case item.SuggestedCategoryID != nil:
			item.CategoryID, item.CategorySource = item.SuggestedCategoryID, "model_suggestion"
		}
		out.Items = append(out.Items, item)
		out.BillDraft.Items = append(out.BillDraft.Items, ScanBillDraftItem{RawName: item.RawName, DisplayName: item.DisplayName,
			CategoryID: item.CategoryID, Quantity: item.Quantity, GrossAmountMinor: item.GrossAmountMinor,
			DiscountAmountMinor: item.DiscountAmountMinor, ModifierIDs: item.ModifierIDs})
	}
	out.ComputedTotalMinor = computed - r.BillDiscountMinor
	out.TotalMatches = r.RawTotalMinor == 0 || r.RawTotalMinor == out.ComputedTotalMinor
	out.BillDraft.MerchantName = r.MerchantName
	out.BillDraft.TransactionDate = out.TransactionDate
	out.BillDraft.CurrencyCode = out.CurrencyCode
	out.BillDraft.BillDiscountMinor = r.BillDiscountMinor
	out.BillDraft.Items = nonNil(out.BillDraft.Items)
	return out, nil
}

// RequeueStaleScans returns jobs stuck in processing (crashed or restarted
// replica) to the queue, failing them after max attempts.
func (s *Service) RequeueStaleScans(ctx context.Context) (int, error) {
	rows, err := s.Q.RequeueStaleScanJobs(ctx, gen.RequeueStaleScanJobsParams{MaxAttempts: int32(s.Cfg.ScanMaxAttempts),
		StaleBefore: s.Now().Add(-s.Cfg.ScanStaleAfter)})
	if err != nil {
		return 0, err
	}
	if len(rows) > 0 {
		s.wakeScanWorkers()
	}
	return len(rows), nil
}
