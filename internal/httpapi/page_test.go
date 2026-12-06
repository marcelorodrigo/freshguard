package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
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

	rec := env.send(t, request{method: http.MethodGet, path: "/api/items", cookie: cookie})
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
	if got := "http://example.com/api/items?limit=10&sort=name"; body.Self != got || body.First != got {
		t.Errorf("self, first = %q, %q; want %q", body.Self, body.First, got)
	}
	if body.Prev != "" {
		t.Errorf("prev = %q, want none on the first page", body.Prev)
	}
	if body.Next == "" || body.Last == "" {
		t.Fatalf("links = next %q, last %q; want both", body.Next, body.Last)
	}
	if body.Query.Sort != "name" || body.Query.Q != "" || len(body.Query.Filters) != 0 {
		t.Errorf("query = %+v, want the resolved order", body.Query)
	}
}

func TestCollectionPageWalksForwardAndBack(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)
	seedItems(t, env, cookie, 12)

	first := pageOf(t, env, cookie, "/api/items")

	second := pageOf(t, env, cookie, "/api/items?cursor="+cursorOf(t, first.Next))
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
	back := pageOf(t, env, cookie, "/api/items?cursor="+cursorOf(t, second.Prev))
	if got := len(back.Items); got != 10 {
		t.Errorf("previous page = %d rows, want the 10 of page one", got)
	}
}

func TestCollectionLastLinkLandsOnTheFinalPage(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)
	seedItems(t, env, cookie, 12)

	first := pageOf(t, env, cookie, "/api/items")

	end := pageOf(t, env, cookie, "/api/items?cursor="+cursorOf(t, first.Last))
	if len(end.Items) != 10 || end.Next != "" {
		t.Fatalf("last page = %d rows, next %q; want 10 rows and no next link",
			len(end.Items), end.Next)
	}
	if got := end.Items[len(end.Items)-1].Name; got != "Item 12" {
		t.Errorf("last page ends with %q, want Item 12", got)
	}

	// The same end is reached after walking forward and back: a backwards read
	// that returns the first page still knows the collection continues.
	second := pageOf(t, env, cookie, "/api/items?cursor="+cursorOf(t, first.Next))
	back := pageOf(t, env, cookie, "/api/items?cursor="+cursorOf(t, second.Prev))
	if len(back.Items) != 10 || back.Next == "" {
		t.Fatalf("step back = %d rows, next %q; want the first page with a next link",
			len(back.Items), back.Next)
	}
	if back.Last == "" {
		t.Fatal("the first page reached backwards has no last link")
	}

	walked := pageOf(t, env, cookie, "/api/items?cursor="+cursorOf(t, back.Last))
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

	first := pageOf(t, env, cookie, "/api/items?q=Item&limit=2")
	if len(first.Items) != 2 || first.Next == "" {
		t.Fatalf("filtered page = %d rows, next %q; want 2 rows and a next link",
			len(first.Items), first.Next)
	}
	if first.Query.Q != "Item" {
		t.Errorf("query = %+v, want the filter it answered", first.Query)
	}

	// The page size is the request's own; the cursor names the rest.
	second := pageOf(t, env, cookie, "/api/items?limit=2&cursor="+cursorOf(t, first.Next))
	if len(second.Items) != 2 {
		t.Errorf("resumed filtered page = %d rows, want 2", len(second.Items))
	}
	if second.Query.Q != "Item" {
		t.Errorf("query = %+v, want the cursor's filter echoed", second.Query)
	}

	swapped := env.send(t, request{
		method: http.MethodGet,
		path:   "/api/items?q=Other&cursor=" + cursorOf(t, first.Next),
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
			want: "http://example.com/api/locations",
		},
		{
			name:    "the configured base URL wins",
			baseURL: "https://pantry.example.org",
			want:    "https://pantry.example.org/api/locations",
		},
		{
			name:    "a proxy header is not trusted",
			headers: map[string]string{"X-Forwarded-Host": "evil.example", "X-Forwarded-Proto": "https"},
			want:    "http://example.com/api/locations",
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
				path:    "/api/locations",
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
		{name: "dir is gone", path: "/api/items?dir=desc", field: "sort"},
		{name: "an empty dir names no direction", path: "/api/items?dir=", field: "sort"},
		{name: "unknown sort", path: "/api/items?sort=colour", field: "sort"},
		{name: "limit is not a size", path: "/api/items?limit=ten", field: "limit"},
		{name: "cursor is not a cursor", path: "/api/items?cursor=bogus", field: "cursor"},
		{name: "locations refuse a bad sort too", path: "/api/locations?sort=colour", field: "sort"},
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

	rec := env.send(t, request{method: http.MethodGet, path: "/api/users", cookie: cookie})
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

// TestFilteredCollectionLinksRoundTrip is the same property over a filtered
// collection: the cursor carries the filter, every link repeats it, walking
// next visits each matching row once, and `last` ends at the final match.
func TestFilteredCollectionLinksRoundTrip(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)
	env.insertLocation(t, "loc-a", "Fridge", "")
	env.insertLocation(t, "loc-b", "Pantry", "")

	tagged := map[string][]string{}
	located := map[string][]string{}
	for i := 1; i <= 9; i++ {
		name := "Item " + twoDigitString(i)
		tag, location := "even", "loc-a"
		if i%2 != 0 {
			tag = "odd"
		}
		if i%3 == 0 {
			location = "loc-b"
		}

		created := createItemHTTP(t, env, cookie, map[string]any{
			"name": name,
			"tags": []string{tag},
		})
		createBatchHTTP(t, env, cookie, created.ID, map[string]any{
			"location_id": location, "expires_at": "2026-02-01", "quantity": 1,
		})

		tagged[tag] = append(tagged[tag], name)
		located[location] = append(located[location], name)
	}

	cases := []struct {
		name   string
		filter string
		want   []string
	}{
		{name: "one tag", filter: "tag=even", want: tagged["even"]},
		{name: "one location", filter: "location=loc-a", want: located["loc-a"]},
		{name: "both, composing", filter: "tag=even&location=loc-b", want: both(tagged["even"], located["loc-b"])},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			walkFilteredPages(t, env, cookie, test.filter, test.want)
		})
	}
}

// both is the names present in each list, in the order of the first: the rows a
// filter on a tag and a location both answers.
func both(first, second []string) []string {
	present := make(map[string]struct{}, len(second))
	for _, name := range second {
		present[name] = struct{}{}
	}

	names := []string{}
	for _, name := range first {
		if _, ok := present[name]; ok {
			names = append(names, name)
		}
	}

	return names
}

// walkFilteredPages walks one filtered collection by its own links, checking
// that every link it follows repeats the filter and that the walk visits every
// matching row once.
func walkFilteredPages(t *testing.T, env *testEnv, cookie *http.Cookie, filter string, want []string) {
	t.Helper()

	seen := []string{}
	page := pageOf(t, env, cookie, "/api/items?limit=2&sort=name&"+filter)
	var previous []string

	for range 100 {
		names := itemNamesOf(page)
		seen = append(seen, names...)

		if page.Query.Filters == nil {
			t.Fatalf("query = %+v, want the filter echoed", page.Query)
		}
		for _, link := range []string{page.Self, page.First, page.Last, page.Next, page.Prev} {
			checkFilterInLink(t, link, filter)
		}
		checkLastEndsTheCollection(t, env, cookie, page, want)
		checkPrevIsThePageJustLeft(t, env, cookie, page, previous, want)

		if page.Next == "" {
			break
		}
		previous = names
		page = pageOf(t, env, cookie, follow(t, page.Next))
	}

	if !slices.Equal(seen, want) {
		t.Errorf("walking next visited %v, want each matching row once in %v", seen, want)
	}
}

// checkFilterInLink proves a link the page hands out repeats the filter it was
// built for: a next link that dropped it would resume another collection.
func checkFilterInLink(t *testing.T, link, filter string) {
	t.Helper()

	if link == "" {
		return
	}

	parsed, err := url.Parse(link)
	if err != nil {
		t.Fatalf("parse link %q: %v", link, err)
	}

	query := parsed.Query()
	for _, pair := range strings.Split(filter, "&") {
		name, value, _ := strings.Cut(pair, "=")
		if got := query.Get(name); got != value {
			t.Errorf("link %q carries %s=%q, want %q", link, name, got, value)
		}
	}
}

// TestCollectionLinksRoundTrip walks every page of a collection and follows
// every link it hands out: paging forward visits each row exactly once, `prev`
// returns the page just left, every cursor the API emits decodes, and `last`
// always ends at the collection's final row. The cases below are the boundaries
// a page size of 3 can fall on — empty, short, exactly one page, one page plus
// one, and several pages.
func TestCollectionLinksRoundTrip(t *testing.T) {
	t.Parallel()

	for _, size := range []int{0, 1, 3, 4, 7, 13} {
		for _, order := range []string{"name", "-name"} {
			t.Run(fmt.Sprintf("%d items sorted %s", size, order), func(t *testing.T) {
				t.Parallel()

				checkPageLinks(t, size, order)
			})
		}
	}
}

// checkPageLinks is one round of the property: a collection of size rows in the
// given order, walked by the links its pages answer.
func checkPageLinks(t *testing.T, size int, order string) {
	t.Helper()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)
	seedItems(t, env, cookie, size)

	want := make([]string, size)
	for i := range want {
		want[i] = "Item " + twoDigitString(i+1)
	}
	if order == "-name" {
		slices.Reverse(want)
	}

	seen := []string{}
	page := pageOf(t, env, cookie, "/api/items?limit=3&sort="+url.QueryEscape(order))
	var previous []string

	for range 100 {
		names := itemNamesOf(page)
		seen = append(seen, names...)

		checkLastEndsTheCollection(t, env, cookie, page, want)
		checkPrevIsThePageJustLeft(t, env, cookie, page, previous, want)

		if page.Next == "" {
			break
		}
		previous = names
		page = pageOf(t, env, cookie, follow(t, page.Next))
	}

	if !slices.Equal(seen, want) {
		t.Errorf("walking next visited %v, want each row once in %v", seen, want)
	}
}

// follow renders a page link as the request the walk issues: the link's own
// query, which carries its limits, its order, its filters and — when the link
// names a page — the cursor it resumes at. A link with no cursor is the first
// page, which `last` names when the collection fits in one.
func follow(t *testing.T, link string) string {
	t.Helper()

	parsed, err := url.Parse(link)
	if err != nil {
		t.Fatalf("parse link %q: %v", link, err)
	}

	return "/api/items?" + parsed.RawQuery
}

// checkLastEndsTheCollection follows `last`, which must land on a page whose own
// final row is the collection's final row.
func checkLastEndsTheCollection(t *testing.T, env *testEnv, cookie *http.Cookie, page *itemsResponse, want []string) {
	t.Helper()

	if page.Last == "" {
		t.Fatal("a page answers no last link, and the page object always carries one")
	}
	if len(want) == 0 {
		// An empty collection: `last` is the first page, and there is no final
		// row for it to end with.
		return
	}

	names := itemNamesOf(pageOf(t, env, cookie, follow(t, page.Last)))
	if len(names) == 0 {
		t.Fatalf("last landed on an empty page, want one ending with %q", want[len(want)-1])
	}
	if got := names[len(names)-1]; got != want[len(want)-1] {
		t.Errorf("last ends with %q, want the collection's final row %q", got, want[len(want)-1])
	}
}

// checkPrevIsThePageJustLeft follows `prev` and compares it with the page the
// walk arrived from, when there was one.
func checkPrevIsThePageJustLeft(t *testing.T, env *testEnv, cookie *http.Cookie, page *itemsResponse, previous, want []string) {
	t.Helper()

	if previous == nil {
		if page.Prev != "" {
			t.Error("the first page has a prev link")
		}
		return
	}
	if page.Prev == "" {
		t.Error("a page reached with next has no prev link")
		return
	}

	left := pageOf(t, env, cookie, follow(t, page.Prev))
	if names := itemNamesOf(left); !slices.Equal(names, previous) {
		t.Errorf("prev returned %v, want the page just left %v", names, previous)
	}

	// The page reached going back must still name the collection's end: a
	// backwards read that fits in one page is the first page, not the last one.
	checkLastEndsTheCollection(t, env, cookie, left, want)
}

// itemNamesOf is the names of a page's rows, in the order it answers them.
func itemNamesOf(page *itemsResponse) []string {
	names := make([]string, len(page.Items))
	for i, item := range page.Items {
		names[i] = item.Name
	}

	return names
}
