package market

import (
	"strings"
	"testing"
	"time"

	"github.com/vortex3964/GoTrade/internal/finnhub"
)

func q(current, prev, high, low, pct float64) finnhub.Quote {
	return finnhub.Quote{Current: current, PrevClose: prev, High: high, Low: low, Open: prev, Percent: pct}
}

func TestAnalyzeFocus(t *testing.T) {
	now := time.Now()
	focus := []Instrument{
		{Symbol: "SPY", Name: "SPDR S&P 500 ETF Trust", Sector: "Index", Index: true},
		{Symbol: "NVDA", Name: "NVIDIA Corporation", Sector: "Information Technology"},
		{Symbol: "AAPL", Name: "Apple Inc.", Sector: "Information Technology"},
		{Symbol: "JPM", Name: "JPMorgan Chase & Co.", Sector: "Financials"},
		{Symbol: "TSLA", Name: "Tesla, Inc.", Sector: "Consumer Discretionary"},
	}
	snap := Snapshot{
		Now:   now,
		Focus: focus,
		Quotes: map[string]QuoteView{
			"SPY":  {Quote: q(101, 100, 102, 99, 1), At: now},
			"NVDA": {Quote: q(104, 100, 108, 100, 4), At: now},
			"AAPL": {Quote: q(98, 100, 101, 97, -2), At: now},
			"JPM":  {Quote: q(100.5, 100, 101, 99, 0.5), At: now},
		},
	}
	stats := AnalyzeFocus(snap)
	if stats.Breadth.Total != 3 {
		t.Fatalf("breadth total = %d", stats.Breadth.Total)
	}
	if stats.Breadth.Advancing != 2 || stats.Breadth.Declining != 1 {
		t.Fatalf("breadth = %+v", stats.Breadth)
	}
	if stats.Leader == nil || stats.Leader.Instrument.Symbol != "NVDA" {
		t.Fatalf("leader = %+v", stats.Leader)
	}
	if stats.Laggard == nil || stats.Laggard.Instrument.Symbol != "AAPL" {
		t.Fatalf("laggard = %+v", stats.Laggard)
	}
	if len(stats.Volatile) == 0 || stats.Volatile[0].Instrument.Symbol != "NVDA" {
		t.Fatalf("volatile = %+v", stats.Volatile)
	}
	if len(stats.Sectors) < 2 || stats.Sectors[0].Sector != "Information Technology" {
		t.Fatalf("sectors = %+v", stats.Sectors)
	}
	if len(stats.Gainers) != 2 || len(stats.Losers) != 1 {
		t.Fatalf("gainers=%d losers=%d", len(stats.Gainers), len(stats.Losers))
	}
	if brief := strings.Join(FocusBrief(stats), " "); !strings.Contains(brief, "NVDA") {
		t.Fatalf("brief missing leader: %s", brief)
	}
	if brief := strings.Join(SymbolBrief(snap, "NVDA"), " "); !strings.Contains(brief, "NVIDIA") && !strings.Contains(brief, "NVDA") {
		t.Fatalf("symbol brief missing symbol: %s", brief)
	}
}

func TestBuildMoversSkipsMissing(t *testing.T) {
	now := time.Now()
	insts := []Instrument{{Symbol: "AAA"}, {Symbol: "BBB"}}
	snap := Snapshot{Now: now, Quotes: map[string]QuoteView{
		"AAA": {Quote: q(10, 9, 11, 9, 11.11), At: now},
	}}
	movers := BuildMovers(insts, snap)
	if len(movers) != 1 || movers[0].Instrument.Symbol != "AAA" {
		t.Fatalf("movers = %+v", movers)
	}
	SortBy(movers, SortChangeAsc)
}

func TestRelevantCompanyNews(t *testing.T) {
	profile := finnhub.Profile{Name: "NVIDIA Corporation"}
	items := []finnhub.News{
		{ID: 1, Headline: "Nvidia unveils a new platform", Source: "Reuters"},
		{ID: 2, Headline: "Healthcare stocks that keep raising guidance", Source: "Yahoo"},
		{ID: 3, Headline: "What the Fed means for chipmakers", Summary: "NVIDIA and rivals...", Source: "Yahoo"},
	}
	filtered := relevantCompanyNews("NVDA", Instrument{Symbol: "NVDA", Name: "NVIDIA Corporation"}, profile, items)
	if len(filtered) != 2 {
		t.Fatalf("filtered = %d: %+v", len(filtered), filtered)
	}
}
