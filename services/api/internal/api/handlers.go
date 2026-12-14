package api

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/folio/folio/services/api/internal/auth"
	"github.com/folio/folio/services/api/internal/httpx"
	"github.com/folio/folio/services/api/internal/service"
)

func principal(r *http.Request) auth.Principal {
	p, _ := auth.FromContext(r.Context())
	return p
}

func pathID(r *http.Request, param, what string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, param))
	if err != nil {
		return uuid.Nil, httpx.NotFound(what)
	}
	return id, nil
}

func optQuery(r *http.Request, name string) *string {
	if v := strings.TrimSpace(r.URL.Query().Get(name)); v != "" {
		return &v
	}
	return nil
}

func boolQuery(r *http.Request, name string) bool {
	v := r.URL.Query().Get(name)
	return v == "1" || strings.EqualFold(v, "true")
}

// respond writes v or the error.
func respond[T any](w http.ResponseWriter, r *http.Request, status int, v T, err error) {
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, status, v)
}

// ---- profile / workspaces ----

func (h *handlers) getMe(w http.ResponseWriter, r *http.Request) {
	me, err := h.svc.Me(r.Context(), principal(r))
	respond(w, r, http.StatusOK, me, err)
}

func (h *handlers) patchMe(w http.ResponseWriter, r *http.Request) {
	var in service.UpdateMeInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	me, err := h.svc.UpdateMe(r.Context(), principal(r), in)
	respond(w, r, http.StatusOK, me, err)
}

func (h *handlers) deleteMe(w http.ResponseWriter, r *http.Request) {
	rep, err := h.svc.DeleteMe(r.Context(), principal(r))
	respond(w, r, http.StatusOK, rep, err)
}

func (h *handlers) listWorkspaces(w http.ResponseWriter, r *http.Request) {
	ws, err := h.svc.ListWorkspaces(r.Context(), principal(r))
	respond(w, r, http.StatusOK, map[string]any{"workspaces": ws}, err)
}

func (h *handlers) createWorkspace(w http.ResponseWriter, r *http.Request) {
	var in service.WorkspaceInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	ws, err := h.svc.CreateWorkspace(r.Context(), principal(r), in)
	respond(w, r, http.StatusCreated, ws, err)
}

func (h *handlers) updateWorkspace(w http.ResponseWriter, r *http.Request) {
	var in service.WorkspaceInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	ws, err := h.svc.UpdateWorkspace(r.Context(), tenantFrom(r), in)
	respond(w, r, http.StatusOK, ws, err)
}

func (h *handlers) seedStarter(w http.ResponseWriter, r *http.Request) {
	rep, err := h.svc.SeedStarter(r.Context(), tenantFrom(r))
	respond(w, r, http.StatusOK, rep, err)
}

func (h *handlers) createExport(w http.ResponseWriter, r *http.Request) {
	job, err := h.svc.CreateExport(r.Context(), tenantFrom(r))
	respond(w, r, http.StatusAccepted, job, err)
}

func (h *handlers) getExport(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "eid", "export")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	job, err := h.svc.GetExport(r.Context(), tenantFrom(r), id)
	respond(w, r, http.StatusOK, job, err)
}

func (h *handlers) fxRate(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	date := time.Now().UTC()
	if s := q.Get("date"); s != "" {
		d, err := httpx.ParseDate(s)
		if err != nil {
			httpx.WriteError(w, r, httpx.Validation(err.Error()))
			return
		}
		date = d.Time
	}
	to := q.Get("to")
	if to == "" {
		to = "EUR"
	}
	rate, err := h.svc.FXRate(r.Context(), q.Get("from"), to, date)
	respond(w, r, http.StatusOK, rate, err)
}

// ---- categories ----

func (h *handlers) listCategories(w http.ResponseWriter, r *http.Request) {
	c, err := h.svc.ListCategories(r.Context(), tenantFrom(r), boolQuery(r, "include_archived"))
	respond(w, r, http.StatusOK, c, err)
}

func (h *handlers) createCategory(w http.ResponseWriter, r *http.Request) {
	var in service.CategoryInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	c, created, err := h.svc.CreateCategory(r.Context(), tenantFrom(r), in)
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	respond(w, r, status, c, err)
}

func (h *handlers) updateCategory(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "cid", "category")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var in service.CategoryPatch
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	c, err := h.svc.UpdateCategory(r.Context(), tenantFrom(r), id, in)
	respond(w, r, http.StatusOK, c, err)
}

func (h *handlers) moveCategory(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "cid", "category")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var in service.MoveInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	c, err := h.svc.MoveCategory(r.Context(), tenantFrom(r), id, in)
	respond(w, r, http.StatusOK, c, err)
}

func (h *handlers) deleteCategory(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "cid", "category")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var reassign *uuid.UUID
	if v := r.URL.Query().Get("reassign_to"); v != "" {
		rid, err := httpx.ParseUUID("reassign_to", v)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		reassign = &rid
	}
	if err := h.svc.DeleteCategory(r.Context(), tenantFrom(r), id, r.URL.Query().Get("mode"), reassign); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.NoContent(w)
}

// ---- modifiers ----

func (h *handlers) listModifiers(w http.ResponseWriter, r *http.Request) {
	m, err := h.svc.ListModifiers(r.Context(), tenantFrom(r), boolQuery(r, "include_archived"))
	respond(w, r, http.StatusOK, map[string]any{"modifiers": m}, err)
}

func (h *handlers) createModifier(w http.ResponseWriter, r *http.Request) {
	var in service.ModifierInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	m, err := h.svc.CreateModifier(r.Context(), tenantFrom(r), in)
	respond(w, r, http.StatusCreated, m, err)
}

func (h *handlers) updateModifier(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "mid", "modifier")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var in service.ModifierInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	m, err := h.svc.UpdateModifier(r.Context(), tenantFrom(r), id, in)
	respond(w, r, http.StatusOK, m, err)
}

func (h *handlers) deleteModifier(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "mid", "modifier")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := h.svc.DeleteModifier(r.Context(), tenantFrom(r), id, r.URL.Query().Get("mode")); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.NoContent(w)
}

// ---- bills ----

func (h *handlers) listBills(w http.ResponseWriter, r *http.Request) {
	f := service.BillFilter{AccountingMonth: optQuery(r, "accounting_month"), Status: optQuery(r, "status"),
		Merchant: optQuery(r, "merchant"), Search: optQuery(r, "search")}
	var err error
	if v := r.URL.Query().Get("category_id"); v != "" {
		id, err := httpx.ParseUUID("category_id", v)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		f.CategoryID = &id
	}
	if f.UmbrellaIDs, err = httpx.QueryUUIDs(r, "umbrella_ids"); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if f.ModifierIDs, err = httpx.QueryUUIDs(r, "modifier_ids"); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if f.Limit, err = httpx.QueryInt(r, "limit", 50, 1, 200); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if f.Offset, err = httpx.QueryInt(r, "offset", 0, 0, 1_000_000); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	page, err := h.svc.ListBills(r.Context(), tenantFrom(r), f)
	respond(w, r, http.StatusOK, page, err)
}

func (h *handlers) createBill(w http.ResponseWriter, r *http.Request) {
	var in service.BillInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	b, err := h.svc.CreateBill(r.Context(), tenantFrom(r), in)
	respond(w, r, http.StatusCreated, b, err)
}

func (h *handlers) getBill(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "bid", "bill")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	b, err := h.svc.GetBill(r.Context(), tenantFrom(r), id)
	respond(w, r, http.StatusOK, b, err)
}

func (h *handlers) updateBill(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "bid", "bill")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var in service.BillInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	b, err := h.svc.UpdateBill(r.Context(), tenantFrom(r), id, in)
	respond(w, r, http.StatusOK, b, err)
}

func (h *handlers) deleteBill(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "bid", "bill")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := h.svc.DeleteBill(r.Context(), tenantFrom(r), id); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.NoContent(w)
}

func (h *handlers) reconcileBill(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "bid", "bill")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var in struct {
		Reconciled *bool `json:"reconciled"`
	}
	if r.ContentLength != 0 {
		if err := httpx.Decode(w, r, &in); err != nil {
			httpx.WriteError(w, r, err)
			return
		}
	}
	b, err := h.svc.SetReconciled(r.Context(), tenantFrom(r), id, in.Reconciled)
	respond(w, r, http.StatusOK, b, err)
}

func (h *handlers) suggestMappings(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	s, err := h.svc.SuggestMappings(r.Context(), tenantFrom(r), q.Get("merchant"), q.Get("raw_name"))
	respond(w, r, http.StatusOK, s, err)
}

// ---- attachments ----

// uploadAttachments streams multipart parts (field "file", repeatable;
// optional field "bill_id") without spilling to disk.
func (h *handlers) uploadAttachments(w http.ResponseWriter, r *http.Request) {
	maxFile := h.svc.Media.MaxBytes()
	maxFiles := h.svc.Cfg.MaxFilesPerUpload
	r.Body = http.MaxBytesReader(w, r.Body, maxFile*int64(maxFiles)+1<<20)
	ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if ct != "multipart/form-data" {
		httpx.WriteError(w, r, httpx.Unsupported("use multipart/form-data with one or more \"file\" parts"))
		return
	}
	mr, err := r.MultipartReader()
	if err != nil {
		httpx.WriteError(w, r, httpx.BadRequest("malformed multipart body"))
		return
	}
	var files []service.Upload
	var billID *uuid.UUID
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				httpx.WriteError(w, r, httpx.TooLarge("upload too large"))
				return
			}
			httpx.WriteError(w, r, httpx.BadRequest("malformed multipart body"))
			return
		}
		switch part.FormName() {
		case "file":
			if len(files) >= maxFiles {
				httpx.WriteError(w, r, httpx.Validation("too many files in one upload"))
				return
			}
			data, err := io.ReadAll(io.LimitReader(part, maxFile+1))
			if err != nil {
				httpx.WriteError(w, r, httpx.TooLarge("upload too large"))
				return
			}
			if int64(len(data)) > maxFile {
				httpx.WriteError(w, r, httpx.TooLarge("a file exceeds the per-file size limit"))
				return
			}
			files = append(files, service.Upload{Filename: part.FileName(), Data: data})
		case "bill_id":
			raw, _ := io.ReadAll(io.LimitReader(part, 64))
			id, err := httpx.ParseUUID("bill_id", strings.TrimSpace(string(raw)))
			if err != nil {
				httpx.WriteError(w, r, err)
				return
			}
			billID = &id
		}
		part.Close()
	}
	atts, err := h.svc.UploadAttachments(r.Context(), tenantFrom(r), files, billID)
	respond(w, r, http.StatusCreated, map[string]any{"attachments": atts}, err)
}

func (h *handlers) attachmentURL(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "aid", "attachment")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	u, err := h.svc.AttachmentURL(r.Context(), tenantFrom(r), id)
	respond(w, r, http.StatusOK, u, err)
}

func (h *handlers) deleteAttachment(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "aid", "attachment")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := h.svc.DeleteAttachment(r.Context(), tenantFrom(r), id); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.NoContent(w)
}

// ---- recurring ----

func (h *handlers) listRecurring(w http.ResponseWriter, r *http.Request) {
	ts, err := h.svc.ListRecurring(r.Context(), tenantFrom(r), boolQuery(r, "include_inactive"))
	respond(w, r, http.StatusOK, map[string]any{"templates": ts}, err)
}

func (h *handlers) createRecurring(w http.ResponseWriter, r *http.Request) {
	var in service.RecurringInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	t, err := h.svc.CreateRecurring(r.Context(), tenantFrom(r), in)
	respond(w, r, http.StatusCreated, t, err)
}

func (h *handlers) updateRecurring(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "tid", "recurring template")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var in service.RecurringInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	t, err := h.svc.UpdateRecurring(r.Context(), tenantFrom(r), id, in)
	respond(w, r, http.StatusOK, t, err)
}

func (h *handlers) deleteRecurring(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "tid", "recurring template")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := h.svc.DeleteRecurring(r.Context(), tenantFrom(r), id); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.NoContent(w)
}

func (h *handlers) pendingRecurring(w http.ResponseWriter, r *http.Request) {
	p, err := h.svc.PendingRecurring(r.Context(), tenantFrom(r), r.URL.Query().Get("month"))
	respond(w, r, http.StatusOK, p, err)
}

func (h *handlers) confirmRecurring(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "tid", "recurring template")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var in service.ConfirmInput
	if r.ContentLength != 0 {
		if err := httpx.Decode(w, r, &in); err != nil {
			httpx.WriteError(w, r, err)
			return
		}
	}
	b, err := h.svc.ConfirmRecurring(r.Context(), tenantFrom(r), id, in)
	respond(w, r, http.StatusOK, b, err)
}

// ---- ledger & analytics ----

func (h *handlers) ledger(w http.ResponseWriter, r *http.Request) {
	umb, err := httpx.QueryUUIDs(r, "umbrella_ids")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	l, err := h.svc.Ledger(r.Context(), tenantFrom(r), r.URL.Query().Get("month"), umb)
	respond(w, r, http.StatusOK, l, err)
}

func (h *handlers) analyticsOverview(w http.ResponseWriter, r *http.Request) {
	umb, err := httpx.QueryUUIDs(r, "umbrella_ids")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	q := r.URL.Query()
	o, err := h.svc.AnalyticsOverview(r.Context(), tenantFrom(r), q.Get("from"), q.Get("to"), umb)
	respond(w, r, http.StatusOK, o, err)
}

func (h *handlers) analyticsModifiers(w http.ResponseWriter, r *http.Request) {
	umb, err := httpx.QueryUUIDs(r, "umbrella_ids")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	q := r.URL.Query()
	o, err := h.svc.AnalyticsModifiers(r.Context(), tenantFrom(r), q.Get("from"), q.Get("to"), umb)
	respond(w, r, http.StatusOK, o, err)
}

func (h *handlers) itemInflation(w http.ResponseWriter, r *http.Request) {
	var cat *uuid.UUID
	if v := r.URL.Query().Get("category_id"); v != "" {
		id, err := httpx.ParseUUID("category_id", v)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		cat = &id
	}
	months, err := httpx.QueryInt(r, "months", 12, 1, 36)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	o, err := h.svc.ItemInflation(r.Context(), tenantFrom(r), cat, r.URL.Query().Get("raw_name"), months, r.URL.Query().Get("to"))
	respond(w, r, http.StatusOK, o, err)
}
