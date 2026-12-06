package httpapi

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/marcelorodrigo/freshguard/internal/pagination"
)

// pageQuery is the subset of a collection query a page echoes back: the filter
// it answered and the order it was read in. The page size and the cursor are
// transport, and they appear in the links instead.
type pageQuery struct {
	Q    string `json:"q,omitempty"`
	Sort string `json:"sort"`
	// Filters are the exact filters the page answered, keyed by the query
	// parameter that spells them. A collection that names none omits them.
	Filters map[string]string `json:"filters,omitempty"`
}

// pageLinks is the link half of a collection page (docs/adr/0001 §Collections).
// Every link is absolute. A neighbour that does not exist is absent rather than
// empty: prev on the first page, next on the last.
type pageLinks struct {
	Self  string    `json:"self"`
	First string    `json:"first"`
	Prev  string    `json:"prev,omitempty"`
	Next  string    `json:"next,omitempty"`
	Last  string    `json:"last"`
	Query pageQuery `json:"query"`
}

// collectionQuery reads the paging parameters of a collection request, plus
// the exact filters the collection declares by name. The deprecated dir is read
// only so the collection can refuse it, and its presence is what is read:
// `?dir=` names no direction either.
func collectionQuery(r *http.Request, exact ...string) pagination.Query {
	values := r.URL.Query()

	query := pagination.Query{
		Q:       values.Get("q"),
		Sort:    values.Get("sort"),
		Limit:   values.Get("limit"),
		Cursor:  values.Get("cursor"),
		Filters: exactFilters(values, exact),
	}
	if values.Has("dir") {
		dir := values.Get("dir")
		query.Dir = &dir
	}

	return query
}

// exactFilters reads the named query parameters a collection filters by. An
// empty value names no filter, so it is not carried in the cursor.
func exactFilters(values url.Values, names []string) map[string]string {
	filters := make(map[string]string, len(names))

	for _, name := range names {
		if value := strings.TrimSpace(values.Get(name)); value != "" {
			filters[name] = value
		}
	}

	if len(filters) == 0 {
		return nil
	}

	return filters
}

// newPageLinks builds the absolute links of one collection page.
func (s *server) newPageLinks(r *http.Request, page pagination.Page, q string, filters map[string]string) pageLinks {
	links := pageLinks{
		Self:  s.collectionURL(r, page, page.Self, q, filters),
		First: s.collectionURL(r, page, "", q, filters),
		Last:  s.collectionURL(r, page, page.Last, q, filters),
		Query: pageQuery{Q: q, Sort: pagination.Format(page.Sort), Filters: filters},
	}

	if page.Prev != "" {
		links.Prev = s.collectionURL(r, page, page.Prev, q, filters)
	}
	if page.Next != "" {
		links.Next = s.collectionURL(r, page, page.Next, q, filters)
	}

	return links
}

// collectionURL renders one link of a collection page: the request's own path,
// the page's query and, when it has one, its cursor.
func (s *server) collectionURL(r *http.Request, page pagination.Page, cursor, q string, filters map[string]string) string {
	values := url.Values{}
	if q != "" {
		values.Set("q", q)
	}
	values.Set("limit", strconv.Itoa(page.Limit))
	values.Set("sort", pagination.Format(page.Sort))
	for name, value := range filters {
		values.Set(name, value)
	}
	if cursor != "" {
		values.Set("cursor", cursor)
	}

	return s.publicURL(r) + r.URL.Path + "?" + values.Encode()
}

// publicURL is the absolute origin this deployment is reachable at: the
// configured base URL when it is set, the request's own scheme and host
// otherwise. It never reads X-Forwarded-*: a reverse proxy in front has to set
// FRESHGUARD_BASE_URL (docs/DEPLOYMENT.md).
func (s *server) publicURL(r *http.Request) string {
	if s.baseURL != "" {
		return s.baseURL
	}

	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}

	return scheme + "://" + r.Host
}

// writePaginationError answers an unusable collection query with the rule token
// its parameter deserves. It reports false for anything else, which the caller
// logs and answers as 500.
func writePaginationError(w http.ResponseWriter, err error) bool {
	var invalid *pagination.InvalidError
	if !errors.As(err, &invalid) {
		return false
	}

	newProblem(problemInvalidInput).
		withViolations(violation{Field: invalid.Field, Rule: invalid.Rule()}).
		write(w)

	return true
}
