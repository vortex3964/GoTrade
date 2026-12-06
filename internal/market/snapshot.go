package market

import (
	"time"

	"github.com/vortex3964/GoTrade/internal/finnhub"
)

// QuoteView is a cached quote plus local fetch timing.
type QuoteView struct {
	Quote       finnhub.Quote
	At          time.Time
	LastAttempt time.Time
}

// NewsView is a story with local read state.
type NewsView struct {
	finnhub.News
	Read    bool
	Company bool
}

// ScanProgress describes background S&P 500 quote coverage.
type ScanProgress struct {
	Total     int
	Quoted    int
	Fresh     int
	StartedAt time.Time
}

// Snapshot is an immutable copy of service state for the UI.
type Snapshot struct {
	Now time.Time

	Quotes   map[string]QuoteView
	Profiles map[string]finnhub.Profile
	Metrics  map[string]finnhub.Metrics
	History  map[string][]Point

	Focus     []Instrument
	Watchlist []string
	Active    string
	Compare   string

	ActiveInstrument  Instrument
	CompareInstrument Instrument
	Dynamic           map[string]Instrument

	News        []NewsView
	CompanyNews []NewsView

	Market   finnhub.MarketStatus
	MarketAt time.Time

	Scan     ScanProgress
	Rate     finnhub.RateStats
	ReadNews map[string]bool

	CacheSavedAt   time.Time
	HasCache       bool
	StartedAt      time.Time
	LastSuccess    time.Time
	MarketNewsAt   time.Time
	CompanyNewsAt  time.Time
	CompanyNewsFor string

	LastError   string
	LastErrorAt time.Time
	FatalError  string
}

// WatchSet returns an efficient membership view of the watchlist.
func (s Snapshot) WatchSet() map[string]bool {
	set := make(map[string]bool, len(s.Watchlist))
	for _, symbol := range s.Watchlist {
		set[symbol] = true
	}
	return set
}

// QuoteFor is a nil-safe quote lookup.
func (s Snapshot) QuoteFor(symbol string) (QuoteView, bool) {
	q, ok := s.Quotes[symbol]
	return q, ok && q.Quote.Valid()
}

// EventKind describes a push from the data service.
type EventKind int

const (
	EventQuotes EventKind = iota
	EventFundamentals
	EventNews
	EventMarket
	EventNotice
	EventFatal
)

// Event is a lightweight update signal. The UI re-reads Snapshot on receipt,
// which keeps the channel small and coalesces bursts naturally.
type Event struct {
	Kind    EventKind
	Symbol  string
	Message string
	At      time.Time
}
