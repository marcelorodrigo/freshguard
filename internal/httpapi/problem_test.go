package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// problemCase is one row of the type table in docs/adr/0001, written out rather
// than derived from the code: it is the reference the implementation is checked
// against, so a wrong status or a renamed title fails here.
type problemCase struct {
	kind   problemType
	uri    string
	status int
	title  string
	// detail is the optional member the type carries when a call site has one.
	detail string
	// conflicted marks a type the ADR answers with instance naming the resource.
	conflicted bool
}

var problemTable = []problemCase{
	{problemUnauthorized, "/problems/unauthorized", http.StatusUnauthorized, "Unauthorized", "", false},
	{problemForbidden, "/problems/forbidden", http.StatusForbidden, "Forbidden", "", false},
	{problemBadOrigin, "/problems/bad-origin", http.StatusForbidden, "Bad Origin", "", false},
	{problemPasswordChangeRequired, "/problems/password-change-required", http.StatusForbidden, "Password Change Required", "", false},
	{problemNotFound, "/problems/not-found", http.StatusNotFound, "Not Found", "", false},
	{problemConflict, "/problems/conflict", http.StatusConflict, "Conflict", "", false},
	{problemLocationHasBatches, "/problems/location-has-batches", http.StatusConflict, "Location Has Batches", "still holds batches: 0190a1b2", true},
	{problemBatchUnavailable, "/problems/batch-unavailable", http.StatusConflict, "Batch Unavailable", "", true},
	{problemLastAdmin, "/problems/last-admin", http.StatusConflict, "Last Administrator", "", true},
	{problemCannotDeleteSelf, "/problems/cannot-delete-self", http.StatusConflict, "Cannot Delete Self", "", true},
	{problemCannotDemoteSelf, "/problems/cannot-demote-self", http.StatusConflict, "Cannot Demote Self", "", true},
	{problemInvalidInput, "/problems/invalid-input", http.StatusUnprocessableEntity, "Invalid Input", "", false},
	{problemInvalidBarcode, "/problems/invalid-barcode", http.StatusUnprocessableEntity, "Invalid Barcode", "a barcode must be 8 to 14 digits", false},
	{problemRateLimited, "/problems/rate-limited", http.StatusTooManyRequests, "Too Many Requests", "", false},
	{problemUpstreamUnavailable, "/problems/upstream-unavailable", http.StatusBadGateway, "Upstream Unavailable", "", false},
	{problemInternal, "/problems/internal", http.StatusInternalServerError, "Internal Server Error", "", false},
	{problemUnsupportedVersion, "/problems/unsupported-version", http.StatusNotAcceptable, "Unsupported Version", "", false},
	{problemUnsupportedMediaType, "/problems/unsupported-media-type", http.StatusUnsupportedMediaType, "Unsupported Media Type", "", false},
}

func TestProblemTableMatchesTheTypeRange(t *testing.T) {
	t.Parallel()

	if len(problemTable) != int(problemUnsupportedMediaType)+1 {
		t.Fatalf("problemTable has %d rows, the type range has %d: every type needs a row",
			len(problemTable), int(problemUnsupportedMediaType)+1)
	}

	for i, tc := range problemTable {
		if int(tc.kind) != i {
			t.Fatalf("row %d is type %d, want the const order to match the table", i, int(tc.kind))
		}
	}
}

func TestProblemBodies(t *testing.T) {
	t.Parallel()

	for _, tc := range problemTable {
		t.Run(tc.uri, func(t *testing.T) {
			t.Parallel()

			rec := recordProblem(tc)

			if rec.Code != tc.status {
				t.Errorf("status = %d, want %d", rec.Code, tc.status)
			}

			assertProblemMediaType(t, rec)
			assertProblemBody(t, rec, tc)
		})
	}
}

// recordProblem writes tc the way a handler would, with the optional member the
// type carries and the request target when the type is a per-resource conflict.
func recordProblem(tc problemCase) *httptest.ResponseRecorder {
	writer := newProblem(tc.kind).because(tc.detail)
	if tc.conflicted {
		writer = writer.at(httptest.NewRequest(http.MethodDelete, "/api/v1/locations/0190a1b2", nil))
	}

	rec := httptest.NewRecorder()
	writer.write(rec)

	return rec
}

func assertProblemMediaType(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()

	contentType := rec.Header().Get("Content-Type")
	if contentType != problemMediaType {
		t.Errorf("Content-Type = %q, want %q", contentType, problemMediaType)
	}
	if strings.Contains(contentType, "charset") {
		t.Errorf("Content-Type = %q, want no charset parameter", contentType)
	}
}

func assertProblemBody(t *testing.T, rec *httptest.ResponseRecorder, tc problemCase) {
	t.Helper()

	body := decodeBody[problem](t, rec)
	if body.Type != tc.uri {
		t.Errorf("type = %q, want %q", body.Type, tc.uri)
	}
	if body.Title != tc.title {
		t.Errorf("title = %q, want %q", body.Title, tc.title)
	}
	if body.Status != tc.status {
		t.Errorf("body status = %d, want %d", body.Status, tc.status)
	}
	if body.Detail != tc.detail {
		t.Errorf("detail = %q, want %q", body.Detail, tc.detail)
	}
	if body.Violations != nil {
		t.Errorf("violations = %+v, want none here", body.Violations)
	}

	wantInstance := ""
	if tc.conflicted {
		wantInstance = "/api/v1/locations/0190a1b2"
	}
	if body.Instance != wantInstance {
		t.Errorf("instance = %q, want %q", body.Instance, wantInstance)
	}
}

func TestProblemInternalHidesTheWrappedError(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	writeProblem(rec, problemInternal)

	want := `{"type":"/problems/internal","title":"Internal Server Error","status":500}`
	if got := rec.Body.String(); got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestProblemViolationsCarryEveryRuleToken(t *testing.T) {
	t.Parallel()

	// The D18 vocabulary plus `invalid`, which the ADR adds for a value the
	// request cannot use. docs/api.md lists the same tokens.
	tokens := []string{
		"required", "max", "min", "email", "unique",
		"mismatch", "date", "exists", "cycle", "invalid",
	}

	for _, token := range tokens {
		rec := httptest.NewRecorder()
		newProblem(problemInvalidInput).
			withViolations(violation{Field: "name", Rule: token}).
			write(rec)

		body := decodeBody[problem](t, rec)
		if len(body.Violations) != 1 {
			t.Fatalf("%s: violations = %+v, want exactly one", token, body.Violations)
		}
		if got := body.Violations[0]; got.Field != "name" || got.Rule != token {
			t.Errorf("%s: violation = %+v, want name:%s", token, got, token)
		}
	}
}

func TestProblemViolationKeys(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	newProblem(problemInvalidInput).
		withViolations(violation{Field: "expires_at", Rule: "date"}).
		write(rec)

	want := `{"field":"expires_at","rule":"date"}`
	if got := rec.Body.String(); !strings.Contains(got, want) {
		t.Errorf("body = %s, want it to carry %s", got, want)
	}
}

func TestProblemOmitsTheOptionalMembers(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	writeProblem(rec, problemNotFound)

	body := rec.Body.String()
	for _, member := range []string{"detail", "instance", "violations"} {
		if strings.Contains(body, member) {
			t.Errorf("body = %s, want no %s member", body, member)
		}
	}
}
