package db_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/folio/folio/services/api/internal/db"
	"github.com/folio/folio/services/api/internal/db/dbtest"
	"github.com/folio/folio/services/api/internal/db/gen"
	"github.com/folio/folio/services/api/internal/domain/accounting"
	"github.com/folio/folio/services/api/internal/domain/mapping"
	"github.com/folio/folio/services/api/internal/domain/money"
)

type env struct {
	t    *testing.T
	ctx  context.Context
	pool *pgxpool.Pool
	q    *gen.Queries
}

func setup(t *testing.T) *env {
	t.Helper()
	pool := dbtest.New(t)
	return &env{t: t, ctx: context.Background(), pool: pool, q: gen.New(pool)}
}

func ptr[T any](v T) *T { return &v }

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// tenant creates a user + workspace + owner membership.
func (e *env) tenant(name string) (ws, user uuid.UUID) {
	e.t.Helper()
	u, err := e.q.CreateUserIfNotExists(e.ctx, gen.CreateUserIfNotExistsParams{
		KeycloakSub: "sub-" + uuid.NewString(), Email: name + "@folio.local", Locale: "en-DE",
	})
	must(e.t, err)
	w, err := e.q.CreateWorkspace(e.ctx, gen.CreateWorkspaceParams{Name: name, BaseCurrency: "EUR", CreatedBy: &u.ID})
	must(e.t, err)
	must(e.t, e.q.AddWorkspaceMember(e.ctx, gen.AddWorkspaceMemberParams{WorkspaceID: w.ID, UserID: u.ID, Role: "owner"}))
	return w.ID, u.ID
}

func (e *env) cat(ws uuid.UUID, parent *uuid.UUID, name string, color *string) gen.Category {
	e.t.Helper()
	c, err := e.q.CreateCategory(e.ctx, gen.CreateCategoryParams{
		WorkspaceID: ws, ParentID: parent, Name: name, ColorHex: color, IncludeInBaseline: true,
	})
	if err != nil {
		e.t.Fatalf("create category %s: %v", name, err)
	}
	return c
}

func (e *env) modifier(ws uuid.UUID, name, code string) gen.Modifier {
	e.t.Helper()
	m, err := e.q.CreateModifier(e.ctx, gen.CreateModifierParams{WorkspaceID: ws, Name: name, ShortCode: code, ColorHex: "#10B981"})
	must(e.t, err)
	return m
}

func (e *env) categories(ws uuid.UUID) []gen.Category {
	e.t.Helper()
	cs, err := e.q.ListCategories(e.ctx, gen.ListCategoriesParams{WorkspaceID: ws, IncludeArchived: true})
	must(e.t, err)
	return cs
}

type itemSpec struct {
	raw      string
	cat      uuid.UUID
	gross    int64
	discount int64
	split    *money.Divisor
	share    *int64
	qty      money.Quantity
	mods     []uuid.UUID
}

type billSpec struct {
	merchant      string
	txDate        time.Time
	deferTo       string // accounting month override
	ccy           string
	rate          money.Rate
	gross         int64 // un-itemized only
	billDiscount  int64
	split         *money.Divisor
	overviewCat   *uuid.UUID
	overviewName  *string
	note          *string
	status        string
	templateID    *uuid.UUID
	items         []itemSpec
	billModifiers []uuid.UUID
	// mutate tampers with the computed rows before insert (integrity tests).
	mutate func(*gen.CreateBillParams, []gen.InsertBillItemsParams)
}

// createBill computes totals with domain/accounting and persists the bill,
// items and modifier links in one transaction (the Phase 3 handler flow).
func (e *env) createBill(ws uuid.UUID, s billSpec) (gen.Bill, accounting.BillTotals, error) {
	e.t.Helper()
	if s.ccy == "" {
		s.ccy, s.rate = "EUR", money.RateOne
	}
	if s.status == "" {
		s.status = "confirmed"
	}
	in := accounting.BillInput{
		CurrencyCode: s.ccy, BaseCurrency: "EUR", ExchangeRate: s.rate,
		GrossMinor: s.gross, BillDiscountMinor: s.billDiscount, SplitDivisor: s.split,
	}
	for _, it := range s.items {
		in.Items = append(in.Items, accounting.ItemInput{GrossMinor: it.gross, DiscountMinor: it.discount, SplitDivisor: it.split, MyShareMinor: it.share})
	}
	tot, err := accounting.Compute(in)
	if err != nil {
		return gen.Bill{}, tot, fmt.Errorf("compute: %w", err)
	}
	accDate, err := accounting.AccountingDate(s.txDate, s.deferTo)
	if err != nil {
		return gen.Bill{}, tot, err
	}
	var bill gen.Bill
	err = db.InTx(e.ctx, e.pool, func(q *gen.Queries) error {
		num, err := q.NextBillNumber(e.ctx, gen.NextBillNumberParams{WorkspaceID: ws, AccountingMonth: accounting.AccountingMonth(accDate)})
		if err != nil {
			return err
		}
		bp := gen.CreateBillParams{
			ID: uuid.New(), WorkspaceID: ws, BillNumber: num,
			MerchantName: s.merchant, NormalizedMerchant: mapping.NormalizeMerchant(s.merchant),
			OverviewDisplayName: s.overviewName, OverviewCategoryID: s.overviewCat, Note: s.note,
			TransactionDate: s.txDate, AccountingDate: accDate, CurrencyCode: s.ccy, ExchangeRate: s.rate,
			BillDiscountMinor: s.billDiscount, TotalDiscountMinor: tot.TotalDiscountMinor,
			GrossAmountMinor: tot.GrossMinor, NetAmountMinor: tot.NetMinor, SplitDivisor: s.split,
			EffectiveAmountMinor: tot.EffectiveMinor, EffectiveBaseAmountMinor: tot.EffectiveBaseMinor,
			Status: s.status, RecurringTemplateID: s.templateID,
		}
		items := make([]gen.InsertBillItemsParams, len(s.items))
		var links []gen.InsertBillItemModifiersParams
		for i, it := range s.items {
			qty := it.qty
			if qty == 0 {
				qty = money.QuantityOne
			}
			items[i] = gen.InsertBillItemsParams{
				ID: uuid.New(), WorkspaceID: ws, BillID: bp.ID, SortOrder: int32(i),
				RawName: it.raw, NormalizedRawName: mapping.NormalizeName(it.raw), CategoryID: it.cat,
				Quantity: qty, GrossAmountMinor: it.gross, DiscountAmountMinor: it.discount,
				SplitDivisor: it.split, MyShareAmountMinor: it.share,
				EffectiveAmountMinor: tot.Items[i].EffectiveMinor, EffectiveBaseAmountMinor: tot.Items[i].EffectiveBaseMinor,
			}
			for _, m := range it.mods {
				links = append(links, gen.InsertBillItemModifiersParams{WorkspaceID: ws, BillItemID: items[i].ID, ModifierID: m})
			}
		}
		if s.mutate != nil {
			s.mutate(&bp, items)
		}
		if bill, err = q.CreateBill(e.ctx, bp); err != nil {
			return err
		}
		if len(items) > 0 {
			if _, err := q.InsertBillItems(e.ctx, items); err != nil {
				return err
			}
		}
		if len(links) > 0 {
			if _, err := q.InsertBillItemModifiers(e.ctx, links); err != nil {
				return err
			}
		}
		if len(s.billModifiers) > 0 {
			var bl []gen.InsertBillModifiersParams
			for _, m := range s.billModifiers {
				bl = append(bl, gen.InsertBillModifiersParams{WorkspaceID: ws, BillID: bp.ID, ModifierID: m})
			}
			if _, err := q.InsertBillModifiers(e.ctx, bl); err != nil {
				return err
			}
		}
		return nil
	})
	return bill, tot, err
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func expectCode(t *testing.T, err error, code, what string) {
	t.Helper()
	if !db.IsCode(err, code) {
		t.Fatalf("%s: expected SQLSTATE %s, got %v", what, code, err)
	}
}

func (e *env) count(sql string, args ...any) int64 {
	e.t.Helper()
	var n int64
	must(e.t, e.pool.QueryRow(e.ctx, sql, args...).Scan(&n))
	return n
}
