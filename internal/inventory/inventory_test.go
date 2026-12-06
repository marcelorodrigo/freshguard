package inventory

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/marcelorodrigo/freshguard/internal/ids"
	"github.com/marcelorodrigo/freshguard/internal/pagination"
	"github.com/marcelorodrigo/freshguard/internal/store"
)

var testNow = time.Date(2026, 1, 24, 8, 27, 26, 0, time.UTC)

type testEnv struct {
	service *Service
	db      *store.Store
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()

	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("store.Close: %v", err)
		}
	})

	service := New(Options{
		Store: db,
		Now:   func() time.Time { return testNow },
	})

	return &testEnv{service: service, db: db}
}

func (e *testEnv) addLocation(t *testing.T, locationID string) {
	t.Helper()

	_, err := e.db.Writer().ExecContext(context.Background(), `INSERT INTO locations
		(id, name, description, expiration_notify_days, parent_id, created_at, updated_at)
		VALUES (?, 'Fridge', NULL, 0, NULL, ?, ?)`,
		locationID, formatTime(testNow), formatTime(testNow))
	if err != nil {
		t.Fatalf("insert location: %v", err)
	}
}

func (e *testEnv) addBatch(t *testing.T, batchID, itemID, locationID, expiresAt string, quantity int) {
	t.Helper()

	_, err := e.db.Writer().ExecContext(context.Background(), `INSERT INTO batches
		(id, item_id, location_id, expires_at, quantity, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		batchID, itemID, locationID, expiresAt, quantity,
		formatTime(testNow), formatTime(testNow))
	if err != nil {
		t.Fatalf("insert batch: %v", err)
	}
}

func createItem(t *testing.T, env *testEnv, input ItemInput) Item {
	t.Helper()

	item, _, err := env.service.CreateItem(context.Background(), input)
	if err != nil {
		t.Fatalf("CreateItem(%q): %v", input.Name, err)
	}
	return item
}

func findItem(t *testing.T, items []Item, name string) Item {
	t.Helper()

	for _, item := range items {
		if item.Name == name {
			return item
		}
	}
	t.Fatalf("item %q not found in %v", name, itemNames(items))
	return Item{}
}

func itemNames(items []Item) []string {
	names := make([]string, len(items))
	for i, item := range items {
		names[i] = item.Name
	}
	return names
}

func TestCreateAndGetItem(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)

	created := createItem(t, env, ItemInput{
		Name:        "  Whole milk ",
		Barcode:     " 7891000100103 ",
		Description: " 1 L ",
		Tags:        []string{"Dairy", " dairy ", "", "Fridge", "DAIRY"},
	})

	if created.Name != "Whole milk" {
		t.Errorf("name = %q, want trimmed", created.Name)
	}
	if created.Barcode != "7891000100103" {
		t.Errorf("barcode = %q, want trimmed", created.Barcode)
	}
	if created.Description != "1 L" {
		t.Errorf("description = %q, want trimmed", created.Description)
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
	if !created.CreatedAt.Equal(testNow) || !created.UpdatedAt.Equal(testNow) {
		t.Errorf("timestamps = %v/%v, want %v", created.CreatedAt, created.UpdatedAt, testNow)
	}
	if created.Batches == nil || len(created.Batches) != 0 {
		t.Errorf("batches = %v, want an empty slice", created.Batches)
	}

	got, err := env.service.Get(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != created.Name || strings.Join(got.Tags, ",") != "Dairy,Fridge" {
		t.Errorf("Get returned %+v, want the created item", got)
	}
}

func TestCreateItemValidation(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		input ItemInput
		field string
		rule  string
	}{
		{
			name:  "missing name",
			input: ItemInput{Name: "   "},
			field: "name",
			rule:  "required",
		},
		{
			name:  "long name",
			input: ItemInput{Name: strings.Repeat("a", MaxNameLength+1)},
			field: "name",
			rule:  "max",
		},
		{
			name:  "long barcode",
			input: ItemInput{Name: "Milk", Barcode: strings.Repeat("1", MaxBarcodeLength+1)},
			field: "barcode",
			rule:  "max",
		},
		{
			name:  "long description",
			input: ItemInput{Name: "Milk", Description: strings.Repeat("a", MaxDescriptionLength+1)},
			field: "description",
			rule:  "max",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := newTestEnv(t)
			_, _, err := env.service.CreateItem(context.Background(), tc.input)

			var fieldErr *FieldError
			if !errors.As(err, &fieldErr) {
				t.Fatalf("error = %v, want a FieldError", err)
			}
			if fieldErr.Field != tc.field || fieldErr.Rule != tc.rule {
				t.Errorf("field error = %+v, want %s:%s", fieldErr, tc.field, tc.rule)
			}
		})
	}
}

func TestListComputesQuantityAndEarliestExpiration(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	milk := createItem(t, env, ItemInput{Name: "Milk"})
	createItem(t, env, ItemInput{Name: "Bread"})

	const locationID = "0190a1b2-0000-7000-8000-000000000010"
	env.addLocation(t, locationID)
	env.addBatch(t, "batch-2", milk.ID, locationID, "2026-02-01", 2)
	env.addBatch(t, "batch-1", milk.ID, locationID, "2026-01-15", 3)

	page, err := env.service.ListItems(context.Background(), pagination.Query{})
	if err != nil {
		t.Fatalf("ListItems: %v", err)
	}
	if got := strings.Join(itemNames(page.Items), ","); got != "Bread,Milk" {
		t.Fatalf("names = %q, want name ascending", got)
	}

	gotMilk := findItem(t, page.Items, "Milk")
	if gotMilk.Quantity != 5 {
		t.Errorf("quantity = %d, want 5", gotMilk.Quantity)
	}
	if gotMilk.EarliestExpiration != "2026-01-15" {
		t.Errorf("earliest expiration = %q, want 2026-01-15", gotMilk.EarliestExpiration)
	}
	if gotMilk.BatchCount != 2 {
		t.Errorf("batch count = %d, want 2", gotMilk.BatchCount)
	}

	bread := findItem(t, page.Items, "Bread")
	if bread.Quantity != 0 || bread.EarliestExpiration != "" || bread.BatchCount != 0 {
		t.Errorf("bread = %+v, want zero quantity and no expiration", bread)
	}

	if _, err := env.db.Writer().ExecContext(context.Background(),
		"DELETE FROM batches WHERE id = ?", "batch-1"); err != nil {
		t.Fatalf("delete batch: %v", err)
	}

	page, err = env.service.ListItems(context.Background(), pagination.Query{})
	if err != nil {
		t.Fatalf("ListItems after delete: %v", err)
	}
	gotMilk = findItem(t, page.Items, "Milk")
	if gotMilk.Quantity != 2 || gotMilk.EarliestExpiration != "2026-02-01" {
		t.Errorf("after delete = quantity %d, earliest %q; want 2, 2026-02-01",
			gotMilk.Quantity, gotMilk.EarliestExpiration)
	}
}

func TestListSearch(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	createItem(t, env, ItemInput{
		Name: "Milk", Description: "Dairy drink", Barcode: "789100", Tags: []string{"fridge"},
	})
	createItem(t, env, ItemInput{
		Name: "Bread", Description: "Bakery", Barcode: "123456", Tags: []string{"pantry"},
	})
	createItem(t, env, ItemInput{
		Name: "Butter", Description: "Milk based", Barcode: "555", Tags: []string{"dairy"},
	})

	cases := []struct {
		term string
		want string
	}{
		{term: "milk", want: "Butter,Milk"},
		{term: "BAKERY", want: "Bread"},
		{term: "789", want: "Milk"},
		{term: "fridge", want: "Milk"},
		{term: "dairy", want: "Butter,Milk"},
		{term: "  ", want: "Bread,Butter,Milk"},
	}

	for _, tc := range cases {
		t.Run(tc.term, func(t *testing.T) {
			page, err := env.service.ListItems(context.Background(), pagination.Query{Q: tc.term})
			if err != nil {
				t.Fatalf("ListItems(%q): %v", tc.term, err)
			}
			if got := strings.Join(itemNames(page.Items), ","); got != tc.want {
				t.Errorf("ListItems(%q) = %q, want %q", tc.term, got, tc.want)
			}
		})
	}
}

// seedItems creates twelve items, the first three with a batch, and returns the
// environment. Their names order the same way as their batches' quantities.
func seedItems(t *testing.T) *testEnv {
	t.Helper()

	env := newTestEnv(t)
	const locationID = "0190a1b2-0000-7000-8000-000000000010"
	env.addLocation(t, locationID)

	for i := 1; i <= 12; i++ {
		item := createItem(t, env, ItemInput{Name: "Item " + twoDigits(i)})
		if i <= 3 {
			env.addBatch(t, "batch-"+twoDigits(i), item.ID, locationID, "2026-02-01", i)
		}
	}

	return env
}

// walkItems reads a whole collection one page at a time, following next.
func walkItems(t *testing.T, env *testEnv, query pagination.Query) []string {
	t.Helper()

	seen := []string{}
	for range 100 {
		page, err := env.service.ListItems(context.Background(), query)
		if err != nil {
			t.Fatalf("ListItems: %v", err)
		}

		seen = append(seen, itemNames(page.Items)...)
		if page.Next == "" {
			break
		}
		query.Cursor = page.Next
	}

	return seen
}

func TestListPages(t *testing.T) {
	t.Parallel()

	env := seedItems(t)
	ctx := context.Background()

	first, err := env.service.ListItems(ctx, pagination.Query{})
	if err != nil {
		t.Fatalf("ListItems page 1: %v", err)
	}
	if len(first.Items) != 10 {
		t.Fatalf("page 1 = %d items, want 10", len(first.Items))
	}
	if first.Next == "" || first.Prev != "" {
		t.Errorf("page 1 links = prev %q, next %q; want only next", first.Prev, first.Next)
	}
	if first.Last == "" {
		t.Error("page 1 has no last link, want the final page")
	}

	second, err := env.service.ListItems(ctx, pagination.Query{Cursor: first.Next})
	if err != nil {
		t.Fatalf("ListItems page 2: %v", err)
	}
	if got := strings.Join(itemNames(second.Items), ","); got != "Item 11,Item 12" {
		t.Errorf("page 2 = %q, want Item 11,Item 12", got)
	}
	if second.Next != "" || second.Prev == "" {
		t.Errorf("page 2 links = prev %q, next %q; want only prev", second.Prev, second.Next)
	}
	if second.Last != second.Self {
		t.Errorf("page 2 last = %q, want its own self %q", second.Last, second.Self)
	}

	back, err := env.service.ListItems(ctx, pagination.Query{Cursor: second.Prev})
	if err != nil {
		t.Fatalf("ListItems back: %v", err)
	}
	if got := strings.Join(itemNames(back.Items), ","); got != strings.Join(itemNames(first.Items), ",") {
		t.Errorf("previous page = %q, want page 1 again", got)
	}

	// The last link lands on the page that ends the collection.
	end, err := env.service.ListItems(ctx, pagination.Query{Cursor: first.Last})
	if err != nil {
		t.Fatalf("ListItems last: %v", err)
	}
	if names := itemNames(end.Items); len(names) != 10 || names[9] != "Item 12" {
		t.Errorf("last page = %v, want 10 rows ending with Item 12", names)
	}
}

func TestListSorts(t *testing.T) {
	t.Parallel()

	env := seedItems(t)

	tests := []struct {
		name  string
		sort  string
		limit string
		want  string
	}{
		{name: "name descending", sort: "-name", limit: "3", want: "Item 12,Item 11,Item 10"},
		{name: "quantity descending", sort: "-quantity", limit: "3", want: "Item 03,Item 02,Item 01"},
		{
			name:  "earliest expiration ascending keeps the items without a batch last",
			sort:  "earliest_expiration",
			limit: "3",
			want:  "Item 01,Item 02,Item 03",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			page, err := env.service.ListItems(context.Background(),
				pagination.Query{Sort: test.sort, Limit: test.limit})
			if err != nil {
				t.Fatalf("ListItems(%s): %v", test.sort, err)
			}
			if got := strings.Join(itemNames(page.Items), ","); got != test.want {
				t.Errorf("%s = %q, want %q", test.sort, got, test.want)
			}
		})
	}
}

// TestListPagesAcrossTies walks a collection whose sort key holds only one
// value: every page boundary falls inside a run of rows sharing that key, which
// is where an offset-based page would repeat or skip a row.
func TestListPagesAcrossTies(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	names := []string{"Milk", "Bread", "Butter", "Cheese", "Yogurt", "Cream", "Rice"}

	const locationID = "0190a1b2-0000-7000-8000-000000000010"
	env.addLocation(t, locationID)

	for i, name := range names {
		item := createItem(t, env, ItemInput{Name: name})
		// Every row holds the same quantity, so only the tie-breaker separates
		// the pages.
		env.addBatch(t, "batch-"+twoDigits(i), item.ID, locationID, "2026-02-01", 1)
	}

	seen := walkItems(t, env, pagination.Query{Sort: "quantity", Limit: "2"})
	if got := strings.Join(seen, ","); got != strings.Join(names, ",") {
		t.Errorf("walked %q, want every item once in %q", got, strings.Join(names, ","))
	}
}

// TestListCursorSurvivesDelete resumes from a page whose last row is gone: the
// cursor carries the boundary's values, so the page after it is still the page
// after it.
func TestListCursorSurvivesDelete(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	for i := 1; i <= 6; i++ {
		createItem(t, env, ItemInput{Name: "Item " + twoDigits(i)})
	}

	first, err := env.service.ListItems(context.Background(), pagination.Query{Limit: "3"})
	if err != nil {
		t.Fatalf("ListItems: %v", err)
	}
	if len(first.Items) != 3 || first.Next == "" {
		t.Fatalf("page 1 = %d items, next %q; want a full page with a next link",
			len(first.Items), first.Next)
	}

	if err := env.service.DeleteItem(context.Background(), first.Items[2].ID); err != nil {
		t.Fatalf("DeleteItem: %v", err)
	}

	second, err := env.service.ListItems(context.Background(), pagination.Query{Cursor: first.Next})
	if err != nil {
		t.Fatalf("ListItems after delete: %v", err)
	}
	if got := strings.Join(itemNames(second.Items), ","); got != "Item 04,Item 05,Item 06" {
		t.Errorf("page after the deleted boundary = %q, want Item 04,Item 05,Item 06", got)
	}
}

// dirParam is the parameter ?sort= replaced, which a request may still carry.
func dirParam(value string) *string { return &value }

func TestListRejectsAnUnusableQuery(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)

	tests := []struct {
		name  string
		query pagination.Query
		field string
	}{
		{name: "dir is gone", query: pagination.Query{Dir: dirParam("desc")}, field: "sort"},
		{name: "unknown sort", query: pagination.Query{Sort: "colour"}, field: "sort"},
		{name: "bad limit", query: pagination.Query{Limit: "lots"}, field: "limit"},
		{name: "bad cursor", query: pagination.Query{Cursor: "not-a-cursor"}, field: "cursor"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := env.service.ListItems(context.Background(), test.query)

			var invalid *pagination.InvalidError
			if !errors.As(err, &invalid) || invalid.Field != test.field {
				t.Fatalf("err = %v, want an InvalidError for %s", err, test.field)
			}
		})
	}
}

// TestListPagesPastMissingValues walks a collection whose sort key is absent on
// half its rows. An item without a batch has no earliest expiration, and those
// rows stay at the end both ways, so no page boundary lands inside a run the
// other direction would order differently.
func TestListPagesPastMissingValues(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	const locationID = "0190a1b2-0000-7000-8000-000000000010"
	env.addLocation(t, locationID)

	// Three items with a batch and three without, interleaved by name.
	dates := map[string]string{"Alpha": "2026-03-01", "Bravo": "", "Charlie": "2026-01-01",
		"Delta": "", "Echo": "2026-02-01", "Foxtrot": ""}
	for name, expires := range dates {
		item := createItem(t, env, ItemInput{Name: name})
		if expires != "" {
			env.addBatch(t, "batch-"+name, item.ID, locationID, expires, 1)
		}
	}

	for _, sort := range []string{"earliest_expiration", "-earliest_expiration"} {
		seen := walkItems(t, env, pagination.Query{Sort: sort, Limit: "2"})
		if len(seen) != len(dates) {
			t.Errorf("%s walked %d items, want %d: %v", sort, len(dates), len(seen), seen)
		}

		tail := slices.Clone(seen[len(seen)-3:])
		slices.Sort(tail)
		if got := strings.Join(tail, ","); got != "Bravo,Delta,Foxtrot" {
			t.Errorf("%s ended with %q, want the items without a batch last", sort, got)
		}
	}

	ascending, err := env.service.ListItems(context.Background(),
		pagination.Query{Sort: "earliest_expiration", Limit: "10"})
	if err != nil {
		t.Fatalf("ListItems: %v", err)
	}

	// The dated items order by their date; the undated ones follow in the
	// order their ids break the tie, so the test only names their set.
	names := itemNames(ascending.Items)
	if got := strings.Join(names[:3], ","); got != "Charlie,Echo,Alpha" {
		t.Errorf("earliest expiration asc = %q, want the dated items first", got)
	}
	undated := slices.Clone(names[3:])
	slices.Sort(undated)
	if got := strings.Join(undated, ","); got != "Bravo,Delta,Foxtrot" {
		t.Errorf("the items without a batch = %q, want them after the dated ones", got)
	}
}

// TestListEmptyCollectionHasNoLinks keeps the first page of an empty collection
// link-free but sortable: the client gets an order to page by, not a crash.
func TestListEmptyCollectionHasNoLinks(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)

	page, err := env.service.ListItems(context.Background(), pagination.Query{})
	if err != nil {
		t.Fatalf("ListItems: %v", err)
	}
	if len(page.Items) != 0 {
		t.Fatalf("items = %d, want none", len(page.Items))
	}
	if page.Self != "" || page.Prev != "" || page.Next != "" || page.Last != "" {
		t.Errorf("links = self %q, prev %q, next %q, last %q; want none",
			page.Self, page.Prev, page.Next, page.Last)
	}
	if got := pagination.Format(page.Sort); got != "name" {
		t.Errorf("sort = %q, want the default name", got)
	}
}

func twoDigits(value int) string {
	if value < 10 {
		return "0" + string(rune('0'+value))
	}
	return string(rune('0'+value/10)) + string(rune('0'+value%10))
}

func TestTagMergeOnWrite(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	first := createItem(t, env, ItemInput{
		Name: "Milk", Tags: []string{"Dairy", "Fridge"},
	})

	var dairyID string
	if err := env.db.Reader().QueryRowContext(context.Background(),
		"SELECT id FROM tags WHERE name = ?", "dairy").Scan(&dairyID); err != nil {
		t.Fatalf("read dairy tag: %v", err)
	}

	updated, err := env.service.UpdateItem(context.Background(), first.ID, ItemPatch{
		Tags: &[]string{"dairy", "Snacks"},
	})
	if err != nil {
		t.Fatalf("UpdateItem: %v", err)
	}
	if got := strings.Join(updated.Tags, ","); got != "Dairy,Snacks" {
		t.Errorf("tags = %q, want the existing Dairy spelling and Snacks", got)
	}

	var dairyCount int
	if err := env.db.Reader().QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM tags WHERE LOWER(name) = 'dairy'").Scan(&dairyCount); err != nil {
		t.Fatalf("count dairy tags: %v", err)
	}
	if dairyCount != 1 {
		t.Errorf("dairy tag rows = %d, want 1", dairyCount)
	}

	second := createItem(t, env, ItemInput{Name: "Butter", Tags: []string{"DAIRY"}})
	var secondDairyID string
	if err := env.db.Reader().QueryRowContext(context.Background(),
		"SELECT tag_id FROM item_tags WHERE item_id = ?", second.ID).Scan(&secondDairyID); err != nil {
		t.Fatalf("read second item tag: %v", err)
	}
	if secondDairyID != dairyID {
		t.Errorf("second item reused tag %q, want %q", secondDairyID, dairyID)
	}

	tags, err := env.service.Tags(context.Background())
	if err != nil {
		t.Fatalf("Tags: %v", err)
	}
	if len(tags) != 2 {
		t.Fatalf("tags = %+v, want Dairy and Snacks", tags)
	}
	if tags[0].Name != "Dairy" || tags[0].ItemCount != 2 {
		t.Errorf("first tag = %+v, want Dairy with two items", tags[0])
	}

	if _, err := env.service.UpdateItem(context.Background(), first.ID, ItemPatch{
		Tags: &[]string{},
	}); err != nil {
		t.Fatalf("clear first tags: %v", err)
	}
	if _, err := env.service.UpdateItem(context.Background(), second.ID, ItemPatch{
		Tags: &[]string{},
	}); err != nil {
		t.Fatalf("clear second tags: %v", err)
	}

	tags, err = env.service.Tags(context.Background())
	if err != nil {
		t.Fatalf("Tags after clearing: %v", err)
	}
	if len(tags) != 0 {
		t.Errorf("tags after clearing = %+v, want none", tags)
	}
}

func TestDeleteItemCascadesBatchesAndTags(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	item := createItem(t, env, ItemInput{Name: "Milk", Tags: []string{"dairy"}})

	const locationID = "0190a1b2-0000-7000-8000-000000000010"
	env.addLocation(t, locationID)
	env.addBatch(t, "batch-1", item.ID, locationID, "2026-02-01", 2)

	if err := env.service.DeleteItem(context.Background(), item.ID); err != nil {
		t.Fatalf("DeleteItem: %v", err)
	}
	if _, err := env.service.Get(context.Background(), item.ID); !errors.Is(err, ErrItemNotFound) {
		t.Errorf("Get after delete error = %v, want ErrItemNotFound", err)
	}

	for _, table := range []string{"batches", "item_tags", "tags"} {
		var count int
		if err := env.db.Reader().QueryRowContext(context.Background(),
			"SELECT COUNT(*) FROM "+table).Scan(&count); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		if count != 0 {
			t.Errorf("%s rows = %d, want 0 after delete", table, count)
		}
	}
}

func TestUpdateValidationLeavesTheItemAlone(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	item := createItem(t, env, ItemInput{Name: "Milk"})

	empty := " "
	_, err := env.service.UpdateItem(context.Background(), item.ID, ItemPatch{Name: &empty})
	var fieldErr *FieldError
	if !errors.As(err, &fieldErr) || fieldErr.Field != "name" || fieldErr.Rule != "required" {
		t.Fatalf("error = %v, want name:required", err)
	}

	got, err := env.service.Get(context.Background(), item.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != "Milk" {
		t.Errorf("name = %q, want Milk after a rejected update", got.Name)
	}
}

func TestUpdateUnknownItem(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	if _, err := env.service.UpdateItem(context.Background(), "missing", ItemPatch{}); !errors.Is(err, ErrItemNotFound) {
		t.Errorf("UpdateItem error = %v, want ErrItemNotFound", err)
	}
	if err := env.service.DeleteItem(context.Background(), "missing"); !errors.Is(err, ErrItemNotFound) {
		t.Errorf("DeleteItem error = %v, want ErrItemNotFound", err)
	}
}

func TestCreateItemWithFirstBatchIsOneWrite(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	env.addLocation(t, "loc-fridge")

	created, isNew, err := env.service.CreateItem(context.Background(), ItemInput{
		Name:  "Milk",
		Batch: &BatchInput{LocationID: "loc-fridge", ExpiresAt: "2026-02-01", Quantity: 2},
	})
	if err != nil {
		t.Fatalf("CreateItem: %v", err)
	}
	if !isNew {
		t.Error("isNew = false, want a first create")
	}
	if created.Quantity != 2 || created.BatchCount != 1 || created.EarliestExpiration != "2026-02-01" {
		t.Errorf("item = %+v, want quantity 2, one batch expiring 2026-02-01", created)
	}
	if len(created.Batches) != 1 || created.Batches[0].LocationName != "Fridge" {
		t.Fatalf("batches = %+v, want the first batch at Fridge", created.Batches)
	}
}

func TestCreateItemRejectsABadFirstBatchWithoutWritingTheItem(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	env.addLocation(t, "loc-fridge")

	cases := []struct {
		name  string
		batch BatchInput
		field string
		rule  string
	}{
		{"missing location", BatchInput{LocationID: "loc-missing", ExpiresAt: "2026-02-01", Quantity: 1}, "location_id", "exists"},
		{"missing expiry", BatchInput{LocationID: "loc-fridge", Quantity: 1}, "expires_at", "required"},
		{"bad expiry", BatchInput{LocationID: "loc-fridge", ExpiresAt: "02/01/2026", Quantity: 1}, "expires_at", "date"},
		{"zero quantity", BatchInput{LocationID: "loc-fridge", ExpiresAt: "2026-02-01", Quantity: 0}, "quantity", "min"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			batch := tc.batch
			var fieldErr *FieldError
			_, _, err := env.service.CreateItem(context.Background(), ItemInput{Name: "Milk", Batch: &batch})
			if !errors.As(err, &fieldErr) {
				t.Fatalf("CreateItem error = %v, want a FieldError", err)
			}
			if fieldErr.Field != tc.field || fieldErr.Rule != tc.rule {
				t.Errorf("field error = %+v, want %s:%s", fieldErr, tc.field, tc.rule)
			}
		})
	}

	var count int
	if err := env.db.Reader().QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM items").Scan(&count); err != nil {
		t.Fatalf("count items: %v", err)
	}
	if count != 0 {
		t.Errorf("items = %d, want 0 after a refused create", count)
	}
}

func TestCreateItemWithARepeatedClientIDWritesNothing(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	env.addLocation(t, "loc-fridge")

	clientID := ids.New()
	first, isNew, err := env.service.CreateItem(context.Background(), ItemInput{
		ID:    clientID,
		Name:  "Milk",
		Batch: &BatchInput{LocationID: "loc-fridge", ExpiresAt: "2026-02-01", Quantity: 2},
	})
	if err != nil {
		t.Fatalf("first CreateItem: %v", err)
	}
	if !isNew || first.ID != clientID {
		t.Fatalf("first create = %+v new=%t, want id %s and new", first, isNew, clientID)
	}

	retried, isNew, err := env.service.CreateItem(context.Background(), ItemInput{
		ID:   clientID,
		Name: "Two litres",
	})
	if err != nil {
		t.Fatalf("retried CreateItem: %v", err)
	}
	if isNew {
		t.Error("retried create reported a new item")
	}
	if retried.ID != clientID || retried.Name != "Milk" {
		t.Errorf("retried item = %+v, want the original Milk", retried)
	}
	if retried.Quantity != 2 || len(retried.Batches) != 1 {
		t.Errorf("retried item lost its batch: %+v", retried)
	}

	var count int
	if err := env.db.Reader().QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM items").Scan(&count); err != nil {
		t.Fatalf("count items: %v", err)
	}
	if count != 1 {
		t.Errorf("items = %d, want 1 after a retry", count)
	}
}

func TestCreateItemRejectsAnIDThatIsNotUUIDv7(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)

	var fieldErr *FieldError
	_, _, err := env.service.CreateItem(context.Background(), ItemInput{
		ID:   "not-a-uuid",
		Name: "Milk",
	})
	if !errors.As(err, &fieldErr) {
		t.Fatalf("CreateItem error = %v, want a FieldError", err)
	}
	if fieldErr.Field != "id" || fieldErr.Rule != "format" {
		t.Errorf("field error = %+v, want id:format", fieldErr)
	}
}

func TestCreateItemWithAnExistingIDAnswersTheOriginalEvenWhenTheRetryBodyIsInvalid(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	env.addLocation(t, "loc-fridge")

	clientID := ids.New()
	original, _, err := env.service.CreateItem(context.Background(), ItemInput{
		ID:    clientID,
		Name:  "Milk",
		Batch: &BatchInput{LocationID: "loc-fridge", ExpiresAt: "2026-02-01", Quantity: 2},
	})
	if err != nil {
		t.Fatalf("first CreateItem: %v", err)
	}

	missing := BatchInput{LocationID: "loc-gone", ExpiresAt: "2026-02-01", Quantity: 1}
	retried, isNew, err := env.service.CreateItem(context.Background(), ItemInput{
		ID:    clientID,
		Name:  "",
		Batch: &missing,
	})
	if err != nil {
		t.Fatalf("retried CreateItem with an invalid body: %v", err)
	}
	if isNew || retried.ID != original.ID || retried.Name != "Milk" {
		t.Errorf("retried item = %+v new=%t, want the original Milk", retried, isNew)
	}
}
