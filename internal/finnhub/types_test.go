package finnhub

import (
	"testing"
	"time"
)

func TestQuoteDerivedValues(t *testing.T) {
	q := Quote{Open: 102, High: 110, Low: 98, Current: 105, PrevClose: 100, Percent: 5}
	if got := q.RangePercent(); got < 11.99 || got > 12.01 {
		t.Fatalf("range = %f", got)
	}
	if got := q.GapPercent(); got != 2 {
		t.Fatalf("gap = %f", got)
	}
	if got := q.RangePosition(); got < 0.583 || got > 0.584 {
		t.Fatalf("position = %f", got)
	}
	bad := Quote{Current: 0}
	if bad.Valid() {
		t.Fatal("zero quote should be invalid")
	}
}

func TestDedupeNews(t *testing.T) {
	now := time.Now()
	items := []News{
		{ID: 1, Datetime: now.Unix(), Headline: "Same headline", Source: "Reuters"},
		{ID: 1, Datetime: now.Unix(), Headline: "Same headline", Source: "Reuters"},
		{ID: 2, Datetime: now.Add(-time.Minute).Unix(), Headline: "Other", Source: "CNBC"},
		{ID: 3, Datetime: now.Add(-2 * time.Minute).Unix(), Headline: "Same headline", Source: "Reuters"},
	}
	out := DedupeNews(items)
	if len(out) != 2 {
		t.Fatalf("len = %d: %+v", len(out), out)
	}
	if out[0].ID != 1 {
		t.Fatalf("order = %+v", out)
	}
}

func TestParseMetrics(t *testing.T) {
	metrics := ParseMetrics("TEST", map[string]any{
		"peTTM": 12.5, "beta": "1.1", "bad": "n/a", "flag": true,
	})
	if v, ok := metrics.Get("peTTM"); !ok || v != 12.5 {
		t.Fatalf("pe = %v %v", v, ok)
	}
	if v, ok := metrics.Get("beta"); !ok || v != 1.1 {
		t.Fatalf("beta = %v %v", v, ok)
	}
	if _, ok := metrics.Get("bad"); ok {
		t.Fatal("bad metric included")
	}
}
