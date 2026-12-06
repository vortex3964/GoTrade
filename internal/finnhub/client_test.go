package finnhub

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testClient(url string) *Client {
	return NewClient("test-token", 55, WithBaseURL(url))
}

func TestQuoteAndAuthHeader(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/quote" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.URL.Query().Get("symbol") != "AAPL" {
			t.Errorf("symbol = %q", r.URL.Query().Get("symbol"))
		}
		if got := r.Header.Get("X-Finnhub-Token"); got != "test-token" {
			t.Errorf("token header = %q", got)
		}
		if strings.Contains(r.URL.RawQuery, "test-token") {
			t.Error("token leaked into URL")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"c":101.5,"d":1.5,"dp":1.5,"h":102,"l":99,"o":100,"pc":100,"t":1700000000}`))
	}))
	defer server.Close()

	client := testClient(server.URL)
	quote, err := client.Quote(context.Background(), "aapl")
	if err != nil {
		t.Fatal(err)
	}
	if quote.Current != 101.5 || quote.Percent != 1.5 {
		t.Fatalf("unexpected quote: %+v", quote)
	}
	if !quote.Valid() {
		t.Fatal("quote should be valid")
	}
}

func TestUnauthorized(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"Invalid API key"}`))
	}))
	defer server.Close()
	_, err := testClient(server.URL).Quote(context.Background(), "AAPL")
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("err = %v", err)
	}
}

func TestMetricsForbiddenIsHandled(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"You don't have access to this resource."}`))
	}))
	defer server.Close()
	metrics, err := testClient(server.URL).Metrics(context.Background(), "AAPL")
	if err != nil {
		t.Fatalf("expected graceful handling, got %v", err)
	}
	if !metrics.Unavailable {
		t.Fatal("expected Unavailable")
	}
}

func TestMetricsParse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{
			"symbol":"AAPL",
			"metricType":"all",
			"metric":{"peTTM":31.2,"beta":"1.24","52WeekHigh":"250.5","grossMarginTTM":46.2,"bad":"n/a"}
		}`))
	}))
	defer server.Close()
	metrics, err := testClient(server.URL).Metrics(context.Background(), "AAPL")
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := metrics.Get(MetricPE); !ok || v != 31.2 {
		t.Fatalf("pe = %v ok=%v", v, ok)
	}
	if v, ok := metrics.Get(MetricBeta); !ok || v != 1.24 {
		t.Fatalf("beta = %v ok=%v", v, ok)
	}
	if _, ok := metrics.Get("bad"); ok {
		t.Fatal("non-numeric metric should be skipped")
	}
}

func TestRateLimitRetries(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"rate limit"}`))
			return
		}
		_, _ = w.Write([]byte(`{"c":100,"d":1,"dp":1,"h":101,"l":99,"o":99,"pc":99,"t":1700000000}`))
	}))
	defer server.Close()
	start := time.Now()
	quote, err := testClient(server.URL).Quote(context.Background(), "AAPL")
	if err != nil {
		t.Fatal(err)
	}
	if quote.Current != 100 {
		t.Fatalf("quote = %+v", quote)
	}
	if calls.Load() != 2 {
		t.Fatalf("calls = %d", calls.Load())
	}
	if time.Since(start) < 900*time.Millisecond {
		t.Fatal("expected the client to honor Retry-After")
	}
}

func TestNewsParamsAndDecode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/news" {
			t.Errorf("path = %s", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("category") != "general" || q.Get("minId") != "42" {
			t.Errorf("unexpected params: %s", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`[{"category":"TOP NEWS","datetime":1700000000,"headline":"Hello","id":43,"source":"Wire","summary":"S","url":"https://example.com"}]`))
	}))
	defer server.Close()
	items, err := testClient(server.URL).MarketNews(context.Background(), "general", 42)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID != 43 || items[0].Headline != "Hello" {
		t.Fatalf("items = %+v", items)
	}
}
