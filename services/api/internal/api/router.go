// Package api is the HTTP surface of services/api (chi router, handlers,
// middleware). Handlers decode input, resolve the tenant, call the service
// and encode DTOs; business rules live in internal/service.
package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/cors"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/folio/folio/services/api/internal/auth"
	"github.com/folio/folio/services/api/internal/httpx"
	"github.com/folio/folio/services/api/internal/service"
)

// Options configures the router.
type Options struct {
	Service        *service.Service
	Verifier       auth.Verifier
	AllowedOrigins []string
	Ready          func(ctx context.Context) error
	Registry       *prometheus.Registry
	Logger         *slog.Logger
}

type handlers struct {
	svc *service.Service
	log *slog.Logger
}

type tenantKey struct{}

func tenantFrom(r *http.Request) service.Tenant {
	return r.Context().Value(tenantKey{}).(service.Tenant)
}

// NewRouter builds the full HTTP handler.
func NewRouter(o Options) http.Handler {
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	if o.Registry == nil {
		o.Registry = prometheus.NewRegistry()
	}
	h := &handlers{svc: o.Service, log: o.Logger}
	m := newMetrics(o.Registry)

	r := chi.NewRouter()
	r.Use(requestID, recoverer(o.Logger), accessLog(o.Logger), m.middleware)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   o.AllowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Authorization", "Content-Type", "X-Request-ID"},
		ExposedHeaders:   []string{"X-Request-ID", "Content-Disposition"},
		AllowCredentials: false,
		MaxAge:           600,
	}))
	r.NotFound(func(w http.ResponseWriter, r *http.Request) { httpx.WriteError(w, r, httpx.NotFound("route")) })
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, &httpx.Error{Status: http.StatusMethodNotAllowed, Code: "method_not_allowed", Message: "method not allowed"})
	})

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "folio-api"})
	})
	r.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		if o.Ready != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			if err := o.Ready(ctx); err != nil {
				httpx.JSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
				return
			}
		}
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})

	r.Route("/api/v1", func(r chi.Router) {
		r.Use(auth.Middleware(o.Verifier))
		r.Get("/me", h.getMe)
		r.Patch("/me", h.patchMe)
		r.Delete("/me", h.deleteMe)
		r.Get("/fx/rate", h.fxRate)
		r.Get("/workspaces", h.listWorkspaces)
		r.Post("/workspaces", h.createWorkspace)

		// Every workspace route goes through the tenant guard.
		r.Route("/workspaces/{wid}", func(r chi.Router) {
			r.Use(h.tenantGuard)
			r.Patch("/", h.updateWorkspace)
			r.Post("/seed-starter", h.seedStarter)
			r.Post("/exports", h.createExport)
			r.Get("/exports/{eid}", h.getExport)

			r.Get("/categories", h.listCategories)
			r.Post("/categories", h.createCategory)
			r.Patch("/categories/{cid}", h.updateCategory)
			r.Post("/categories/{cid}/move", h.moveCategory)
			r.Delete("/categories/{cid}", h.deleteCategory)

			r.Get("/modifiers", h.listModifiers)
			r.Post("/modifiers", h.createModifier)
			r.Patch("/modifiers/{mid}", h.updateModifier)
			r.Delete("/modifiers/{mid}", h.deleteModifier)

			r.Get("/bills", h.listBills)
			r.Post("/bills", h.createBill)
			r.Get("/bills/{bid}", h.getBill)
			r.Patch("/bills/{bid}", h.updateBill)
			r.Delete("/bills/{bid}", h.deleteBill)
			r.Post("/bills/{bid}/reconcile", h.reconcileBill)

			r.Get("/mappings/suggest", h.suggestMappings)

			r.Post("/attachments", h.uploadAttachments)
			r.Get("/attachments/{aid}/url", h.attachmentURL)
			r.Delete("/attachments/{aid}", h.deleteAttachment)

			r.Post("/scans", h.createScan)
			r.Get("/scans/{sid}", h.getScan)
			r.Get("/scans/{sid}/events", h.scanEvents)

			r.Get("/recurring", h.listRecurring)
			r.Post("/recurring", h.createRecurring)
			r.Get("/recurring/pending", h.pendingRecurring)
			r.Patch("/recurring/{tid}", h.updateRecurring)
			r.Delete("/recurring/{tid}", h.deleteRecurring)
			r.Post("/recurring/{tid}/confirm", h.confirmRecurring)

			r.Get("/ledger", h.ledger)
			r.Get("/analytics/overview", h.analyticsOverview)
			r.Get("/analytics/modifiers", h.analyticsModifiers)
			r.Get("/analytics/item-inflation", h.itemInflation)
		})
	})
	return r
}

// tenantGuard resolves {wid} through a membership row; non-members get 404.
func (h *handlers) tenantGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wid, err := httpx.ParseUUID("workspace id", chi.URLParam(r, "wid"))
		if err != nil {
			httpx.WriteError(w, r, httpx.NotFound("workspace"))
			return
		}
		p, _ := auth.FromContext(r.Context())
		t, err := h.svc.ResolveTenant(r.Context(), p.Subject, wid)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), tenantKey{}, t)))
	})
}

func requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" || len(id) > 64 {
			var b [8]byte
			_, _ = rand.Read(b[:])
			id = hex.EncodeToString(b[:])
		}
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(httpx.WithRequestID(r.Context(), id)))
	})
}

func recoverer(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if v := recover(); v != nil {
					if v == http.ErrAbortHandler {
						panic(v)
					}
					log.ErrorContext(r.Context(), "panic", "value", v, "stack", string(debug.Stack()), "request_id", httpx.RequestID(r.Context()))
					httpx.WriteError(w, r, httpx.Internal(nil))
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (s *statusWriter) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	n, err := s.ResponseWriter.Write(b)
	s.bytes += n
	return n, err
}

func (s *statusWriter) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func accessLog(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sw := &statusWriter{ResponseWriter: w}
			next.ServeHTTP(sw, r)
			if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
				return
			}
			log.InfoContext(r.Context(), "http", "method", r.Method, "route", routePattern(r), "status", sw.status,
				"bytes", sw.bytes, "duration_ms", time.Since(start).Milliseconds(), "request_id", httpx.RequestID(r.Context()))
		})
	}
}

func routePattern(r *http.Request) string {
	if rc := chi.RouteContext(r.Context()); rc != nil {
		if p := rc.RoutePattern(); p != "" {
			return p
		}
	}
	return "unmatched"
}

type metrics struct {
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
}

// MetricsHandler serves the registry for Prometheus. It is deliberately NOT
// on the public router: cmd/api mounts it on a separate internal port
// (METRICS_PORT) that the Service and Ingress never expose.
func MetricsHandler(reg *prometheus.Registry) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	return mux
}

func newMetrics(reg *prometheus.Registry) *metrics {
	m := &metrics{
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{Name: "folio_http_requests_total", Help: "HTTP requests by route and status."},
			[]string{"method", "route", "status"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "folio_http_request_duration_seconds", Help: "HTTP request latency.",
			Buckets: prometheus.DefBuckets}, []string{"method", "route"}),
	}
	reg.MustRegister(m.requests, m.duration)
	return m
}

func (m *metrics) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		route := routePattern(r)
		m.requests.WithLabelValues(r.Method, route, strconv.Itoa(sw.status)).Inc()
		m.duration.WithLabelValues(r.Method, route).Observe(time.Since(start).Seconds())
	})
}
