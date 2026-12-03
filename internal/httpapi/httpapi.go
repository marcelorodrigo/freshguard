// Package httpapi wires HTTP routes to the rest of the application.
//
// Handlers own validation and response shapes; the packages under them own
// SQL and rules. Every failure leaves as an RFC 9457 problem object, described
// in docs/api.md and pinned in docs/adr/0001.
package httpapi

import (
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/marcelorodrigo/freshguard/internal/auth"
	"github.com/marcelorodrigo/freshguard/internal/barcode"
	"github.com/marcelorodrigo/freshguard/internal/inventory"
	"github.com/marcelorodrigo/freshguard/internal/web"
)

// Options configures the root handler.
type Options struct {
	// Version is the build version reported by the health endpoint.
	Version string
	// Logger receives one line per request. Nil discards them.
	Logger *slog.Logger
	// Web is the SPA filesystem. Nil embeds the build in this binary.
	Web fs.FS
	// Auth is the account and session service. Required.
	Auth *auth.Service
	// Inventory is the item and tag service. Required.
	Inventory *inventory.Service
	// Barcode is the Open Food Facts client. Required.
	Barcode *barcode.Client
	// BaseURL is the public address printed in reset links. Empty derives it
	// from the request.
	BaseURL string
	// Now overrides the clock in tests. Nil uses time.Now.
	Now func() time.Time
}

// New builds the root handler: the API, the middleware chain around it, and the SPA.
func New(opts Options) http.Handler {
	return newServer(opts).handler()
}

func newServer(opts Options) *server {
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Web == nil {
		opts.Web = web.Dist()
	}
	if opts.Auth == nil {
		panic("httpapi: New requires Options.Auth")
	}
	if opts.Inventory == nil {
		panic("httpapi: New requires Options.Inventory")
	}
	if opts.Barcode == nil {
		panic("httpapi: New requires Options.Barcode")
	}

	return &server{
		version:        opts.Version,
		logger:         opts.Logger,
		web:            opts.Web,
		auth:           opts.Auth,
		inventory:      opts.Inventory,
		barcode:        opts.Barcode,
		baseURL:        opts.BaseURL,
		now:            opts.Now,
		loginLimiter:   newRateLimiter(loginAttempts, loginWindow),
		apiLimiter:     newRateLimiter(apiRequests, apiWindow),
		barcodeLimiter: newRateLimiter(barcodeRequests, barcodeWindow),
	}
}

type server struct {
	version        string
	logger         *slog.Logger
	web            fs.FS
	auth           *auth.Service
	inventory      *inventory.Service
	barcode        *barcode.Client
	baseURL        string
	now            func() time.Time
	loginLimiter   *rateLimiter
	apiLimiter     *rateLimiter
	barcodeLimiter *rateLimiter
}

type healthResponse struct {
	Status        string `json:"status"`
	Version       string `json:"version"`
	SetupRequired bool   `json:"setup_required"`
	Time          string `json:"time"`
}

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	required, err := s.auth.SetupRequired(r.Context())
	if err != nil {
		s.internal(w, r, "health", err)
		return
	}

	writeProbeJSON(w, http.StatusOK, healthResponse{
		Status:        "ok",
		Version:       s.version,
		SetupRequired: required,
		Time:          s.now().UTC().Format(time.RFC3339),
	})
}

func (s *server) notFound(w http.ResponseWriter, _ *http.Request) {
	writeProblem(w, problemNotFound)
}

// created writes a 201 for a resource that now has an address, with the
// Location header the guidelines require (docs/adr/0001 §Headers).
//
// The value is the resource's rooted path, and gains an origin only when
// FRESHGUARD_BASE_URL names the deployment. The request's own Host is
// caller-controlled, so echoing it here would hand a follower of the header a
// host of the caller's choosing — `curl -L` follows Location on a 201. A rooted
// path is a URI-reference that resolves against the address the caller already
// posted to (RFC 9110 §10.2.2), which is all a relative reference needs.
func (s *server) created(w http.ResponseWriter, path string, payload any) {
	w.Header().Set("Location", s.baseURL+path)
	writeJSON(w, http.StatusCreated, payload)
}

// writeJSON renders a resource response under the versioned media type: the
// version is a parameter, not a path segment and not a charset, because JSON is
// UTF-8 by definition (RFC 8259 §8.1).
func writeJSON(w http.ResponseWriter, status int, payload any) {
	writeJSONAs(w, versionedMediaType, status, payload)
}

// writeProbeJSON renders the health payload as plain JSON. The container probe,
// the distroless healthcheck and the Android shell all read this one, and none
// of them negotiates.
func writeProbeJSON(w http.ResponseWriter, status int, payload any) {
	writeJSONAs(w, plainJSON, status, payload)
}

func writeJSONAs(w http.ResponseWriter, contentType string, status int, payload any) {
	body, err := json.Marshal(payload)
	if err != nil {
		// A payload that cannot be encoded is a bug here, not a client error.
		writeProblem(w, problemInternal)
		return
	}

	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// rateLimitAPI applies the general per-address bucket. Health stays exempt so
// a probe cannot exhaust the budget or be refused during a deploy.
func (s *server) rateLimitAPI(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, apiPath) && r.URL.Path != healthPath {
			if allowed, retryAfter := s.apiLimiter.allow(clientIP(r), s.now()); !allowed {
				writeRateLimited(w, retryAfter)
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}

func logRequests(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

		// The flow id is written before the handler can answer, so even a
		// refusal carries the id its log line names.
		flow := flowID(r)
		w.Header().Set(flowIDHeader, flow)

		next.ServeHTTP(recorder, r)

		route := r.Pattern
		if route == "" {
			route = "unmatched"
		}

		logger.LogAttrs(r.Context(), slog.LevelInfo, "request",
			slog.String("flow_id", flow),
			slog.String("method", r.Method),
			slog.String("route", route),
			slog.Int("status", recorder.status),
			slog.Duration("duration", time.Since(start)),
		)
	})
}

// statusRecorder captures the status code for the request log.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

// Unwrap exposes the original writer to http.ResponseController.
func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}
