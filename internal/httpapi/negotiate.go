package httpapi

import (
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/marcelorodrigo/freshguard/internal/ids"
)

const (
	// apiVersion is the only version this server serves.
	apiVersion = "1"
	// apiMediaType is the resource media type without its version parameter.
	apiMediaType = "application/x.freshguard+json"
	// versionedMediaType is what a resource response is typed with: the version
	// lives in the media type, not in the URL (docs/adr/0001 §Media types).
	versionedMediaType = apiMediaType + ";version=" + apiVersion
	// plainJSON is what the health probe answers, and an Accept of plain JSON
	// means v1 everywhere else.
	plainJSON = "application/json"
	// apiPath and healthPath are the two shapes the middleware below tells apart.
	apiPath    = "/api/"
	healthPath = "/api/health"
	// flowIDHeader carries the correlation id a client may supply and the
	// server always answers (docs/adr/0001 §Headers).
	flowIDHeader = "X-Flow-ID"
)

// negotiate answers the media type the version lives in. A resource request
// that names a version this server does not serve is 406, and a write that
// carries a body in a type it cannot parse is 415. Health is exempt: a probe
// must never be refused by content negotiation.
func (s *server) negotiate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api" && !strings.HasPrefix(r.URL.Path, apiPath) {
			next.ServeHTTP(w, r)
			return
		}

		w.Header().Set("Vary", "Accept, Content-Type")

		// A retired path is answered by the mux's 404 whatever headers it
		// carries: a client that has not updated learns the address is gone,
		// not that its media type is unsupported.
		if retiredPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		if r.URL.Path != healthPath {
			if !acceptsVersion(r.Header.Get("Accept")) {
				newProblem(problemUnsupportedVersion).
					because("version " + apiVersion + " is the only version this server serves").
					write(w)
				return
			}

			if carriesBody(r.Method) && !acceptsContentType(r.Header.Get("Content-Type"), bodied(r)) {
				newProblem(problemUnsupportedMediaType).
					because("a write accepts " + plainJSON + " or " + versionedMediaType).
					write(w)
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}

// acceptsVersion reports whether an Accept header names v1. An absent header, a
// bare application/json and the versioned type all mean v1, as does the type
// without its parameter: v1 is the only version, and so the latest one. A
// wildcard is a client that did not care — curl sends `*/*` by default — which
// also means v1.
func acceptsVersion(header string) bool {
	if strings.TrimSpace(header) == "" {
		return true
	}

	for _, part := range strings.Split(header, ",") {
		mediaType, params, err := mime.ParseMediaType(strings.TrimSpace(part))
		if err != nil {
			continue
		}

		// q=0 is how a client says "not this one": a range it refuses cannot
		// speak for it (RFC 9110 §12.5.1).
		if refused(params) {
			continue
		}

		switch mediaType {
		case plainJSON, "*/*", "application/*":
			return true
		case apiMediaType:
			if version, named := params["version"]; !named || version == apiVersion {
				return true
			}
		}
	}

	return false
}

// acceptsContentType reports whether a request body is in a type the decoder can
// read. An absent header is accepted only when there is no body to read: a
// consumption carries none, and refusing it for a header it does not need would
// be a lie about the failure, while a body with no declared type is not
// parseable and is a 415 like any other unusable one.
func acceptsContentType(header string, hasBody bool) bool {
	if strings.TrimSpace(header) == "" {
		return !hasBody
	}

	mediaType, params, err := mime.ParseMediaType(header)
	if err != nil {
		return false
	}

	switch mediaType {
	case plainJSON:
		return true
	case apiMediaType:
		version, named := params["version"]
		return !named || version == apiVersion
	default:
		return false
	}
}

// carriesBody reports whether a method is one whose body this server reads. A
// DELETE carries no body here, so its Content-Type is not examined.
func carriesBody(method string) bool {
	return method == http.MethodPost || method == http.MethodPatch
}

// bodied reports whether the request carries something to parse. A chunked
// request reports -1, which is a body too.
func bodied(r *http.Request) bool {
	return r.ContentLength != 0
}

// refused reports whether a media range carries q=0, the quality a client uses
// to exclude a type from what it accepts.
func refused(params map[string]string) bool {
	quality, named := params["q"]
	if !named {
		return false
	}

	value, err := strconv.ParseFloat(quality, 64)

	return err == nil && value == 0
}

// retiredPath reports whether a request addresses the pre-ADR surface. The mux
// answers it with the not-found problem; nothing negotiates for it.
func retiredPath(path string) bool {
	return path == "/api/v1" || strings.HasPrefix(path, "/api/v1/")
}

// writeRateLimited answers 429 with the seconds until the bucket empties, so a
// client backs off instead of retrying into the same window (docs/adr/0001).
func writeRateLimited(w http.ResponseWriter, retryAfter time.Duration) {
	seconds := int(retryAfter.Seconds())
	if retryAfter%time.Second != 0 {
		seconds++
	}
	if seconds < 1 {
		seconds = 1
	}

	w.Header().Set("Retry-After", strconv.Itoa(seconds))
	writeProblem(w, problemRateLimited)
}

// flowID is the correlation id of one request: the client's own when it is a
// canonical UUID, a fresh UUIDv7 otherwise. Anything else is replaced rather
// than echoed, so a header cannot smuggle text into the request log.
func flowID(r *http.Request) string {
	if id := r.Header.Get(flowIDHeader); ids.Valid(id) {
		return id
	}

	return ids.New()
}
