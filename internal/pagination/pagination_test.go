package pagination_test

import (
	"encoding/base64"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/marcelorodrigo/freshguard/internal/pagination"
)

// sortable is the collection the tests page through: a text key, a numeric key
// that may tie, and an id.
func sortable() pagination.Sortable {
	return pagination.Sortable{
		Fields: []pagination.Field{
			{Name: "name", Expr: "i.name"},
			{Name: "rank", Expr: "i.rank", Integer: true},
			{Name: "expires", Expr: "i.expires", Nullable: true},
		},
		Default: "+name",
		ID:      pagination.Field{Name: "id", Expr: "i.id"},
	}
}

func TestParse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		query pagination.Query
		limit int
		sort  string
	}{
		{name: "empty query takes the defaults", query: pagination.Query{}, limit: 10, sort: "name"},
		{name: "limit is read", query: pagination.Query{Limit: "25"}, limit: 25, sort: "name"},
		{name: "limit is capped", query: pagination.Query{Limit: "500"}, limit: 100, sort: "name"},
		{name: "a leading plus is accepted", query: pagination.Query{Sort: "+rank"}, limit: 10, sort: "rank"},
		{name: "a minus descends", query: pagination.Query{Sort: "-rank"}, limit: 10, sort: "-rank"},
		{
			name:  "a comma list keeps its order",
			query: pagination.Query{Sort: "-rank,+name"},
			limit: 10,
			sort:  "-rank,name",
		},
		{
			name:  "a repeated field orders nothing new",
			query: pagination.Query{Sort: "name,-name,name"},
			limit: 10,
			sort:  "name",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			request, err := test.query.Parse(sortable())
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if request.Limit != test.limit {
				t.Errorf("limit = %d, want %d", request.Limit, test.limit)
			}
			if got := pagination.Format(request.Sort); got != test.sort {
				t.Errorf("sort = %q, want %q", got, test.sort)
			}
		})
	}
}

// dirParam is the parameter ?sort= replaced, which a request may still carry.
func dirParam(value string) *string { return &value }

func TestParseRejectsAnUnusableQuery(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		query pagination.Query
		field string
	}{
		{name: "dir is gone", query: pagination.Query{Dir: dirParam("desc")}, field: "sort"},
		{name: "an empty dir names no direction either", query: pagination.Query{Dir: dirParam("")}, field: "sort"},
		{name: "limit is not a number", query: pagination.Query{Limit: "ten"}, field: "limit"},
		{name: "limit is not positive", query: pagination.Query{Limit: "0"}, field: "limit"},
		{name: "sort names an unknown field", query: pagination.Query{Sort: "colour"}, field: "sort"},
		{name: "a key carries one prefix", query: pagination.Query{Sort: "--name"}, field: "sort"},
		{name: "sort names an empty field", query: pagination.Query{Sort: "name,"}, field: "sort"},
		{name: "cursor is not base64", query: pagination.Query{Cursor: "%%%"}, field: "cursor"},
		{
			name:  "a search term longer than any field it matches",
			query: pagination.Query{Q: strings.Repeat("a", pagination.MaxFilterLength+1)},
			field: "q",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := test.query.Parse(sortable())

			var invalid *pagination.InvalidError
			if !errors.As(err, &invalid) {
				t.Fatalf("err = %v, want an InvalidError", err)
			}
			if invalid.Field != test.field {
				t.Errorf("field = %q, want %q", invalid.Field, test.field)
			}
			if invalid.Rule() != "invalid" {
				t.Errorf("rule = %q, want invalid", invalid.Rule())
			}
		})
	}
}

func TestCursorRoundTrip(t *testing.T) {
	t.Parallel()

	cursor := pagination.Cursor{
		Sort:     mustSort(t, sortable(), "-rank,name,expires"),
		Backward: true,
		Values: []pagination.Value{
			pagination.Number(4),
			pagination.Text("Milk"),
			pagination.Null(),
			pagination.Text("0190a1b2-0000-7000-8000-000000000001"),
		},
	}

	decoded, err := pagination.Decode(cursor.Encode(), sortable())
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}

	if got := pagination.Format(decoded.Sort); got != "-rank,name,expires" {
		t.Errorf("sort = %q, want -rank,name,expires", got)
	}
	if !decoded.Backward {
		t.Error("backward = false, want true")
	}
	if len(decoded.Values) != len(cursor.Values) {
		t.Fatalf("values = %d, want %d", len(decoded.Values), len(cursor.Values))
	}
	if decoded.Values[0].Int != 4 || decoded.Values[1].Text == nil || *decoded.Values[1].Text != "Milk" {
		t.Errorf("values = %+v, want the encoded ones", decoded.Values)
	}
	if decoded.Values[2].Text != nil {
		t.Errorf("value 3 = %q, want NULL", *decoded.Values[2].Text)
	}
}

// TestCursorAtTheAcceptedBoundStaysDecodable proves the emitted token of the
// largest accepted request is inside the length Decode enforces: otherwise the
// API would refuse the next link of a page it had just answered.
func TestCursorAtTheAcceptedBoundStaysDecodable(t *testing.T) {
	t.Parallel()

	id := pagination.Text("0190a1b2-0000-7000-8000-000000000001")
	tests := []struct {
		name   string
		filter string
		tag    string
	}{
		{name: "a search term at the bound", filter: strings.Repeat("d", pagination.MaxFilterLength), tag: strings.Repeat("t", 255)},
		{name: "a term JSON escapes six bytes per rune", filter: strings.Repeat("\x01", pagination.MaxFilterLength), tag: strings.Repeat("\x01", 255)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			cursor := pagination.Cursor{
				Sort:    mustSort(t, sortable(), "name"),
				Values:  []pagination.Value{pagination.Text(strings.Repeat("n", 255)), id},
				Filter:  test.filter,
				Filters: map[string]string{"tag": test.tag},
			}

			if _, err := pagination.Decode(cursor.Encode(), sortable()); err != nil {
				t.Fatalf("the largest accepted cursor does not decode: %v", err)
			}
		})
	}
}

func TestDecodeRejectsAMalformedCursor(t *testing.T) {
	t.Parallel()

	valid := pagination.Cursor{
		Sort:   mustSort(t, sortable(), "rank"),
		Values: []pagination.Value{pagination.Number(2), pagination.Text("id-1")},
	}.Encode()

	tests := []struct {
		name   string
		cursor string
	}{
		{name: "not base64", cursor: "***"},
		{name: "not json", cursor: base64.RawURLEncoding.EncodeToString([]byte("nope"))},
		{
			name:   "unknown sort field",
			cursor: token(t, `{"sort":["colour"],"backward":false,"values":[1,"id-1"]}`),
		},
		{name: "no sort", cursor: token(t, `{"sort":[],"backward":false,"values":["id-1"]}`)},
		{
			name:   "a value short",
			cursor: token(t, `{"sort":["rank"],"backward":false,"values":[1]}`),
		},
		{
			name:   "a value too many",
			cursor: token(t, `{"sort":["rank"],"backward":false,"values":[1,"id-1","extra"]}`),
		},
		{
			name:   "a number where the field is text",
			cursor: token(t, `{"sort":["name"],"backward":false,"values":[7,"id-1"]}`),
		},
		{
			name:   "text where the field is a number",
			cursor: token(t, `{"sort":["rank"],"backward":false,"values":["seven","id-1"]}`),
		},
		{
			name:   "no id",
			cursor: token(t, `{"sort":["name"],"backward":false,"values":["Milk",null]}`),
		},
		{
			name:   "a second value after the object",
			cursor: token(t, `{"sort":["name"],"backward":false,"values":["Milk","id-1"]}{}`),
		},
		{
			name:   "a NULL for a field a row always has",
			cursor: token(t, `{"sort":["name"],"backward":false,"values":[null,"id-1"]}`),
		},
		{name: "too long", cursor: strings.Repeat("A", 20000)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := pagination.Decode(test.cursor, sortable())

			var invalid *pagination.InvalidError
			if !errors.As(err, &invalid) || invalid.Field != "cursor" {
				t.Fatalf("err = %v, want an InvalidError for cursor", err)
			}
		})
	}

	if _, err := pagination.Decode(valid, sortable()); err != nil {
		t.Fatalf("the valid cursor of this test does not decode: %v", err)
	}
}

func TestParseResumesOnlyItsOwnFilter(t *testing.T) {
	t.Parallel()

	cursor := pagination.Cursor{
		Sort:   mustSort(t, sortable(), "name"),
		Values: []pagination.Value{pagination.Text("Milk"), pagination.Text("id-1")},
		Filter: "milk",
	}.Encode()

	resumed, err := pagination.Query{Q: " milk ", Cursor: cursor}.Parse(sortable())
	if err != nil || resumed.Filter != "milk" {
		t.Errorf("the cursor's own filter was refused: %v", err)
	}

	// A cursor alone carries the filter it was built for.
	alone, err := pagination.Query{Cursor: cursor}.Parse(sortable())
	if err != nil || alone.Filter != "milk" {
		t.Errorf("a request with only the cursor resumed %q, %v", alone.Filter, err)
	}

	_, err = (pagination.Query{Q: "bread", Cursor: cursor}).Parse(sortable())

	var invalid *pagination.InvalidError
	if !errors.As(err, &invalid) || invalid.Field != "cursor" {
		t.Fatalf("err = %v, want an InvalidError for cursor", err)
	}
}

// filterCase is one request resuming a cursor, and what it should resolve to.
type filterCase struct {
	name     string
	query    pagination.Query
	wantQ    string
	wantLoc  string
	wantTag  string
	wantFail bool
}

// TestParseCarriesTheExactFilters is the filter slot of the cursor: the values
// beside ?q= travel with the page, so a cursor cannot resume a collection it
// was not built for.
func TestParseCarriesTheExactFilters(t *testing.T) {
	t.Parallel()

	cursor := pagination.Cursor{
		Sort:    mustSort(t, sortable(), "name"),
		Values:  []pagination.Value{pagination.Text("Milk"), pagination.Text("id-1")},
		Filter:  "milk",
		Filters: map[string]string{"location": "loc-fridge", "tag": "dairy"},
	}.Encode()
	plain := pagination.Cursor{
		Sort:   mustSort(t, sortable(), "name"),
		Values: []pagination.Value{pagination.Text("Milk"), pagination.Text("id-1")},
	}.Encode()

	tests := []filterCase{
		{
			name:    "a request names its own filters",
			query:   pagination.Query{Filters: map[string]string{"location": "loc-fridge"}},
			wantLoc: "loc-fridge",
		},
		{
			name:    "a cursor alone carries the filters it was built for",
			query:   pagination.Query{Cursor: cursor},
			wantQ:   "milk",
			wantLoc: "loc-fridge",
			wantTag: "dairy",
		},
		{
			name:    "the filters and the search resume together",
			query:   pagination.Query{Q: "milk", Filters: map[string]string{"location": "loc-fridge", "tag": "dairy"}, Cursor: cursor},
			wantQ:   "milk",
			wantLoc: "loc-fridge",
			wantTag: "dairy",
		},
		{name: "another tag is another collection", query: pagination.Query{Filters: map[string]string{"tag": "bread"}, Cursor: cursor}, wantFail: true},
		{name: "a filter the cursor did not carry", query: pagination.Query{Filters: map[string]string{"location": "loc-fridge"}, Cursor: plain}, wantFail: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			checkFilterRequest(t, test)
		})
	}
}

// checkFilterRequest parses one case and compares the collection it resumed.
func checkFilterRequest(t *testing.T, test filterCase) {
	t.Helper()

	request, err := test.query.Parse(sortable())

	var invalid *pagination.InvalidError
	if test.wantFail {
		if !errors.As(err, &invalid) || invalid.Field != "cursor" {
			t.Fatalf("err = %v, want an InvalidError for cursor", err)
		}
		return
	}
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if request.Filter != test.wantQ {
		t.Errorf("q = %q, want %q", request.Filter, test.wantQ)
	}
	if got := request.Filters["location"]; got != test.wantLoc {
		t.Errorf("location = %q, want %q", got, test.wantLoc)
	}
	if got := request.Filters["tag"]; got != test.wantTag {
		t.Errorf("tag = %q, want %q", got, test.wantTag)
	}
}

// TestCursorCarriesTheFiltersItWasBuiltFor proves the token itself keeps the
// slot, not only the request that built it.
func TestCursorCarriesTheFiltersItWasBuiltFor(t *testing.T) {
	t.Parallel()

	encoded := pagination.Cursor{
		Sort:    mustSort(t, sortable(), "name"),
		Values:  []pagination.Value{pagination.Text("Milk"), pagination.Text("id-1")},
		Filters: map[string]string{"location": "loc-fridge"},
	}.Encode()

	decoded, err := pagination.Decode(encoded, sortable())
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if got := decoded.Filters["location"]; got != "loc-fridge" {
		t.Errorf("filters = %v, want the location it was built for", got)
	}
}

func TestParseResumesWithTheCursorsSort(t *testing.T) {
	t.Parallel()

	cursor := pagination.Cursor{
		Sort:   mustSort(t, sortable(), "-rank"),
		Values: []pagination.Value{pagination.Number(2), pagination.Text("id-1")},
	}.Encode()

	resumed, err := pagination.Query{Cursor: cursor}.Parse(sortable())
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := pagination.Format(resumed.Sort); got != "-rank" {
		t.Errorf("sort = %q, want the cursor's -rank", got)
	}

	if _, err := (pagination.Query{Cursor: cursor, Sort: "+name"}).Parse(sortable()); err == nil {
		t.Error("a cursor built for another order resumed the request")
	}

	if _, err := (pagination.Query{Cursor: cursor, Sort: "-rank"}).Parse(sortable()); err != nil {
		t.Errorf("a matching sort was refused: %v", err)
	}
}

func TestOrder(t *testing.T) {
	t.Parallel()

	spec := mustSort(t, sortable(), "-rank,name")

	tests := []struct {
		name     string
		backward bool
		want     string
	}{
		{
			name: "forward follows the sort",
			want: "i.rank DESC, i.name ASC, i.id ASC",
		},
		{
			name:     "backward is its exact reverse",
			backward: true,
			want:     "i.rank ASC, i.name DESC, i.id DESC",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := pagination.Order(spec, sortable().ID, test.backward); got != test.want {
				t.Errorf("Order = %q, want %q", got, test.want)
			}
		})
	}
}

func TestWhere(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		sort string
		// cursor builds the boundary from the sort's own key values.
		values   []pagination.Value
		backward bool
		want     string
		args     []any
	}{
		{
			name: "the first page needs no predicate",
		},
		{
			name:   "ascending text",
			sort:   "name",
			values: []pagination.Value{pagination.Text("Milk"), pagination.Text("id-1")},
			want: "((i.name IS NOT NULL AND i.name > ?) OR " +
				"(i.name IS ? AND (i.id IS NOT NULL AND i.id > ?)))",
			args: []any{"Milk", "Milk", "id-1"},
		},
		{
			name:     "backward flips every comparison",
			sort:     "name",
			values:   []pagination.Value{pagination.Text("Milk"), pagination.Text("id-1")},
			backward: true,
			want: "((i.name IS NULL OR i.name < ?) OR " +
				"(i.name IS ? AND (i.id IS NULL OR i.id < ?)))",
			args: []any{"Milk", "Milk", "id-1"},
		},
		{
			name:   "a number binds as a number",
			sort:   "-rank",
			values: []pagination.Value{pagination.Number(4), pagination.Text("id-1")},
			want: "((i.rank IS NULL OR i.rank < ?) OR " +
				"(i.rank IS ? AND (i.id IS NOT NULL AND i.id > ?)))",
			args: []any{int64(4), int64(4), "id-1"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			checkWhere(t, test.want, test.args, test.sort, test.values, test.backward)
		})
	}
}

// checkWhere renders one keyset predicate and compares it with the expectation.
func checkWhere(t *testing.T, want string, wantArgs []any, sort string, values []pagination.Value, backward bool) {
	t.Helper()

	var cursor *pagination.Cursor
	if want != "" {
		cursor = &pagination.Cursor{
			Sort:     mustSort(t, sortable(), sort),
			Backward: backward,
			Values:   values,
		}
	}

	where, args := pagination.Where(cursor, sortable().ID)
	if where != want {
		t.Errorf("Where = %q, want %q", where, want)
	}
	if !slices.Equal(args, wantArgs) {
		t.Errorf("args = %v, want %v", args, wantArgs)
	}
}

// spanCase is one page read: what the query returned and the cursors the page
// should carry.
type spanCase struct {
	name  string
	span  pagination.Span
	self  string
	first []pagination.Value
	last  []pagination.Value
	final []pagination.Value
	// want* are the cursors the page should carry, as value/id; "=self" is the
	// page's own cursor echoed back.
	wantPrev string
	wantNext string
	wantLast string
}

func TestSpanPage(t *testing.T) {
	t.Parallel()

	spec := mustSort(t, sortable(), "name")
	first := []pagination.Value{pagination.Text("A"), pagination.Text("id-1")}
	last := []pagination.Value{pagination.Text("J"), pagination.Text("id-10")}
	final := []pagination.Value{pagination.Text("T"), pagination.Text("id-20")}

	tests := []spanCase{
		{
			name:     "a first page with more after it",
			span:     pagination.Span{Limit: 10, Rows: 11},
			first:    first,
			last:     last,
			final:    final,
			wantNext: "J/id-10",
			// The final page is read from the other end.
			wantLast: "T/id-20",
		},
		{
			name:     "a resumed page with more after it",
			span:     pagination.Span{Limit: 10, Rows: 11, Resumed: true},
			self:     "the-request-cursor",
			first:    first,
			last:     last,
			final:    final,
			wantPrev: "A/id-1<",
			wantNext: "J/id-10",
			wantLast: "T/id-20",
		},
		{
			name:  "a single page is its own last page",
			span:  pagination.Span{Limit: 10, Rows: 3},
			first: first,
			last:  last,
		},
		{
			name:     "the final page points back and nowhere forward",
			span:     pagination.Span{Limit: 10, Rows: 4, Resumed: true},
			self:     "A/id-1",
			first:    first,
			last:     last,
			wantPrev: "A/id-1<",
			// It is final, so last is this very page.
			wantLast: "=self",
		},
		{
			name:     "pages read backwards",
			span:     pagination.Span{Limit: 10, Rows: 11, Resumed: true, Backward: true},
			self:     "the-request-cursor",
			first:    first,
			last:     last,
			final:    final,
			wantPrev: "A/id-1<",
			// The cursor's row is always the one after this page.
			wantNext: "J/id-10",
			wantLast: "T/id-20",
		},
		{
			name:  "a backwards read that reached the first page",
			span:  pagination.Span{Limit: 10, Rows: 4, Resumed: true, Backward: true},
			self:  "the-request-cursor",
			first: first,
			last:  last,
			// A backwards read knows nothing about what follows, so the tail is
			// read: the collection continues past this page.
			final:    final,
			wantNext: "J/id-10",
			wantLast: "T/id-20",
		},
		{
			name: "a backwards read of a collection that fits in one page",
			span: pagination.Span{Limit: 10, Rows: 4, Resumed: true, Backward: true},
			self: "the-request-cursor",
			// No tail boundary: the collection has one page, so `last` is the
			// first page, which is the URL without a cursor.
			first:    first,
			last:     last,
			wantNext: "J/id-10",
		},
		{
			name: "an empty page has no neighbouring page",
			span: pagination.Span{Limit: 10},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			checkSpanPage(t, test, spec)
		})
	}
}

// checkSpanPage renders one page's metadata and compares every link with what
// the case expects.
func checkSpanPage(t *testing.T, test spanCase, spec []pagination.Key) {
	t.Helper()

	request := pagination.Request{Sort: spec}
	if test.self != "" {
		request.Cursor = &pagination.Cursor{Sort: spec, Values: test.first}
	}

	page := test.span.Page(request, test.first, test.last, test.final)

	if page.Limit != test.span.Limit {
		t.Errorf("limit = %d, want %d", page.Limit, test.span.Limit)
	}
	if page.Self != request.Self() {
		t.Errorf("self = %q, want the request's own cursor %q", page.Self, request.Self())
	}

	check(t, "prev", page.Prev, test.wantPrev)
	check(t, "next", page.Next, test.wantNext)

	if test.wantLast != "=self" {
		check(t, "last", page.Last, test.wantLast)
		return
	}
	if page.Last != page.Self {
		t.Errorf("last = %q, want the page's own cursor %q", page.Last, page.Self)
	}
}

func TestCut(t *testing.T) {
	t.Parallel()

	rows := []int{5, 4, 3, 2}

	backward := pagination.Cut(rows, pagination.Span{Limit: 3, Rows: 4, Backward: true})
	if len(backward) != 3 || backward[0] != 3 || backward[2] != 5 {
		t.Errorf("Cut backwards = %v, want the page in sort order [3 4 5]", backward)
	}

	forward := pagination.Cut([]int{1, 2, 3, 4}, pagination.Span{Limit: 3, Rows: 4})
	if len(forward) != 3 || forward[0] != 1 || forward[2] != 3 {
		t.Errorf("Cut forwards = %v, want [1 2 3]", forward)
	}
}

// check compares one rendered cursor with the expectation, decoding it so the
// assertion is about the boundary rather than about a token's spelling.
func check(t *testing.T, name, encoded, want string) {
	t.Helper()

	if want == "" {
		if encoded != "" {
			t.Errorf("%s = %q, want no page", name, encoded)
		}
		return
	}
	if encoded == "" {
		t.Errorf("%s is absent, want %q", name, want)
		return
	}

	cursor, err := pagination.Decode(encoded, sortable())
	if err != nil {
		t.Fatalf("decode %s: %v", name, err)
	}

	backward := ""
	if cursor.Backward {
		backward = "<"
	}
	if got := *cursor.Values[0].Text + "/" + *cursor.Values[1].Text + backward; got != want {
		t.Errorf("%s = %q, want %q", name, got, want)
	}
}

// mustSort parses a sort the collection accepts, failing the test otherwise.
func mustSort(t *testing.T, sortable pagination.Sortable, raw string) []pagination.Key {
	t.Helper()

	request, err := pagination.Query{Sort: raw}.Parse(sortable)
	if err != nil {
		t.Fatalf("parse sort %q: %v", raw, err)
	}

	return request.Sort
}

// token encodes a raw cursor body, so a test can write a shape Encode would
// never produce.
func token(t *testing.T, body string) string {
	t.Helper()

	return base64.RawURLEncoding.EncodeToString([]byte(body))
}
