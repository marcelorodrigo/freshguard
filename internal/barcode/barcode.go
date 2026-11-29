// Package barcode resolves barcodes through Open Food Facts.
//
// It owns the validation, the request budget, the retries and the cache, so the
// HTTP layer only maps a Result onto the envelope in docs/api.md. The barcode
// itself never reaches a log line: only its length does.
package barcode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// MinDigits and MaxDigits bound a barcode before any network call.
	MinDigits = 8
	MaxDigits = 14

	// DefaultBaseURL is the public Open Food Facts endpoint.
	DefaultBaseURL = "https://world.openfoodfacts.org"
	// DefaultAttempts is the total number of requests for a retryable failure.
	DefaultAttempts = 3
	// DefaultRetryDelay is the first backoff; each further attempt doubles it.
	DefaultRetryDelay = 100 * time.Millisecond
	// DefaultTimeout bounds one request attempt.
	DefaultTimeout = 5 * time.Second
	// DefaultSuccessTTL keeps a hit for a day; a miss gets an hour.
	DefaultSuccessTTL = 24 * time.Hour
	// DefaultNotFoundTTL keeps a miss long enough to spare the upstream, short
	// enough that a newly added product appears the same day.
	DefaultNotFoundTTL = time.Hour
	// DefaultCacheEntries bounds the in-memory cache.
	DefaultCacheEntries = 1024

	maxResponseBytes = 1 << 20
	productFields    = "product_name,generic_name,categories_hierarchy"
)

// Status is the outcome class the HTTP layer maps to a response.
type Status string

// Result classes from docs/api.md.
const (
	StatusSuccess         Status = "success"
	StatusNotFound        Status = "not_found"
	StatusInvalid         Status = "invalid"
	StatusUpstreamFailure Status = "upstream_failure"
)

// Product is the subset of an Open Food Facts document the item form fills.
type Product struct {
	Name        string
	Description string
	Tags        []string
}

// Result is one lookup outcome. Product is set only for StatusSuccess.
type Result struct {
	Status  Status
	Product Product
}

// Valid reports whether code is 8 to 14 ASCII digits.
func Valid(code string) bool {
	if len(code) < MinDigits || len(code) > MaxDigits {
		return false
	}

	for i := 0; i < len(code); i++ {
		if code[i] < '0' || code[i] > '9' {
			return false
		}
	}

	return true
}

// Options configures a Client. The zero value of every field has a default;
// tests override Now, RetryDelay, Timeout and the HTTP client.
type Options struct {
	// BaseURL is the Open Food Facts endpoint, without a trailing slash.
	BaseURL string
	// HTTPClient makes the requests. Nil uses a transport with a 3 s dial timeout.
	HTTPClient *http.Client
	// UserAgent identifies this installation to Open Food Facts.
	UserAgent string
	// Logger receives upstream failures. Nil discards them.
	Logger *slog.Logger
	// Now overrides the clock used for cache TTLs. Nil uses time.Now.
	Now func() time.Time
	// Attempts is the total request count for a retryable failure.
	Attempts int
	// RetryDelay is the first backoff between attempts.
	RetryDelay time.Duration
	// Timeout bounds one request attempt.
	Timeout time.Duration
	// SuccessTTL and NotFoundTTL are the cache lifetimes.
	SuccessTTL  time.Duration
	NotFoundTTL time.Duration
	// CacheEntries bounds the cache.
	CacheEntries int
}

// Client looks barcodes up in Open Food Facts and caches the answers.
type Client struct {
	baseURL     string
	httpClient  *http.Client
	userAgent   string
	logger      *slog.Logger
	now         func() time.Time
	attempts    int
	retryDelay  time.Duration
	timeout     time.Duration
	successTTL  time.Duration
	notFoundTTL time.Duration
	cache       *resultCache
}

// New builds a client from opts, applying a default to every empty field.
func New(opts Options) *Client {
	if opts.BaseURL == "" {
		opts.BaseURL = DefaultBaseURL
	}
	if opts.HTTPClient == nil {
		opts.HTTPClient = &http.Client{Transport: defaultTransport()}
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Attempts <= 0 {
		opts.Attempts = DefaultAttempts
	}
	if opts.RetryDelay <= 0 {
		opts.RetryDelay = DefaultRetryDelay
	}
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultTimeout
	}
	if opts.SuccessTTL <= 0 {
		opts.SuccessTTL = DefaultSuccessTTL
	}
	if opts.NotFoundTTL <= 0 {
		opts.NotFoundTTL = DefaultNotFoundTTL
	}
	if opts.CacheEntries <= 0 {
		opts.CacheEntries = DefaultCacheEntries
	}

	return &Client{
		baseURL:     strings.TrimRight(opts.BaseURL, "/"),
		httpClient:  opts.HTTPClient,
		userAgent:   opts.UserAgent,
		logger:      opts.Logger,
		now:         opts.Now,
		attempts:    opts.Attempts,
		retryDelay:  opts.RetryDelay,
		timeout:     opts.Timeout,
		successTTL:  opts.SuccessTTL,
		notFoundTTL: opts.NotFoundTTL,
		cache:       newResultCache(opts.CacheEntries),
	}
}

// Lookup answers one barcode. Invalid input never leaves the process and is
// never cached; hits and misses are cached with their own lifetimes.
func (c *Client) Lookup(ctx context.Context, code string) Result {
	if !Valid(code) {
		return Result{Status: StatusInvalid}
	}

	now := c.now()
	if result, ok := c.cache.get(code, now); ok {
		return result
	}

	result := c.fetch(ctx, code)

	// The fetch may have taken a while; the TTL starts when the answer arrives.
	now = c.now()
	switch result.Status {
	case StatusSuccess:
		c.cache.put(code, result, now.Add(c.successTTL), now)
	case StatusNotFound:
		c.cache.put(code, result, now.Add(c.notFoundTTL), now)
	}

	return result
}

// fetch retries a connection or server failure with a doubling delay.
func (c *Client) fetch(ctx context.Context, code string) Result {
	var lastErr error

	for attempt := 1; attempt <= c.attempts; attempt++ {
		result, err, retry := c.attempt(ctx, code)
		lastErr = err
		if !retry {
			return result
		}
		if attempt == c.attempts {
			break
		}

		delay := c.retryDelay << (attempt - 1)
		if err := sleep(ctx, delay); err != nil {
			lastErr = err
			break
		}
	}

	c.logger.Warn("OpenFoodFacts barcode lookup failed",
		slog.Int("barcode_length", len(code)),
		slog.String("error", errorText(lastErr)),
	)

	return Result{Status: StatusUpstreamFailure}
}

// attempt performs one request. The bool reports whether another attempt is
// allowed: only connection and server failures qualify.
func (c *Client) attempt(ctx context.Context, code string) (Result, error, bool) {
	requestCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, c.productURL(code), nil)
	if err != nil {
		return Result{Status: StatusUpstreamFailure}, err, false
	}
	request.Header.Set("Accept", "application/json")
	if c.userAgent != "" {
		request.Header.Set("User-Agent", c.userAgent)
	}

	response, err := c.httpClient.Do(request)
	if err != nil {
		return Result{Status: StatusUpstreamFailure}, err, retryableTransport(err)
	}
	defer func() { _ = response.Body.Close() }()

	switch {
	case response.StatusCode == http.StatusNotFound:
		return Result{Status: StatusNotFound}, nil, false
	case response.StatusCode >= http.StatusInternalServerError:
		return Result{Status: StatusUpstreamFailure}, fmt.Errorf("status %d", response.StatusCode), true
	case response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices:
		return Result{Status: StatusUpstreamFailure}, fmt.Errorf("status %d", response.StatusCode), false
	}

	result, err := decodeProduct(response.Body)
	return result, err, false
}

func (c *Client) productURL(code string) string {
	return c.baseURL + "/api/v2/product/" + url.PathEscape(code) + ".json?fields=" + url.QueryEscape(productFields)
}

type productPayload struct {
	Status  int `json:"status"`
	Product struct {
		Name        string   `json:"product_name"`
		Description string   `json:"generic_name"`
		Tags        []string `json:"categories_hierarchy"`
	} `json:"product"`
}

// decodeProduct turns a 2xx body into a success or not-found result.
func decodeProduct(body io.Reader) (Result, error) {
	var payload productPayload
	if err := json.NewDecoder(io.LimitReader(body, maxResponseBytes)).Decode(&payload); err != nil {
		return Result{Status: StatusUpstreamFailure}, fmt.Errorf("decode product: %w", err)
	}

	if payload.Status != 1 {
		return Result{Status: StatusNotFound}, nil
	}

	return Result{
		Status: StatusSuccess,
		Product: Product{
			Name:        strings.TrimSpace(payload.Product.Name),
			Description: strings.TrimSpace(payload.Product.Description),
			Tags:        categoryTags(payload.Product.Tags),
		},
	}, nil
}

// categoryTags strips the language prefix from each category and drops blanks.
func categoryTags(categories []string) []string {
	if len(categories) == 0 {
		return nil
	}

	tags := make([]string, 0, len(categories))
	for _, category := range categories {
		tag := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(category), "en:"))
		if tag != "" {
			tags = append(tags, tag)
		}
	}

	if len(tags) == 0 {
		return nil
	}

	return tags
}

// retryableTransport reports a transport failure worth retrying. Cancellation
// and timeouts are terminal: the caller has already waited the request budget.
// Everything else in the connect phase, including DNS and TLS failures, gets
// the same brief retry as a refused or reset connection.
func retryableTransport(err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}

	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return false
	}

	return true
}

func defaultTransport() *http.Transport {
	return &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   3 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          10,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
}

func sleep(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
