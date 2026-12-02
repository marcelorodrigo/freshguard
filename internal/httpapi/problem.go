package httpapi

import (
	"encoding/json"
	"net/http"
)

// problemMediaType is the media type of every failure body (RFC 9457). It
// carries no charset: JSON is UTF-8 by definition (RFC 8259 §8.1).
const problemMediaType = "application/problem+json"

// problemType is one row of the type table in docs/adr/0001. The constants are
// declared in that table's order, and the table test walks this whole range, so
// a type added here without a matching row there fails.
type problemType int

const (
	problemUnauthorized problemType = iota
	problemForbidden
	problemBadOrigin
	problemPasswordChangeRequired
	problemNotFound
	problemConflict
	problemLocationHasBatches
	problemBatchUnavailable
	problemLastAdmin
	problemCannotDeleteSelf
	problemCannotDemoteSelf
	problemInvalidInput
	problemInvalidBarcode
	problemRateLimited
	problemUpstreamUnavailable
	problemInternal
	problemUnsupportedVersion
	problemUnsupportedMediaType
)

// problemKind is what the ADR pins for one type: the URI that names it, the
// status it is answered with, and a fixed title. The title is never localized:
// the API stays locale-free and the SPA owns the sentence (D18).
type problemKind struct {
	uri    string
	status int
	title  string
}

func (t problemType) kind() problemKind {
	switch t {
	case problemUnauthorized:
		return problemKind{"/problems/unauthorized", http.StatusUnauthorized, "Unauthorized"}
	case problemForbidden:
		return problemKind{"/problems/forbidden", http.StatusForbidden, "Forbidden"}
	case problemBadOrigin:
		return problemKind{"/problems/bad-origin", http.StatusForbidden, "Bad Origin"}
	case problemPasswordChangeRequired:
		return problemKind{"/problems/password-change-required", http.StatusForbidden, "Password Change Required"}
	case problemNotFound:
		return problemKind{"/problems/not-found", http.StatusNotFound, "Not Found"}
	case problemConflict:
		return problemKind{"/problems/conflict", http.StatusConflict, "Conflict"}
	case problemLocationHasBatches:
		return problemKind{"/problems/location-has-batches", http.StatusConflict, "Location Has Batches"}
	case problemBatchUnavailable:
		return problemKind{"/problems/batch-unavailable", http.StatusConflict, "Batch Unavailable"}
	case problemLastAdmin:
		return problemKind{"/problems/last-admin", http.StatusConflict, "Last Administrator"}
	case problemCannotDeleteSelf:
		return problemKind{"/problems/cannot-delete-self", http.StatusConflict, "Cannot Delete Self"}
	case problemCannotDemoteSelf:
		return problemKind{"/problems/cannot-demote-self", http.StatusConflict, "Cannot Demote Self"}
	case problemInvalidInput:
		return problemKind{"/problems/invalid-input", http.StatusUnprocessableEntity, "Invalid Input"}
	case problemInvalidBarcode:
		return problemKind{"/problems/invalid-barcode", http.StatusUnprocessableEntity, "Invalid Barcode"}
	case problemRateLimited:
		return problemKind{"/problems/rate-limited", http.StatusTooManyRequests, "Too Many Requests"}
	case problemUpstreamUnavailable:
		return problemKind{"/problems/upstream-unavailable", http.StatusBadGateway, "Upstream Unavailable"}
	case problemUnsupportedVersion:
		return problemKind{"/problems/unsupported-version", http.StatusNotAcceptable, "Unsupported Version"}
	case problemUnsupportedMediaType:
		return problemKind{"/problems/unsupported-media-type", http.StatusUnsupportedMediaType, "Unsupported Media Type"}
	default:
		return problemKind{"/problems/internal", http.StatusInternalServerError, "Internal Server Error"}
	}
}

// uri is the `type` member of t, the key the SPA maps to a sentence.
func (t problemType) uri() string { return t.kind().uri }

// violation is one field failure, as a rule token rather than prose (D18).
type violation struct {
	Field string `json:"field"`
	Rule  string `json:"rule"`
}

// problem is the RFC 9457 body. Type, Title and Status are always present;
// Detail and Instance only where a call site has something a client can act on,
// and Violations only when the request named fields it could not use.
type problem struct {
	Type       string      `json:"type"`
	Title      string      `json:"title"`
	Status     int         `json:"status"`
	Detail     string      `json:"detail,omitempty"`
	Instance   string      `json:"instance,omitempty"`
	Violations []violation `json:"violations,omitempty"`
}

// newProblem returns the body for t with no optional member set.
func newProblem(t problemType) problem {
	kind := t.kind()

	return problem{Type: kind.uri, Title: kind.title, Status: kind.status}
}

// writeProblem answers t with nothing added.
func writeProblem(w http.ResponseWriter, t problemType) {
	newProblem(t).write(w)
}

// at sets instance to the request target, for a conflict about one resource.
func (p problem) at(r *http.Request) problem {
	p.Instance = r.URL.Path
	return p
}

// because sets detail, used where it says something the type cannot.
func (p problem) because(detail string) problem {
	p.Detail = detail
	return p
}

// withViolations sets the field failures of a validation 422.
func (p problem) withViolations(violations ...violation) problem {
	p.Violations = violations
	return p
}

// write renders the body with the problem media type and its own status.
func (p problem) write(w http.ResponseWriter) {
	w.Header().Set("Content-Type", problemMediaType)

	body, err := json.Marshal(p)
	if err != nil {
		// Unreachable for this struct; the fallback is a fixed literal rather
		// than http.Error so the media type stays application/problem+json.
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"type":"/problems/internal","title":"Internal Server Error","status":500}`))
		return
	}

	w.WriteHeader(p.Status)
	_, _ = w.Write(body)
}
