package service

import (
	"context"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/folio/folio/services/api/internal/db/gen"
	"github.com/folio/folio/services/api/internal/domain/accounting"
	"github.com/folio/folio/services/api/internal/domain/categorytree"
	"github.com/folio/folio/services/api/internal/domain/money"
	"github.com/folio/folio/services/api/internal/httpx"
)

// Ledger rules (Monthly Ledger Sheet, PRD §1.1 / §7.2):
//   - Only confirmed bills count; pending recurring drafts are listed apart.
//   - A bill with overview_display_name is ONE entry under its overview
//     category (label = overview name, item_count shown); its line items stay
//     stored and drive analytics, not the ledger layout.
//   - An un-itemized bill is one entry under its overview category.
//   - Otherwise every line item is an entry under its own category.
//   - Subtotals roll up every tree level; the umbrella totals sum exactly to
//     Total Spend. Baseline = umbrellas with include_in_baseline.
//   - umbrella_ids (optional) restricts every figure to those umbrellas.
//   - Running accumulators: in the month, simple bills (un-itemized or with a
//     single line, no overview name) grouped by normalized merchant; groups of
//     two or more become a card (Laundry, Lime, Miles ...).

// LedgerEntryDTO is one line on the ledger sheet.
type LedgerEntryDTO struct {
	Kind            string     `json:"kind"` // overview | bill | item
	BillID          uuid.UUID  `json:"bill_id"`
	BillNumber      int        `json:"bill_number"`
	ItemID          *uuid.UUID `json:"item_id"`
	Label           string     `json:"label"`
	MerchantName    string     `json:"merchant_name"`
	TransactionDate httpx.Date `json:"transaction_date"`
	AmountMinor     int64      `json:"amount_minor"`
	ItemCount       int        `json:"item_count"`
	IsReconciled    bool       `json:"is_reconciled"`
	Note            *string    `json:"note"`
}

// LedgerNodeDTO is a category with its subtree total and entries.
type LedgerNodeDTO struct {
	CategoryID        uuid.UUID        `json:"category_id"`
	Name              string           `json:"name"`
	Color             string           `json:"color"`
	Depth             int              `json:"depth"`
	IncludeInBaseline bool             `json:"include_in_baseline"`
	TotalMinor        int64            `json:"total_minor"`
	OwnMinor          int64            `json:"own_minor"`
	Entries           []LedgerEntryDTO `json:"entries"`
	Children          []*LedgerNodeDTO `json:"children"`
}

// AccumulatorDTO is a running monthly accumulator card.
type AccumulatorDTO struct {
	NormalizedMerchant string           `json:"normalized_merchant"`
	MerchantName       string           `json:"merchant_name"`
	CategoryID         uuid.UUID        `json:"category_id"`
	Count              int              `json:"count"`
	TotalMinor         int64            `json:"total_minor"`
	Entries            []LedgerEntryDTO `json:"entries"`
}

// LedgerTotalsDTO are the sheet's headline figures (base currency).
type LedgerTotalsDTO struct {
	TotalMinor          int64 `json:"total_minor"`
	BaselineMinor       int64 `json:"baseline_minor"`
	DiscountsSavedMinor int64 `json:"discounts_saved_minor"`
	BillCount           int   `json:"bill_count"`
	ReconciledCount     int   `json:"reconciled_count"`
}

// PeriodTotalsDTO is a compact month total.
type PeriodTotalsDTO struct {
	Month         string `json:"month"`
	TotalMinor    int64  `json:"total_minor"`
	BaselineMinor int64  `json:"baseline_minor"`
}

// LedgerDTO is GET /ledger.
type LedgerDTO struct {
	Month            string           `json:"month"`
	BaseCurrency     string           `json:"base_currency"`
	UmbrellaIDs      []uuid.UUID      `json:"umbrella_ids"`
	Totals           LedgerTotalsDTO  `json:"totals"`
	Previous         PeriodTotalsDTO  `json:"previous"`
	Delta            PeriodTotalsDTO  `json:"delta"`
	Umbrellas        []*LedgerNodeDTO `json:"umbrellas"`
	Accumulators     []AccumulatorDTO `json:"accumulators"`
	PendingRecurring []BillDTO        `json:"pending_recurring"`
}

type ledgerEntry struct {
	LedgerEntryDTO
	categoryID uuid.UUID
}

// attribute turns ledger rows into entries (ledger attribution rules).
func attribute(rows []gen.LedgerRowsRow) (entries []ledgerEntry, bills map[uuid.UUID][]gen.LedgerRowsRow, order []uuid.UUID) {
	bills = map[uuid.UUID][]gen.LedgerRowsRow{}
	for _, r := range rows {
		if _, ok := bills[r.BillID]; !ok {
			order = append(order, r.BillID)
		}
		bills[r.BillID] = append(bills[r.BillID], r)
	}
	for _, id := range order {
		rs := bills[id]
		b := rs[0]
		base := LedgerEntryDTO{BillID: b.BillID, BillNumber: int(b.BillNumber), MerchantName: b.MerchantName,
			TransactionDate: httpx.NewDate(b.TransactionDate), ItemCount: int(b.ItemCount), IsReconciled: b.IsReconciled, Note: b.Note}
		switch {
		case b.OverviewDisplayName != nil:
			e := base
			e.Kind, e.Label, e.AmountMinor = "overview", *b.OverviewDisplayName, b.BillBaseMinor
			entries = append(entries, ledgerEntry{e, *b.OverviewCategoryID})
		case b.ItemID == nil:
			e := base
			e.Kind, e.Label, e.AmountMinor = "bill", b.MerchantName, b.BillBaseMinor
			entries = append(entries, ledgerEntry{e, *b.OverviewCategoryID})
		default:
			for _, r := range rs {
				e := base
				e.Kind, e.ItemID, e.AmountMinor = "item", r.ItemID, *r.ItemBaseMinor
				e.Label = deref(r.ItemRawName)
				if r.ItemDisplayName != nil {
					e.Label = *r.ItemDisplayName
				}
				entries = append(entries, ledgerEntry{e, *r.ItemCategoryID})
			}
		}
	}
	return entries, bills, order
}

func umbrellaFilter(idx *categorytree.Index, ids []uuid.UUID) func(uuid.UUID) bool {
	if len(ids) == 0 {
		return func(uuid.UUID) bool { return true }
	}
	sel := map[uuid.UUID]bool{}
	for _, id := range ids {
		sel[id] = true
	}
	return func(cat uuid.UUID) bool {
		n, ok := idx.Get(cat)
		return ok && sel[n.RootUmbrellaID]
	}
}

func isBaseline(idx *categorytree.Index, cat uuid.UUID) bool {
	n, ok := idx.Get(cat)
	if !ok {
		return false
	}
	root, ok := idx.Get(n.RootUmbrellaID)
	return ok && root.IncludeInBaseline
}

func (s *Service) ledgerFigures(ctx context.Context, t Tenant, idx *categorytree.Index, month string, umbrellas []uuid.UUID) ([]ledgerEntry, map[uuid.UUID][]gen.LedgerRowsRow, []uuid.UUID, LedgerTotalsDTO, error) {
	rows, err := s.Q.LedgerRows(ctx, gen.LedgerRowsParams{WorkspaceID: t.WorkspaceID, AccountingMonth: month})
	if err != nil {
		return nil, nil, nil, LedgerTotalsDTO{}, err
	}
	all, bills, order := attribute(rows)
	keep := umbrellaFilter(idx, umbrellas)
	var entries []ledgerEntry
	var tot LedgerTotalsDTO
	included := map[uuid.UUID]bool{}
	for _, e := range all {
		if !keep(e.categoryID) {
			continue
		}
		entries = append(entries, e)
		tot.TotalMinor += e.AmountMinor
		if isBaseline(idx, e.categoryID) {
			tot.BaselineMinor += e.AmountMinor
		}
		included[e.BillID] = true
	}
	for _, id := range order {
		if !included[id] {
			continue
		}
		b := bills[id][0]
		tot.BillCount++
		if b.IsReconciled {
			tot.ReconciledCount++
		}
		if b.TotalDiscountMinor != 0 {
			d, err := money.ConvertToBase(b.TotalDiscountMinor, b.CurrencyCode, t.BaseCurrency, b.ExchangeRate)
			if err != nil {
				return nil, nil, nil, tot, err
			}
			tot.DiscountsSavedMinor += d
		}
	}
	return entries, bills, order, tot, nil
}

// Ledger builds the Monthly Ledger Sheet.
func (s *Service) Ledger(ctx context.Context, t Tenant, month string, umbrellas []uuid.UUID) (LedgerDTO, error) {
	if month == "" {
		month = s.currentMonth()
	}
	if _, err := accounting.ParseMonth(month); err != nil {
		return LedgerDTO{}, mapDomainError(err)
	}
	_, idx, err := s.loadNodes(ctx, s.Q, t.WorkspaceID)
	if err != nil {
		return LedgerDTO{}, err
	}
	entries, bills, order, tot, err := s.ledgerFigures(ctx, t, idx, month, umbrellas)
	if err != nil {
		return LedgerDTO{}, err
	}
	prevMonth, _ := accounting.ShiftMonth(month, -1)
	_, _, _, prev, err := s.ledgerFigures(ctx, t, idx, prevMonth, umbrellas)
	if err != nil {
		return LedgerDTO{}, err
	}
	out := LedgerDTO{
		Month: month, BaseCurrency: t.BaseCurrency, UmbrellaIDs: nonNil(umbrellas), Totals: tot,
		Previous:  PeriodTotalsDTO{Month: prevMonth, TotalMinor: prev.TotalMinor, BaselineMinor: prev.BaselineMinor},
		Delta:     PeriodTotalsDTO{Month: month, TotalMinor: tot.TotalMinor - prev.TotalMinor, BaselineMinor: tot.BaselineMinor - prev.BaselineMinor},
		Umbrellas: buildLedgerTree(idx, entries), Accumulators: accumulators(entries, bills, order),
	}
	pending, err := s.Q.ListPendingRecurringBills(ctx, gen.ListPendingRecurringBillsParams{WorkspaceID: t.WorkspaceID, AccountingMonth: month})
	if err != nil {
		return LedgerDTO{}, err
	}
	if out.PendingRecurring, err = s.billDTOs(ctx, s.Q, t, pending); err != nil {
		return LedgerDTO{}, err
	}
	return out, nil
}

func buildLedgerTree(idx *categorytree.Index, entries []ledgerEntry) []*LedgerNodeDTO {
	nodes := map[uuid.UUID]*LedgerNodeDTO{}
	var get func(id uuid.UUID) *LedgerNodeDTO
	get = func(id uuid.UUID) *LedgerNodeDTO {
		if n, ok := nodes[id]; ok {
			return n
		}
		c, _ := idx.Get(id)
		n := &LedgerNodeDTO{CategoryID: id, Name: c.Name, Color: idx.EffectiveColor(id), Depth: c.Depth,
			IncludeInBaseline: isBaseline(idx, id), Entries: []LedgerEntryDTO{}, Children: []*LedgerNodeDTO{}}
		nodes[id] = n
		if c.ParentID != nil {
			p := get(*c.ParentID)
			p.Children = append(p.Children, n)
		}
		return n
	}
	for _, e := range entries {
		n := get(e.categoryID)
		n.Entries = append(n.Entries, e.LedgerEntryDTO)
		n.OwnMinor += e.AmountMinor
		for cur := e.categoryID; ; {
			nodes[cur].TotalMinor += e.AmountMinor
			c, _ := idx.Get(cur)
			if c.ParentID == nil {
				break
			}
			cur = *c.ParentID
		}
	}
	var roots []*LedgerNodeDTO
	for id, n := range nodes {
		if c, _ := idx.Get(id); c.IsRoot() {
			roots = append(roots, n)
		}
	}
	var sortRec func([]*LedgerNodeDTO)
	sortRec = func(list []*LedgerNodeDTO) {
		sort.SliceStable(list, func(i, j int) bool {
			a, _ := idx.Get(list[i].CategoryID)
			b, _ := idx.Get(list[j].CategoryID)
			if a.SortOrder != b.SortOrder {
				return a.SortOrder < b.SortOrder
			}
			return strings.ToLower(a.Name) < strings.ToLower(b.Name)
		})
		for _, n := range list {
			sortRec(n.Children)
		}
	}
	sortRec(roots)
	return nonNil(roots)
}

func accumulators(entries []ledgerEntry, bills map[uuid.UUID][]gen.LedgerRowsRow, order []uuid.UUID) []AccumulatorDTO {
	byBill := map[uuid.UUID][]ledgerEntry{}
	for _, e := range entries {
		byBill[e.BillID] = append(byBill[e.BillID], e)
	}
	groups := map[string]*AccumulatorDTO{}
	var keys []string
	for _, id := range order {
		es := byBill[id]
		b := bills[id][0]
		if len(es) != 1 || b.OverviewDisplayName != nil || b.ItemCount > 1 {
			continue
		}
		g, ok := groups[b.NormalizedMerchant]
		if !ok {
			g = &AccumulatorDTO{NormalizedMerchant: b.NormalizedMerchant, MerchantName: b.MerchantName, CategoryID: es[0].categoryID}
			groups[b.NormalizedMerchant] = g
			keys = append(keys, b.NormalizedMerchant)
		}
		g.Count++
		g.TotalMinor += es[0].AmountMinor
		g.Entries = append(g.Entries, es[0].LedgerEntryDTO)
	}
	out := []AccumulatorDTO{}
	for _, k := range keys {
		if g := groups[k]; g.Count >= 2 {
			out = append(out, *g)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].TotalMinor > out[j].TotalMinor })
	return out
}
