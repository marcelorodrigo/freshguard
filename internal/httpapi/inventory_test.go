package httpapi

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

var itemOrigin = map[string]string{"Origin": "http://example.com"}

func createItemHTTP(t *testing.T, env *testEnv, cookie *http.Cookie, body map[string]any) itemDetailResponse {
	t.Helper()

	rec := env.send(t, request{
		method:  http.MethodPost,
		path:    "/api/items",
		body:    body,
		cookie:  cookie,
		headers: itemOrigin,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /items = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	return decodeBody[itemDetailResponse](t, rec)
}

func TestItemsRequireSession(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	rec := env.send(t, request{method: http.MethodGet, path: "/api/items"})

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /items without a session = %d, want 401", rec.Code)
	}
	if got := decodeProblem(t, rec).Type; got != problemUnauthorized.uri() {
		t.Errorf("type = %q, want %q", got, problemUnauthorized.uri())
	}
}

func TestCreateItem(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)

	created := createItemHTTP(t, env, cookie, map[string]any{
		"name":        " Whole milk ",
		"barcode":     "7891000100103",
		"description": "1 L",
		"tags":        []string{"Dairy", "dairy", "Fridge"},
	})

	if created.Name != "Whole milk" {
		t.Errorf("name = %q, want trimmed", created.Name)
	}
	if got := strings.Join(created.Tags, ","); got != "Dairy,Fridge" {
		t.Errorf("tags = %q, want Dairy,Fridge", got)
	}
	if created.Quantity != 0 || created.BatchCount != 0 {
		t.Errorf("quantity/batches = %d/%d, want 0/0", created.Quantity, created.BatchCount)
	}
	if created.EarliestExpiration != "" {
		t.Errorf("earliest expiration = %q, want empty", created.EarliestExpiration)
	}
	if created.Batches == nil || len(created.Batches) != 0 {
		t.Errorf("batches = %v, want an empty array", created.Batches)
	}
}

func TestListItemAndTags(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)
	created := createItemHTTP(t, env, cookie, map[string]any{
		"name": "Whole milk",
		"tags": []string{"Dairy", "Fridge"},
	})

	list := env.send(t, request{
		method: http.MethodGet,
		path:   "/api/items?q=milk&sort=-quantity&limit=10",
		cookie: cookie,
	})
	if list.Code != http.StatusOK {
		t.Fatalf("GET /items = %d, want 200: %s", list.Code, list.Body.String())
	}
	listBody := decodeBody[itemsResponse](t, list)
	if len(listBody.Items) != 1 || listBody.Items[0].ID != created.ID {
		t.Fatalf("list = %+v, want the created item", listBody.Items)
	}
	if listBody.Next != "" || listBody.Prev != "" {
		t.Errorf("links = prev %q, next %q; want neither on one page", listBody.Prev, listBody.Next)
	}
	if listBody.Query.Sort != "-quantity" || listBody.Query.Q != "milk" {
		t.Errorf("query = %+v, want the answered filter and order", listBody.Query)
	}

	tags := env.send(t, request{
		method: http.MethodGet,
		path:   "/api/tags",
		cookie: cookie,
	})
	if tags.Code != http.StatusOK {
		t.Fatalf("GET /tags = %d, want 200: %s", tags.Code, tags.Body.String())
	}
	tagsBody := decodeBody[tagsResponse](t, tags)
	if len(tagsBody.Data) != 2 || tagsBody.Data[0].Name != "Dairy" {
		t.Errorf("tags = %+v, want Dairy and Fridge", tagsBody.Data)
	}
	if tagsBody.Data[0].ItemCount != 1 {
		t.Errorf("Dairy item_count = %d, want 1", tagsBody.Data[0].ItemCount)
	}
}

func TestUpdateAndDeleteItem(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)
	created := createItemHTTP(t, env, cookie, map[string]any{
		"name": "Whole milk",
		"tags": []string{"Fridge"},
	})

	renamed := "Whole milk 3%"
	patch := env.send(t, request{
		method: http.MethodPatch,
		path:   "/api/items/" + created.ID,
		body: map[string]any{
			"name": renamed,
			"tags": []string{"fridge"},
		},
		cookie:  cookie,
		headers: itemOrigin,
	})
	if patch.Code != http.StatusOK {
		t.Fatalf("PATCH /items/{id} = %d, want 200: %s", patch.Code, patch.Body.String())
	}
	patched := decodeBody[itemDetailResponse](t, patch)
	if patched.Name != renamed || strings.Join(patched.Tags, ",") != "Fridge" {
		t.Errorf("patched = %+v, want the new name and Fridge", patched)
	}

	detail := env.send(t, request{
		method: http.MethodGet,
		path:   "/api/items/" + created.ID,
		cookie: cookie,
	})
	if detail.Code != http.StatusOK {
		t.Fatalf("GET /items/{id} = %d, want 200: %s", detail.Code, detail.Body.String())
	}

	deleted := env.send(t, request{
		method:  http.MethodDelete,
		path:    "/api/items/" + created.ID,
		cookie:  cookie,
		headers: itemOrigin,
	})
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("DELETE /items/{id} = %d, want 204: %s", deleted.Code, deleted.Body.String())
	}

	missing := env.send(t, request{
		method: http.MethodGet,
		path:   "/api/items/" + created.ID,
		cookie: cookie,
	})
	if missing.Code != http.StatusNotFound {
		t.Fatalf("GET deleted item = %d, want 404", missing.Code)
	}
	if got := decodeProblem(t, missing).Type; got != problemNotFound.uri() {
		t.Errorf("type = %q, want %q", got, problemNotFound.uri())
	}
}

func TestItemValidationProblem(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)

	rec := env.send(t, request{
		method:  http.MethodPost,
		path:    "/api/items",
		body:    map[string]any{"name": "  "},
		cookie:  cookie,
		headers: itemOrigin,
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", rec.Code, rec.Body.String())
	}

	body := decodeProblem(t, rec)
	if body.Type != problemInvalidInput.uri() {
		t.Errorf("type = %q, want %q", body.Type, problemInvalidInput.uri())
	}
	if ruleFor(body, "name") != "required" {
		t.Errorf("violations = %+v, want name:required", body.Violations)
	}
}

func TestItemsPaginationAndSearch(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)

	for i := 1; i <= 12; i++ {
		createItemHTTP(t, env, cookie, map[string]any{
			"name":        "Item " + twoDigitString(i),
			"description": "shelf " + twoDigitString(i),
			"tags":        []string{"pantry"},
		})
	}

	first := env.send(t, request{
		method: http.MethodGet,
		path:   "/api/items",
		cookie: cookie,
	})
	if first.Code != http.StatusOK {
		t.Fatalf("GET items = %d, want 200: %s", first.Code, first.Body.String())
	}
	opened := decodeBody[itemsResponse](t, first)
	if len(opened.Items) != 10 || opened.Next == "" {
		t.Fatalf("first page = %d rows, next %q; want a full page with a next link",
			len(opened.Items), opened.Next)
	}

	second := env.send(t, request{
		method: http.MethodGet,
		path:   "/api/items?cursor=" + cursorOf(t, opened.Next),
		cookie: cookie,
	})
	if second.Code != http.StatusOK {
		t.Fatalf("GET page 2 = %d, want 200: %s", second.Code, second.Body.String())
	}
	page := decodeBody[itemsResponse](t, second)
	if len(page.Items) != 2 || page.Next != "" {
		t.Errorf("page 2 = %d rows, next %q; want 2 rows and no next link",
			len(page.Items), page.Next)
	}

	search := env.send(t, request{
		method: http.MethodGet,
		path:   "/api/items?q=shelf%2003",
		cookie: cookie,
	})
	if search.Code != http.StatusOK {
		t.Fatalf("GET search = %d, want 200: %s", search.Code, search.Body.String())
	}
	found := decodeBody[itemsResponse](t, search)
	if len(found.Items) != 1 || found.Items[0].Name != "Item 03" {
		t.Errorf("search = %+v, want Item 03", found.Items)
	}
}

func twoDigitString(value int) string {
	return string([]rune{rune('0' + value/10), rune('0' + value%10)})
}

// seedFilterItems creates two locations and three items: milk and "Dairy milk"
// hold stock in the fridge, bread in the pantry, and only milk and bread carry
// a tag. The names are what makes an exact tag distinguishable from the
// substring ?q= matches.
func seedFilterItems(t *testing.T, env *testEnv, cookie *http.Cookie) {
	t.Helper()

	env.insertLocation(t, "loc-fridge", "Fridge", "")
	env.insertLocation(t, "loc-pantry", "Pantry", "")

	for _, row := range []struct {
		name     string
		tags     []string
		location string
	}{
		{name: "Milk", tags: []string{"Dairy"}, location: "loc-fridge"},
		{name: "Dairy milk", tags: []string{}, location: "loc-fridge"},
		{name: "Bread", tags: []string{"Bakery"}, location: "loc-pantry"},
	} {
		item := createItemHTTP(t, env, cookie, map[string]any{
			"name": row.name,
			"tags": row.tags,
		})
		createBatchHTTP(t, env, cookie, item.ID, map[string]any{
			"location_id": row.location, "expires_at": "2026-02-01", "quantity": 1,
		})
	}
}

// filteredItems reads one filtered page and fails the test on a non-200.
func filteredItems(t *testing.T, env *testEnv, cookie *http.Cookie, path string) []string {
	t.Helper()

	return itemNamesOf(pageOf(t, env, cookie, path))
}

// TestItemsFilterByExactLocationAndTag covers the two filters the Items screen
// adds: both exact, both composing with the search and with each other, and an
// unknown value answering an empty page rather than a rule violation.
func TestItemsFilterByExactLocationAndTag(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)
	seedFilterItems(t, env, cookie)

	tests := []struct {
		name string
		path string
		want []string
	}{
		{name: "no filter", path: "/api/items", want: []string{"Bread", "Dairy milk", "Milk"}},
		{name: "one location", path: "/api/items?location=loc-fridge", want: []string{"Dairy milk", "Milk"}},
		{name: "one tag", path: "/api/items?tag=Dairy", want: []string{"Milk"}},
		{name: "the tag is exact, not a substring", path: "/api/items?tag=Dai", want: []string{}},
		{name: "the tag is case-insensitive", path: "/api/items?tag=dAiRy", want: []string{"Milk"}},
		{name: "the filters compose", path: "/api/items?location=loc-fridge&tag=Dairy", want: []string{"Milk"}},
		{name: "the search composes", path: "/api/items?q=milk&location=loc-fridge", want: []string{"Dairy milk", "Milk"}},
		{name: "a tag with a search", path: "/api/items?q=bread&tag=Bakery", want: []string{"Bread"}},
		{name: "an unknown location is an empty page", path: "/api/items?location=loc-gone", want: []string{}},
		{name: "an unknown tag is an empty page", path: "/api/items?tag=gone", want: []string{}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := filteredItems(t, env, cookie, test.path); !slices.Equal(got, test.want) {
				t.Errorf("GET %s = %v, want %v", test.path, got, test.want)
			}
		})
	}
}

// TestItemsFilterTravelsWithTheCursor proves the filter slot over HTTP: the
// page echoes it, every link repeats it, a cursor alone resumes it, and a
// request that swaps it is refused.
func TestItemsFilterTravelsWithTheCursor(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)

	env.insertLocation(t, "loc-fridge", "Fridge", "")
	env.insertLocation(t, "loc-pantry", "Pantry", "")
	for i := 1; i <= 4; i++ {
		item := createItemHTTP(t, env, cookie, map[string]any{
			"name": "Item " + twoDigitString(i),
			"tags": []string{"dairy"},
		})
		createBatchHTTP(t, env, cookie, item.ID, map[string]any{
			"location_id": "loc-fridge", "expires_at": "2026-02-01", "quantity": 1,
		})
	}

	first := pageOf(t, env, cookie, "/api/items?limit=2&location=loc-fridge&tag=dairy")
	if got := first.Query.Filters; got["location"] != "loc-fridge" || got["tag"] != "dairy" {
		t.Errorf("query filters = %v, want the filter it answered", got)
	}
	if !strings.Contains(first.Self, "location=loc-fridge") || !strings.Contains(first.Self, "tag=dairy") {
		t.Errorf("self = %q, want the filter repeated", first.Self)
	}

	// The cursor alone carries the collection it was built for.
	second := pageOf(t, env, cookie, "/api/items?limit=2&cursor="+cursorOf(t, first.Next))
	if got := itemNamesOf(second); !slices.Equal(got, []string{"Item 03", "Item 04"}) {
		t.Errorf("resumed page = %v, want the filtered remainder", got)
	}
	if second.Query.Filters["tag"] != "dairy" {
		t.Errorf("query = %+v, want the cursor's filter echoed", second.Query)
	}

	swapped := env.send(t, request{
		method: http.MethodGet,
		path:   "/api/items?tag=bakery&cursor=" + cursorOf(t, first.Next),
		cookie: cookie,
	})
	if swapped.Code != http.StatusUnprocessableEntity {
		t.Fatalf("resuming another filter = %d, want 422: %s", swapped.Code, swapped.Body.String())
	}
	if got := ruleFor(decodeProblem(t, swapped), "cursor"); got != "invalid" {
		t.Errorf("violation = %q, want invalid for cursor", got)
	}
}
