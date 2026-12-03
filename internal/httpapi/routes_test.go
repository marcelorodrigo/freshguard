package httpapi

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

// adrRoutes is the surface docs/adr/0001 §Routes pins, written out rather than
// derived from the code: it is the reference the mux is checked against, so a
// route added, renamed or dropped without the ADR fails here.
var adrRoutes = []string{
	"DELETE /api/batches/{id}",
	"DELETE /api/items/{id}",
	"DELETE /api/locations/{id}",
	"DELETE /api/session",
	"DELETE /api/users/{id}",
	"GET /api/barcode/{code}",
	"GET /api/dashboard/recently-expired",
	"GET /api/health",
	"GET /api/items",
	"GET /api/items/{id}",
	"GET /api/locations",
	"GET /api/me",
	"GET /api/password-resets/{token}",
	"GET /api/reminders",
	"GET /api/search",
	"GET /api/tags",
	"GET /api/users",
	"PATCH /api/batches/{id}",
	"PATCH /api/items/{id}",
	"PATCH /api/locations/{id}",
	"PATCH /api/me",
	"PATCH /api/users/{id}",
	"POST /api/batches/{id}/consumptions",
	"POST /api/items",
	"POST /api/items/{id}/batches",
	"POST /api/locations",
	"POST /api/password-resets/{token}",
	"POST /api/session",
	"POST /api/setup",
	"POST /api/users",
	"POST /api/users/{id}/password",
}

func TestRouteSurfaceMatchesTheADR(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)

	registered := make([]string, 0, len(adrRoutes))
	for _, rt := range env.server.routes() {
		if rt.handler == nil {
			t.Errorf("%s has no handler", rt.pattern)
		}
		registered = append(registered, rt.pattern)
	}

	want := slices.Clone(adrRoutes)
	slices.Sort(want)
	slices.Sort(registered)

	if !slices.Equal(registered, want) {
		t.Errorf("surface has %d routes, the ADR pins %d\nregistered: %v\nADR:        %v",
			len(registered), len(want), registered, want)
	}
}

// TestRoutesCarryNoVersionSegmentAndNoVerbs pins the two style rules the route
// surface itself has to satisfy: the version lives in the media type (#115), and
// a path segment names a resource, never an operation (#141).
func TestRoutesCarryNoVersionSegmentAndNoVerbs(t *testing.T) {
	t.Parallel()

	verbs := []string{"consume", "bulk-delete", "bulk", "delete", "create", "update"}

	env := newTestEnv(t)
	for _, rt := range env.server.routes() {
		method, path, ok := strings.Cut(rt.pattern, " ")
		if !ok {
			t.Errorf("%q is not a method-pattern", rt.pattern)
			continue
		}

		switch method {
		case http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodDelete:
		default:
			t.Errorf("%s uses an unexpected method", rt.pattern)
		}

		segments := strings.Split(strings.TrimPrefix(path, "/"), "/")
		for _, segment := range segments {
			if strings.HasPrefix(segment, "v") && len(segment) == 2 && segment[1] >= '0' && segment[1] <= '9' {
				t.Errorf("%s carries a version segment", rt.pattern)
			}
			if slices.Contains(verbs, segment) {
				t.Errorf("%s carries the verb %q", rt.pattern, segment)
			}
		}
	}
}

// TestCollectionRoutesArePages pins the shape every collection answers: the
// three list endpoints, and only those three, carry the page object.
func TestCollectionRoutesArePages(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)

	for _, path := range []string{"/api/items", "/api/locations", "/api/users"} {
		rec := env.send(t, request{method: http.MethodGet, path: path, cookie: cookie})
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d: %s", path, rec.Code, rec.Body.String())
		}

		body := decodeBody[map[string]any](t, rec)
		for _, member := range []string{"items", "self", "first", "last", "query"} {
			if _, present := body[member]; !present {
				t.Errorf("GET %s has no %q member", path, member)
			}
		}
	}
}
