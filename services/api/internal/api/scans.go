package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/folio/folio/services/api/internal/httpx"
	"github.com/folio/folio/services/api/internal/service"
)

func (h *handlers) createScan(w http.ResponseWriter, r *http.Request) {
	var in service.ScanInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	job, err := h.svc.CreateScan(r.Context(), tenantFrom(r), in)
	respond(w, r, http.StatusAccepted, job, err)
}

func (h *handlers) getScan(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "sid", "scan")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	job, err := h.svc.GetScan(r.Context(), tenantFrom(r), id)
	respond(w, r, http.StatusOK, job, err)
}

// scanEvents streams job progress as Server-Sent Events:
//
//	event: status     {job}   on connect and whenever the status changes
//	event: completed  {job}   terminal, includes the enriched result
//	event: failed     {job}   terminal, error_message is user-safe
//
// The job row is re-read about once a second, so progress is visible no
// matter which replica's worker runs the scan. Auth is the usual Bearer
// header (clients use fetch streaming; tokens never go in the URL).
func (h *handlers) scanEvents(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "sid", "scan")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	t := tenantFrom(r)
	job, err := h.svc.GetScan(r.Context(), t, id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	rc := http.NewResponseController(w)
	// Scans can outlast the server's WriteTimeout: lift it for this stream.
	_ = rc.SetWriteDeadline(time.Time{})
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	seq := 0
	send := func(event string, v any) bool {
		data, _ := json.Marshal(v)
		seq++
		if _, err := fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", seq, event, data); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	emit := func(j service.ScanJobDTO) (done bool, ok bool) {
		switch j.Status {
		case "completed":
			return true, send("completed", j)
		case "failed":
			return true, send("failed", j)
		}
		return false, send("status", j)
	}
	if _, err := fmt.Fprint(w, "retry: 3000\n\n"); err != nil {
		return
	}
	done, ok := emit(job)
	if done || !ok {
		return
	}
	last := job.Status
	poll := time.NewTicker(h.svc.Cfg.SSEPollEvery)
	defer poll.Stop()
	beat := time.NewTicker(h.svc.Cfg.SSEHeartbeat)
	defer beat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-beat.C:
			if _, err := fmt.Fprint(w, ": keep-alive\n\n"); err != nil || rc.Flush() != nil {
				return
			}
		case <-poll.C:
			j, err := h.svc.GetScan(r.Context(), t, id)
			if err != nil {
				return
			}
			if j.Status == last {
				continue
			}
			last = j.Status
			if done, ok := emit(j); done || !ok {
				return
			}
		}
	}
}
