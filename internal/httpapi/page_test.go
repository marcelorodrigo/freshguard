package httpapi

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"testing"
)

// cursorOf reads the cursor out of an absolute page link: the SPA navigates by
// cursor, so the link has to carry one.
func cursorOf(t *testing.T, link string) string {
	t.Helper()

	parsed, err := url.Parse(link)
	if err != nil {
		t.Fatalf("parse link %q: %v", link, err)
	}

	cursor := parsed.Query().Get("cursor")
	if cursor == "" {
		t.Fatalf("link %q carries no cursor", link)
	}

	return cursor
}

// seedItems creates count items named "Item NN".
func seedItems(t *testing.T, env *testEnv, cookie *http.Cookie, count int) {
	t.Helper()

	for i := 1; i <= count; i++ {
		createItemHTTP(t, env, cookie, map[string]any{"name": "Item " + twoDigitString(i)})
	}
}

// pageOf reads one collection page over HTTP, failing the test on a non-200.
func pageOf(t *testing.T, env *testEnv, cookie *http.Cookie, path string) *itemsResponse {
	t.Helper()

	rec := env.send(t, request{method: http.MethodGet, path: path, cookie: cookie})
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200: %s", path, rec.Code, rec.Body.String())
	}

	body := decodeBody[itemsResponse](t, rec)

	return &body
}

func TestCollectionPageIsALinkObject(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)
	seedItems(t, env, cookie, 12)

	rec := env.send(t, request{method: http.MethodGet, path: "/api/v1/items", cookie: cookie})
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /items = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	// The body carries the page object and nothing else: no total, no page
	// count, no offset.
	var raw map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode: %v", err)
	}
	members := make([]string, 0, len(raw))
	for member := range raw {
		members = append(members, member)
	}
	slices.Sort(members)

	want := []string{"first", "items", "last", "next", "query", "self"}
	if !slices.Equal(members, want) {
		t.Errorf("page members = %v, want %v", members, want)
	}

	body := decodeBody[itemsResponse](t, rec)
	if len(body.Items) != 10 {
		t.Fatalf("first page = %d rows, want the default 10", len(body.Items))
	}
	if got := "http://example.com/api/v1/items?limit=10&sort=name"; body.Self != got || body.First != got {
		t.Errorf("self, first = %q, %q; want %q", body.Self, body.First, got)
	}
	if body.Prev != "" {
		t.Errorf("prev = %q, want none on the first page", body.Prev)
	}
	if body.Next == "" || body.Last == "" {
		t.Fatalf("links = next %q, last %q; want both", body.Next, body.Last)
	}
	if body.Query != (pageQuery{Sort: "name"}) {
		t.Errorf("query = %+v, want the resolved order", body.Query)
	}
}

func TestCollectionPageWalksForwardAndBack(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)
	seedItems(t, env, cookie, 12)

	first := pageOf(t, env, cookie, "/api/v1/items")

	second := pageOf(t, env, cookie, "/api/v1/items?cursor="+cursorOf(t, first.Next))
	if len(second.Items) != 2 {
		t.Errorf("second page = %d rows, want 2", len(second.Items))
	}
	if second.Self != first.Next {
		t.Errorf("second self = %q, want the link it was followed from %q", second.Self, first.Next)
	}
	if second.Next != "" || second.Prev == "" {
		t.Errorf("second links = prev %q, next %q; want only prev", second.Prev, second.Next)
	}

	// Page two read backwards is page one again.
	back := pageOf(t, env, cookie, "/api/v1/items?cursor="+cursorOf(t, second.Prev))
	if got := len(back.Items); got != 10 {
		t.Errorf("previous page = %d rows, want the 10 of page one", got)
	}
}

func TestCollectionLastLinkLandsOnTheFinalPage(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)
	seedItems(t, env, cookie, 12)

	first := pageOf(t, env, cookie, "/api/v1/items")

	end := pageOf(t, env, cookie, "/api/v1/items?cursor="+cursorOf(t, first.Last))
	if len(end.Items) != 10 || end.Next != "" {
		t.Fatalf("last page = %d rows, next %q; want 10 rows and no next link",
			len(end.Items), end.Next)
	}
	if got := end.Items[len(end.Items)-1].Name; got != "Item 12" {
		t.Errorf("last page ends with %q, want Item 12", got)
	}

	// The same end is reached after walking forward and back: a backwards read
	// that returns the first page still knows the collection continues.
	second := pageOf(t, env, cookie, "/api/v1/items?cursor="+cursorOf(t, first.Next))
	back := pageOf(t, env, cookie, "/api/v1/items?cursor="+cursorOf(t, second.Prev))
	if len(back.Items) != 10 || back.Next == "" {
		t.Fatalf("step back = %d rows, next %q; want the first page with a next link",
			len(back.Items), back.Next)
	}
	if back.Last == "" {
		t.Fatal("the first page reached backwards has no last link")
	}

	walked := pageOf(t, env, cookie, "/api/v1/items?cursor="+cursorOf(t, back.Last))
	if got := walked.Items[len(walked.Items)-1].Name; got != "Item 12" {
		t.Errorf("last after walking back ends with %q, want Item 12", got)
	}
}

// TestCollectionPageResumesItsOwnFilter follows a link built while filtering:
// the cursor names the filter it was built for, so the page it resumes is the
// same collection, and a request that swaps the filter is refused.
func TestCollectionPageResumesItsOwnFilter(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)
	seedItems(t, env, cookie, 12)

	first := pageOf(t, env, cookie, "/api/v1/items?q=Item&limit=2")
	if len(first.Items) != 2 || first.Next == "" {
		t.Fatalf("filtered page = %d rows, next %q; want 2 rows and a next link",
			len(first.Items), first.Next)
	}
	if first.Query.Q != "Item" {
		t.Errorf("query = %+v, want the filter it answered", first.Query)
	}

	// The page size is the request's own; the cursor names the rest.
	second := pageOf(t, env, cookie, "/api/v1/items?limit=2&cursor="+cursorOf(t, first.Next))
	if len(second.Items) != 2 {
		t.Errorf("resumed filtered page = %d rows, want 2", len(second.Items))
	}
	if second.Query.Q != "Item" {
		t.Errorf("query = %+v, want the cursor's filter echoed", second.Query)
	}

	swapped := env.send(t, request{
		method: http.MethodGet,
		path:   "/api/v1/items?q=Other&cursor=" + cursorOf(t, first.Next),
		cookie: cookie,
	})
	if swapped.Code != http.StatusUnprocessableEntity {
		t.Fatalf("resuming another filter = %d, want 422: %s",
			swapped.Code, swapped.Body.String())
	}
	if got := ruleFor(decodeProblem(t, swapped), "cursor"); got != "invalid" {
		t.Errorf("violation = %q, want invalid for cursor", got)
	}
}

func TestCollectionLinksAreAbsolute(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		baseURL string
		headers map[string]string
		want    string
	}{
		{
			name: "the request's own host and scheme",
			want: "http://example.com/api/v1/locations",
		},
		{
			name:    "the configured base URL wins",
			baseURL: "https://pantry.example.org",
			want:    "https://pantry.example.org/api/v1/locations",
		},
		{
			name:    "a proxy header is not trusted",
			headers: map[string]string{"X-Forwarded-Host": "evil.example", "X-Forwarded-Proto": "https"},
			want:    "http://example.com/api/v1/locations",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			env := newTestEnv(t)
			cookie, _ := env.setup(t)
			env.server.baseURL = test.baseURL

			headers := map[string]string{}
			for key, value := range test.headers {
				headers[key] = value
			}

			rec := env.send(t, request{
				method:  http.MethodGet,
				path:    "/api/v1/locations",
				cookie:  cookie,
				headers: headers,
			})
			if rec.Code != http.StatusOK {
				t.Fatalf("GET /locations = %d, want 200: %s", rec.Code, rec.Body.String())
			}

			body := decodeBody[locationsResponse](t, rec)
			if got := body.Self; got != test.want+"?limit=10&sort=name" {
				t.Errorf("self = %q, want %q", got, test.want+"?limit=10&sort=name")
			}
			if body.First != body.Self {
				t.Errorf("first = %q, want the same link as self", body.First)
			}
		})
	}
}

func TestCollectionRejectsAnUnusableQuery(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)

	tests := []struct {
		name  string
		path  string
		field string
	}{
		{name: "dir is gone", path: "/api/v1/items?dir=desc", field: "sort"},
		{name: "an empty dir names no direction", path: "/api/v1/items?dir=", field: "sort"},
		{name: "unknown sort", path: "/api/v1/items?sort=colour", field: "sort"},
		{name: "limit is not a size", path: "/api/v1/items?limit=ten", field: "limit"},
		{name: "cursor is not a cursor", path: "/api/v1/items?cursor=bogus", field: "cursor"},
		{name: "locations refuse a bad sort too", path: "/api/v1/locations?sort=colour", field: "sort"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			rec := env.send(t, request{method: http.MethodGet, path: test.path, cookie: cookie})
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422: %s", rec.Code, rec.Body.String())
			}

			body := decodeProblem(t, rec)
			if body.Type != problemInvalidInput.uri() {
				t.Errorf("type = %q, want %q", body.Type, problemInvalidInput.uri())
			}
			if len(body.Violations) != 1 {
				t.Fatalf("violations = %+v, want exactly one", body.Violations)
			}
			if got := ruleFor(body, test.field); got != "invalid" {
				t.Errorf("violation for %s = %q, want invalid", test.field, got)
			}
		})
	}
}

// TestUsersCollectionHasNoPageCount walks the admin collection as well: the
// count a page used to carry is gone from every list, not just the items one.
func TestUsersCollectionHasNoPageCount(t *testing.T) {
	t.Parallel()

	env, cookie := listUsersEnv(t)

	rec := env.send(t, request{method: http.MethodGet, path: "/api/v1/users", cookie: cookie})
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /users = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var raw map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode: %v", err)
	}
	for _, member := range []string{"meta", "total", "pages", "page", "per_page", "data"} {
		if _, exists := raw[member]; exists {
			t.Errorf("the users page carries %q, want only the page object", member)
		}
	}

	if len(decodeBody[usersResponse](t, rec).Items) != 4 {
		t.Error("the users page does not list every account")
	}
}
