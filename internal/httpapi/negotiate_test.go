package httpapi

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// TestAcceptMatrix pins docs/adr/0001 §Media types: absent, bare JSON and the
// versioned type all answer v1, and a version this server does not serve is 406.
// An unauthenticated collection read is the probe: 401 means negotiation let the
// request through, 406 means it did not.
func TestAcceptMatrix(t *testing.T) {
	t.Parallel()

	cases := []struct {
		accept string
		want   int
	}{
		{"", http.StatusUnauthorized},
		{plainJSON, http.StatusUnauthorized},
		{versionedMediaType, http.StatusUnauthorized},
		{apiMediaType, http.StatusUnauthorized},
		{"*/*", http.StatusUnauthorized},
		{plainJSON + ", " + apiMediaType + ";version=2", http.StatusUnauthorized},
		{apiMediaType + ";version=2", http.StatusNotAcceptable},
		{apiMediaType + ";version=2, text/html", http.StatusNotAcceptable},
		{"text/html", http.StatusNotAcceptable},
		// q=0 excludes a range: it cannot rescue the request.
		{"text/html, " + plainJSON + ";q=0", http.StatusNotAcceptable},
		{"text/html, " + versionedMediaType + ";q=0", http.StatusNotAcceptable},
	}

	for _, tc := range cases {
		t.Run(tc.accept, func(t *testing.T) {
			t.Parallel()

			env := newTestEnv(t)
			headers := map[string]string{}
			if tc.accept != "" {
				headers["Accept"] = tc.accept
			}

			rec := env.send(t, request{method: http.MethodGet, path: "/api/items", headers: headers})
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.want, rec.Body.String())
			}

			if tc.want == http.StatusNotAcceptable {
				if got := decodeProblem(t, rec).Type; got != problemUnsupportedVersion.uri() {
					t.Errorf("type = %q, want %q", got, problemUnsupportedVersion.uri())
				}
			}
		})
	}
}

// TestWriteContentTypeMatrix pins the other half: a write that carries a body
// in a type the server cannot parse is 415, and plain or versioned JSON is read.
func TestWriteContentTypeMatrix(t *testing.T) {
	t.Parallel()

	cases := []struct {
		contentType string
		want        int
	}{
		{plainJSON, http.StatusUnauthorized},
		{versionedMediaType, http.StatusUnauthorized},
		{plainJSON + ";charset=utf-8", http.StatusUnauthorized},
		{"text/plain", http.StatusUnsupportedMediaType},
		{"application/x-www-form-urlencoded", http.StatusUnsupportedMediaType},
		{apiMediaType + ";version=2", http.StatusUnsupportedMediaType},
	}

	for _, tc := range cases {
		t.Run(tc.contentType, func(t *testing.T) {
			t.Parallel()

			env := newTestEnv(t)
			rec := env.send(t, request{
				method:  http.MethodPost,
				path:    "/api/session",
				body:    map[string]string{"email": "nobody@example.com", "password": "wrong"},
				headers: map[string]string{"Content-Type": tc.contentType},
			})

			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.want, rec.Body.String())
			}

			if tc.want == http.StatusUnsupportedMediaType {
				if got := decodeProblem(t, rec).Type; got != problemUnsupportedMediaType.uri() {
					t.Errorf("type = %q, want %q", got, problemUnsupportedMediaType.uri())
				}
			}
		})
	}
}

// TestBodylessWriteNeedsNoContentType pins the other half of the 415 rule: a
// write with nothing to parse is not refused for the header it does not need.
func TestBodylessWriteNeedsNoContentType(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)

	rec := env.send(t, request{
		method:  http.MethodPost,
		path:    "/api/batches/missing/consumptions",
		cookie:  cookie,
		headers: map[string]string{"Origin": "http://example.com"},
	})

	// 409 is the batch's own rule; the point is that it is not a 415.
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409: %s", rec.Code, rec.Body.String())
	}
}

// TestHealthIsNotNegotiated pins the probe's exemption: whatever Accept says,
// the health endpoint answers plain JSON, because nothing that reads it
// negotiates.
func TestHealthIsNotNegotiated(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	rec := env.send(t, request{
		method:  http.MethodGet,
		path:    "/api/health",
		headers: map[string]string{"Accept": apiMediaType + ";version=9"},
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != plainJSON {
		t.Errorf("Content-Type = %q, want %q", got, plainJSON)
	}
}

// TestResourceResponsesCarryTheVersionedType pins the response half of the media
// type decision, and the Vary the negotiation depends on.
func TestResourceResponsesCarryTheVersionedType(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, user := env.setup(t)

	rec := env.send(t, request{method: http.MethodGet, path: "/api/me", cookie: cookie})
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /me = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	if got := rec.Header().Get("Content-Type"); got != versionedMediaType {
		t.Errorf("Content-Type = %q, want %q", got, versionedMediaType)
	}
	if got := rec.Header().Get("Vary"); got != "Accept, Content-Type" {
		t.Errorf("Vary = %q, want %q", got, "Accept, Content-Type")
	}

	body := decodeBody[userResponse](t, rec)
	if body.ID != user.ID {
		t.Errorf("id = %q, want %q", body.ID, user.ID)
	}
}

// TestFlowID is the correlation id's whole contract: a canonical UUID is echoed,
// anything else is replaced with a fresh UUIDv7.
func TestFlowID(t *testing.T) {
	t.Parallel()

	supplied := "0190a1b2-0000-7000-8000-000000000001"

	cases := []struct {
		name   string
		header string
		echoed bool
	}{
		{"absent", "", false},
		{"supplied", supplied, true},
		{"not a uuid", "not-a-uuid", false},
		{"uuid but not canonical", "{" + supplied + "}", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := flowIDOf(t, tc.header)

			if tc.echoed {
				if got != tc.header {
					t.Errorf("X-Flow-ID = %q, want the supplied %q", got, tc.header)
				}
				return
			}

			assertGeneratedFlowID(t, got, tc.header)
		})
	}
}

// flowIDOf sends one health request and returns the id the server answered.
func flowIDOf(t *testing.T, header string) string {
	t.Helper()

	headers := map[string]string{}
	if header != "" {
		headers[flowIDHeader] = header
	}

	rec := newTestEnv(t).send(t, request{
		method:  http.MethodGet,
		path:    "/api/health",
		headers: headers,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	got := rec.Header().Get(flowIDHeader)
	if got == "" {
		t.Fatal("no X-Flow-ID on the response")
	}

	return got
}

// assertGeneratedFlowID pins what a replaced header becomes: a fresh UUIDv7 that
// is not the value the request carried.
func assertGeneratedFlowID(t *testing.T, got, supplied string) {
	t.Helper()

	parsed, err := uuid.Parse(got)
	if err != nil {
		t.Fatalf("X-Flow-ID = %q, want a UUID: %v", got, err)
	}
	if version := parsed.Version(); version != 7 {
		t.Errorf("generated X-Flow-ID has version %d, want 7", version)
	}
	if supplied != "" && got == supplied {
		t.Errorf("X-Flow-ID echoed the unusable header %q", supplied)
	}
}

// TestFlowIDIsLogged pins that the id in the response is the id in the log line,
// which is the only thing that makes either useful.
func TestFlowIDIsLogged(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo}))
	clock := &testClock{now: testNow}
	accounts, stock, _ := testAuth(t, clock)
	srv := newServer(Options{
		Version:   "1.0.0",
		Logger:    logger,
		Web:       testWeb(),
		Auth:      accounts,
		Inventory: stock,
		Barcode:   testBarcodeClient("http://127.0.0.1:1"),
		Now:       clock.Now,
	})

	rec := httptest.NewRecorder()
	srv.handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))

	flow := rec.Header().Get(flowIDHeader)
	if flow == "" {
		t.Fatal("no X-Flow-ID on the response")
	}
	if !strings.Contains(logs.String(), "flow_id="+flow) {
		t.Errorf("log line has no flow_id=%s: %s", flow, logs.String())
	}
}

// TestFlowIDOnARefusal pins the case the header exists for: a request the
// middleware turned away still carries the id its log line names.
func TestFlowIDOnARefusal(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	rec := env.send(t, request{
		method:  http.MethodGet,
		path:    "/api/items",
		headers: map[string]string{"Accept": apiMediaType + ";version=2"},
	})

	if rec.Code != http.StatusNotAcceptable {
		t.Fatalf("status = %d, want 406: %s", rec.Code, rec.Body.String())
	}

	flow := rec.Header().Get(flowIDHeader)
	if _, err := uuid.Parse(flow); err != nil {
		t.Errorf("X-Flow-ID = %q on a refusal, want a UUID: %v", flow, err)
	}
}

// TestRateLimitedCarriesRetryAfter pins the 429 contract: the seconds until the
// bucket empties, not a bare refusal.
func TestRateLimitedCarriesRetryAfter(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	env.server.apiLimiter = newRateLimiter(1, 30*time.Second)

	first := env.send(t, request{method: http.MethodGet, path: "/api/items"})
	if first.Code != http.StatusUnauthorized {
		t.Fatalf("first status = %d, want 401", first.Code)
	}

	rec := env.send(t, request{method: http.MethodGet, path: "/api/tags"})
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Retry-After"); got != "30" {
		t.Errorf("Retry-After = %q, want 30", got)
	}
	if got := decodeProblem(t, rec).Type; got != problemRateLimited.uri() {
		t.Errorf("type = %q, want %q", got, problemRateLimited.uri())
	}
}

// TestCreatedCarriesLocation pins Location on every 201 the surface answers
// (docs/adr/0001 §Headers): the address of the resource that now exists, as the
// rooted path the caller resolves against the request URI while
// FRESHGUARD_BASE_URL is unset.
func TestCreatedCarriesLocation(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)
	origin := map[string]string{"Origin": "http://example.com"}

	itemRec := env.send(t, request{
		method: http.MethodPost, path: "/api/items",
		body: map[string]any{"name": "Milk"}, cookie: cookie, headers: origin,
	})
	item := decodeBody[itemDetailResponse](t, itemRec)

	locationRec := env.send(t, request{
		method: http.MethodPost, path: "/api/locations",
		body: map[string]any{"name": "Fridge"}, cookie: cookie, headers: origin,
	})
	location := decodeBody[locationResponse](t, locationRec)

	batchRec := env.send(t, request{
		method: http.MethodPost, path: "/api/items/" + item.ID + "/batches",
		body:    map[string]any{"location_id": location.ID, "expires_at": "2026-02-10", "quantity": 1},
		cookie:  cookie,
		headers: origin,
	})
	batch := decodeBody[batchResponse](t, batchRec)

	userRec := env.send(t, request{
		method: http.MethodPost, path: "/api/users",
		body: map[string]any{
			"name": "Ana", "email": "ana@example.com", "password": adminPassword, "is_admin": false,
		},
		cookie: cookie, headers: origin,
	})
	user := decodeBody[userResponse](t, userRec)

	cases := []struct{ name, got, want string }{
		// The session is the created thing; /api/me is the only address that
		// represents it, because the user row is admin-readable.
		{"setup", setupLocation(t), mePath},
		{"item", itemRec.Header().Get("Location"), "/api/items/" + item.ID},
		{"location", locationRec.Header().Get("Location"), "/api/locations/" + location.ID},
		{"batch", batchRec.Header().Get("Location"), "/api/batches/" + batch.ID},
		{"user", userRec.Header().Get("Location"), "/api/users/" + user.ID},
	}

	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("%s Location = %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}

// TestCreatedLocationIgnoresTheRequestHost pins the open-redirect fix: the
// caller's Host is untrusted, so a create never echoes it into Location. A
// client that follows the header (curl -L follows it on a 201) would otherwise
// be sent to a host the caller named.
func TestCreatedLocationIgnoresTheRequestHost(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)

	rec := env.send(t, request{
		method: http.MethodPost, path: "/api/items",
		body:   map[string]any{"name": "Milk"},
		cookie: cookie,
		// The Origin matches the Host the caller claims, so the write is the
		// caller's own; only the redirect target is at stake.
		headers: map[string]string{"Origin": "http://evil.example"},
		host:    "evil.example",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	item := decodeBody[itemDetailResponse](t, rec)

	if got, want := rec.Header().Get("Location"), "/api/items/"+item.ID; got != want {
		t.Errorf("Location = %q, want %q", got, want)
	}
}

// TestCreatedLocationUsesTheConfiguredOrigin covers the other half: an origin
// spelled out in FRESHGUARD_BASE_URL is trusted, so the header is absolute.
func TestCreatedLocationUsesTheConfiguredOrigin(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	env.server.baseURL = "https://pantry.example.org"
	cookie, _ := env.setup(t)

	rec := env.send(t, request{
		method: http.MethodPost, path: "/api/locations",
		body:    map[string]any{"name": "Fridge"},
		cookie:  cookie,
		headers: map[string]string{"Origin": "http://example.com"},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	location := decodeBody[locationResponse](t, rec)

	want := "https://pantry.example.org/api/locations/" + location.ID
	if got := rec.Header().Get("Location"); got != want {
		t.Errorf("Location = %q, want %q", got, want)
	}
}

// setupLocation runs the first-admin call on an empty database and reports the
// Location it answered, which is the one 201 whose resource is the account
// itself.
func setupLocation(t *testing.T) string {
	t.Helper()

	rec := newTestEnv(t).send(t, request{
		method: http.MethodPost, path: "/api/setup",
		body: map[string]string{
			"name": adminName, "email": adminEmail, "password": adminPassword,
		},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup = %d, want 201: %s", rec.Code, rec.Body.String())
	}

	return rec.Header().Get("Location")
}

// TestRetiredPathsAreNotFound pins the one in-place break: /api/v1/… is gone,
// and the answer names not-found rather than falling through to the SPA.
func TestRetiredPathsAreNotFound(t *testing.T) {
	t.Parallel()

	browserAccept := "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"

	cases := []struct {
		method  string
		path    string
		headers map[string]string
	}{
		{http.MethodGet, "/api/v1/health", nil},
		{http.MethodGet, "/api/v1/items", nil},
		{http.MethodPost, "/api/v1/items/bulk-delete", nil},
		{http.MethodPost, "/api/v1/batches/batch-1/consume", nil},
		{http.MethodGet, "/api/nope", nil},
		// A stale client's headers do not turn "gone" into "unsupported".
		{http.MethodGet, "/api/v1/items", map[string]string{"Accept": browserAccept}},
		{http.MethodGet, "/api/v1/items", map[string]string{"Accept": apiMediaType + ";version=2"}},
		{http.MethodPost, "/api/v1/items/bulk-delete", map[string]string{"Content-Type": "text/plain"}},
	}

	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			t.Parallel()

			env := newTestEnv(t)
			rec := env.send(t, request{method: tc.method, path: tc.path, headers: tc.headers})

			if rec.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want 404: %s", rec.Code, rec.Body.String())
			}
			if got := decodeProblem(t, rec).Type; got != problemNotFound.uri() {
				t.Errorf("type = %q, want %q", got, problemNotFound.uri())
			}
		})
	}
}

// TestBulkDeleteEndpointsAreGone pins the removal itself: the surface has no
// bulk delete, so the retired paths cannot come back by accident.
func TestBulkDeleteEndpointsAreGone(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)

	for _, path := range []string{"/api/items/bulk-delete", "/api/locations/bulk-delete"} {
		rec := env.send(t, request{
			method:  http.MethodPost,
			path:    path,
			body:    map[string]any{"ids": []string{"0190a1b2-0000-7000-8000-000000000001"}},
			cookie:  cookie,
			headers: map[string]string{"Origin": "http://example.com"},
		})
		if rec.Code != http.StatusNotFound {
			t.Errorf("POST %s = %d, want 404", path, rec.Code)
		}
	}
}
