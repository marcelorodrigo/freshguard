// Package pagination implements the keyset paging the API's collections share:
// the limit and sort query parameters, the opaque cursor, and the SQL that
// resumes a page after one.
//
// A page is a window on an ordered collection, not an offset into it, so a row
// inserted or deleted between two requests neither duplicates nor skips a
// neighbour. Every order ends with the row's id, which makes it total: two rows
// that share a sort key still have one fixed place each.
//
// The package holds no state and knows no domain. A collection lends it the
// fields it can be sorted by, with the SQL expression each one orders by, and
// gets back the predicate and the ORDER BY text a page query needs.
package pagination

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	// DefaultLimit is the page size a request that names none gets.
	DefaultLimit = 10
	// MaxLimit caps a caller that asks for everything.
	MaxLimit = 100
	// MaxFilterLength bounds ?q=. The longest field a term can match is a
	// 1000-rune description, and a cursor carries the term, so a longer term
	// cannot name a row this API stores.
	MaxFilterLength = 1000
	// maxCursorLength bounds the token the API is willing to decode. It is the
	// base64 of the largest cursor an accepted request can build: the search
	// term, a tag name and a sort-key name at their longest, JSON-escaped at six
	// bytes per rune, plus the sort keys and the row's id. A smaller bound would
	// refuse the next link of a page this API had just answered.
	maxCursorLength = 16384
	// ruleInvalid is the rule token a collection answers for an unusable query
	// parameter (docs/adr/0001).
	ruleInvalid = "invalid"
)

// Field is one field a collection can be sorted by.
type Field struct {
	// Name is the public name, as ?sort= spells it.
	Name string
	// Expr is the SQL expression the field orders by. It may be an aggregate,
	// in which case the predicate lands in a grouped query's HAVING clause.
	Expr string
	// Integer marks a numeric field, whose cursor value compares as a number
	// rather than as text.
	Integer bool
	// Nullable marks a field a row may not have, such as an aggregate over no
	// rows. Its absent values sort last in both directions, so the pages hold
	// them at the end whichever way the client reads.
	Nullable bool
}

// Sortable is a collection's sort surface.
type Sortable struct {
	// Fields are the names ?sort= accepts.
	Fields []Field
	// Default is the sort applied when a request names none, spelled the way
	// ?sort= spells it: "+name".
	Default string
	// ID identifies one row and breaks every tie. It is never a public field:
	// a caller cannot sort by it, so the cursor's last value is always its own.
	ID Field
}

// Key is one field with the direction it is ordered in.
type Key struct {
	Field Field
	Desc  bool
}

// String renders the key as ?sort= spells it: a "-" prefix for a descending
// field, nothing for an ascending one.
func (k Key) String() string {
	if k.Desc {
		return "-" + k.Field.Name
	}
	return k.Field.Name
}

// Format renders a whole sort as one ?sort= value.
func Format(keys []Key) string {
	rendered := make([]string, len(keys))
	for i, key := range keys {
		rendered[i] = key.String()
	}
	return strings.Join(rendered, ",")
}

// Value is one key of a cursor boundary: the value a sort field held on the row
// the cursor points at. IsInt selects the numeric member; otherwise Text holds
// the value, and a nil Text is SQL NULL.
type Value struct {
	IsInt bool
	Int   int64
	Text  *string
}

// Text returns the value of a text field.
func Text(value string) Value { return Value{Text: &value} }

// Null returns the absent value of a text field, such as an item with no batch
// and therefore no earliest expiration.
func Null() Value { return Value{} }

// Number returns the value of a numeric field.
func Number(value int64) Value { return Value{IsInt: true, Int: value} }

// Bool returns the value of a stored flag, which SQL holds as an integer.
func Bool(value bool) Value { return Number(boolCount(value)) }

// bind returns the Go value the comparison binds, nil for SQL NULL.
func (v Value) bind() any {
	switch {
	case v.IsInt:
		return v.Int
	case v.Text == nil:
		return nil
	default:
		return *v.Text
	}
}

// wire renders the value for the cursor's JSON. A nil text marshals as null.
func (v Value) wire() any {
	switch {
	case v.IsInt:
		return v.Int
	case v.Text == nil:
		return nil
	default:
		return *v.Text
	}
}

// InvalidError names the query parameter a collection could not use. The API
// answers it with a 422 /problems/invalid-input whose violation carries the
// rule token "invalid" for that field.
type InvalidError struct {
	Field string
}

func (e *InvalidError) Error() string {
	return "pagination: invalid " + e.Field
}

// Rule is the rule token the violation carries.
func (e *InvalidError) Rule() string { return ruleInvalid }

// Query is the raw collection query a handler read from the URL. Every member
// is the string the request carried, because a value the collection cannot use
// is a 422 rather than a default.
type Query struct {
	Q      string
	Sort   string
	Limit  string
	Cursor string
	// Filters are the exact filters the collection names beside the search
	// term, keyed by the query parameter that spells them. A collection reads
	// only the keys it declares; the rest travel with the cursor untouched.
	Filters map[string]string
	// Dir is the parameter ?sort= replaced, nil when the request carried none.
	// It is refused rather than ignored — even with an empty value — so a
	// client written against the old collection shape fails loudly.
	Dir *string
}

// Request is a validated collection query.
type Request struct {
	// Sort is the order the request resolved to, without the id tie-breaker.
	Sort []Key
	// Limit is the page size, already capped at MaxLimit.
	Limit int
	// Cursor is the boundary the request resumes from; nil on the first page.
	Cursor *Cursor
	// Filter is the ?q= the page answers, trimmed. A cursor carries it, so a
	// cursor cannot resume a collection it was not built for.
	Filter string
	// Filters are the exact filters the page answers, keyed by the query
	// parameter that spells them. They travel with the cursor beside the
	// search term, so a page resumes only the collection it was built for.
	Filters map[string]string
}

// Resumed reports whether the request carried a cursor.
func (r Request) Resumed() bool { return r.Cursor != nil }

// Backward reports whether the request reads the page before its cursor: the
// previous page, in the order the sort names.
func (r Request) Backward() bool { return r.Cursor != nil && r.Cursor.Backward }

// Self returns the cursor this request resumed from, as the page's own link
// carries it. It is empty on the first page, which is what makes that link the
// one without a cursor.
func (r Request) Self() string {
	if r.Cursor == nil {
		return ""
	}

	return r.Cursor.Encode()
}

// cursor renders a boundary of this request's collection: the sort, the filter
// and the direction travel with the values, so the token resumes this query and
// no other.
func (r Request) cursor(values []Value, backward bool) string {
	return Cursor{
		Sort:     r.Sort,
		Backward: backward,
		Values:   values,
		Filter:   r.Filter,
		Filters:  r.Filters,
	}.Encode()
}

// Parse validates a collection query against the fields the collection offers.
// An empty sort falls back to the collection's default, and a cursor carries
// the sort it was built for, so a request may omit ?sort= and still resume.
func (q Query) Parse(sortable Sortable) (Request, error) {
	if q.Dir != nil {
		return Request{}, &InvalidError{Field: "sort"}
	}

	limit, err := parseLimit(q.Limit)
	if err != nil {
		return Request{}, err
	}

	keys, err := sortable.keys(q.Sort)
	if err != nil {
		return Request{}, err
	}

	cursor, err := Decode(q.Cursor, sortable)
	if err != nil {
		return Request{}, err
	}

	filter, err := resolveFilter(strings.TrimSpace(q.Q), cursor)
	if err != nil {
		return Request{}, err
	}
	if utf8.RuneCountInString(filter) > MaxFilterLength {
		return Request{}, &InvalidError{Field: "q"}
	}

	filters, err := resolveFilters(q.Filters, cursor)
	if err != nil {
		return Request{}, err
	}

	if keys, err = resolveSort(keys, cursor, sortable); err != nil {
		return Request{}, err
	}

	return Request{Sort: keys, Limit: limit, Cursor: cursor, Filter: filter, Filters: filters}, nil
}

// resolveSort picks the order a request runs in: the one it asked for, the one
// its cursor was built for, or the collection's default.
func resolveSort(keys []Key, cursor *Cursor, sortable Sortable) ([]Key, error) {
	switch {
	case keys != nil && cursor == nil:
		return keys, nil
	case keys != nil && Format(keys) == Format(cursor.Sort):
		return keys, nil
	case keys != nil:
		// A cursor built for another order cannot resume this one: its values
		// mean nothing to a different comparison.
		return nil, &InvalidError{Field: "cursor"}
	case cursor != nil:
		return cursor.Sort, nil
	default:
		return sortable.keys(sortable.Default)
	}
}

// resolveFilter picks the ?q= the page answers: the one the request named, the
// one its cursor was built for, or none. A cursor that resumed a different
// filter would page a collection its boundary means nothing to.
func resolveFilter(filter string, cursor *Cursor) (string, error) {
	switch {
	case cursor == nil:
		return filter, nil
	case filter == "":
		return cursor.Filter, nil
	case filter != cursor.Filter:
		return "", &InvalidError{Field: "cursor"}
	default:
		return filter, nil
	}
}

// resolveFilters picks the exact filters the page answers: the ones the request
// named, the ones its cursor was built for, or none. A request that names any
// of them asks for a different collection, so its cursor is refused.
func resolveFilters(named map[string]string, cursor *Cursor) (map[string]string, error) {
	switch {
	case cursor == nil:
		return copyFilters(named), nil
	case len(named) == 0:
		return copyFilters(cursor.Filters), nil
	case !maps.Equal(named, cursor.Filters):
		return nil, &InvalidError{Field: "cursor"}
	default:
		return copyFilters(named), nil
	}
}

// copyFilters detaches a filter map from the caller's, so a page cannot be
// changed by whoever built the query it read.
func copyFilters(filters map[string]string) map[string]string {
	if len(filters) == 0 {
		return nil
	}

	return maps.Clone(filters)
}

// parseLimit reads ?limit=, defaulting and capping, and refuses a value that is
// not a page size at all.
func parseLimit(raw string) (int, error) {
	if strings.TrimSpace(raw) == "" {
		return DefaultLimit, nil
	}

	limit, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || limit < 1 {
		return 0, &InvalidError{Field: "limit"}
	}

	return min(limit, MaxLimit), nil
}

// keys parses a ?sort= value: a comma list of field names, each optionally
// prefixed with "+" or "-". It returns nil for an empty value, which is what a
// request that named no order asks for.
func (s Sortable) keys(raw string) ([]Key, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}

	names := strings.Split(raw, ",")
	keys := make([]Key, 0, len(names))
	seen := make(map[string]struct{}, len(names))

	for _, name := range names {
		name = strings.TrimSpace(name)
		// One prefix per key: "--name" names no field, so the lookup refuses it.
		descending := strings.HasPrefix(name, "-")
		field, ok := s.field(strings.TrimPrefix(strings.TrimPrefix(name, "+"), "-"))
		if !ok {
			return nil, &InvalidError{Field: "sort"}
		}

		// A repeated field orders nothing the first mention did not, and the
		// cursor it would build could outgrow the length Decode accepts.
		if _, repeated := seen[field.Name]; repeated {
			continue
		}
		seen[field.Name] = struct{}{}

		keys = append(keys, Key{Field: field, Desc: descending})
	}

	return keys, nil
}

// field resolves a public field name.
func (s Sortable) field(name string) (Field, bool) {
	for _, field := range s.Fields {
		if field.Name == name {
			return field, true
		}
	}
	return Field{}, false
}

// Cursor is a decoded page boundary: the query it was built for, the direction
// the caller travels, and the sort-key values of the row it points at.
//
// Values holds one value per key of Sort and then the row's id, so the boundary
// is a total order: a cursor whose row has been deleted still resumes exactly
// where that row was.
type Cursor struct {
	Sort     []Key
	Backward bool
	Values   []Value
	// Filter is the ?q= the cursor was built for.
	Filter string
	// Filters are the exact filters the cursor was built for, keyed by the
	// query parameter that spells them.
	Filters map[string]string
}

// cursorWire is the cursor as the token carries it.
type cursorWire struct {
	Sort     []string          `json:"sort"`
	Filter   string            `json:"filter,omitempty"`
	Filters  map[string]string `json:"filters,omitempty"`
	Backward bool              `json:"backward"`
	Values   []any             `json:"values"`
}

// Encode renders the cursor as the opaque token a client sends back.
func (c Cursor) Encode() string {
	wire := cursorWire{
		Sort:     make([]string, len(c.Sort)),
		Filter:   c.Filter,
		Filters:  c.Filters,
		Backward: c.Backward,
		Values:   make([]any, len(c.Values)),
	}
	for i, key := range c.Sort {
		wire.Sort[i] = key.String()
	}
	for i, value := range c.Values {
		wire.Values[i] = value.wire()
	}

	body, err := json.Marshal(wire)
	if err != nil {
		// The wire holds strings, numbers, booleans and nil only.
		return ""
	}

	return base64.RawURLEncoding.EncodeToString(body)
}

// Decode parses the token a request carried. An empty token is the first page.
// Every unusable token answers the same rule, so no caller has to tell a
// truncated base64 from an unknown field or a missing value.
func Decode(raw string, sortable Sortable) (*Cursor, error) {
	if raw == "" {
		return nil, nil
	}

	invalid := &InvalidError{Field: "cursor"}
	if len(raw) > maxCursorLength {
		return nil, invalid
	}

	body, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return nil, invalid
	}

	var wire cursorWire
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err := decoder.Decode(&wire); err != nil {
		return nil, invalid
	}
	// One JSON object and nothing after it: a second value is not a cursor.
	if err := decoder.Decode(new(struct{})); !errors.Is(err, io.EOF) {
		return nil, invalid
	}

	keys, err := sortable.keys(strings.Join(wire.Sort, ","))
	if err != nil || len(keys) == 0 || len(wire.Values) != len(keys)+1 {
		return nil, invalid
	}

	values := make([]Value, len(wire.Values))
	for i, raw := range wire.Values {
		field := sortable.ID
		if i < len(keys) {
			field = keys[i].Field
		}

		value, ok := bind(field, raw)
		if !ok {
			return nil, invalid
		}
		values[i] = value
	}

	// The id is never NULL, so a cursor that lacks one points at no row.
	if values[len(values)-1].Text == nil {
		return nil, invalid
	}

	return &Cursor{
		Sort:     keys,
		Backward: wire.Backward,
		Values:   values,
		Filter:   wire.Filter,
		Filters:  wire.Filters,
	}, nil
}

// bind reads one wire value as the field's kind stores it.
func bind(field Field, raw any) (Value, bool) {
	if field.Integer {
		number, ok := raw.(json.Number)
		if !ok {
			return Value{}, false
		}
		parsed, err := number.Int64()
		if err != nil {
			return Value{}, false
		}
		return Number(parsed), true
	}

	if raw == nil {
		// Only a field a row can lack may carry its absence.
		return Null(), field.Nullable
	}

	text, ok := raw.(string)
	if !ok {
		return Value{}, false
	}

	return Text(text), true
}

// column is one comparison an order and its keyset predicate are made of: a
// sort field, the presence of a nullable field ahead of its value, or the id
// tie-breaker. value is the boundary the cursor carries for it.
type column struct {
	expr  string
	desc  bool
	value Value
	// strict marks an expression that is never NULL, so its comparison needs
	// no null case. The presence column of a nullable field is one.
	strict bool
}

// columns expands a sort into the comparisons it is ordered and compared by.
// A nullable field contributes its presence first, which is what keeps absent
// values at the end in both directions; the id tie-breaker closes the list.
// values holds one value per key and then the row's id, as both a decoded cursor
// and a rendered row do; nil is for a caller that only renders the order.
func columns(keys []Key, id Field, values []Value) []column {
	full := make([]Key, 0, len(keys)+1)
	full = append(full, keys...)
	full = append(full, Key{Field: id})

	expanded := make([]column, 0, len(full)+len(keys))
	for i, key := range full {
		value := Null()
		if values != nil {
			value = values[i]
		}

		if key.Field.Nullable {
			expanded = append(expanded, column{
				expr:   "(" + key.Field.Expr + " IS NULL)",
				value:  Bool(value.Text == nil),
				strict: true,
			})
		}
		expanded = append(expanded, column{expr: key.Field.Expr, desc: key.Desc, value: value})
	}

	return expanded
}

// Order renders the ORDER BY key list one page is read in. Every direction
// flips when the request travels backwards, which makes that read the exact
// reverse of the forward one.
func Order(keys []Key, id Field, backward bool) string {
	expanded := columns(keys, id, nil)
	parts := make([]string, len(expanded))

	for i, column := range expanded {
		parts[i] = column.expr
		if column.desc != backward {
			parts[i] += " DESC"
		} else {
			parts[i] += " ASC"
		}
	}

	return strings.Join(parts, ", ")
}

// Where renders the SQL predicate that keeps the rows strictly after the
// cursor's boundary in the direction the request travels, with the values it
// binds. A nil cursor is the first page and needs no predicate.
//
// Each comparison is null-aware: within one column SQLite sorts NULLs first
// ascending and last descending, and the columns of a nullable field are
// expanded so that its absent values stay last either way.
//
// The predicate names aggregates when the sort does, so a grouped query puts it
// in HAVING rather than WHERE.
func Where(cursor *Cursor, id Field) (string, []any) {
	if cursor == nil {
		return "", nil
	}

	expanded := columns(cursor.Sort, id, cursor.Values)

	terms := make([]string, 0, len(expanded))
	args := make([]any, 0, len(expanded))

	equals := make([]string, 0, len(expanded))
	equalArgs := make([]any, 0, len(expanded))

	for _, column := range expanded {
		condition, bound := after(column, column.desc != cursor.Backward)
		terms = append(terms, term(equals, condition))
		args = slices.Concat(args, equalArgs, bound)

		equals = append(equals, column.expr+" IS ?")
		equalArgs = append(equalArgs, column.value.bind())
	}

	return "(" + strings.Join(terms, " OR ") + ")", args
}

// boolCount renders a flag as the integer SQL compares.
func boolCount(value bool) int64 {
	if value {
		return 1
	}

	return 0
}

// term renders one disjunct of the keyset predicate: every earlier column equal
// and this one ordered after. The first column has no equals to repeat.
func term(equals []string, condition string) string {
	if len(equals) == 0 {
		return condition
	}

	return "(" + strings.Join(slices.Concat(equals, []string{condition}), " AND ") + ")"
}

// after renders the comparison that holds for the rows ordered after one
// column's boundary value.
func after(column column, desc bool) (string, []any) {
	bound := column.value.bind()

	switch {
	case column.strict && desc:
		return "(" + column.expr + " < ?)", []any{bound}
	case column.strict:
		return "(" + column.expr + " > ?)", []any{bound}
	case desc && bound == nil:
		// Descending, NULL last: nothing is ordered after the final NULL.
		return "0", nil
	case desc:
		return "(" + column.expr + " IS NULL OR " + column.expr + " < ?)", []any{bound}
	case bound == nil:
		// Ascending, NULL first: every present value follows the NULL.
		return column.expr + " IS NOT NULL", nil
	default:
		return "(" + column.expr + " IS NOT NULL AND " + column.expr + " > ?)", []any{bound}
	}
}

// Span is what one page query read: how many rows it returned in the direction
// it travelled, before the page was cut to its limit.
type Span struct {
	// Limit is the page size the request asked for.
	Limit int
	// Rows is how many rows the query returned; a query reads one row beyond
	// the page to learn whether the collection continues.
	Rows int
	// Resumed says the request carried a cursor.
	Resumed bool
	// Backward says the request read the page before its cursor.
	Backward bool
}

// More reports whether the collection continues past this page in the
// direction travelled.
func (s Span) More() bool { return s.Rows > s.Limit }

// Ends reports whether the read established that this page holds the
// collection's last row. Only a forward read can: it is the one that looks past
// the page. A backwards read that found nothing earlier is the first page, not
// the last one.
func (s Span) Ends() bool { return !s.Backward && !s.More() }

// Cut trims the rows a page query read to the page size and, when the read
// travelled backwards, puts them back in the sort's own order.
func Cut[T any](rows []T, span Span) []T {
	page := rows[:min(len(rows), span.Limit)]
	if span.Backward {
		slices.Reverse(page)
	}

	return page
}

// Page is the link half of a collection page: the order it was read in and the
// cursors of the neighbouring pages. An empty cursor means that page does not
// exist, and the link is then absent from the response.
type Page struct {
	Sort []Key
	// Limit is the page size the links carry.
	Limit int
	Self  string
	Prev  string
	Next  string
	Last  string
}

// Page assembles the paging metadata of the page this span read. first and last
// hold the sort-key values of the page's first and last row in sort order, both
// nil for an empty page; final holds the key values of the row before the
// collection's final page, nil when the collection fits in one page or when the
// page read does not know it. A caller reads final whenever the read did not
// establish that the page ends the collection — that is, unless Ends().
//
// A cursor resumes at the rows after the row it names, so `self` is the cursor
// the request resumed from and `prev` is a backwards cursor at the page's own
// first row.
func (s Span) Page(request Request, first, last, final []Value) Page {
	page := Page{Sort: request.Sort, Limit: s.Limit, Self: request.Self()}
	if first == nil {
		return page
	}

	// A backwards read always has the cursor's row after it; a forward one only
	// when the query found a row beyond the page.
	if s.Backward || s.More() {
		page.Next = request.cursor(last, false)
	}

	// The page before this one exists unless this is the first page.
	if page.Self != "" && (!s.Backward || s.More()) {
		page.Prev = request.cursor(first, true)
	}

	switch {
	case final != nil:
		page.Last = request.cursor(final, false)
	case page.Self != "" && s.Ends():
		// This page is the final one, so that is where `last` points.
		page.Last = page.Self
	}

	return page
}
