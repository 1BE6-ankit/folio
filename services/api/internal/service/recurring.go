package service

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/folio/folio/services/api/internal/db"
	"github.com/folio/folio/services/api/internal/db/gen"
	"github.com/folio/folio/services/api/internal/domain/accounting"
	"github.com/folio/folio/services/api/internal/domain/mapping"
	"github.com/folio/folio/services/api/internal/domain/money"
	"github.com/folio/folio/services/api/internal/httpx"
)

// RecurringInput is the POST/PATCH /recurring body (PATCH replaces).
type RecurringInput struct {
	Name                string    `json:"name"`
	MerchantName        string    `json:"merchant_name"`
	OverviewDisplayName *string   `json:"overview_display_name"`
	CategoryID          uuid.UUID `json:"category_id"`
	DefaultAmountMinor  int64     `json:"default_amount_minor"`
	CurrencyCode        *string   `json:"currency_code"`
	DayOfMonth          int       `json:"day_of_month"`
	Note                *string   `json:"note"`
	IsActive            *bool     `json:"is_active"`
}

func (s *Service) validateTemplate(ctx context.Context, t Tenant, in *RecurringInput) (gen.CreateRecurringTemplateParams, error) {
	var p gen.CreateRecurringTemplateParams
	name := strings.Join(strings.Fields(in.Name), " ")
	if name == "" || utf8.RuneCountInString(name) > 120 {
		return p, httpx.Validation("name must be 1-120 characters")
	}
	merchant := strings.Join(strings.Fields(in.MerchantName), " ")
	if merchant == "" {
		merchant = name
	}
	if utf8.RuneCountInString(merchant) > 200 {
		return p, httpx.Validation("merchant_name must be at most 200 characters")
	}
	overview, err := trimOptional(in.OverviewDisplayName, 200, "overview_display_name")
	if err != nil {
		return p, err
	}
	note, err := trimOptional(in.Note, 2000, "note")
	if err != nil {
		return p, err
	}
	if in.DayOfMonth < 1 || in.DayOfMonth > 31 {
		return p, httpx.Validation("day_of_month must be between 1 and 31")
	}
	if err := money.CheckAmount(in.DefaultAmountMinor); err != nil {
		return p, httpx.ValidationErr("default_amount_minor is out of range", err)
	}
	ccy := t.BaseCurrency
	if in.CurrencyCode != nil {
		ccy = strings.ToUpper(strings.TrimSpace(*in.CurrencyCode))
	}
	if err := money.ValidateCurrency(ccy); err != nil {
		return p, httpx.ValidationErr("currency_code must be an ISO 4217 code", err)
	}
	n, err := s.Q.CountActiveCategoriesByIDs(ctx, gen.CountActiveCategoriesByIDsParams{WorkspaceID: t.WorkspaceID, Ids: []uuid.UUID{in.CategoryID}})
	if err != nil {
		return p, err
	}
	if n != 1 {
		return p, httpx.Validation("category_id is unknown or archived in this workspace")
	}
	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	}
	return gen.CreateRecurringTemplateParams{WorkspaceID: t.WorkspaceID, Name: name, MerchantName: merchant, OverviewDisplayName: overview,
		CategoryID: in.CategoryID, DefaultAmountMinor: in.DefaultAmountMinor, CurrencyCode: ccy, DayOfMonth: int32(in.DayOfMonth),
		Note: note, IsActive: active}, nil
}

// ListRecurring returns templates.
func (s *Service) ListRecurring(ctx context.Context, t Tenant, includeInactive bool) ([]RecurringTemplateDTO, error) {
	ts, err := s.Q.ListRecurringTemplates(ctx, gen.ListRecurringTemplatesParams{WorkspaceID: t.WorkspaceID, IncludeInactive: includeInactive})
	if err != nil {
		return nil, err
	}
	out := make([]RecurringTemplateDTO, len(ts))
	for i, x := range ts {
		out[i] = templateDTO(x)
	}
	return out, nil
}

// CreateRecurring creates a template.
func (s *Service) CreateRecurring(ctx context.Context, t Tenant, in RecurringInput) (RecurringTemplateDTO, error) {
	p, err := s.validateTemplate(ctx, t, &in)
	if err != nil {
		return RecurringTemplateDTO{}, err
	}
	x, err := s.Q.CreateRecurringTemplate(ctx, p)
	if err != nil {
		return RecurringTemplateDTO{}, mapDBError(err, "recurring template")
	}
	return templateDTO(x), nil
}

// UpdateRecurring replaces a template. Already materialized drafts keep
// their amounts (confirm can override them).
func (s *Service) UpdateRecurring(ctx context.Context, t Tenant, id uuid.UUID, in RecurringInput) (RecurringTemplateDTO, error) {
	p, err := s.validateTemplate(ctx, t, &in)
	if err != nil {
		return RecurringTemplateDTO{}, err
	}
	x, err := s.Q.UpdateRecurringTemplate(ctx, gen.UpdateRecurringTemplateParams{WorkspaceID: t.WorkspaceID, ID: id, Name: p.Name,
		MerchantName: p.MerchantName, OverviewDisplayName: p.OverviewDisplayName, CategoryID: p.CategoryID,
		DefaultAmountMinor: p.DefaultAmountMinor, CurrencyCode: p.CurrencyCode, DayOfMonth: p.DayOfMonth, Note: p.Note, IsActive: p.IsActive})
	if err != nil {
		return RecurringTemplateDTO{}, mapDBError(err, "recurring template")
	}
	return templateDTO(x), nil
}

// DeleteRecurring deletes a template and its unconfirmed drafts; confirmed
// bills stay (their template link is cleared).
func (s *Service) DeleteRecurring(ctx context.Context, t Tenant, id uuid.UUID) error {
	err := s.tx(ctx, func(q *gen.Queries) error {
		if _, err := q.DeletePendingBillsForTemplate(ctx, gen.DeletePendingBillsForTemplateParams{WorkspaceID: t.WorkspaceID, TemplateID: &id}); err != nil {
			return err
		}
		n, err := q.DeleteRecurringTemplate(ctx, gen.DeleteRecurringTemplateParams{WorkspaceID: t.WorkspaceID, ID: id})
		if err != nil {
			return err
		}
		if n == 0 {
			return httpx.NotFound("recurring template")
		}
		return nil
	})
	return mapDBError(err, "recurring template")
}

// SkippedTemplate explains why a template produced no draft.
type SkippedTemplate struct {
	TemplateID uuid.UUID `json:"template_id"`
	Reason     string    `json:"reason"`
}

// PendingDTO is the pending-recurring strip for one month.
type PendingDTO struct {
	Month   string            `json:"month"`
	Bills   []BillDTO         `json:"bills"`
	Skipped []SkippedTemplate `json:"skipped"`
}

// inWindow: drafts are materialized only from the template's creation month
// up to RecurringFutureMonths ahead of today (viewing 2019 must not spawn
// years of drafts for a template created in 2026).
func (s *Service) inWindow(tpl gen.RecurringTemplate, month string) bool {
	created := accounting.AccountingMonth(tpl.CreatedAt.UTC())
	last, _ := accounting.ShiftMonth(s.currentMonth(), s.Cfg.RecurringFutureMonths)
	return month >= created && month <= last
}

func (s *Service) materialize(ctx context.Context, q *gen.Queries, t Tenant, tpl gen.RecurringTemplate, month string) (gen.Bill, error) {
	due, err := accounting.DueDate(month, int(tpl.DayOfMonth))
	if err != nil {
		return gen.Bill{}, err
	}
	rate := money.RateOne
	if tpl.CurrencyCode != t.BaseCurrency {
		if s.FX == nil {
			return gen.Bill{}, httpx.Validation("no FX provider for foreign-currency template")
		}
		qte, err := s.FX.Rate(ctx, tpl.CurrencyCode, t.BaseCurrency, due)
		if err != nil {
			return gen.Bill{}, httpx.ValidationErr("exchange rate unavailable for "+tpl.CurrencyCode, err)
		}
		rate = qte.Rate
	}
	tot, err := accounting.Compute(accounting.BillInput{CurrencyCode: tpl.CurrencyCode, BaseCurrency: t.BaseCurrency, ExchangeRate: rate, GrossMinor: tpl.DefaultAmountMinor})
	if err != nil {
		return gen.Bill{}, mapDomainError(err)
	}
	num, err := q.NextBillNumber(ctx, gen.NextBillNumberParams{WorkspaceID: t.WorkspaceID, AccountingMonth: month})
	if err != nil {
		return gen.Bill{}, err
	}
	catID := tpl.CategoryID
	return q.CreateBill(ctx, gen.CreateBillParams{
		ID: uuid.New(), WorkspaceID: t.WorkspaceID, BillNumber: num, MerchantName: tpl.MerchantName,
		NormalizedMerchant: mapping.NormalizeMerchant(tpl.MerchantName), OverviewDisplayName: tpl.OverviewDisplayName,
		OverviewCategoryID: &catID, Note: tpl.Note, TransactionDate: due, AccountingDate: due, CurrencyCode: tpl.CurrencyCode,
		ExchangeRate: rate, GrossAmountMinor: tot.GrossMinor, NetAmountMinor: tot.NetMinor, TotalDiscountMinor: tot.TotalDiscountMinor,
		EffectiveAmountMinor: tot.EffectiveMinor, EffectiveBaseAmountMinor: tot.EffectiveBaseMinor,
		Status: "pending_recurring", RecurringTemplateID: &tpl.ID, CreatedBy: &t.UserID,
	})
}

// PendingRecurring lazily materializes drafts for every active template that
// has no bill in month yet, then returns the month's unconfirmed drafts.
// Idempotent and safe under concurrency (advisory lock + unique index).
func (s *Service) PendingRecurring(ctx context.Context, t Tenant, month string) (PendingDTO, error) {
	if month == "" {
		month = s.currentMonth()
	}
	if _, err := accounting.ParseMonth(month); err != nil {
		return PendingDTO{}, mapDomainError(err)
	}
	out := PendingDTO{Month: month, Skipped: []SkippedTemplate{}}
	err := s.tx(ctx, func(q *gen.Queries) error {
		if err := q.LockRecurringMonth(ctx, gen.LockRecurringMonthParams{WorkspaceID: t.WorkspaceID, AccountingMonth: month}); err != nil {
			return err
		}
		missing, err := q.ListTemplatesMissingBill(ctx, gen.ListTemplatesMissingBillParams{WorkspaceID: t.WorkspaceID, AccountingMonth: month})
		if err != nil {
			return err
		}
		for _, tpl := range missing {
			if !s.inWindow(tpl, month) {
				continue
			}
			if _, err := s.materialize(ctx, q, t, tpl, month); err != nil {
				if apiErr, ok := err.(*httpx.Error); ok && apiErr.Status < 500 {
					out.Skipped = append(out.Skipped, SkippedTemplate{TemplateID: tpl.ID, Reason: apiErr.Message})
					continue
				}
				return err
			}
		}
		return nil
	})
	if err != nil {
		return PendingDTO{}, mapDBError(err, "recurring bill")
	}
	bills, err := s.Q.ListPendingRecurringBills(ctx, gen.ListPendingRecurringBillsParams{WorkspaceID: t.WorkspaceID, AccountingMonth: month})
	if err != nil {
		return PendingDTO{}, err
	}
	if out.Bills, err = s.billDTOs(ctx, s.Q, t, bills); err != nil {
		return PendingDTO{}, err
	}
	return out, nil
}

// ConfirmInput is the one-tap confirm body; every field is optional.
type ConfirmInput struct {
	Month           *string     `json:"month"`
	AmountMinor     *int64      `json:"amount_minor"`
	Note            *string     `json:"note"`
	TransactionDate *httpx.Date `json:"transaction_date"`
	ExchangeRate    *money.Rate `json:"exchange_rate"`
}

// ConfirmRecurring turns the month's draft for a template into a confirmed
// bill (materializing it first if needed), with optional amount / note /
// date overrides. Totals are recomputed by the accounting engine.
func (s *Service) ConfirmRecurring(ctx context.Context, t Tenant, templateID uuid.UUID, in ConfirmInput) (BillDTO, error) {
	month := s.currentMonth()
	if in.Month != nil {
		month = *in.Month
	}
	if _, err := accounting.ParseMonth(month); err != nil {
		return BillDTO{}, mapDomainError(err)
	}
	note, err := trimOptional(in.Note, 2000, "note")
	if err != nil {
		return BillDTO{}, err
	}
	var billID uuid.UUID
	err = s.tx(ctx, func(q *gen.Queries) error {
		if err := q.LockRecurringMonth(ctx, gen.LockRecurringMonthParams{WorkspaceID: t.WorkspaceID, AccountingMonth: month}); err != nil {
			return err
		}
		tpl, err := q.GetRecurringTemplate(ctx, gen.GetRecurringTemplateParams{WorkspaceID: t.WorkspaceID, ID: templateID})
		if err != nil {
			return err
		}
		bill, err := q.GetRecurringBillForMonth(ctx, gen.GetRecurringBillForMonthParams{WorkspaceID: t.WorkspaceID, TemplateID: &templateID, AccountingMonth: month})
		switch {
		case db.IsNotFound(err):
			if !tpl.IsActive {
				return httpx.Conflict("template_inactive", "the recurring template is inactive")
			}
			if bill, err = s.materialize(ctx, q, t, tpl, month); err != nil {
				return err
			}
		case err != nil:
			return err
		}
		if bill.Status == "confirmed" {
			return httpx.Conflict("already_confirmed", "this recurring bill is already confirmed for "+month)
		}
		amount := bill.GrossAmountMinor
		if in.AmountMinor != nil {
			amount = *in.AmountMinor
		}
		rate := bill.ExchangeRate
		if in.ExchangeRate != nil {
			if bill.CurrencyCode == t.BaseCurrency && *in.ExchangeRate != money.RateOne {
				return httpx.Validation("exchange_rate must be 1 for base-currency bills")
			}
			rate = *in.ExchangeRate
		}
		txDate, accDate := bill.TransactionDate, bill.AccountingDate
		if in.TransactionDate != nil {
			txDate = in.TransactionDate.Time
			// The bill stays in the month being confirmed (deferred billing).
			if accounting.AccountingMonth(txDate) == month {
				accDate = txDate
			} else {
				accDate, _ = accounting.ParseMonth(month)
			}
		}
		if note == nil {
			note = bill.Note
		}
		tot, err := accounting.Compute(accounting.BillInput{CurrencyCode: bill.CurrencyCode, BaseCurrency: t.BaseCurrency, ExchangeRate: rate, GrossMinor: amount})
		if err != nil {
			return mapDomainError(err)
		}
		_, err = q.UpdateBill(ctx, gen.UpdateBillParams{
			WorkspaceID: t.WorkspaceID, ID: bill.ID, BillNumber: bill.BillNumber, MerchantName: bill.MerchantName,
			NormalizedMerchant: bill.NormalizedMerchant, OverviewDisplayName: bill.OverviewDisplayName,
			OverviewCategoryID: bill.OverviewCategoryID, Note: note, TransactionDate: txDate, AccountingDate: accDate,
			CurrencyCode: bill.CurrencyCode, ExchangeRate: rate, GrossAmountMinor: tot.GrossMinor, NetAmountMinor: tot.NetMinor,
			TotalDiscountMinor: tot.TotalDiscountMinor, EffectiveAmountMinor: tot.EffectiveMinor,
			EffectiveBaseAmountMinor: tot.EffectiveBaseMinor, Status: "confirmed",
		})
		billID = bill.ID
		return err
	})
	if err != nil {
		return BillDTO{}, mapDBError(err, "recurring template")
	}
	return s.GetBill(ctx, t, billID)
}

// FXRate looks up a rate for the FX endpoint.
func (s *Service) FXRate(ctx context.Context, from, to string, date time.Time) (FXRateDTO, error) {
	from, to = strings.ToUpper(from), strings.ToUpper(to)
	if money.ValidateCurrency(from) != nil || money.ValidateCurrency(to) != nil {
		return FXRateDTO{}, httpx.Validation("from and to must be ISO 4217 codes")
	}
	if date.After(s.today()) {
		return FXRateDTO{}, httpx.Validation("date cannot be in the future")
	}
	if s.FX == nil {
		return FXRateDTO{}, httpx.Upstream("fx_unavailable", "no FX provider configured", nil)
	}
	q, err := s.FX.Rate(ctx, from, to, date)
	if err != nil {
		return FXRateDTO{}, httpx.Upstream("fx_unavailable", "exchange rate lookup failed", err)
	}
	return FXRateDTO{From: from, To: to, RequestedDate: httpx.NewDate(date), Date: httpx.NewDate(q.Date), Rate: q.Rate}, nil
}
