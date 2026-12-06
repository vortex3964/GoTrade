package finnhub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var (
	// ErrUnauthorized means the API key was rejected.
	ErrUnauthorized = errors.New("finnhub: unauthorized")
	// ErrForbidden means the key is valid but the endpoint is unavailable.
	ErrForbidden = errors.New("finnhub: forbidden")
	// ErrRateLimited means Finnhub returned HTTP 429.
	ErrRateLimited = errors.New("finnhub: rate limited")
)

// APIError is a structured HTTP error from Finnhub.
type APIError struct {
	Status  int
	Message string
	Premium bool
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("finnhub HTTP %d: %s", e.Status, e.Message)
	}
	return fmt.Sprintf("finnhub HTTP %d", e.Status)
}

// Is allows errors.Is(err, ErrUnauthorized) and friends.
func (e *APIError) Is(target error) bool {
	switch target {
	case ErrUnauthorized:
		return e.Status == http.StatusUnauthorized
	case ErrForbidden:
		return e.Status == http.StatusForbidden
	case ErrRateLimited:
		return e.Status == http.StatusTooManyRequests
	default:
		return false
	}
}

// Client is a small Finnhub REST client. The API token is only ever placed
// in the X-Finnhub-Token request header.
type Client struct {
	key       string
	baseURL   string
	http      *http.Client
	limiter   *Limiter
	userAgent string
}

// Option customizes a Client.
type Option func(*Client)

// WithBaseURL is used by tests and mirrors.
func WithBaseURL(base string) Option {
	return func(c *Client) { c.baseURL = strings.TrimRight(base, "/") }
}

// WithHTTPClient injects an HTTP client, primarily for tests.
func WithHTTPClient(client *http.Client) Option {
	return func(c *Client) {
		if client != nil {
			c.http = client
		}
	}
}

// WithLimiter shares a limiter across clients.
func WithLimiter(l *Limiter) Option {
	return func(c *Client) {
		if l != nil {
			c.limiter = l
		}
	}
}

// NewClient creates a Finnhub client with a conservative free-tier limiter.
func NewClient(key string, limit int, opts ...Option) *Client {
	c := &Client{
		key:     strings.TrimSpace(key),
		baseURL: "https://finnhub.io/api/v1",
		http: &http.Client{
			Timeout: 20 * time.Second,
			Transport: func() http.RoundTripper {
				base, ok := http.DefaultTransport.(*http.Transport)
				if !ok {
					return http.DefaultTransport
				}
				transport := base.Clone()
				transport.MaxIdleConns = 20
				transport.MaxIdleConnsPerHost = 10
				transport.IdleConnTimeout = 90 * time.Second
				return transport
			}(),
		},
		limiter:   NewLimiter(limit),
		userAgent: "GoTrade/" + "0.1",
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// RateStats exposes the client-side budget.
func (c *Client) RateStats() RateStats { return c.limiter.Stats() }

// Quote fetches a real-time quote.
func (c *Client) Quote(ctx context.Context, symbol string) (Quote, error) {
	var out Quote
	err := c.get(ctx, "/quote", url.Values{"symbol": {normalizeSymbol(symbol)}}, &out)
	return out, err
}

// Profile fetches company profile data.
func (c *Client) Profile(ctx context.Context, symbol string) (Profile, error) {
	var out Profile
	err := c.get(ctx, "/stock/profile2", url.Values{"symbol": {normalizeSymbol(symbol)}}, &out)
	return out, err
}

// Metrics fetches basic financials. On a free key this endpoint may be
// unavailable; callers should treat ErrForbidden as a capability signal.
func (c *Client) Metrics(ctx context.Context, symbol string) (Metrics, error) {
	var raw RawMetrics
	err := c.get(ctx, "/stock/metric", url.Values{
		"symbol": {normalizeSymbol(symbol)},
		"metric": {"all"},
	}, &raw)
	if err != nil {
		if errors.Is(err, ErrForbidden) {
			return Metrics{Symbol: normalizeSymbol(symbol), Unavailable: true}, nil
		}
		return Metrics{Symbol: normalizeSymbol(symbol)}, err
	}
	m := ParseMetrics(normalizeSymbol(symbol), raw.Metric)
	m.FetchedAt = time.Now()
	return m, nil
}

// MarketStatus fetches the exchange session.
func (c *Client) MarketStatus(ctx context.Context, exchange string) (MarketStatus, error) {
	var out MarketStatus
	err := c.get(ctx, "/stock/market-status", url.Values{"exchange": {exchange}}, &out)
	return out, err
}

// MarketNews fetches general market news. When minID is greater than zero,
// Finnhub returns only stories newer than that ID.
func (c *Client) MarketNews(ctx context.Context, category string, minID int64) ([]News, error) {
	params := url.Values{"category": {category}}
	if minID > 0 {
		params.Set("minId", strconv.FormatInt(minID, 10))
	}
	var out []News
	err := c.get(ctx, "/news", params, &out)
	return out, err
}

// CompanyNews fetches headlines for a symbol in an inclusive date range.
func (c *Client) CompanyNews(ctx context.Context, symbol string, from, to time.Time) ([]News, error) {
	var out []News
	err := c.get(ctx, "/company-news", url.Values{
		"symbol": {normalizeSymbol(symbol)},
		"from":   {from.Format("2006-01-02")},
		"to":     {to.Format("2006-01-02")},
	}, &out)
	return out, err
}

// Search looks up symbols.
func (c *Client) Search(ctx context.Context, query string) ([]SearchResult, error) {
	var raw SearchResponse
	err := c.get(ctx, "/search", url.Values{"q": {query}}, &raw)
	return raw.Result, err
}

func (c *Client) get(ctx context.Context, path string, params url.Values, dst any) error {
	if strings.TrimSpace(c.key) == "" {
		return fmt.Errorf("%w: no API key", ErrUnauthorized)
	}
	endpoint := c.baseURL + path
	if len(params) > 0 {
		endpoint += "?" + params.Encode()
	}

	const maxAttempts = 3
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		release, err := c.limiter.Acquire(ctx)
		if err != nil {
			return err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			release()
			return fmt.Errorf("build request: %w", err)
		}
		req.Header.Set("X-Finnhub-Token", c.key)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", c.userAgent)

		resp, err := c.http.Do(req)
		if err != nil {
			release()
			c.limiter.RecordError()
			lastErr = fmt.Errorf("finnhub request: %w", err)
			if attempt < maxAttempts && !errors.Is(err, context.Canceled) {
				if err := sleepContext(ctx, time.Duration(attempt)*600*time.Millisecond); err != nil {
					return err
				}
				continue
			}
			return lastErr
		}

		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		release()
		if readErr != nil {
			c.limiter.RecordError()
			lastErr = fmt.Errorf("read finnhub response: %w", readErr)
			if attempt < maxAttempts {
				continue
			}
			return lastErr
		}

		switch {
		case resp.StatusCode >= 200 && resp.StatusCode < 300:
			if len(body) == 0 {
				return nil
			}
			if err := json.Unmarshal(body, dst); err != nil {
				c.limiter.RecordError()
				return fmt.Errorf("decode finnhub response: %w", err)
			}
			return nil
		case resp.StatusCode == http.StatusTooManyRequests:
			c.limiter.RecordError()
			delay := retryAfter(resp.Header.Get("Retry-After"), 15*time.Second)
			c.limiter.Penalize(delay)
			lastErr = &APIError{Status: resp.StatusCode, Message: "rate limit reached"}
			if attempt < maxAttempts {
				// Acquire honors the global cooldown.
				continue
			}
			return lastErr
		case resp.StatusCode == http.StatusUnauthorized:
			c.limiter.RecordError()
			return &APIError{Status: resp.StatusCode, Message: "API key rejected"}
		case resp.StatusCode == http.StatusForbidden:
			c.limiter.RecordError()
			msg := apiMessage(body)
			if msg == "" {
				msg = "endpoint not included in the current plan"
			}
			return &APIError{Status: resp.StatusCode, Message: msg, Premium: true}
		case resp.StatusCode >= 500:
			c.limiter.RecordError()
			lastErr = &APIError{Status: resp.StatusCode, Message: apiMessage(body)}
			if attempt < maxAttempts {
				if err := sleepContext(ctx, time.Duration(attempt)*800*time.Millisecond); err != nil {
					return err
				}
				continue
			}
			return lastErr
		default:
			c.limiter.RecordError()
			return &APIError{Status: resp.StatusCode, Message: apiMessage(body)}
		}
	}
	if lastErr == nil {
		lastErr = errors.New("finnhub request failed")
	}
	return lastErr
}

func apiMessage(body []byte) string {
	var payload struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(body, &payload); err == nil && payload.Error != "" {
		return sanitize(payload.Error)
	}
	return sanitize(string(body))
}

func sanitize(value string) string {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\n", " "))
	if len(value) > 180 {
		value = value[:180] + "…"
	}
	return value
}

func retryAfter(header string, fallback time.Duration) time.Duration {
	header = strings.TrimSpace(header)
	if header == "" {
		return fallback
	}
	if seconds, err := strconv.Atoi(header); err == nil && seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	if at, err := http.ParseTime(header); err == nil {
		if wait := time.Until(at); wait > 0 {
			return wait
		}
	}
	return fallback
}

func normalizeSymbol(symbol string) string {
	return strings.ToUpper(strings.TrimSpace(symbol))
}
