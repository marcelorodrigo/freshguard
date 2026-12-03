package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

type barcodeBody struct {
	Status      string   `json:"status"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
}

func TestBarcodeLookupSuccess(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Path; got != "/api/v2/product/3017620422003.json" {
			t.Errorf("path = %q", got)
		}
		_, _ = io.WriteString(w, `{"status":1,"product":{`+
			`"product_name":"Nutella",`+
			`"generic_name":"Hazelnut spread",`+
			`"categories_hierarchy":["en:spreads","en:breakfasts"]}}`)
	}))
	t.Cleanup(server.Close)

	env := newTestEnvWithOFF(t, server.URL)
	cookie, _ := env.setup(t)

	rec := env.send(t, request{
		method: http.MethodGet,
		path:   "/api/barcode/3017620422003",
		cookie: cookie,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	body := decodeBody[barcodeBody](t, rec)
	if body.Status != "success" {
		t.Errorf("status = %q, want success", body.Status)
	}
	if body.Name != "Nutella" || body.Description != "Hazelnut spread" {
		t.Errorf("product = %+v", body)
	}
	if got := strings.Join(body.Tags, ","); got != "spreads,breakfasts" {
		t.Errorf("tags = %q, want the en: prefix stripped", got)
	}
}

func TestBarcodeLookupOmitsMissingFields(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"status":1,"product":{"product_name":"Water"}}`)
	}))
	t.Cleanup(server.Close)

	env := newTestEnvWithOFF(t, server.URL)
	cookie, _ := env.setup(t)

	rec := env.send(t, request{
		method: http.MethodGet,
		path:   "/api/barcode/1111111111111",
		cookie: cookie,
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["name"] != "Water" {
		t.Errorf("name = %v, want Water", body["name"])
	}
	for _, key := range []string{"description", "tags"} {
		if _, present := body[key]; present {
			t.Errorf("%s is present for a product without it: %s", key, rec.Body.String())
		}
	}
}

func TestBarcodeLookupNotFound(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"status":0,"status_verbose":"product not found"}`)
	}))
	t.Cleanup(server.Close)

	env := newTestEnvWithOFF(t, server.URL)
	cookie, _ := env.setup(t)

	rec := env.send(t, request{
		method: http.MethodGet,
		path:   "/api/barcode/0000000000000",
		cookie: cookie,
	})

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404: %s", rec.Code, rec.Body.String())
	}
	if got := decodeProblem(t, rec).Type; got != problemNotFound.uri() {
		t.Errorf("type = %q, want %q", got, problemNotFound.uri())
	}
}

func TestBarcodeLookupInvalidSkipsUpstream(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = io.WriteString(w, `{"status":1,"product":{"product_name":"Nutella"}}`)
	}))
	t.Cleanup(server.Close)

	env := newTestEnvWithOFF(t, server.URL)
	cookie, _ := env.setup(t)

	for _, code := range []string{"1234567", "123456789012345", "ABC12345"} {
		rec := env.send(t, request{
			method: http.MethodGet,
			path:   "/api/barcode/" + code,
			cookie: cookie,
		})

		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s: status = %d, want 422: %s", code, rec.Code, rec.Body.String())
		}
		if got := decodeProblem(t, rec).Type; got != problemInvalidBarcode.uri() {
			t.Errorf("%s: type = %q, want %q", code, got, problemInvalidBarcode.uri())
		}
	}

	if calls.Load() != 0 {
		t.Errorf("upstream calls = %d, want 0 before validation", calls.Load())
	}
}

func TestBarcodeLookupUpstreamFailure(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(server.Close)

	env := newTestEnvWithOFF(t, server.URL)
	cookie, _ := env.setup(t)

	rec := env.send(t, request{
		method: http.MethodGet,
		path:   "/api/barcode/3017620422003",
		cookie: cookie,
	})

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502: %s", rec.Code, rec.Body.String())
	}
	if got := decodeProblem(t, rec).Type; got != problemUpstreamUnavailable.uri() {
		t.Errorf("type = %q, want %q", got, problemUpstreamUnavailable.uri())
	}
}

func TestBarcodeLookupRequiresSession(t *testing.T) {
	t.Parallel()

	env := newTestEnvWithOFF(t, "http://127.0.0.1:1")

	rec := env.send(t, request{
		method: http.MethodGet,
		path:   "/api/barcode/3017620422003",
	})

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	if got := decodeProblem(t, rec).Type; got != problemUnauthorized.uri() {
		t.Errorf("type = %q, want %q", got, problemUnauthorized.uri())
	}
}

func TestBarcodeLookupRateLimitIsPerUser(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = io.WriteString(w, `{"status":1,"product":{"product_name":"Water"}}`)
	}))
	t.Cleanup(server.Close)

	env := newTestEnvWithOFF(t, server.URL)
	adminCookie, _ := env.setup(t)
	env.createAccount(t, "Ana", "ana@example.com", false)
	memberCookie := env.signIn(t, "ana@example.com", adminPassword)

	for i := 0; i < barcodeRequests; i++ {
		rec := env.send(t, request{
			method: http.MethodGet,
			path:   "/api/barcode/" + fmt.Sprintf("%013d", i),
			cookie: adminCookie,
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d: status = %d, want 200: %s", i+1, rec.Code, rec.Body.String())
		}
	}

	blocked := env.send(t, request{
		method: http.MethodGet,
		path:   "/api/barcode/" + fmt.Sprintf("%013d", barcodeRequests),
		cookie: adminCookie,
	})
	if blocked.Code != http.StatusTooManyRequests {
		t.Fatalf("request %d: status = %d, want 429: %s", barcodeRequests+1, blocked.Code, blocked.Body.String())
	}
	if got := decodeProblem(t, blocked).Type; got != problemRateLimited.uri() {
		t.Errorf("type = %q, want %q", got, problemRateLimited.uri())
	}
	if got := blocked.Header().Get("Retry-After"); got != "60" {
		t.Errorf("Retry-After = %q, want the 60-second window", got)
	}

	other := env.send(t, request{
		method: http.MethodGet,
		path:   "/api/barcode/" + fmt.Sprintf("%013d", barcodeRequests+1),
		cookie: memberCookie,
	})
	if other.Code != http.StatusOK {
		t.Errorf("second user status = %d, want 200: %s", other.Code, other.Body.String())
	}
	if calls.Load() != barcodeRequests+1 {
		t.Errorf("upstream calls = %d, want %d", calls.Load(), barcodeRequests+1)
	}
}
