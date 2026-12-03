package httpapi

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/marcelorodrigo/freshguard/internal/pagination"
)

// pageQuery is the subset of a collection query a page echoes back: the filter
// it answered and the order it was read in. The page size and the cursor are
// transport, and they appear in the links instead.
type pageQuery struct {
	Q    string `json:"q,omitempty"`
	Sort string `json:"sort"`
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

// collectionQuery reads the paging parameters of a collection request. The
// deprecated dir is read only so the collection can refuse it, and its presence
// is what is read: `?dir=` names no direction either.
func collectionQuery(r *http.Request) pagination.Query {
	values := r.URL.Query()

	query := pagination.Query{
		Q:      values.Get("q"),
		Sort:   values.Get("sort"),
		Limit:  values.Get("limit"),
		Cursor: values.Get("cursor"),
	}
	if values.Has("dir") {
		dir := values.Get("dir")
		query.Dir = &dir
	}

	return query
}

// newPageLinks builds the absolute links of one collection page.
func (s *server) newPageLinks(r *http.Request, page pagination.Page, q string) pageLinks {
	links := pageLinks{
		Self:  s.collectionURL(r, page, page.Self, q),
		First: s.collectionURL(r, page, "", q),
		Last:  s.collectionURL(r, page, page.Last, q),
		Query: pageQuery{Q: q, Sort: pagination.Format(page.Sort)},
	}

	if page.Prev != "" {
		links.Prev = s.collectionURL(r, page, page.Prev, q)
	}
	if page.Next != "" {
		links.Next = s.collectionURL(r, page, page.Next, q)
	}

	return links
}

// collectionURL renders one link of a collection page: the request's own path,
// the page's query and, when it has one, its cursor.
func (s *server) collectionURL(r *http.Request, page pagination.Page, cursor, q string) string {
	values := url.Values{}
	if q != "" {
		values.Set("q", q)
	}
	values.Set("limit", strconv.Itoa(page.Limit))
	values.Set("sort", pagination.Format(page.Sort))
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
