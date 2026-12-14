package db_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/folio/folio/services/api/internal/db"
	"github.com/folio/folio/services/api/internal/db/dbtest"
	"github.com/folio/folio/services/api/internal/db/gen"
	"github.com/folio/folio/services/api/internal/domain/accounting"
	"github.com/folio/folio/services/api/internal/domain/categorytree"
	"github.com/folio/folio/services/api/internal/domain/mapping"
	"github.com/folio/folio/services/api/internal/domain/money"
)

func TestMigrationsUpDownUp(t *testing.T) {
	dsn := dbtest.URL(t)
	v, err := db.MigrateUp(dsn)
	if err != nil || v != 7 {
		t.Fatalf("up: version=%d err=%v", v, err)
	}
	if v, err = db.MigrateUp(dsn); err != nil || v != 7 {
		t.Fatalf("second up must be a no-op: version=%d err=%v", v, err)
	}
	m, err := db.NewMigrator(dsn)
	must(t, err)
	if err := m.Down(); err != nil {
		t.Fatalf("down: %v", err)
	}
	if _, _, err := m.Version(); !errors.Is(err, migrate.ErrNilVersion) {
		t.Fatalf("expected no version after down, got %v", err)
	}
	m.Close()
	if v, err = db.MigrateUp(dsn); err != nil || v != 7 {
		t.Fatalf("re-up: version=%d err=%v", v, err)
	}
}

func TestTenantIsolationIsEnforcedByTheDatabase(t *testing.T) {
	e := setup(t)
	wsA, userA := e.tenant("alice")
	wsB, _ := e.tenant("bob")
	catA := e.cat(wsA, nil, "Essentials", ptr("#10B981"))
	catB := e.cat(wsB, nil, "Essentials", ptr("#10B981"))
	modB := e.modifier(wsB, "Healthy", "+")

	if _, err := e.q.GetWorkspaceForMember(e.ctx, gen.GetWorkspaceForMemberParams{WorkspaceID: wsB, UserID: userA}); !db.IsNotFound(err) {
		t.Fatalf("non-member must not see workspace: %v", err)
	}
	if _, err := e.q.GetCategory(e.ctx, gen.GetCategoryParams{WorkspaceID: wsA, ID: catB.ID}); !db.IsNotFound(err) {
		t.Fatalf("category of B must be invisible from A: %v", err)
	}

	_, _, err := e.createBill(wsA, billSpec{merchant: "Penny", txDate: date(2026, 8, 3),
		items: []itemSpec{{raw: "Milch", cat: catB.ID, gross: 119}}})
	expectCode(t, err, db.CodeForeignKeyViolation, "item -> other tenant's category")

	_, _, err = e.createBill(wsA, billSpec{merchant: "Penny", txDate: date(2026, 8, 3),
		items: []itemSpec{{raw: "Milch", cat: catA.ID, gross: 119, mods: []uuid.UUID{modB.ID}}}})
	expectCode(t, err, db.CodeForeignKeyViolation, "item -> other tenant's modifier")

	_, err = e.q.CreateCategory(e.ctx, gen.CreateCategoryParams{WorkspaceID: wsA, ParentID: &catB.ID, Name: "Sneaky"})
	expectCode(t, err, db.CodeForeignKeyViolation, "child under other tenant's parent")

	_, err = e.q.CreateAttachment(e.ctx, gen.CreateAttachmentParams{ID: uuid.New(), WorkspaceID: wsA,
		ObjectKey: fmt.Sprintf("workspaces/%s/receipt.webp", wsB), ContentType: "image/webp", SizeBytes: 10})
	expectCode(t, err, db.CodeCheckViolation, "object key outside tenant prefix")

	_, err = e.q.UpsertMapping(e.ctx, gen.UpsertMappingParams{WorkspaceID: wsA, NormalizedRawName: "milch", CategoryID: catB.ID, ModifierIds: []uuid.UUID{}})
	expectCode(t, err, db.CodeForeignKeyViolation, "mapping -> other tenant's category")

	n, err := e.q.MoveCategorySubtree(e.ctx, gen.MoveCategorySubtreeParams{WorkspaceID: wsA, CategoryID: catA.ID, NewParentID: &catB.ID})
	if err != nil || n != 0 {
		t.Fatalf("cross-tenant move must touch nothing: n=%d err=%v", n, err)
	}

	if _, _, err := e.createBill(wsB, billSpec{merchant: "Lidl", txDate: date(2026, 8, 3),
		items: []itemSpec{{raw: "Brot", cat: catB.ID, gross: 249}}}); err != nil {
		t.Fatal(err)
	}
	bills, err := e.q.ListBills(e.ctx, gen.ListBillsParams{WorkspaceID: wsA, RowLimit: 100})
	if err != nil || len(bills) != 0 {
		t.Fatalf("A must not list B's bills: %d %v", len(bills), err)
	}
}

func TestCategoryTreeTriggersAndSubtreeMoves(t *testing.T) {
	e := setup(t)
	ws, _ := e.tenant("tree")
	ess := e.cat(ws, nil, "Essentials", ptr("#10B981"))
	food := e.cat(ws, &ess.ID, "Food", nil)
	fruits := e.cat(ws, &food.ID, "Fruits", nil)
	melon := e.cat(ws, &fruits.ID, "W-Melon", nil)
	drinks := e.cat(ws, &ess.ID, "Drinks", nil)
	misc := e.cat(ws, nil, "Misc", ptr("#F59E0B"))
	clothes := e.cat(ws, &misc.ID, "Clothes", nil)

	// Trigger-derived fields match the domain model exactly.
	if melon.Depth != 3 || melon.RootUmbrellaID != ess.ID ||
		melon.Path != categorytree.PathFor(categorytree.PathFor(categorytree.PathFor(categorytree.Label(ess.ID), food.ID), fruits.ID), melon.ID) {
		t.Fatalf("W-Melon derived fields wrong: %+v", melon)
	}
	nodes := db.CategoryNodes(e.categories(ws))
	must(t, categorytree.Verify(nodes))

	// Domain plan vs. SQL set-based move must agree node by node.
	plan, err := categorytree.NewIndex(nodes).PlanMove(food.ID, &misc.ID)
	must(t, err)
	want := categorytree.Apply(nodes, plan)
	var moved int64
	must(t, db.InTx(e.ctx, e.pool, func(q *gen.Queries) error {
		if err := q.LockCategoryTree(e.ctx, ws); err != nil {
			return err
		}
		moved, err = q.MoveCategorySubtree(e.ctx, gen.MoveCategorySubtreeParams{WorkspaceID: ws, CategoryID: food.ID, NewParentID: &misc.ID})
		return err
	}))
	if moved != 3 {
		t.Fatalf("moved %d rows, want 3", moved)
	}
	got := db.CategoryNodes(e.categories(ws))
	must(t, categorytree.Verify(got))
	byID := map[uuid.UUID]categorytree.Node{}
	for _, n := range got {
		byID[n.ID] = n
	}
	for _, w := range want {
		g := byID[w.ID]
		if g.Path != w.Path || g.Depth != w.Depth || g.RootUmbrellaID != w.RootUmbrellaID || !slices.Equal(idOf(g.ParentID), idOf(w.ParentID)) {
			t.Fatalf("%s: db=%+v domain=%+v", w.Name, g, w)
		}
	}

	// Cycles and self-parenting are refused inside SQL (0 rows), not just in Go.
	for _, c := range []struct{ node, target uuid.UUID }{{misc.ID, melon.ID}, {misc.ID, misc.ID}, {food.ID, fruits.ID}} {
		n, err := e.q.MoveCategorySubtree(e.ctx, gen.MoveCategorySubtreeParams{WorkspaceID: ws, CategoryID: c.node, NewParentID: &c.target})
		if err != nil || n != 0 {
			t.Fatalf("cycle move must be refused: n=%d err=%v", n, err)
		}
	}

	// Promote Fruits (with W-Melon) to an umbrella; a color is filled in.
	n, err := e.q.MoveCategorySubtree(e.ctx, gen.MoveCategorySubtreeParams{WorkspaceID: ws, CategoryID: fruits.ID, RootColor: ptr("#0EA5E9")})
	if err != nil || n != 2 {
		t.Fatalf("promote: n=%d err=%v", n, err)
	}
	fr, err := e.q.GetCategory(e.ctx, gen.GetCategoryParams{WorkspaceID: ws, ID: fruits.ID})
	must(t, err)
	if fr.ParentID != nil || fr.Depth != 0 || fr.RootUmbrellaID != fruits.ID || fr.ColorHex == nil || *fr.ColorHex != "#0EA5E9" {
		t.Fatalf("promoted root wrong: %+v", fr)
	}
	must(t, categorytree.Verify(db.CategoryNodes(e.categories(ws))))

	// Changing parent_id without rewriting paths is rejected at COMMIT.
	tx, err := e.pool.Begin(e.ctx)
	must(t, err)
	_, err = tx.Exec(e.ctx, "UPDATE categories SET parent_id = $1 WHERE id = $2", drinks.ID, clothes.ID)
	must(t, err)
	expectCode(t, tx.Commit(e.ctx), db.CodeIntegrityViolation, "parent change without path rewrite")

	// Roots need a color; sibling names are unique case-insensitively.
	_, err = e.q.CreateCategory(e.ctx, gen.CreateCategoryParams{WorkspaceID: ws, Name: "Travel"})
	expectCode(t, err, db.CodeCheckViolation, "root without color")
	_, err = e.q.CreateCategory(e.ctx, gen.CreateCategoryParams{WorkspaceID: ws, ParentID: &misc.ID, Name: "clothes"})
	expectCode(t, err, db.CodeUniqueViolation, "duplicate sibling")
	if c, err := e.q.GetActiveChildByName(e.ctx, gen.GetActiveChildByNameParams{WorkspaceID: ws, ParentID: &misc.ID, Name: "CLOTHES"}); err != nil || c.ID != clothes.ID {
		t.Fatalf("inline-create lookup: %v", err)
	}
	if c, err := e.q.GetActiveChildByName(e.ctx, gen.GetActiveChildByNameParams{WorkspaceID: ws, Name: "misc"}); err != nil || c.ID != misc.ID {
		t.Fatalf("root lookup by name: %v", err)
	}

	// Archived parents accept no children.
	if n, err := e.q.ArchiveCategorySubtree(e.ctx, gen.ArchiveCategorySubtreeParams{WorkspaceID: ws, CategoryID: drinks.ID}); err != nil || n != 1 {
		t.Fatalf("archive: %d %v", n, err)
	}
	_, err = e.q.CreateCategory(e.ctx, gen.CreateCategoryParams{WorkspaceID: ws, ParentID: &drinks.ID, Name: "Juice"})
	expectCode(t, err, db.CodeCheckViolation, "child under archived parent")

	// In-use subtrees cannot be deleted until reassigned.
	_, _, err = e.createBill(ws, billSpec{merchant: "TK Maxx", txDate: date(2026, 8, 3),
		items: []itemSpec{{raw: "Jacke", cat: clothes.ID, gross: 4999}}})
	must(t, err)
	_, err = e.q.DeleteCategorySubtree(e.ctx, gen.DeleteCategorySubtreeParams{WorkspaceID: ws, CategoryID: misc.ID})
	expectCode(t, err, db.CodeForeignKeyViolation, "delete in-use subtree")
	usage, err := e.q.CountCategorySubtreeUsage(e.ctx, gen.CountCategorySubtreeUsageParams{WorkspaceID: ws, CategoryID: misc.ID})
	must(t, err)
	if usage.ItemCount != 1 || usage.CategoryCount != 3 { // Misc, Clothes, Food
		t.Fatalf("usage = %+v", usage)
	}
	must(t, db.InTx(e.ctx, e.pool, func(q *gen.Queries) error {
		if _, err := q.ReassignSubtreeItems(e.ctx, gen.ReassignSubtreeItemsParams{WorkspaceID: ws, CategoryID: misc.ID, TargetID: ess.ID}); err != nil {
			return err
		}
		n, err := q.DeleteCategorySubtree(e.ctx, gen.DeleteCategorySubtreeParams{WorkspaceID: ws, CategoryID: misc.ID})
		if err == nil && n != 3 {
			return fmt.Errorf("deleted %d, want 3", n)
		}
		return err
	}))
	must(t, categorytree.Verify(db.CategoryNodes(e.categories(ws))))
}

func TestDeepTreeMoveMatchesDomain(t *testing.T) {
	e := setup(t)
	ws, _ := e.tenant("deep")
	root := e.cat(ws, nil, "Root", ptr("#123456"))
	parent := root.ID
	for i := 0; i < 40; i++ {
		c := e.cat(ws, &parent, fmt.Sprintf("L%d", i+1), nil)
		parent = c.ID
	}
	leaf, err := e.q.GetCategory(e.ctx, gen.GetCategoryParams{WorkspaceID: ws, ID: parent})
	must(t, err)
	if leaf.Depth != 40 || leaf.RootUmbrellaID != root.ID {
		t.Fatalf("deep leaf: depth=%d", leaf.Depth)
	}
	other := e.cat(ws, nil, "Other", ptr("#654321"))
	nodes := db.CategoryNodes(e.categories(ws))
	// Move the middle of the chain (subtree of 30) under Other.
	var mid uuid.UUID
	for _, n := range nodes {
		if n.Name == "L10" {
			mid = n.ID
		}
	}
	plan, err := categorytree.NewIndex(nodes).PlanMove(mid, &other.ID)
	must(t, err)
	n, err := e.q.MoveCategorySubtree(e.ctx, gen.MoveCategorySubtreeParams{WorkspaceID: ws, CategoryID: mid, NewParentID: &other.ID})
	if err != nil || int(n) != len(plan.Updates) {
		t.Fatalf("moved %d want %d (%v)", n, len(plan.Updates), err)
	}
	got := db.CategoryNodes(e.categories(ws))
	must(t, categorytree.Verify(got))
	want := categorytree.Apply(nodes, plan)
	for i := range want {
		idx := slices.IndexFunc(got, func(g categorytree.Node) bool { return g.ID == want[i].ID })
		if got[idx].Path != want[i].Path || got[idx].Depth != want[i].Depth {
			t.Fatalf("%s mismatch", want[i].Name)
		}
	}
}

func TestBillPersistenceAndIntegrity(t *testing.T) {
	e := setup(t)
	ws, _ := e.tenant("ledger")
	ess := e.cat(ws, nil, "Essentials", ptr("#10B981"))
	food := e.cat(ws, &ess.ID, "Food", nil)
	shake := e.cat(ws, &food.ID, "Shake", nil)
	fruits := e.cat(ws, &food.ID, "Fruits", nil)
	snacks := e.cat(ws, &food.ID, "Snacks", nil)
	fixed := e.cat(ws, nil, "Fixed", ptr("#6366F1"))
	healthy := e.modifier(ws, "Healthy", "+")
	lazy := e.modifier(ws, "Lazy / Convenience", "-L")

	half := money.Divisor(250)
	penny, tot, err := e.createBill(ws, billSpec{
		merchant: "PENNY Markt GmbH", txDate: date(2026, 8, 3), billDiscount: 100, note: ptr("Work -> Home"),
		items: []itemSpec{
			{raw: "Bio Blattspinat", cat: shake.ID, gross: 199, mods: []uuid.UUID{healthy.ID}},
			{raw: "Wassermelone", cat: fruits.ID, gross: 449, discount: 50, qty: 2455},
			{raw: "Chips Paprika", cat: snacks.ID, gross: 249, split: &half, mods: []uuid.UUID{lazy.ID}},
			{raw: "Pfand", cat: food.ID, gross: -25},
		},
	})
	must(t, err)
	if penny.BillNumber != 1 || penny.AccountingMonth != "2026-08" || penny.NormalizedMerchant != "penny markt" {
		t.Fatalf("header: #%d %s %q", penny.BillNumber, penny.AccountingMonth, penny.NormalizedMerchant)
	}
	if penny.EffectiveAmountMinor != tot.EffectiveMinor || penny.TotalDiscountMinor != 150 || penny.GrossAmountMinor != 872 {
		t.Fatalf("stored totals %+v vs computed %+v", penny, tot)
	}
	items, err := e.q.ListBillItems(e.ctx, gen.ListBillItemsParams{WorkspaceID: ws, BillID: penny.ID})
	must(t, err)
	var sumEff int64
	for i, it := range items {
		sumEff += it.EffectiveAmountMinor
		if it.EffectiveAmountMinor != tot.Items[i].EffectiveMinor {
			t.Fatalf("item %d effective %d want %d", i, it.EffectiveAmountMinor, tot.Items[i].EffectiveMinor)
		}
	}
	if sumEff != penny.EffectiveAmountMinor {
		t.Fatalf("Σ items %d != bill %d", sumEff, penny.EffectiveAmountMinor)
	}
	if items[1].Quantity != 2455 || items[1].Quantity.String() != "2.455" || items[2].SplitDivisor == nil || *items[2].SplitDivisor != half || items[0].SplitDivisor != nil {
		t.Fatalf("fixed-point round trip: qty=%s split=%v", items[1].Quantity, items[2].SplitDivisor)
	}

	// Foreign currency: the NUMERIC(18,8) rate round-trips exactly.
	rate, _ := money.ParseRate("0.92345678")
	usd, _, err := e.createBill(ws, billSpec{merchant: "Amazon US", txDate: date(2026, 8, 10), ccy: "USD", rate: rate,
		items: []itemSpec{{raw: "Lifting belt", cat: snacks.ID, gross: 3999}}})
	must(t, err)
	if usd.ExchangeRate != rate || usd.EffectiveBaseAmountMinor != 3693 || usd.BillNumber != 2 {
		t.Fatalf("usd bill: rate=%s base=%d #%d", usd.ExchangeRate, usd.EffectiveBaseAmountMinor, usd.BillNumber)
	}

	// Deferred billing: bought 30 Jul, accounted in August -> August numbering.
	deferred, _, err := e.createBill(ws, billSpec{merchant: "Laundry", txDate: date(2026, 7, 30), deferTo: "2026-08",
		overviewCat: &food.ID, gross: 300, note: ptr("deferred to 1st Aug")})
	must(t, err)
	if deferred.AccountingMonth != "2026-08" || deferred.BillNumber != 3 || !deferred.TransactionDate.Equal(date(2026, 7, 30)) {
		t.Fatalf("deferred: %s #%d %v", deferred.AccountingMonth, deferred.BillNumber, deferred.TransactionDate)
	}
	sept, _, err := e.createBill(ws, billSpec{merchant: "Rent", txDate: date(2026, 9, 1), overviewCat: &fixed.ID,
		overviewName: ptr("Rent September"), gross: 105000})
	must(t, err)
	if sept.BillNumber != 1 {
		t.Fatalf("new month must restart numbering, got #%d", sept.BillNumber)
	}

	// Integrity: un-itemized bills need a category; totals must match items.
	_, _, err = e.createBill(ws, billSpec{merchant: "Mystery", txDate: date(2026, 8, 5), gross: 500})
	expectCode(t, err, db.CodeCheckViolation, "un-itemized bill without category")
	_, _, err = e.createBill(ws, billSpec{merchant: "Tamper", txDate: date(2026, 8, 5),
		items: []itemSpec{{raw: "x", cat: food.ID, gross: 100}},
		mutate: func(b *gen.CreateBillParams, _ []gen.InsertBillItemsParams) {
			b.EffectiveAmountMinor++
			b.EffectiveBaseAmountMinor++
		}})
	expectCode(t, err, db.CodeCheckViolation, "bill totals drift from items")
	_, _, err = e.createBill(ws, billSpec{merchant: "Tamper", txDate: date(2026, 8, 5),
		items:  []itemSpec{{raw: "x", cat: food.ID, gross: 100}},
		mutate: func(b *gen.CreateBillParams, _ []gen.InsertBillItemsParams) { b.NetAmountMinor++ }})
	expectCode(t, err, db.CodeCheckViolation, "net != gross - discount")
	_, _, err = e.createBill(ws, billSpec{merchant: "Overview", txDate: date(2026, 8, 5), overviewName: ptr("Name only"),
		items: []itemSpec{{raw: "x", cat: food.ID, gross: 100}}})
	expectCode(t, err, db.CodeCheckViolation, "overview name without category")

	// Filters.
	list := func(p gen.ListBillsParams) []string {
		p.WorkspaceID, p.RowLimit = ws, 50
		bs, err := e.q.ListBills(e.ctx, p)
		must(t, err)
		var out []string
		for _, b := range bs {
			out = append(out, b.MerchantName)
		}
		return out
	}
	aug := "2026-08"
	if got := list(gen.ListBillsParams{AccountingMonth: &aug}); len(got) != 3 {
		t.Fatalf("august bills = %v", got)
	}
	if got := list(gen.ListBillsParams{UmbrellaIds: []uuid.UUID{fixed.ID}}); !slices.Equal(got, []string{"Rent"}) {
		t.Fatalf("umbrella filter = %v", got)
	}
	if got := list(gen.ListBillsParams{ModifierIds: []uuid.UUID{lazy.ID}}); !slices.Equal(got, []string{"PENNY Markt GmbH"}) {
		t.Fatalf("modifier filter = %v", got)
	}
	search := func(input string) []string {
		return list(gen.ListBillsParams{Search: ptr(strings.ToLower(input)), SearchNorm: ptr(mapping.NormalizeName(input))})
	}
	if got := search("Spinat"); !slices.Equal(got, []string{"PENNY Markt GmbH"}) {
		t.Fatalf("item search = %v", got)
	}
	if got := search("Work -> Home"); !slices.Equal(got, []string{"PENNY Markt GmbH"}) {
		t.Fatalf("note search = %v", got)
	}
	_, _, err = e.createBill(ws, billSpec{merchant: "Bäckerei Müller", txDate: date(2026, 8, 12),
		items: []itemSpec{{raw: "Weißbrot 500g", cat: food.ID, gross: 289}}})
	must(t, err)
	for _, q := range []string{"Müller", "bäckerei", "Weißbrot", "WEISSBROT", "weissbrot 500"} {
		if got := search(q); !slices.Equal(got, []string{"Bäckerei Müller"}) {
			t.Fatalf("umlaut/ß search %q = %v", q, got)
		}
	}
	if got := list(gen.ListBillsParams{CategoryID: &food.ID, AccountingMonth: &aug}); len(got) != 4 {
		t.Fatalf("category subtree filter (items + overview) = %v", got)
	}
	if got := list(gen.ListBillsParams{CategoryID: &shake.ID}); !slices.Equal(got, []string{"PENNY Markt GmbH"}) {
		t.Fatalf("leaf category filter = %v", got)
	}

	// Reconcile toggle + delete cascade.
	r, err := e.q.SetBillReconciled(e.ctx, gen.SetBillReconciledParams{WorkspaceID: ws, ID: penny.ID})
	must(t, err)
	if !r.IsReconciled {
		t.Fatal("toggle must set reconciled")
	}
	if n, err := e.q.DeleteBill(e.ctx, gen.DeleteBillParams{WorkspaceID: ws, ID: penny.ID}); err != nil || n != 1 {
		t.Fatalf("delete: %d %v", n, err)
	}
	if c := e.count("SELECT count(*) FROM bill_items WHERE bill_id = $1", penny.ID); c != 0 {
		t.Fatalf("items not cascaded: %d", c)
	}
	if c := e.count("SELECT count(*) FROM bill_item_modifiers WHERE workspace_id = $1", ws); c != 0 {
		t.Fatalf("modifier links not cascaded: %d", c)
	}
}

func TestRecurringMaterializationIsIdempotent(t *testing.T) {
	e := setup(t)
	ws, _ := e.tenant("recurring")
	fixed := e.cat(ws, nil, "Fixed", ptr("#6366F1"))
	tpl, err := e.q.CreateRecurringTemplate(e.ctx, gen.CreateRecurringTemplateParams{WorkspaceID: ws, Name: "Rent",
		MerchantName: "Vonovia", CategoryID: fixed.ID, DefaultAmountMinor: 105000, CurrencyCode: "EUR", DayOfMonth: 31, IsActive: true})
	must(t, err)
	missing, err := e.q.ListTemplatesMissingBill(e.ctx, gen.ListTemplatesMissingBillParams{WorkspaceID: ws, AccountingMonth: "2026-02"})
	must(t, err)
	if len(missing) != 1 {
		t.Fatalf("missing = %d", len(missing))
	}
	due, err := accounting.DueDate("2026-02", int(tpl.DayOfMonth))
	must(t, err)
	spec := billSpec{merchant: tpl.MerchantName, txDate: due, overviewCat: &fixed.ID, gross: tpl.DefaultAmountMinor,
		status: "pending_recurring", templateID: &tpl.ID}
	pending, _, err := e.createBill(ws, spec)
	must(t, err)
	if !pending.TransactionDate.Equal(date(2026, 2, 28)) {
		t.Fatalf("due date clamp: %v", pending.TransactionDate)
	}
	_, _, err = e.createBill(ws, spec)
	expectCode(t, err, db.CodeUniqueViolation, "second materialization for the same month")
	if missing, _ = e.q.ListTemplatesMissingBill(e.ctx, gen.ListTemplatesMissingBillParams{WorkspaceID: ws, AccountingMonth: "2026-02"}); len(missing) != 0 {
		t.Fatal("template must no longer be missing")
	}
	pend, err := e.q.ListPendingRecurringBills(e.ctx, gen.ListPendingRecurringBillsParams{WorkspaceID: ws, AccountingMonth: "2026-02"})
	must(t, err)
	if len(pend) != 1 {
		t.Fatalf("pending = %d", len(pend))
	}
	// A pending draft pins its template; once confirmed, deleting the template
	// keeps the bill (template link nulled, workspace intact).
	_, err = e.q.DeleteRecurringTemplate(e.ctx, gen.DeleteRecurringTemplateParams{WorkspaceID: ws, ID: tpl.ID})
	expectCode(t, err, db.CodeCheckViolation, "delete template with pending draft")
	_, err = e.pool.Exec(e.ctx, "UPDATE bills SET status = 'confirmed' WHERE id = $1", pending.ID)
	must(t, err)
	if n, err := e.q.DeleteRecurringTemplate(e.ctx, gen.DeleteRecurringTemplateParams{WorkspaceID: ws, ID: tpl.ID}); err != nil || n != 1 {
		t.Fatalf("delete template: %d %v", n, err)
	}
	b, err := e.q.GetBill(e.ctx, gen.GetBillParams{WorkspaceID: ws, ID: pending.ID})
	must(t, err)
	if b.RecurringTemplateID != nil || b.WorkspaceID != ws {
		t.Fatalf("SET NULL (column) broke the bill: %+v", b)
	}
}

func TestMappingHistoryTop5AndRankingParity(t *testing.T) {
	e := setup(t)
	ws, _ := e.tenant("mappings")
	ess := e.cat(ws, nil, "Essentials", ptr("#10B981"))
	var cats []gen.Category
	for i := 0; i < 8; i++ {
		cats = append(cats, e.cat(ws, &ess.ID, fmt.Sprintf("C%d", i), nil))
	}
	healthy := e.modifier(ws, "Healthy", "+")
	lazy := e.modifier(ws, "Lazy", "-L")
	t0 := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	raw := mapping.NormalizeName("Bio Blattspinat")

	upsert := func(merchant string, cat uuid.UUID, mods []uuid.UUID, at time.Time) gen.ItemMappingHistory {
		t.Helper()
		var row gen.ItemMappingHistory
		must(t, db.InTx(e.ctx, e.pool, func(q *gen.Queries) error {
			var err error
			row, err = q.UpsertMapping(e.ctx, gen.UpsertMappingParams{WorkspaceID: ws, NormalizedMerchant: merchant,
				NormalizedRawName: raw, CategoryID: cat, ModifierIds: mods, UsedAt: &at})
			if err != nil {
				return err
			}
			_, err = q.PruneMappings(e.ctx, gen.PruneMappingsParams{WorkspaceID: ws, NormalizedMerchant: merchant, NormalizedRawName: raw})
			return err
		}))
		return row
	}

	for i := 0; i < 7; i++ {
		upsert("penny", cats[i].ID, nil, t0.Add(time.Duration(i)*time.Minute))
	}
	if n := e.count("SELECT count(*) FROM item_mapping_history WHERE normalized_merchant = 'penny'"); n != 5 {
		t.Fatalf("pruned to %d rows, want 5", n)
	}
	if n := e.count("SELECT count(*) FROM item_mapping_history WHERE category_id = ANY($1)", []uuid.UUID{cats[0].ID, cats[1].ID}); n != 0 {
		t.Fatal("the two oldest mappings must be pruned")
	}

	// Same target re-used with modifiers tapped in different orders -> one row.
	a := upsert("penny", cats[3].ID, []uuid.UUID{lazy.ID, healthy.ID}, t0.Add(10*time.Minute))
	b := upsert("penny", cats[3].ID, []uuid.UUID{healthy.ID, lazy.ID, healthy.ID}, t0.Add(11*time.Minute))
	if a.ID != b.ID || b.UseCount != 2 || !slices.Equal(b.ModifierIds, mapping.CanonicalModifierIDs([]uuid.UUID{lazy.ID, healthy.ID})) {
		t.Fatalf("canonical modifier key broken: a=%s b=%s uses=%d mods=%v", a.ID, b.ID, b.UseCount, b.ModifierIds)
	}
	_, err := e.pool.Exec(e.ctx, "INSERT INTO item_mapping_history (workspace_id, normalized_raw_name, category_id, modifier_ids) VALUES ($1, 'x', $2, $3)",
		ws, cats[0].ID, []uuid.UUID{lazy.ID, healthy.ID, lazy.ID})
	expectCode(t, err, db.CodeCheckViolation, "non-canonical modifier array")

	// Learned elsewhere: newer, but other merchant; one shares a target.
	upsert("lidl", cats[7].ID, nil, t0.Add(30*time.Minute))
	upsert("lidl", cats[6].ID, nil, t0.Add(31*time.Minute))
	upsert("", cats[5].ID, nil, t0.Add(32*time.Minute))

	parity := func(merchant string) []uuid.UUID {
		t.Helper()
		sqlRows, err := e.q.SuggestMappings(e.ctx, gen.SuggestMappingsParams{WorkspaceID: ws, NormalizedMerchant: merchant, NormalizedRawName: raw})
		must(t, err)
		cands, err := e.q.ListMappingCandidates(e.ctx, gen.ListMappingCandidatesParams{WorkspaceID: ws, NormalizedRawNames: []string{raw, "other"}})
		must(t, err)
		var entries []mapping.Entry
		for _, c := range cands {
			entries = append(entries, db.MappingEntry(c))
		}
		s := mapping.Rank(entries, raw, merchant)
		var goIDs, sqlIDs []uuid.UUID
		if s.Default != nil {
			goIDs = append(goIDs, s.Default.ID)
		}
		for _, alt := range s.Alternatives {
			goIDs = append(goIDs, alt.ID)
		}
		for _, r := range sqlRows {
			sqlIDs = append(sqlIDs, r.ID)
		}
		if !slices.Equal(goIDs, sqlIDs) {
			t.Fatalf("merchant %q: SQL %v != Go %v", merchant, sqlIDs, goIDs)
		}
		return sqlIDs
	}
	pennyIDs := parity("penny")
	if len(pennyIDs) != 5 {
		t.Fatalf("expected 5 suggestions, got %d", len(pennyIDs))
	}
	top, err := e.q.SuggestMappings(e.ctx, gen.SuggestMappingsParams{WorkspaceID: ws, NormalizedMerchant: "penny", NormalizedRawName: raw})
	must(t, err)
	if top[0].CategoryID != cats[3].ID || top[0].NormalizedMerchant != "penny" {
		t.Fatalf("default must be the most recent penny mapping, got %+v", top[0])
	}
	for _, r := range top[:4] {
		if r.NormalizedMerchant != "penny" {
			t.Fatal("same-merchant mappings must rank first")
		}
	}
	parity("lidl")
	parity("edeka")

	// Archived categories are never suggested; deleting a modifier purges.
	_, err = e.q.ArchiveCategorySubtree(e.ctx, gen.ArchiveCategorySubtreeParams{WorkspaceID: ws, CategoryID: cats[3].ID})
	must(t, err)
	if ids := parity("penny"); slices.Contains(ids, a.ID) {
		t.Fatal("archived category suggested")
	}
	if _, err := e.q.DeleteModifier(e.ctx, gen.DeleteModifierParams{WorkspaceID: ws, ID: lazy.ID}); err != nil {
		t.Fatal(err)
	}
	if n := e.count("SELECT count(*) FROM item_mapping_history WHERE id = $1", a.ID); n != 0 {
		t.Fatal("mapping referencing a deleted modifier must be purged")
	}
}

func TestOCRScanJobLifecycle(t *testing.T) {
	e := setup(t)
	ws, user := e.tenant("ocr")
	att := uuid.New()
	_, err := e.q.CreateAttachment(e.ctx, gen.CreateAttachmentParams{ID: att, WorkspaceID: ws,
		ObjectKey: fmt.Sprintf("workspaces/%s/uploads/%s.webp", ws, att), ContentType: "image/webp", SizeBytes: 2048,
		Width: ptr(int32(1200)), Height: ptr(int32(1600)), CreatedBy: &user})
	must(t, err)
	job, err := e.q.CreateScanJob(e.ctx, gen.CreateScanJobParams{WorkspaceID: ws, CreatedBy: &user, AttachmentIds: []uuid.UUID{att}, ProviderUsed: "mock"})
	must(t, err)
	if job.Status != "pending" {
		t.Fatal(job.Status)
	}
	claimed, err := e.q.ClaimNextScanJob(e.ctx)
	must(t, err)
	if claimed.ID != job.ID || claimed.Status != "processing" || claimed.Attempts != 1 || claimed.StartedAt == nil {
		t.Fatalf("claim: %+v", claimed)
	}
	if _, err := e.q.ClaimNextScanJob(e.ctx); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("nothing left to claim: %v", err)
	}
	// Orphan cleanup must not delete attachments of an open scan.
	orphans, err := e.q.DeleteOrphanAttachments(e.ctx, time.Now().Add(time.Hour))
	must(t, err)
	if len(orphans) != 0 {
		t.Fatal("attachment of an in-flight scan was deleted")
	}
	result := json.RawMessage(`{"merchant_name":"Penny","items":[]}`)
	done, err := e.q.CompleteScanJob(e.ctx, gen.CompleteScanJobParams{WorkspaceID: ws, ID: job.ID, RawResultJson: result})
	must(t, err)
	if done.Status != "completed" || done.CompletedAt == nil || string(done.RawResultJson) == "" {
		t.Fatalf("complete: %+v", done)
	}
	if _, err := e.q.FailScanJob(e.ctx, gen.FailScanJobParams{WorkspaceID: ws, ID: job.ID, ErrorMessage: ptr("late")}); !db.IsNotFound(err) {
		t.Fatalf("completed jobs are terminal: %v", err)
	}
	orphans, err = e.q.DeleteOrphanAttachments(e.ctx, time.Now().Add(time.Hour))
	must(t, err)
	if len(orphans) != 1 {
		t.Fatalf("finished scan's unlinked upload should be collectable, got %d", len(orphans))
	}

	// Crashed worker: requeue until max attempts, then fail.
	stuck, err := e.q.CreateScanJob(e.ctx, gen.CreateScanJobParams{WorkspaceID: ws, AttachmentIds: []uuid.UUID{uuid.New()}, ProviderUsed: "ollama:qwen2.5vl:7b"})
	must(t, err)
	for attempt := 1; attempt <= 3; attempt++ {
		c, err := e.q.ClaimNextScanJob(e.ctx)
		must(t, err)
		if c.ID != stuck.ID || int(c.Attempts) != attempt {
			t.Fatalf("attempt %d: %+v", attempt, c)
		}
		rows, err := e.q.RequeueStaleScanJobs(e.ctx, gen.RequeueStaleScanJobsParams{MaxAttempts: 3, StaleBefore: time.Now().Add(time.Minute)})
		must(t, err)
		want := "pending"
		if attempt == 3 {
			want = "failed"
		}
		if len(rows) != 1 || rows[0].Status != want {
			t.Fatalf("attempt %d requeue: %+v", attempt, rows)
		}
	}
}

func TestWorkspaceAndUserErasureCascade(t *testing.T) {
	e := setup(t)
	ws, user := e.tenant("erase-me")
	keep, _ := e.tenant("keep-me")
	ess := e.cat(ws, nil, "Essentials", ptr("#10B981"))
	food := e.cat(ws, &ess.ID, "Food", nil)
	mod := e.modifier(ws, "Healthy", "+")
	_, _, err := e.createBill(ws, billSpec{merchant: "Penny", txDate: date(2026, 8, 3), billModifiers: []uuid.UUID{mod.ID},
		items: []itemSpec{{raw: "Milch", cat: food.ID, gross: 119, mods: []uuid.UUID{mod.ID}}}})
	must(t, err)
	_, err = e.q.UpsertMapping(e.ctx, gen.UpsertMappingParams{WorkspaceID: ws, NormalizedRawName: "milch", CategoryID: food.ID, ModifierIds: []uuid.UUID{mod.ID}})
	must(t, err)
	_, err = e.q.CreateRecurringTemplate(e.ctx, gen.CreateRecurringTemplateParams{WorkspaceID: ws, Name: "SIM", MerchantName: "Congstar",
		CategoryID: ess.ID, DefaultAmountMinor: 1000, CurrencyCode: "EUR", DayOfMonth: 1, IsActive: true})
	must(t, err)
	_, err = e.q.CreateScanJob(e.ctx, gen.CreateScanJobParams{WorkspaceID: ws, AttachmentIds: []uuid.UUID{uuid.New()}, ProviderUsed: "mock"})
	must(t, err)
	_, err = e.q.CreateExportJob(e.ctx, gen.CreateExportJobParams{WorkspaceID: ws, RequestedBy: &user})
	must(t, err)
	keepCat := e.cat(keep, nil, "Essentials", ptr("#10B981"))

	sole, err := e.q.ListSoleMemberWorkspaces(e.ctx, user)
	must(t, err)
	if !slices.Equal(sole, []uuid.UUID{ws}) {
		t.Fatalf("sole-member workspaces = %v", sole)
	}
	must(t, db.InTx(e.ctx, e.pool, func(q *gen.Queries) error {
		if _, err := q.DeleteWorkspace(e.ctx, ws); err != nil {
			return err
		}
		_, err := q.DeleteUser(e.ctx, user)
		return err
	}))
	for _, table := range []string{"categories", "modifiers", "bills", "bill_items", "bill_item_modifiers", "bill_modifiers",
		"bill_attachments", "recurring_templates", "item_mapping_history", "ocr_scan_jobs", "data_export_jobs",
		"bill_number_counters", "workspace_members"} {
		if n := e.count("SELECT count(*) FROM "+table+" WHERE workspace_id = $1", ws); n != 0 {
			t.Fatalf("%s still has %d rows after erasure", table, n)
		}
	}
	if n := e.count("SELECT count(*) FROM users WHERE id = $1", user); n != 0 {
		t.Fatal("user row not erased")
	}
	if _, err := e.q.GetCategory(e.ctx, gen.GetCategoryParams{WorkspaceID: keep, ID: keepCat.ID}); err != nil {
		t.Fatalf("other tenant affected: %v", err)
	}
}

func idOf(p *uuid.UUID) []uuid.UUID {
	if p == nil {
		return nil
	}
	return []uuid.UUID{*p}
}
