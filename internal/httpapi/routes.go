package httpapi

import (
	"net/http"

	"github.com/marcelorodrigo/freshguard/internal/web"
)

const (
	// mePath and sessionPath are named because the must_reset rule and the
	// session Location point at them outside the route table.
	mePath      = "/api/me"
	sessionPath = "/api/session"
)

// route is one endpoint: the method-pattern the mux matches and the handler it
// dispatches to. routes() is the single list the mux is built from, so the
// surface can be enumerated without reaching into the mux internals.
type route struct {
	pattern string
	handler http.HandlerFunc
}

// routes is the API's whole surface, in the order docs/adr/0001 lists it.
// Nothing is registered outside this slice except the two catch-alls below, so
// a route exists here or it does not exist.
func (s *server) routes() []route {
	return []route{
		{"GET /api/health", s.health},

		{"POST /api/setup", s.setup},
		{"POST " + sessionPath, s.login},
		{"DELETE " + sessionPath, s.authenticated(s.logout)},
		{"GET " + mePath, s.authenticated(s.me)},
		{"PATCH " + mePath, s.authenticated(s.updateMe)},
		{"GET /api/password-resets/{token}", s.resetToken},
		{"POST /api/password-resets/{token}", s.resetPassword},

		{"GET /api/items", s.authenticated(s.listItems)},
		{"POST /api/items", s.authenticated(s.createItem)},
		{"GET /api/items/{id}", s.authenticated(s.getItem)},
		{"PATCH /api/items/{id}", s.authenticated(s.updateItem)},
		{"DELETE /api/items/{id}", s.authenticated(s.deleteItem)},
		{"POST /api/items/{id}/batches", s.authenticated(s.createBatch)},
		{"PATCH /api/batches/{id}", s.authenticated(s.updateBatch)},
		{"DELETE /api/batches/{id}", s.authenticated(s.deleteBatch)},
		{"POST /api/batches/{id}/consumptions", s.authenticated(s.createConsumption)},

		{"GET /api/search", s.authenticated(s.search)},
		{"GET /api/dashboard/recently-expired", s.authenticated(s.recentlyExpired)},
		{"GET /api/reminders", s.authenticated(s.reminders)},

		{"GET /api/locations", s.authenticated(s.listLocations)},
		{"POST /api/locations", s.authenticated(s.createLocation)},
		{"PATCH /api/locations/{id}", s.authenticated(s.updateLocation)},
		{"DELETE /api/locations/{id}", s.authenticated(s.deleteLocation)},

		{"GET /api/tags", s.authenticated(s.listTags)},
		{"GET /api/barcode/{code}", s.authenticated(s.barcodeLookup)},

		{"GET /api/users", s.administrator(s.listUsers)},
		{"POST /api/users", s.administrator(s.createUser)},
		{"PATCH /api/users/{id}", s.administrator(s.updateUser)},
		{"DELETE /api/users/{id}", s.administrator(s.deleteUser)},
		{"POST /api/users/{id}/password", s.administrator(s.setUserPassword)},
	}
}

// mux registers every route plus the two catch-alls: an unknown API path is a
// problem, and everything else is the SPA. The API catch-alls also answer the
// retired /api/v1/… paths, which is how a stale client learns it is stale.
func (s *server) mux() *http.ServeMux {
	mux := http.NewServeMux()

	for _, rt := range s.routes() {
		mux.HandleFunc(rt.pattern, rt.handler)
	}

	mux.HandleFunc("/api", s.notFound)
	mux.HandleFunc("/api/", s.notFound)
	mux.Handle("/", web.Handler(s.web))

	return mux
}

// handlerWith wraps a mux in the chain every request passes, in order: the
// request log and flow id, the general bucket, then content negotiation. The
// bucket sits outside negotiation so a flood of refused Accepts is charged like
// any other request. Taking the mux as an argument lets a test register one
// extra route and still exercise the production chain.
func (s *server) handlerWith(mux *http.ServeMux) http.Handler {
	return logRequests(s.logger, s.rateLimitAPI(s.negotiate(mux)))
}

// handler is the production root handler.
func (s *server) handler() http.Handler { return s.handlerWith(s.mux()) }
