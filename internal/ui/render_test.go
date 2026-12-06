package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/x/ansi"
	"github.com/vortex3964/GoTrade/internal/finnhub"
	"github.com/vortex3964/GoTrade/internal/market"
)

func testModel(t *testing.T) *Model {
	t.Helper()
	u, err := market.NewUniverse()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	focus := u.Focus()
	watch := []string{"NVDA", "AAPL", "MSFT", "TSLA", "AMD", "SPY"}
	quotes := make(map[string]market.QuoteView)
	for i, inst := range focus {
		pct := float64((i%9)-4) * 0.73
		prev := 100 + float64(i)*3
		current := prev * (1 + pct/100)
		q := finnhub.Quote{
			Current: current, PrevClose: prev, Open: prev * 0.997,
			High: current + 1.7, Low: current - 1.4, Change: current - prev,
			Percent: pct, Timestamp: now.Unix(),
		}
		quotes[inst.Symbol] = market.QuoteView{Quote: q, At: now.Add(-time.Duration(i) * time.Minute)}
	}
	for i, inst := range u.SP500()[:24] {
		pct := float64((i%11)-5) * 0.4
		prev := 40 + float64(i)
		q := finnhub.Quote{Current: prev * (1 + pct/100), PrevClose: prev, Open: prev, High: prev * 1.02, Low: prev * 0.98, Percent: pct}
		quotes[inst.Symbol] = market.QuoteView{Quote: q, At: now.Add(-time.Duration(i) * 2 * time.Minute)}
	}
	history := map[string][]market.Point{
		"NVDA": {{T: now.Add(-10 * time.Minute).Unix(), P: 100}, {T: now.Add(-5 * time.Minute).Unix(), P: 103}, {T: now.Unix(), P: 101}},
		"SPY":  {{T: now.Add(-10 * time.Minute).Unix(), P: 100}, {T: now.Unix(), P: 102}},
	}
	profiles := map[string]finnhub.Profile{
		"NVDA": {Name: "NVIDIA Corporation", Exchange: "NASDAQ NMS - GLOBAL MARKET", Industry: "Semiconductors", Country: "US", IPO: "1999-01-22", WebURL: "https://www.nvidia.com", ShareOutstanding: 24100, MarketCapitalization: 3_350_000},
		"MSFT": {Name: "Microsoft Corporation", Exchange: "NASDAQ", Industry: "Software", Country: "US"},
	}
	metrics := map[string]finnhub.Metrics{
		"NVDA": {
			Symbol: "NVDA", FetchedAt: now,
			Values: map[string]float64{
				finnhub.MetricPE: 31.2, finnhub.MetricForwardPE: 28.4, finnhub.MetricPB: 28.8,
				finnhub.MetricBeta: 2.4, finnhub.MetricRevenueGrowth: 93.3, finnhub.MetricGrossMargin: 74.9,
				finnhub.MetricNetMargin: 62.5, finnhub.MetricROE: 106.7, finnhub.MetricAvgVol3M: 176.3,
				finnhub.Metric52WeekHigh: 243.37, finnhub.Metric52WeekLow: 124.5, finnhub.MetricCurrentRatio: 3.9,
			},
		},
		"MSFT": {
			Symbol: "MSFT", FetchedAt: now,
			Values: map[string]float64{
				finnhub.MetricPE: 35.4, finnhub.MetricRevenueGrowth: 15.3, finnhub.MetricGrossMargin: 68.1,
				finnhub.MetricBeta: 0.9, finnhub.Metric52WeekHigh: 520, finnhub.Metric52WeekLow: 340,
			},
		},
	}
	news := []market.NewsView{
		{News: finnhub.News{ID: 1, Feed: "general", Category: "TOP NEWS", Datetime: now.Add(-time.Hour).Unix(), Headline: "Stocks climb as chipmakers rally", Source: "Reuters", Summary: "A broad rally lifted semiconductor shares.", URL: "https://example.com/1"}},
		{News: finnhub.News{ID: 2, Feed: "merger", Category: "M&A", Datetime: now.Add(-2 * time.Hour).Unix(), Headline: "Two industrial groups agree to merge", Source: "Bloomberg", Summary: "The deal is expected to close next year."}},
		{News: finnhub.News{ID: 3, Feed: "general", Category: "BUSINESS", Datetime: now.Add(-3 * time.Hour).Unix(), Headline: "Fed officials signal patience", Source: "CNBC", Summary: "Markets are watching the next meeting."}},
	}
	companyNews := []market.NewsView{
		{News: finnhub.News{ID: 4, Feed: "company", Category: "COMPANY", Datetime: now.Add(-30 * time.Minute).Unix(), Headline: "Nvidia announces a new platform", Source: "Yahoo", Summary: "The company detailed its next generation."}, Company: true},
	}
	snap := market.Snapshot{
		Now: now, Quotes: quotes, History: history, Profiles: profiles, Metrics: metrics,
		Focus: focus, Watchlist: watch, Active: "NVDA", Compare: "MSFT",
		ActiveInstrument: u.Focus()[0], CompareInstrument: market.Instrument{Symbol: "MSFT", Name: "Microsoft"},
		Dynamic: map[string]market.Instrument{},
		News:    news, CompanyNews: companyNews,
		Market: finnhub.MarketStatus{Exchange: "US", Session: "", IsOpen: false}, MarketAt: now,
		Scan:     market.ScanProgress{Total: u.SP500Count(), Quoted: 24, Fresh: 20, StartedAt: now.Add(-time.Hour)},
		Rate:     finnhub.RateStats{Limit: 55, Used: 12, Remaining: 43, Total: 120, InFlight: 1},
		ReadNews: map[string]bool{"2": true}, CacheSavedAt: now, HasCache: true,
		StartedAt: now.Add(-time.Hour), LastSuccess: now, MarketNewsAt: now,
		CompanyNewsAt: now, CompanyNewsFor: "NVDA",
	}
	ti := textinput.New()
	ti.Width = 50
	m := &Model{
		universe: u, snap: snap, now: now, width: 150, height: 44,
		view: viewPulse, prevView: viewPulse, spSort: market.SortChangeDesc,
		search: searchModel{input: ti}, autoMarked: map[int64]bool{},
	}
	m.search.items = []searchItem{{Symbol: "NVDA", Name: "NVIDIA Corporation", Detail: "Information Technology"}}
	m.search.local = m.search.items
	return m
}

func TestViewsFitTerminal(t *testing.T) {
	m := testModel(t)
	sizes := []struct{ w, h int }{
		{150, 44}, {120, 34}, {100, 30}, {80, 24}, {64, 18},
	}
	views := []viewID{viewPulse, viewSP500, viewWatchlist, viewNews, viewDetail}
	for _, size := range sizes {
		for _, view := range views {
			m.width, m.height = size.w, size.h
			m.view = view
			m.overlay = overlayNone
			m.pulseCursor = 3
			m.spCursor = 2
			m.spSelected = ""
			m.watchCursor = 1
			m.newsCursor = 1
			m.newsFilter = 0
			m.detailScroll = 0
			out := m.View()
			assertScreen(t, out, size.w, size.h, string(rune('A'+view)))
		}
	}
	m.overlay = overlayHelp
	m.width, m.height = 150, 44
	assertScreen(t, m.View(), 150, 44, "help")
	m.overlay = overlaySearch
	m.search.mode = searchSymbol
	m.search.items = []searchItem{{Symbol: "NVDA", Name: "NVIDIA Corporation", Detail: "Information Technology"}}
	assertScreen(t, m.View(), 150, 44, "search")
}

func TestTooSmallScreen(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 50, 12
	assertScreen(t, m.View(), 50, 12, "small")
}

func assertScreen(t *testing.T, out string, width, height int, label string) {
	t.Helper()
	lines := strings.Split(out, "\n")
	if len(lines) != height {
		t.Fatalf("%s: height=%d want %d", label, len(lines), height)
	}
	for i, line := range lines {
		if got := ansi.StringWidth(line); got != width {
			t.Fatalf("%s line %d: width=%d want %d: %q", label, i, got, width, line)
		}
	}
}
