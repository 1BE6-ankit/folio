package service

import (
	"context"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/folio/folio/services/api/internal/db/gen"
	"github.com/folio/folio/services/api/internal/domain/accounting"
	"github.com/folio/folio/services/api/internal/domain/categorytree"
	"github.com/folio/folio/services/api/internal/domain/mapping"
	"github.com/folio/folio/services/api/internal/domain/money"
	"github.com/folio/folio/services/api/internal/httpx"
)

// Analytics attribution: line items count under their own categories (so
// overview roll-ups never distort longitudinal category analytics);
// un-itemized bills count under their overview category. Confirmed bills only.

// MaxAnalyticsMonths bounds a range query.
const MaxAnalyticsMonths = 36

// MonthPointDTO is one month of the trend.
type MonthPointDTO struct {
	Month         string `json:"month"`
	TotalMinor    int64  `json:"total_minor"`
	BaselineMinor int64  `json:"baseline_minor"`
}

// AnalyticsNodeDTO is a category with its total over the range.
type AnalyticsNodeDTO struct {
	CategoryID uuid.UUID           `json:"category_id"`
	Name       string              `json:"name"`
	Color      string              `json:"color"`
	TotalMinor int64               `json:"total_minor"`
	OwnMinor   int64               `json:"own_minor"`
	Children   []*AnalyticsNodeDTO `json:"children"`
}

// OverviewDTO is GET /analytics/overview.
type OverviewDTO struct {
	From                 string              `json:"from"`
	To                   string              `json:"to"`
	BaseCurrency         string              `json:"base_currency"`
	UmbrellaIDs          []uuid.UUID         `json:"umbrella_ids"`
	Months               []MonthPointDTO     `json:"months"`
	TotalMinor           int64               `json:"total_minor"`
	BaselineMinor        int64               `json:"baseline_minor"`
	TotalAverageMinor    int64               `json:"total_average_minor"`
	BaselineAverageMinor int64               `json:"baseline_average_minor"`
	Tree                 []*AnalyticsNodeDTO `json:"tree"`
}

func monthRange(from, to string, defMonths int, now string) ([]string, error) {
	if to == "" {
		to = now
	}
	if from == "" {
		from, _ = accounting.ShiftMonth(to, -(defMonths - 1))
	}
	if _, err := accounting.ParseMonth(from); err != nil {
		return nil, mapDomainError(err)
	}
	if _, err := accounting.ParseMonth(to); err != nil {
		return nil, mapDomainError(err)
	}
	if from > to {
		return nil, httpx.Validation("from must not be after to")
	}
	var months []string
	for m := from; m <= to; m, _ = accounting.ShiftMonth(m, 1) {
		months = append(months, m)
		if len(months) > MaxAnalyticsMonths {
			return nil, httpx.Validation("the range may span at most 36 months")
		}
	}
	return months, nil
}

func buildAnalyticsTree(idx *categorytree.Index, amounts map[uuid.UUID]int64) []*AnalyticsNodeDTO {
	nodes := map[uuid.UUID]*AnalyticsNodeDTO{}
	var get func(uuid.UUID) *AnalyticsNodeDTO
	get = func(id uuid.UUID) *AnalyticsNodeDTO {
		if n, ok := nodes[id]; ok {
			return n
		}
		c, _ := idx.Get(id)
		n := &AnalyticsNodeDTO{CategoryID: id, Name: c.Name, Color: idx.EffectiveColor(id), Children: []*AnalyticsNodeDTO{}}
		nodes[id] = n
		if c.ParentID != nil {
			p := get(*c.ParentID)
			p.Children = append(p.Children, n)
		}
		return n
	}
	for id, amt := range amounts {
		get(id).OwnMinor += amt
		for cur := id; ; {
			nodes[cur].TotalMinor += amt
			c, _ := idx.Get(cur)
			if c.ParentID == nil {
				break
			}
			cur = *c.ParentID
		}
	}
	var roots []*AnalyticsNodeDTO
	for id, n := range nodes {
		if c, _ := idx.Get(id); c.IsRoot() {
			roots = append(roots, n)
		}
	}
	var sortRec func([]*AnalyticsNodeDTO)
	sortRec = func(list []*AnalyticsNodeDTO) {
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].TotalMinor != list[j].TotalMinor {
				return list[i].TotalMinor > list[j].TotalMinor
			}
			return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name)
		})
		for _, n := range list {
			sortRec(n.Children)
		}
	}
	sortRec(roots)
	return nonNil(roots)
}

// AnalyticsOverview returns monthly Baseline vs Total trends and the
// drill-down category tree for [from, to] (default: last 12 months).
func (s *Service) AnalyticsOverview(ctx context.Context, t Tenant, from, to string, umbrellas []uuid.UUID) (OverviewDTO, error) {
	months, err := monthRange(from, to, 12, s.currentMonth())
	if err != nil {
		return OverviewDTO{}, err
	}
	_, idx, err := s.loadNodes(ctx, s.Q, t.WorkspaceID)
	if err != nil {
		return OverviewDTO{}, err
	}
	rows, err := s.Q.CategoryMonthSpend(ctx, gen.CategoryMonthSpendParams{WorkspaceID: t.WorkspaceID, FromMonth: months[0], ToMonth: months[len(months)-1]})
	if err != nil {
		return OverviewDTO{}, err
	}
	keep := umbrellaFilter(idx, umbrellas)
	points := map[string]*MonthPointDTO{}
	out := OverviewDTO{From: months[0], To: months[len(months)-1], BaseCurrency: t.BaseCurrency, UmbrellaIDs: nonNil(umbrellas)}
	for _, m := range months {
		p := &MonthPointDTO{Month: m}
		points[m] = p
	}
	amounts := map[uuid.UUID]int64{}
	for _, r := range rows {
		if !keep(r.CategoryID) {
			continue
		}
		p := points[r.Month]
		p.TotalMinor += r.AmountMinor
		if isBaseline(idx, r.CategoryID) {
			p.BaselineMinor += r.AmountMinor
		}
		amounts[r.CategoryID] += r.AmountMinor
	}
	for _, m := range months {
		p := points[m]
		out.Months = append(out.Months, *p)
		out.TotalMinor += p.TotalMinor
		out.BaselineMinor += p.BaselineMinor
	}
	n := int64(len(months))
	out.TotalAverageMinor, _ = money.DivRound(out.TotalMinor, n)
	out.BaselineAverageMinor, _ = money.DivRound(out.BaselineMinor, n)
	out.Tree = buildAnalyticsTree(idx, amounts)
	return out, nil
}

// ModifierBreakdownDTO is one modifier's spend.
type ModifierBreakdownDTO struct {
	ModifierID uuid.UUID           `json:"modifier_id"`
	Name       string              `json:"name"`
	ShortCode  string              `json:"short_code"`
	ColorHex   string              `json:"color_hex"`
	TotalMinor int64               `json:"total_minor"`
	LineCount  int64               `json:"line_count"`
	ByUmbrella []CategoryAmountDTO `json:"by_umbrella"`
	ByCategory []CategoryAmountDTO `json:"by_category"`
}

// CategoryAmountDTO is an amount attributed to a category.
type CategoryAmountDTO struct {
	CategoryID  uuid.UUID `json:"category_id"`
	Name        string    `json:"name"`
	Color       string    `json:"color"`
	AmountMinor int64     `json:"amount_minor"`
}

// ModifiersAnalyticsDTO is GET /analytics/modifiers.
type ModifiersAnalyticsDTO struct {
	From         string                 `json:"from"`
	To           string                 `json:"to"`
	BaseCurrency string                 `json:"base_currency"`
	Modifiers    []ModifierBreakdownDTO `json:"modifiers"`
}

// AnalyticsModifiers returns spend per modifier across categories. A line
// tagged both on the item and on its bill counts once.
func (s *Service) AnalyticsModifiers(ctx context.Context, t Tenant, from, to string, umbrellas []uuid.UUID) (ModifiersAnalyticsDTO, error) {
	months, err := monthRange(from, to, 1, s.currentMonth())
	if err != nil {
		return ModifiersAnalyticsDTO{}, err
	}
	_, idx, err := s.loadNodes(ctx, s.Q, t.WorkspaceID)
	if err != nil {
		return ModifiersAnalyticsDTO{}, err
	}
	mods, err := s.Q.ListModifiers(ctx, gen.ListModifiersParams{WorkspaceID: t.WorkspaceID, IncludeArchived: true})
	if err != nil {
		return ModifiersAnalyticsDTO{}, err
	}
	rows, err := s.Q.ModifierSpend(ctx, gen.ModifierSpendParams{WorkspaceID: t.WorkspaceID, FromMonth: months[0], ToMonth: months[len(months)-1]})
	if err != nil {
		return ModifiersAnalyticsDTO{}, err
	}
	keep := umbrellaFilter(idx, umbrellas)
	type agg struct {
		total, lines int64
		umb, cat     map[uuid.UUID]int64
	}
	byMod := map[uuid.UUID]*agg{}
	for _, r := range rows {
		if !keep(r.CategoryID) {
			continue
		}
		a := byMod[r.ModifierID]
		if a == nil {
			a = &agg{umb: map[uuid.UUID]int64{}, cat: map[uuid.UUID]int64{}}
			byMod[r.ModifierID] = a
		}
		a.total += r.AmountMinor
		a.lines += r.LineCount
		a.cat[r.CategoryID] += r.AmountMinor
		if c, ok := idx.Get(r.CategoryID); ok {
			a.umb[c.RootUmbrellaID] += r.AmountMinor
		}
	}
	amounts := func(m map[uuid.UUID]int64) []CategoryAmountDTO {
		out := []CategoryAmountDTO{}
		for id, v := range m {
			c, _ := idx.Get(id)
			out = append(out, CategoryAmountDTO{CategoryID: id, Name: c.Name, Color: idx.EffectiveColor(id), AmountMinor: v})
		}
		sort.Slice(out, func(i, j int) bool {
			if out[i].AmountMinor != out[j].AmountMinor {
				return out[i].AmountMinor > out[j].AmountMinor
			}
			return out[i].Name < out[j].Name
		})
		return out
	}
	res := ModifiersAnalyticsDTO{From: months[0], To: months[len(months)-1], BaseCurrency: t.BaseCurrency, Modifiers: []ModifierBreakdownDTO{}}
	for _, m := range mods {
		a := byMod[m.ID]
		if a == nil && m.ArchivedAt != nil {
			continue
		}
		d := ModifierBreakdownDTO{ModifierID: m.ID, Name: m.Name, ShortCode: m.ShortCode, ColorHex: m.ColorHex,
			ByUmbrella: []CategoryAmountDTO{}, ByCategory: []CategoryAmountDTO{}}
		if a != nil {
			d.TotalMinor, d.LineCount, d.ByUmbrella, d.ByCategory = a.total, a.lines, amounts(a.umb), amounts(a.cat)
		}
		res.Modifiers = append(res.Modifiers, d)
	}
	sort.SliceStable(res.Modifiers, func(i, j int) bool { return res.Modifiers[i].TotalMinor > res.Modifiers[j].TotalMinor })
	return res, nil
}

// InflationPointDTO is one month of the item / category inflation tracker.
type InflationPointDTO struct {
	Month             string         `json:"month"`
	SpendMinor        int64          `json:"spend_minor"`
	PurchaseCount     int            `json:"purchase_count"`
	Quantity          money.Quantity `json:"quantity"`
	AvgUnitPriceMinor *int64         `json:"avg_unit_price_minor"` // net (after item discount) per 1 unit, base currency
}

// InflationDTO is GET /analytics/item-inflation.
type InflationDTO struct {
	CategoryID        *uuid.UUID          `json:"category_id"`
	NormalizedRawName *string             `json:"normalized_raw_name"`
	BaseCurrency      string              `json:"base_currency"`
	Months            []InflationPointDTO `json:"months"`
}

// ItemInflation tracks monthly spend and unit price for a category subtree
// (e.g. Eggs) and/or a specific raw item name.
func (s *Service) ItemInflation(ctx context.Context, t Tenant, categoryID *uuid.UUID, rawName string, months int, to string) (InflationDTO, error) {
	if categoryID == nil && strings.TrimSpace(rawName) == "" {
		return InflationDTO{}, httpx.Validation("category_id or raw_name is required")
	}
	rng, err := monthRange("", to, months, s.currentMonth())
	if err != nil {
		return InflationDTO{}, err
	}
	out := InflationDTO{CategoryID: categoryID, BaseCurrency: t.BaseCurrency}
	p := gen.ItemSpendRowsParams{WorkspaceID: t.WorkspaceID, FromMonth: rng[0], ToMonth: rng[len(rng)-1], CategoryID: categoryID}
	if strings.TrimSpace(rawName) != "" {
		n := mapping.NormalizeName(rawName)
		p.NormalizedRawName, out.NormalizedRawName = &n, &n
	}
	if categoryID != nil {
		if _, err := s.Q.GetCategory(ctx, gen.GetCategoryParams{WorkspaceID: t.WorkspaceID, ID: *categoryID}); err != nil {
			return InflationDTO{}, mapDBError(err, "category")
		}
	}
	rows, err := s.Q.ItemSpendRows(ctx, p)
	if err != nil {
		return InflationDTO{}, err
	}
	type agg struct {
		spend, netBase int64
		count          int
		qty            money.Quantity
	}
	byMonth := map[string]*agg{}
	for _, r := range rows {
		a := byMonth[r.Month]
		if a == nil {
			a = &agg{}
			byMonth[r.Month] = a
		}
		net, err := money.ConvertToBase(r.GrossAmountMinor-r.DiscountAmountMinor, r.CurrencyCode, t.BaseCurrency, r.ExchangeRate)
		if err != nil {
			return InflationDTO{}, err
		}
		a.spend += r.EffectiveBaseAmountMinor
		a.netBase += net
		a.count++
		a.qty += r.Quantity
	}
	for _, m := range rng {
		pt := InflationPointDTO{Month: m}
		if a := byMonth[m]; a != nil {
			pt.SpendMinor, pt.PurchaseCount, pt.Quantity = a.spend, a.count, a.qty
			if a.qty > 0 {
				// net / (qty/1000) = net*1000/qty
				v, _ := money.DivRound(a.netBase*int64(money.QuantityOne), int64(a.qty))
				pt.AvgUnitPriceMinor = &v
			}
		}
		out.Months = append(out.Months, pt)
	}
	return out, nil
}
