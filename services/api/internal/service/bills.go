package service

import (
	"bytes"
	"context"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/folio/folio/services/api/internal/db/gen"
	"github.com/folio/folio/services/api/internal/domain/accounting"
	"github.com/folio/folio/services/api/internal/domain/mapping"
	"github.com/folio/folio/services/api/internal/domain/money"
	"github.com/folio/folio/services/api/internal/httpx"
)

// BillItemInput is one line item in a bill request.
type BillItemInput struct {
	RawName             string          `json:"raw_name"`
	DisplayName         *string         `json:"display_name"`
	CategoryID          uuid.UUID       `json:"category_id"`
	Quantity            *money.Quantity `json:"quantity"`
	GrossAmountMinor    int64           `json:"gross_amount_minor"`
	DiscountAmountMinor int64           `json:"discount_amount_minor"`
	SplitDivisor        *money.Divisor  `json:"split_divisor"`
	MyShareAmountMinor  *int64          `json:"my_share_amount_minor"`
	ModifierIDs         []uuid.UUID     `json:"modifier_ids"`
}

// BillInput is the POST /bills and PATCH /bills/{id} body. PATCH replaces
// the whole bill (header, items, tags and attachment order).
type BillInput struct {
	MerchantName        string          `json:"merchant_name"`
	OverviewDisplayName *string         `json:"overview_display_name"`
	OverviewCategoryID  *uuid.UUID      `json:"overview_category_id"`
	Note                *string         `json:"note"`
	TransactionDate     *httpx.Date     `json:"transaction_date"`
	AccountingMonth     *string         `json:"accounting_month"` // override (deferred billing)
	CurrencyCode        *string         `json:"currency_code"`
	ExchangeRate        *money.Rate     `json:"exchange_rate"` // omitted: looked up for transaction_date
	BillDiscountMinor   int64           `json:"bill_discount_minor"`
	GrossAmountMinor    *int64          `json:"gross_amount_minor"` // un-itemized bills only
	SplitDivisor        *money.Divisor  `json:"split_divisor"`
	MyShareAmountMinor  *int64          `json:"my_share_amount_minor"`
	Status              *string         `json:"status"` // draft | confirmed (default)
	ModifierIDs         []uuid.UUID     `json:"modifier_ids"`
	AttachmentIDs       []uuid.UUID     `json:"attachment_ids"`
	Items               []BillItemInput `json:"items"`
}

// preparedBill is a validated, fully computed bill ready to persist.
type preparedBill struct {
	header      gen.CreateBillParams
	items       []gen.InsertBillItemsParams
	itemMods    [][]uuid.UUID
	billMods    []uuid.UUID
	attachments []uuid.UUID
	month       string
}

func trimOptional(p *string, max int, field string) (*string, error) {
	if p == nil {
		return nil, nil
	}
	v := strings.TrimSpace(*p)
	if v == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(v) > max {
		return nil, httpx.Validation(fmt.Sprintf("%s must be at most %d characters", field, max))
	}
	return &v, nil
}

func uniqueIDs(ids []uuid.UUID) []uuid.UUID {
	return mapping.CanonicalModifierIDs(ids)
}

// prepare validates the input, resolves currency / FX, runs the accounting
// engine and builds the rows to write.
func (s *Service) prepare(ctx context.Context, t Tenant, in BillInput, status string) (preparedBill, error) {
	var pb preparedBill
	merchant := strings.Join(strings.Fields(in.MerchantName), " ")
	if merchant == "" || utf8.RuneCountInString(merchant) > 200 {
		return pb, httpx.Validation("merchant_name must be 1-200 characters")
	}
	if in.TransactionDate == nil || in.TransactionDate.IsZero() {
		return pb, httpx.Validation("transaction_date is required (YYYY-MM-DD)")
	}
	overviewName, err := trimOptional(in.OverviewDisplayName, 200, "overview_display_name")
	if err != nil {
		return pb, err
	}
	note, err := trimOptional(in.Note, 2000, "note")
	if err != nil {
		return pb, err
	}
	if overviewName != nil && in.OverviewCategoryID == nil {
		return pb, httpx.Validation("overview_category_id is required when overview_display_name is set")
	}
	if len(in.Items) == 0 {
		if in.GrossAmountMinor == nil {
			return pb, httpx.Validation("gross_amount_minor is required for a bill without line items")
		}
		if in.OverviewCategoryID == nil {
			return pb, httpx.Validation("overview_category_id is required for a bill without line items")
		}
	} else if in.GrossAmountMinor != nil {
		return pb, httpx.Validation("gross_amount_minor is derived from the items; omit it for itemized bills")
	}
	if len(in.AttachmentIDs) > 20 {
		return pb, httpx.Validation("at most 20 attachments per bill")
	}

	accDate, err := accounting.AccountingDate(in.TransactionDate.Time, deref(in.AccountingMonth))
	if err != nil {
		return pb, mapDomainError(err)
	}
	ccy := t.BaseCurrency
	if in.CurrencyCode != nil {
		ccy = strings.ToUpper(strings.TrimSpace(*in.CurrencyCode))
	}
	if err := money.ValidateCurrency(ccy); err != nil {
		return pb, httpx.ValidationErr("currency_code must be an ISO 4217 code", err)
	}
	rate := money.RateOne
	switch {
	case ccy == t.BaseCurrency:
		if in.ExchangeRate != nil && *in.ExchangeRate != money.RateOne {
			return pb, httpx.Validation("exchange_rate must be 1 when the bill is in the base currency")
		}
	case in.ExchangeRate != nil:
		if *in.ExchangeRate <= 0 {
			return pb, httpx.Validation("exchange_rate must be positive")
		}
		rate = *in.ExchangeRate
	default:
		if s.FX == nil {
			return pb, httpx.Validation("exchange_rate is required for foreign-currency bills")
		}
		q, err := s.FX.Rate(ctx, ccy, t.BaseCurrency, in.TransactionDate.Time)
		if err != nil {
			return pb, httpx.ValidationErr("could not look up an exchange rate; pass exchange_rate explicitly", err)
		}
		rate = q.Rate
	}

	calc := accounting.BillInput{CurrencyCode: ccy, BaseCurrency: t.BaseCurrency, ExchangeRate: rate,
		BillDiscountMinor: in.BillDiscountMinor, SplitDivisor: in.SplitDivisor, MyShareMinor: in.MyShareAmountMinor}
	if in.GrossAmountMinor != nil {
		calc.GrossMinor = *in.GrossAmountMinor
	}
	pb.itemMods = make([][]uuid.UUID, len(in.Items))
	for i, it := range in.Items {
		raw := strings.Join(strings.Fields(it.RawName), " ")
		if raw == "" || utf8.RuneCountInString(raw) > 300 {
			return pb, httpx.Validation("raw_name must be 1-300 characters").WithDetail("item_index", i)
		}
		if it.CategoryID == uuid.Nil {
			return pb, httpx.Validation("category_id is required for every item").WithDetail("item_index", i)
		}
		if it.Quantity != nil && *it.Quantity <= 0 {
			return pb, httpx.Validation("quantity must be positive").WithDetail("item_index", i)
		}
		if _, err := trimOptional(it.DisplayName, 200, "display_name"); err != nil {
			return pb, err
		}
		calc.Items = append(calc.Items, accounting.ItemInput{GrossMinor: it.GrossAmountMinor, DiscountMinor: it.DiscountAmountMinor,
			SplitDivisor: it.SplitDivisor, MyShareMinor: it.MyShareAmountMinor})
		pb.itemMods[i] = uniqueIDs(it.ModifierIDs)
	}
	tot, err := accounting.Compute(calc)
	if err != nil {
		return pb, mapDomainError(err)
	}

	billID := uuid.New()
	pb.month = accounting.AccountingMonth(accDate)
	pb.header = gen.CreateBillParams{
		ID: billID, WorkspaceID: t.WorkspaceID, MerchantName: merchant, NormalizedMerchant: mapping.NormalizeMerchant(merchant),
		OverviewDisplayName: overviewName, OverviewCategoryID: in.OverviewCategoryID, Note: note,
		TransactionDate: in.TransactionDate.Time, AccountingDate: accDate, CurrencyCode: ccy, ExchangeRate: rate,
		BillDiscountMinor: in.BillDiscountMinor, TotalDiscountMinor: tot.TotalDiscountMinor, GrossAmountMinor: tot.GrossMinor,
		NetAmountMinor: tot.NetMinor, SplitDivisor: in.SplitDivisor, MyShareAmountMinor: in.MyShareAmountMinor,
		EffectiveAmountMinor: tot.EffectiveMinor, EffectiveBaseAmountMinor: tot.EffectiveBaseMinor,
		Status: status, CreatedBy: &t.UserID,
	}
	for i, it := range in.Items {
		qty := money.QuantityOne
		if it.Quantity != nil {
			qty = *it.Quantity
		}
		display, _ := trimOptional(it.DisplayName, 200, "display_name")
		raw := strings.Join(strings.Fields(it.RawName), " ")
		pb.items = append(pb.items, gen.InsertBillItemsParams{
			ID: uuid.New(), WorkspaceID: t.WorkspaceID, BillID: billID, SortOrder: int32(i), RawName: raw,
			NormalizedRawName: mapping.NormalizeName(raw), DisplayName: display, CategoryID: it.CategoryID, Quantity: qty,
			GrossAmountMinor: it.GrossAmountMinor, DiscountAmountMinor: it.DiscountAmountMinor, SplitDivisor: it.SplitDivisor,
			MyShareAmountMinor: it.MyShareAmountMinor, EffectiveAmountMinor: tot.Items[i].EffectiveMinor,
			EffectiveBaseAmountMinor: tot.Items[i].EffectiveBaseMinor,
		})
	}
	pb.billMods = uniqueIDs(in.ModifierIDs)
	pb.attachments = in.AttachmentIDs
	return pb, nil
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func billStatus(p *string, def string) (string, error) {
	if p == nil {
		return def, nil
	}
	switch *p {
	case "draft", "confirmed":
		return *p, nil
	}
	return "", httpx.Validation("status must be draft or confirmed")
}

// checkReferences verifies that every category / modifier the bill uses is
// active in the workspace. Ids already used by the bill before an edit are
// exempt (a category archived later must not block editing the old bill).
func checkReferences(ctx context.Context, q *gen.Queries, ws uuid.UUID, pb preparedBill, prevCats, prevMods map[uuid.UUID]bool) error {
	cats := map[uuid.UUID]bool{}
	if pb.header.OverviewCategoryID != nil && !prevCats[*pb.header.OverviewCategoryID] {
		cats[*pb.header.OverviewCategoryID] = true
	}
	for _, it := range pb.items {
		if !prevCats[it.CategoryID] {
			cats[it.CategoryID] = true
		}
	}
	mods := map[uuid.UUID]bool{}
	for _, m := range pb.billMods {
		if !prevMods[m] {
			mods[m] = true
		}
	}
	for _, ms := range pb.itemMods {
		for _, m := range ms {
			if !prevMods[m] {
				mods[m] = true
			}
		}
	}
	if len(cats) > 0 {
		ids := keys(cats)
		n, err := q.CountActiveCategoriesByIDs(ctx, gen.CountActiveCategoriesByIDsParams{WorkspaceID: ws, Ids: ids})
		if err != nil {
			return err
		}
		if int(n) != len(ids) {
			return httpx.Validation("one or more category_id values are unknown or archived in this workspace")
		}
	}
	if len(mods) > 0 {
		ids := keys(mods)
		n, err := q.CountActiveModifiersByIDs(ctx, gen.CountActiveModifiersByIDsParams{WorkspaceID: ws, Ids: ids})
		if err != nil {
			return err
		}
		if int(n) != len(ids) {
			return httpx.Validation("one or more modifier_ids are unknown or archived in this workspace")
		}
	}
	return nil
}

func keys(m map[uuid.UUID]bool) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return bytes.Compare(out[i][:], out[j][:]) < 0 })
	return out
}

// writeChildren inserts items, item tags, bill tags and links attachments.
func writeChildren(ctx context.Context, q *gen.Queries, ws, billID uuid.UUID, pb preparedBill) error {
	if len(pb.items) > 0 {
		for i := range pb.items {
			pb.items[i].BillID = billID
		}
		if _, err := q.InsertBillItems(ctx, pb.items); err != nil {
			return err
		}
	}
	var links []gen.InsertBillItemModifiersParams
	for i, ms := range pb.itemMods {
		for _, m := range ms {
			links = append(links, gen.InsertBillItemModifiersParams{WorkspaceID: ws, BillItemID: pb.items[i].ID, ModifierID: m})
		}
	}
	if len(links) > 0 {
		if _, err := q.InsertBillItemModifiers(ctx, links); err != nil {
			return err
		}
	}
	if len(pb.billMods) > 0 {
		bl := make([]gen.InsertBillModifiersParams, len(pb.billMods))
		for i, m := range pb.billMods {
			bl[i] = gen.InsertBillModifiersParams{WorkspaceID: ws, BillID: billID, ModifierID: m}
		}
		if _, err := q.InsertBillModifiers(ctx, bl); err != nil {
			return err
		}
	}
	if len(pb.attachments) > 0 {
		ids := pb.attachments
		seen := map[uuid.UUID]bool{}
		for _, id := range ids {
			if seen[id] {
				return httpx.Validation("attachment_ids contains duplicates")
			}
			seen[id] = true
		}
		n, err := q.AssignAttachmentsToBill(ctx, gen.AssignAttachmentsToBillParams{WorkspaceID: ws, BillID: billID, Ids: ids})
		if err != nil {
			return err
		}
		if int(n) != len(ids) {
			return httpx.Validation("one or more attachment_ids are unknown or belong to another bill")
		}
	}
	return nil
}

type mappingKey struct {
	merchant, raw string
	category      uuid.UUID
	mods          string
	display       string
}

func keyOf(merchant, raw string, cat uuid.UUID, mods []uuid.UUID, display *string) mappingKey {
	var b strings.Builder
	for _, m := range mapping.CanonicalModifierIDs(mods) {
		b.WriteString(m.String())
	}
	return mappingKey{merchant: merchant, raw: raw, category: cat, mods: b.String(), display: deref(display)}
}

// learnMappings records (merchant, raw name) -> (category, modifiers) for
// every item whose mapping is new relative to `previous`, then prunes each
// key to its 5 most recent rows.
func learnMappings(ctx context.Context, q *gen.Queries, ws uuid.UUID, pb preparedBill, previous map[mappingKey]bool) error {
	for i, it := range pb.items {
		if it.NormalizedRawName == "" {
			continue
		}
		k := keyOf(pb.header.NormalizedMerchant, it.NormalizedRawName, it.CategoryID, pb.itemMods[i], it.DisplayName)
		if previous[k] {
			continue
		}
		previous[k] = true
		if _, err := q.UpsertMapping(ctx, gen.UpsertMappingParams{WorkspaceID: ws, NormalizedMerchant: pb.header.NormalizedMerchant,
			NormalizedRawName: it.NormalizedRawName, CategoryID: it.CategoryID, ModifierIds: pb.itemMods[i], DisplayName: it.DisplayName}); err != nil {
			return err
		}
		if _, err := q.PruneMappings(ctx, gen.PruneMappingsParams{WorkspaceID: ws, NormalizedMerchant: pb.header.NormalizedMerchant, NormalizedRawName: it.NormalizedRawName}); err != nil {
			return err
		}
	}
	return nil
}

// CreateBill atomically creates a bill with items, tags, attachment links and
// mapping-history updates.
func (s *Service) CreateBill(ctx context.Context, t Tenant, in BillInput) (BillDTO, error) {
	status, err := billStatus(in.Status, "confirmed")
	if err != nil {
		return BillDTO{}, err
	}
	pb, err := s.prepare(ctx, t, in, status)
	if err != nil {
		return BillDTO{}, err
	}
	err = s.tx(ctx, func(q *gen.Queries) error {
		if err := checkReferences(ctx, q, t.WorkspaceID, pb, nil, nil); err != nil {
			return err
		}
		num, err := q.NextBillNumber(ctx, gen.NextBillNumberParams{WorkspaceID: t.WorkspaceID, AccountingMonth: pb.month})
		if err != nil {
			return err
		}
		pb.header.BillNumber = num
		if _, err := q.CreateBill(ctx, pb.header); err != nil {
			return err
		}
		if err := writeChildren(ctx, q, t.WorkspaceID, pb.header.ID, pb); err != nil {
			return err
		}
		return learnMappings(ctx, q, t.WorkspaceID, pb, map[mappingKey]bool{})
	})
	if err != nil {
		return BillDTO{}, mapDBError(err, "bill")
	}
	return s.GetBill(ctx, t, pb.header.ID)
}

// UpdateBill replaces a bill. The ledger number is kept unless the
// accounting month changes (then the bill is numbered in its new month).
func (s *Service) UpdateBill(ctx context.Context, t Tenant, id uuid.UUID, in BillInput) (BillDTO, error) {
	var removedKeys []string
	err := s.tx(ctx, func(q *gen.Queries) error {
		old, err := q.GetBillForUpdate(ctx, gen.GetBillForUpdateParams{WorkspaceID: t.WorkspaceID, ID: id})
		if err != nil {
			return err
		}
		if old.Status == "pending_recurring" {
			return httpx.Conflict("pending_recurring", "confirm pending recurring bills via /recurring/{id}/confirm")
		}
		status, err := billStatus(in.Status, old.Status)
		if err != nil {
			return err
		}
		pb, err := s.prepare(ctx, t, in, status)
		if err != nil {
			return err
		}
		oldItems, err := q.ListBillItems(ctx, gen.ListBillItemsParams{WorkspaceID: t.WorkspaceID, BillID: id})
		if err != nil {
			return err
		}
		itemMods, err := q.ListItemModifiersForBills(ctx, gen.ListItemModifiersForBillsParams{WorkspaceID: t.WorkspaceID, BillIds: []uuid.UUID{id}})
		if err != nil {
			return err
		}
		billMods, err := q.ListBillModifiersForBills(ctx, gen.ListBillModifiersForBillsParams{WorkspaceID: t.WorkspaceID, BillIds: []uuid.UUID{id}})
		if err != nil {
			return err
		}
		prevCats, prevMods := map[uuid.UUID]bool{}, map[uuid.UUID]bool{}
		if old.OverviewCategoryID != nil {
			prevCats[*old.OverviewCategoryID] = true
		}
		modsByItem := map[uuid.UUID][]uuid.UUID{}
		for _, m := range itemMods {
			modsByItem[m.BillItemID] = append(modsByItem[m.BillItemID], m.ModifierID)
			prevMods[m.ModifierID] = true
		}
		for _, m := range billMods {
			prevMods[m.ModifierID] = true
		}
		previous := map[mappingKey]bool{}
		for _, it := range oldItems {
			prevCats[it.CategoryID] = true
			previous[keyOf(old.NormalizedMerchant, it.NormalizedRawName, it.CategoryID, modsByItem[it.ID], it.DisplayName)] = true
		}
		if err := checkReferences(ctx, q, t.WorkspaceID, pb, prevCats, prevMods); err != nil {
			return err
		}
		number := old.BillNumber
		if pb.month != old.AccountingMonth {
			if number, err = q.NextBillNumber(ctx, gen.NextBillNumberParams{WorkspaceID: t.WorkspaceID, AccountingMonth: pb.month}); err != nil {
				return err
			}
		}
		h := pb.header
		if _, err := q.UpdateBill(ctx, gen.UpdateBillParams{
			WorkspaceID: t.WorkspaceID, ID: id, BillNumber: number, MerchantName: h.MerchantName, NormalizedMerchant: h.NormalizedMerchant,
			OverviewDisplayName: h.OverviewDisplayName, OverviewCategoryID: h.OverviewCategoryID, Note: h.Note,
			TransactionDate: h.TransactionDate, AccountingDate: h.AccountingDate, CurrencyCode: h.CurrencyCode, ExchangeRate: h.ExchangeRate,
			BillDiscountMinor: h.BillDiscountMinor, TotalDiscountMinor: h.TotalDiscountMinor, GrossAmountMinor: h.GrossAmountMinor,
			NetAmountMinor: h.NetAmountMinor, SplitDivisor: h.SplitDivisor, MyShareAmountMinor: h.MyShareAmountMinor,
			EffectiveAmountMinor: h.EffectiveAmountMinor, EffectiveBaseAmountMinor: h.EffectiveBaseAmountMinor, Status: status,
		}); err != nil {
			return err
		}
		if _, err := q.DeleteBillItems(ctx, gen.DeleteBillItemsParams{WorkspaceID: t.WorkspaceID, BillID: id}); err != nil {
			return err
		}
		if _, err := q.DeleteBillModifiers(ctx, gen.DeleteBillModifiersParams{WorkspaceID: t.WorkspaceID, BillID: id}); err != nil {
			return err
		}
		if removedKeys, err = q.DetachAttachmentsNotIn(ctx, gen.DetachAttachmentsNotInParams{WorkspaceID: t.WorkspaceID, BillID: id, KeepIds: pb.attachments}); err != nil {
			return err
		}
		if err := writeChildren(ctx, q, t.WorkspaceID, id, pb); err != nil {
			return err
		}
		return learnMappings(ctx, q, t.WorkspaceID, pb, previous)
	})
	if err != nil {
		return BillDTO{}, mapDBError(err, "bill")
	}
	s.deleteObjects(ctx, removedKeys)
	return s.GetBill(ctx, t, id)
}

// DeleteBill deletes a bill, its items and its receipt files.
func (s *Service) DeleteBill(ctx context.Context, t Tenant, id uuid.UUID) error {
	var keysToDelete []string
	err := s.tx(ctx, func(q *gen.Queries) error {
		var err error
		if keysToDelete, err = q.ListBillObjectKeys(ctx, gen.ListBillObjectKeysParams{WorkspaceID: t.WorkspaceID, BillID: id}); err != nil {
			return err
		}
		n, err := q.DeleteBill(ctx, gen.DeleteBillParams{WorkspaceID: t.WorkspaceID, ID: id})
		if err != nil {
			return err
		}
		if n == 0 {
			return httpx.NotFound("bill")
		}
		return nil
	})
	if err != nil {
		return mapDBError(err, "bill")
	}
	s.deleteObjects(ctx, keysToDelete)
	return nil
}

func (s *Service) deleteObjects(ctx context.Context, keys []string) {
	for _, k := range keys {
		if err := s.Store.Delete(ctx, k); err != nil {
			s.Log.WarnContext(ctx, "orphaned object left in storage", "key", k, "err", err)
		}
	}
}

// GetBill returns one bill with items, tags and attachments.
func (s *Service) GetBill(ctx context.Context, t Tenant, id uuid.UUID) (BillDTO, error) {
	b, err := s.Q.GetBill(ctx, gen.GetBillParams{WorkspaceID: t.WorkspaceID, ID: id})
	if err != nil {
		return BillDTO{}, mapDBError(err, "bill")
	}
	out, err := s.billDTOs(ctx, s.Q, t, []gen.Bill{b})
	if err != nil {
		return BillDTO{}, err
	}
	return out[0], nil
}

// SetReconciled sets (value != nil) or toggles the reconciliation check.
func (s *Service) SetReconciled(ctx context.Context, t Tenant, id uuid.UUID, value *bool) (BillDTO, error) {
	if _, err := s.Q.SetBillReconciled(ctx, gen.SetBillReconciledParams{WorkspaceID: t.WorkspaceID, ID: id, Value: value}); err != nil {
		return BillDTO{}, mapDBError(err, "bill")
	}
	return s.GetBill(ctx, t, id)
}

// BillFilter holds GET /bills filters.
type BillFilter struct {
	AccountingMonth *string
	Status          *string
	Merchant        *string
	Search          *string
	CategoryID      *uuid.UUID
	UmbrellaIDs     []uuid.UUID
	ModifierIDs     []uuid.UUID
	Limit, Offset   int
}

// BillPage is a page of bills.
type BillPage struct {
	Bills   []BillDTO `json:"bills"`
	Limit   int       `json:"limit"`
	Offset  int       `json:"offset"`
	HasMore bool      `json:"has_more"`
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

// ListBills returns a filtered page of bills.
func (s *Service) ListBills(ctx context.Context, t Tenant, f BillFilter) (BillPage, error) {
	p := gen.ListBillsParams{WorkspaceID: t.WorkspaceID, Status: f.Status, CategoryID: f.CategoryID,
		UmbrellaIds: f.UmbrellaIDs, ModifierIds: f.ModifierIDs, RowLimit: int32(f.Limit + 1), RowOffset: int32(f.Offset)}
	if f.AccountingMonth != nil {
		if _, err := accounting.ParseMonth(*f.AccountingMonth); err != nil {
			return BillPage{}, mapDomainError(err)
		}
		p.AccountingMonth = f.AccountingMonth
	}
	if f.Status != nil {
		switch *f.Status {
		case "draft", "pending_recurring", "confirmed":
		default:
			return BillPage{}, httpx.Validation("status must be draft, pending_recurring or confirmed")
		}
	}
	if f.Merchant != nil {
		m := mapping.NormalizeMerchant(*f.Merchant)
		p.Merchant = &m
	}
	if f.Search != nil && strings.TrimSpace(*f.Search) != "" {
		raw := escapeLike(strings.ToLower(strings.TrimSpace(*f.Search)))
		norm := escapeLike(mapping.NormalizeName(*f.Search))
		p.Search, p.SearchNorm = &raw, &norm
	}
	bills, err := s.Q.ListBills(ctx, p)
	if err != nil {
		return BillPage{}, err
	}
	page := BillPage{Limit: f.Limit, Offset: f.Offset, Bills: []BillDTO{}}
	if len(bills) > f.Limit {
		page.HasMore = true
		bills = bills[:f.Limit]
	}
	if page.Bills, err = s.billDTOs(ctx, s.Q, t, bills); err != nil {
		return BillPage{}, err
	}
	return page, nil
}

// billDTOs batch-loads items, tags and attachments for bills.
func (s *Service) billDTOs(ctx context.Context, q *gen.Queries, t Tenant, bills []gen.Bill) ([]BillDTO, error) {
	out := make([]BillDTO, len(bills))
	if len(bills) == 0 {
		return out, nil
	}
	ids := make([]uuid.UUID, len(bills))
	for i, b := range bills {
		ids[i] = b.ID
	}
	items, err := q.ListBillItemsForBills(ctx, gen.ListBillItemsForBillsParams{WorkspaceID: t.WorkspaceID, BillIds: ids})
	if err != nil {
		return nil, err
	}
	itemMods, err := q.ListItemModifiersForBills(ctx, gen.ListItemModifiersForBillsParams{WorkspaceID: t.WorkspaceID, BillIds: ids})
	if err != nil {
		return nil, err
	}
	billMods, err := q.ListBillModifiersForBills(ctx, gen.ListBillModifiersForBillsParams{WorkspaceID: t.WorkspaceID, BillIds: ids})
	if err != nil {
		return nil, err
	}
	atts, err := q.ListAttachmentsForBills(ctx, gen.ListAttachmentsForBillsParams{WorkspaceID: t.WorkspaceID, BillIds: ids})
	if err != nil {
		return nil, err
	}
	modsByItem := map[uuid.UUID][]uuid.UUID{}
	for _, m := range itemMods {
		modsByItem[m.BillItemID] = append(modsByItem[m.BillItemID], m.ModifierID)
	}
	itemsByBill := map[uuid.UUID][]BillItemDTO{}
	for _, it := range items {
		mods := modsByItem[it.ID]
		if mods == nil {
			mods = []uuid.UUID{}
		}
		itemsByBill[it.BillID] = append(itemsByBill[it.BillID], BillItemDTO{
			ID: it.ID, SortOrder: int(it.SortOrder), RawName: it.RawName, NormalizedRawName: it.NormalizedRawName,
			DisplayName: it.DisplayName, CategoryID: it.CategoryID, Quantity: it.Quantity, GrossAmountMinor: it.GrossAmountMinor,
			DiscountAmountMinor: it.DiscountAmountMinor, SplitDivisor: it.SplitDivisor, MyShareAmountMinor: it.MyShareAmountMinor,
			EffectiveAmountMinor: it.EffectiveAmountMinor, EffectiveBaseAmountMinor: it.EffectiveBaseAmountMinor, ModifierIDs: mods,
		})
	}
	modsByBill := map[uuid.UUID][]uuid.UUID{}
	for _, m := range billMods {
		modsByBill[m.BillID] = append(modsByBill[m.BillID], m.ModifierID)
	}
	attsByBill := map[uuid.UUID][]AttachmentDTO{}
	for _, a := range atts {
		attsByBill[*a.BillID] = append(attsByBill[*a.BillID], attachmentDTO(a))
	}
	for i, b := range bills {
		d := BillDTO{
			ID: b.ID, BillNumber: int(b.BillNumber), MerchantName: b.MerchantName, NormalizedMerchant: b.NormalizedMerchant,
			OverviewDisplayName: b.OverviewDisplayName, OverviewCategoryID: b.OverviewCategoryID, Note: b.Note,
			TransactionDate: httpx.NewDate(b.TransactionDate), AccountingDate: httpx.NewDate(b.AccountingDate),
			AccountingMonth: b.AccountingMonth, CurrencyCode: b.CurrencyCode, ExchangeRate: b.ExchangeRate, BaseCurrency: t.BaseCurrency,
			BillDiscountMinor: b.BillDiscountMinor, TotalDiscountMinor: b.TotalDiscountMinor, GrossAmountMinor: b.GrossAmountMinor,
			NetAmountMinor: b.NetAmountMinor, SplitDivisor: b.SplitDivisor, MyShareAmountMinor: b.MyShareAmountMinor,
			EffectiveAmountMinor: b.EffectiveAmountMinor, EffectiveBaseAmountMinor: b.EffectiveBaseAmountMinor,
			Status: b.Status, RecurringTemplateID: b.RecurringTemplateID, IsReconciled: b.IsReconciled,
			ModifierIDs: modsByBill[b.ID], Items: itemsByBill[b.ID], Attachments: attsByBill[b.ID],
			CreatedAt: b.CreatedAt, UpdatedAt: b.UpdatedAt,
		}
		if d.ModifierIDs == nil {
			d.ModifierIDs = []uuid.UUID{}
		}
		if d.Items == nil {
			d.Items = []BillItemDTO{}
		}
		if d.Attachments == nil {
			d.Attachments = []AttachmentDTO{}
		}
		d.ItemCount = len(d.Items)
		out[i] = d
	}
	return out, nil
}
