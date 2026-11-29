package barcode

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

type fakeClock struct {
	now time.Time
}

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) Advance(d time.Duration) { c.now = c.now.Add(d) }

func newTestClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 1, 24, 8, 27, 26, 0, time.UTC)}
}

func productBody() string {
	return `{"status":1,"product":{` +
		`"product_name":" Nutella ",` +
		`"generic_name":"Hazelnut spread",` +
		`"categories_hierarchy":["en:spreads","en:breakfasts","fr:pate"]}}`
}

func TestValid(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		code string
		want bool
	}{
		"eight digits":         {code: "12345678", want: true},
		"fourteen digits":      {code: "12345678901234", want: true},
		"seven digits":         {code: "1234567"},
		"fifteen digits":       {code: "123456789012345"},
		"letters":              {code: "1234567a"},
		"punctuation":          {code: "1234-5678"},
		"empty":                {code: ""},
		"arabic-indic digits":  {code: "١٢٣٤٥٦٧٨"},
		"surrounding spaces":   {code: " 12345678 "},
		"leading zero is fine": {code: "00000000", want: true},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if got := Valid(tc.code); got != tc.want {
				t.Errorf("Valid(%q) = %v, want %v", tc.code, got, tc.want)
			}
		})
	}
}

func TestLookupSuccess(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if got := r.URL.Path; got != "/api/v2/product/3017620422003.json" {
			t.Errorf("path = %q", got)
		}
		if got := r.URL.Query().Get("fields"); got != productFields {
			t.Errorf("fields = %q, want %q", got, productFields)
		}
		if got := r.Header.Get("User-Agent"); got != "FreshGuard test" {
			t.Errorf("User-Agent = %q", got)
		}
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Errorf("Accept = %q", got)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, productBody())
	}))
	t.Cleanup(server.Close)

	client := New(Options{BaseURL: server.URL, UserAgent: "FreshGuard test"})
	result := client.Lookup(t.Context(), "3017620422003")

	if result.Status != StatusSuccess {
		t.Fatalf("status = %q, want %q", result.Status, StatusSuccess)
	}
	if result.Product.Name != "Nutella" {
		t.Errorf("name = %q, want trimmed Nutella", result.Product.Name)
	}
	if result.Product.Description != "Hazelnut spread" {
		t.Errorf("description = %q", result.Product.Description)
	}
	if got, want := strings.Join(result.Product.Tags, ","), "spreads,breakfasts,fr:pate"; got != want {
		t.Errorf("tags = %q, want %q (only the en: prefix is stripped)", got, want)
	}
	if calls.Load() != 1 {
		t.Errorf("upstream calls = %d, want 1", calls.Load())
	}
}

func TestLookupNotFound(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		status int
		body   string
	}{
		"status zero": {status: http.StatusOK, body: `{"status":0,"status_verbose":"product not found"}`},
		"http 404":    {status: http.StatusNotFound, body: `{"status":0}`},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			t.Cleanup(server.Close)

			result := New(Options{BaseURL: server.URL}).Lookup(t.Context(), "0000000000000")
			if result.Status != StatusNotFound {
				t.Errorf("status = %q, want %q", result.Status, StatusNotFound)
			}
		})
	}
}

func TestLookupInvalidNeverCallsUpstream(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = io.WriteString(w, productBody())
	}))
	t.Cleanup(server.Close)

	client := New(Options{BaseURL: server.URL})

	for _, code := range []string{"", "1234567", "123456789012345", "ABC-123", "1234 5678"} {
		if result := client.Lookup(t.Context(), code); result.Status != StatusInvalid {
			t.Errorf("Lookup(%q) status = %q, want %q", code, result.Status, StatusInvalid)
		}
	}

	if calls.Load() != 0 {
		t.Errorf("upstream calls = %d, want 0 for invalid input", calls.Load())
	}
}

func TestLookupUpstreamFailure(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		handler    http.HandlerFunc
		wantCalls  int32
		wantStatus Status
	}{
		"server errors exhaust retries": {
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusServiceUnavailable)
			},
			wantCalls:  3,
			wantStatus: StatusUpstreamFailure,
		},
		"client error is not retried": {
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusBadRequest)
			},
			wantCalls:  1,
			wantStatus: StatusUpstreamFailure,
		},
		"malformed json is terminal": {
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, "{not json")
			},
			wantCalls:  1,
			wantStatus: StatusUpstreamFailure,
		},
		"transient server error recovers": {
			handler: func() http.HandlerFunc {
				var calls atomic.Int32
				return func(w http.ResponseWriter, _ *http.Request) {
					if calls.Add(1) < 3 {
						w.WriteHeader(http.StatusBadGateway)
						return
					}
					_, _ = io.WriteString(w, productBody())
				}
			}(),
			wantCalls:  3,
			wantStatus: StatusSuccess,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				tc.handler(w, r)
			}))
			t.Cleanup(server.Close)

			client := New(Options{BaseURL: server.URL, RetryDelay: time.Millisecond})
			result := client.Lookup(t.Context(), "3017620422003")

			if result.Status != tc.wantStatus {
				t.Errorf("status = %q, want %q", result.Status, tc.wantStatus)
			}
			if calls.Load() != tc.wantCalls {
				t.Errorf("upstream calls = %d, want %d", calls.Load(), tc.wantCalls)
			}
		})
	}
}

func TestLookupLogsNoBarcode(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(server.Close)

	client := New(Options{
		BaseURL:    server.URL,
		Logger:     logger,
		RetryDelay: time.Millisecond,
		Attempts:   1,
	})
	if result := client.Lookup(t.Context(), "3017620422003"); result.Status != StatusUpstreamFailure {
		t.Fatalf("status = %q, want %q", result.Status, StatusUpstreamFailure)
	}

	line := logs.String()
	if strings.Contains(line, "3017620422003") {
		t.Fatalf("log leaked the barcode: %s", line)
	}
	if !strings.Contains(line, "barcode_length=13") {
		t.Errorf("log has no barcode_length: %s", line)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func TestLookupRetriesConnectionFailures(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	transport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		if calls.Add(1) < 3 {
			return nil, &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}
		}

		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(productBody())),
		}, nil
	})

	client := New(Options{
		HTTPClient: &http.Client{Transport: transport},
		RetryDelay: time.Millisecond,
	})
	result := client.Lookup(t.Context(), "3017620422003")

	if result.Status != StatusSuccess {
		t.Fatalf("status = %q, want %q", result.Status, StatusSuccess)
	}
	if calls.Load() != 3 {
		t.Errorf("attempts = %d, want 3", calls.Load())
	}
}

func TestLookupRetriesDNSErrors(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	transport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		if calls.Add(1) < 3 {
			return nil, &net.DNSError{Err: "no such host", Name: "world.openfoodfacts.org"}
		}

		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(productBody())),
		}, nil
	})

	client := New(Options{
		HTTPClient: &http.Client{Transport: transport},
		RetryDelay: time.Millisecond,
	})
	result := client.Lookup(t.Context(), "3017620422003")

	if result.Status != StatusSuccess {
		t.Fatalf("status = %q, want %q", result.Status, StatusSuccess)
	}
	if calls.Load() != 3 {
		t.Errorf("attempts = %d, want 3: a DNS failure is a connection error", calls.Load())
	}
}

func TestLookupConnectionFailureExhaustsAttempts(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	transport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		calls.Add(1)
		return nil, &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}
	})

	client := New(Options{
		HTTPClient: &http.Client{Transport: transport},
		RetryDelay: time.Millisecond,
	})
	result := client.Lookup(t.Context(), "3017620422003")

	if result.Status != StatusUpstreamFailure {
		t.Errorf("status = %q, want %q", result.Status, StatusUpstreamFailure)
	}
	if calls.Load() != DefaultAttempts {
		t.Errorf("attempts = %d, want %d", calls.Load(), DefaultAttempts)
	}
}

func TestLookupTimeoutIsTerminal(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		time.Sleep(200 * time.Millisecond)
		_, _ = io.WriteString(w, productBody())
	}))
	t.Cleanup(server.Close)

	client := New(Options{
		BaseURL:    server.URL,
		Timeout:    50 * time.Millisecond,
		RetryDelay: time.Millisecond,
	})

	start := time.Now()
	result := client.Lookup(context.Background(), "3017620422003")
	elapsed := time.Since(start)

	if result.Status != StatusUpstreamFailure {
		t.Errorf("status = %q, want %q", result.Status, StatusUpstreamFailure)
	}
	if calls.Load() != 1 {
		t.Errorf("upstream calls = %d, want 1: a timeout is not retried", calls.Load())
	}
	if elapsed > time.Second {
		t.Errorf("lookup took %v, want it bounded by the request timeout", elapsed)
	}
}

func TestLookupContextCancellationStopsRetries(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	transport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		calls.Add(1)
		return nil, &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}
	})

	client := New(Options{
		HTTPClient: &http.Client{Transport: transport},
		RetryDelay: time.Hour,
	})

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	result := client.Lookup(ctx, "3017620422003")
	if result.Status != StatusUpstreamFailure {
		t.Errorf("status = %q, want %q", result.Status, StatusUpstreamFailure)
	}
	if calls.Load() > 1 {
		t.Errorf("attempts = %d, want at most 1 after cancellation", calls.Load())
	}
}

func TestLookupCachesSuccessesForLongerThanMisses(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		body      string
		status    Status
		advance   time.Duration
		wantCalls int32
	}{
		"hit before its TTL":         {body: productBody(), status: StatusSuccess, advance: DefaultSuccessTTL - time.Hour, wantCalls: 1},
		"hit expires after a day":    {body: productBody(), status: StatusSuccess, advance: DefaultSuccessTTL, wantCalls: 2},
		"miss before its TTL":        {body: `{"status":0}`, status: StatusNotFound, advance: DefaultNotFoundTTL - time.Minute, wantCalls: 1},
		"miss expires after an hour": {body: `{"status":0}`, status: StatusNotFound, advance: DefaultNotFoundTTL, wantCalls: 2},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			clock := newTestClock()
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				_, _ = io.WriteString(w, tc.body)
			}))
			t.Cleanup(server.Close)

			client := New(Options{BaseURL: server.URL, Now: clock.Now})
			first := client.Lookup(t.Context(), "3017620422003")
			if first.Status != tc.status {
				t.Fatalf("first status = %q, want %q", first.Status, tc.status)
			}

			clock.Advance(tc.advance)
			second := client.Lookup(t.Context(), "3017620422003")
			if second.Status != tc.status {
				t.Fatalf("second status = %q, want %q", second.Status, tc.status)
			}

			if calls.Load() != tc.wantCalls {
				t.Errorf("upstream calls = %d, want %d", calls.Load(), tc.wantCalls)
			}
		})
	}
}

func TestLookupCacheDoesNotLeakMutableTags(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, productBody())
	}))
	t.Cleanup(server.Close)

	client := New(Options{BaseURL: server.URL})

	first := client.Lookup(t.Context(), "3017620422003")
	first.Product.Tags[0] = "mutated"

	second := client.Lookup(t.Context(), "3017620422003")
	if got := second.Product.Tags[0]; got != "spreads" {
		t.Errorf("cached tag = %q, want spreads", got)
	}
}

func TestLookupBoundsTheCache(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = io.WriteString(w, `{"status":0}`)
	}))
	t.Cleanup(server.Close)

	client := New(Options{BaseURL: server.URL, CacheEntries: 1})
	client.Lookup(t.Context(), "11111111")
	client.Lookup(t.Context(), "22222222")
	client.Lookup(t.Context(), "11111111")

	if calls.Load() != 3 {
		t.Errorf("upstream calls = %d, want 3: the first entry was evicted", calls.Load())
	}
}

func TestNewAppliesDefaults(t *testing.T) {
	t.Parallel()

	client := New(Options{})

	if client.baseURL != DefaultBaseURL {
		t.Errorf("baseURL = %q, want %q", client.baseURL, DefaultBaseURL)
	}
	if client.attempts != DefaultAttempts {
		t.Errorf("attempts = %d, want %d", client.attempts, DefaultAttempts)
	}
	if client.timeout != DefaultTimeout {
		t.Errorf("timeout = %v, want %v", client.timeout, DefaultTimeout)
	}
	if client.successTTL != DefaultSuccessTTL || client.notFoundTTL != DefaultNotFoundTTL {
		t.Errorf("TTLs = %v/%v, want %v/%v", client.successTTL, client.notFoundTTL, DefaultSuccessTTL, DefaultNotFoundTTL)
	}
}
