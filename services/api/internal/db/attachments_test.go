package db_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/folio/folio/services/api/internal/db/gen"
)

func TestAttachmentLinkingOrderAndDetach(t *testing.T) {
	e := setup(t)
	ws, user := e.tenant("attachments")
	ess := e.cat(ws, nil, "Essentials", ptr("#10B981"))
	bill, _, err := e.createBill(ws, billSpec{merchant: "Penny", txDate: date(2026, 8, 3), items: []itemSpec{{raw: "Milch", cat: ess.ID, gross: 119}}})
	must(t, err)
	other, _, err := e.createBill(ws, billSpec{merchant: "Lidl", txDate: date(2026, 8, 4), items: []itemSpec{{raw: "Brot", cat: ess.ID, gross: 249}}})
	must(t, err)

	upload := func() uuid.UUID {
		id := uuid.New()
		_, err := e.q.CreateAttachment(e.ctx, gen.CreateAttachmentParams{ID: id, WorkspaceID: ws,
			ObjectKey: fmt.Sprintf("workspaces/%s/receipts/%s.webp", ws, id), ContentType: "image/webp", SizeBytes: 1024, CreatedBy: &user})
		must(t, err)
		return id
	}
	a, b, c := upload(), upload(), upload()

	// Long receipt photographed bottom-up: the client's order is the page order.
	n, err := e.q.AssignAttachmentsToBill(e.ctx, gen.AssignAttachmentsToBillParams{WorkspaceID: ws, BillID: bill.ID, Ids: []uuid.UUID{c, a, b}})
	if err != nil || n != 3 {
		t.Fatalf("assign: %d %v", n, err)
	}
	got, err := e.q.ListAttachmentsForBills(e.ctx, gen.ListAttachmentsForBillsParams{WorkspaceID: ws, BillIds: []uuid.UUID{bill.ID}})
	must(t, err)
	var order []uuid.UUID
	for _, g := range got {
		order = append(order, g.ID)
	}
	if !slices.Equal(order, []uuid.UUID{c, a, b}) {
		t.Fatalf("page order = %v", order)
	}
	// Attachments of one bill cannot be stolen by another.
	if n, _ := e.q.AssignAttachmentsToBill(e.ctx, gen.AssignAttachmentsToBillParams{WorkspaceID: ws, BillID: other.ID, Ids: []uuid.UUID{a}}); n != 0 {
		t.Fatal("re-linking another bill's attachment must be refused")
	}
	keys, err := e.q.DetachAttachmentsNotIn(e.ctx, gen.DetachAttachmentsNotInParams{WorkspaceID: ws, BillID: bill.ID, KeepIds: []uuid.UUID{a}})
	must(t, err)
	if len(keys) != 2 {
		t.Fatalf("detached %d, want 2", len(keys))
	}
	// A nil keep-list (Go nil slice -> SQL NULL) removes everything.
	keys, err = e.q.DetachAttachmentsNotIn(e.ctx, gen.DetachAttachmentsNotInParams{WorkspaceID: ws, BillID: bill.ID, KeepIds: nil})
	must(t, err)
	if len(keys) != 1 {
		t.Fatalf("nil keep-list detached %d, want 1", len(keys))
	}
}
