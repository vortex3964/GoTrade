package market

import (
	_ "embed"
	"encoding/csv"
	"sort"
	"strings"
)

//go:embed data/sp500.csv
var sp500CSV string

// Instrument is the static local metadata for a symbol.
type Instrument struct {
	Symbol   string
	Name     string
	Sector   string
	Industry string
	Index    bool
	Focus    bool
}

// Universe is the embedded S&P 500 scan universe plus a curated focus set.
type Universe struct {
	bySymbol map[string]Instrument
	sp500    []Instrument
	focus    []Instrument
	index    map[string]bool
	focusSet map[string]bool
	sp500Set map[string]bool
}

var indexSymbols = []string{"SPY", "QQQ", "DIA", "IWM"}

// focusSymbols intentionally spans mega-cap leadership, high-beta names and
// index proxies. These receive fast polling; the full S&P 500 is scanned
// more slowly in the background.
var focusSymbols = []string{
	"SPY", "QQQ", "DIA", "IWM",
	"AAPL", "MSFT", "NVDA", "AMZN", "GOOGL", "META", "TSLA", "AVGO",
	"BRK.B", "JPM", "LLY", "XOM", "WMT", "V", "ORCL", "NFLX",
	"AMD", "PLTR", "COIN", "MSTR", "SMCI", "SOFI", "HOOD", "RIVN",
	"ARM", "TSM", "MU", "UBER", "DIS", "BA", "GS", "CRWD",
}

var extraInstruments = []Instrument{
	{Symbol: "SPY", Name: "SPDR S&P 500 ETF Trust", Sector: "Index", Industry: "Large Blend ETF", Index: true},
	{Symbol: "QQQ", Name: "Invesco QQQ Trust", Sector: "Index", Industry: "Large Growth ETF", Index: true},
	{Symbol: "DIA", Name: "SPDR Dow Jones Industrial Average ETF", Sector: "Index", Industry: "Large Value ETF", Index: true},
	{Symbol: "IWM", Name: "iShares Russell 2000 ETF", Sector: "Index", Industry: "Small Blend ETF", Index: true},
	{Symbol: "MSTR", Name: "Strategy Inc.", Sector: "Information Technology", Industry: "Application Software"},
	{Symbol: "SOFI", Name: "SoFi Technologies, Inc.", Sector: "Financials", Industry: "Consumer Finance"},
	{Symbol: "HOOD", Name: "Robinhood Markets, Inc.", Sector: "Financials", Industry: "Investment Banking & Brokerage"},
	{Symbol: "RIVN", Name: "Rivian Automotive, Inc.", Sector: "Consumer Discretionary", Industry: "Automobile Manufacturers"},
	{Symbol: "ARM", Name: "Arm Holdings plc", Sector: "Information Technology", Industry: "Semiconductors"},
	{Symbol: "TSM", Name: "Taiwan Semiconductor Manufacturing", Sector: "Information Technology", Industry: "Semiconductors"},
}

// largeCapScanOrder puts recognizable, heavily traded constituents at the
// front of the background scan. Unknown or delisted symbols are ignored.
var largeCapScanOrder = []string{
	"AAPL", "MSFT", "NVDA", "AMZN", "GOOGL", "META", "AVGO", "TSLA", "BRK.B",
	"JPM", "LLY", "V", "XOM", "WMT", "ORCL", "MA", "NFLX", "COST", "HD",
	"PG", "JNJ", "ABBV", "BAC", "KO", "CRM", "AMD", "MRK", "CVX", "ADBE",
	"PEP", "TMO", "LIN", "CSCO", "ACN", "MCD", "ABT", "WFC", "INTU", "QCOM",
	"TXN", "DHR", "AMGN", "CAT", "IBM", "PM", "GE", "RTX", "NOW", "ISRG",
	"PFE", "UBER", "UNH", "DIS", "SPGI", "GS", "BKNG", "AXP", "MS", "NEE",
	"T", "VZ", "LOW", "BLK", "PLD", "SYK", "ETN", "TJX", "CEG", "MU",
	"ADI", "LRCX", "KLAC", "REGN", "VRTX", "PGR", "APH", "MDT", "CB", "FI",
	"SO", "DUK", "BMY", "SCHW", "BA", "PLTR", "COIN", "SMCI", "CRWD", "PANW",
	"SNOW", "MRVL", "PANW", "ANET", "APO", "KKR", "PGR", "WELL", "SPG",
	"EQIX", "PSA", "CI", "ELV", "MDLZ", "ADP", "MMC", "AON", "ICE", "CME",
	"USB", "PNC", "TFC", "COF", "GD", "LMT", "NOC", "EMR", "ETR", "XEL",
	"OXY", "SLB", "COP", "EOG", "MPC", "PSX", "VLO", "WMB", "KMI", "OKE",
	"MAR", "HLT", "ABNB", "LULU", "SBUX", "MCD", "YUM", "CMG", "ORLY",
	"AZO", "ROST", "TGT", "DG", "DLTR", "KHC", "MDLZ", "GIS", "HSY",
	"MO", "PM", "CL", "KMB", "EL", "NKE", "LULU", "F", "GM", "TSLA",
	"DE", "HON", "UPS", "FDX", "UNP", "CSX", "NSC", "WM", "RSG",
	"AMT", "CCI", "DLR", "VICI", "O", "PLD", "SPG", "PSA", "EQIX",
	"T", "VZ", "TMUS", "CHTR", "CMCSA", "DIS", "NFLX", "PARA", "WBD",
	"GOOG", "META", "SNAP", "PINS", "RDDT", "SPOT", "UBER", "LYFT", "DASH",
}

// NewUniverse parses the embedded constituent snapshot.
func NewUniverse() (*Universe, error) {
	u := &Universe{
		bySymbol: make(map[string]Instrument, 520),
		index:    make(map[string]bool, len(indexSymbols)),
		focusSet: make(map[string]bool, len(focusSymbols)),
		sp500Set: make(map[string]bool, 503),
	}
	for _, sym := range indexSymbols {
		u.index[sym] = true
	}
	for _, sym := range focusSymbols {
		u.focusSet[sym] = true
	}

	reader := csv.NewReader(strings.NewReader(sp500CSV))
	reader.FieldsPerRecord = -1
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) < 2 {
		return nil, errEmptyUniverse
	}
	for _, row := range rows[1:] {
		if len(row) < 3 {
			continue
		}
		sym := strings.ToUpper(strings.TrimSpace(row[0]))
		if sym == "" {
			continue
		}
		inst := Instrument{
			Symbol:   sym,
			Name:     strings.TrimSpace(row[1]),
			Sector:   strings.TrimSpace(row[2]),
			Industry: strings.TrimSpace(row[3]),
			Index:    u.index[sym],
			Focus:    u.focusSet[sym],
		}
		u.bySymbol[sym] = inst
		u.sp500 = append(u.sp500, inst)
		u.sp500Set[sym] = true
	}
	// Extra instruments include ETFs and notable non-constituents.
	for _, inst := range extraInstruments {
		inst.Index = u.index[inst.Symbol]
		inst.Focus = u.focusSet[inst.Symbol]
		if _, exists := u.bySymbol[inst.Symbol]; !exists {
			u.bySymbol[inst.Symbol] = inst
		}
	}

	rank := make(map[string]int, len(largeCapScanOrder))
	for i, sym := range largeCapScanOrder {
		if _, seen := rank[sym]; !seen {
			rank[sym] = i
		}
	}
	scanOrder := append([]Instrument(nil), u.sp500...)
	sort.SliceStable(scanOrder, func(i, j int) bool {
		ri, iOK := rank[scanOrder[i].Symbol]
		rj, jOK := rank[scanOrder[j].Symbol]
		switch {
		case iOK && jOK:
			if ri != rj {
				return ri < rj
			}
		case iOK:
			return true
		case jOK:
			return false
		}
		return scanOrder[i].Symbol < scanOrder[j].Symbol
	})
	u.sp500 = scanOrder

	for _, sym := range focusSymbols {
		inst, ok := u.bySymbol[sym]
		if !ok {
			// Focus symbols outside the embedded list still need metadata.
			inst = Instrument{Symbol: sym, Name: sym, Sector: "Other"}
			u.bySymbol[sym] = inst
		}
		inst.Focus = true
		u.focus = append(u.focus, inst)
	}
	return u, nil
}

// Lookup returns metadata for a symbol.
func (u *Universe) Lookup(symbol string) (Instrument, bool) {
	inst, ok := u.bySymbol[strings.ToUpper(strings.TrimSpace(symbol))]
	return inst, ok
}

// Focus returns the fast-polling universe in display order.
func (u *Universe) Focus() []Instrument {
	return append([]Instrument(nil), u.focus...)
}

// SP500 returns all constituents in background-scan priority order.
func (u *Universe) SP500() []Instrument {
	return append([]Instrument(nil), u.sp500...)
}

// IsSP500 reports whether a symbol is in the embedded constituent list.
func (u *Universe) IsSP500(symbol string) bool {
	return u.sp500Set[strings.ToUpper(strings.TrimSpace(symbol))]
}

// SP500Count returns the number of embedded constituents.
func (u *Universe) SP500Count() int { return len(u.sp500) }

// Symbols returns every known symbol. The order is focus, then the remaining
// S&P 500 constituents.
func (u *Universe) Symbols() []string {
	seen := make(map[string]bool, len(u.bySymbol))
	out := make([]string, 0, len(u.bySymbol))
	for _, inst := range u.focus {
		if !seen[inst.Symbol] {
			seen[inst.Symbol] = true
			out = append(out, inst.Symbol)
		}
	}
	for _, inst := range u.sp500 {
		if !seen[inst.Symbol] {
			seen[inst.Symbol] = true
			out = append(out, inst.Symbol)
		}
	}
	return out
}

// SearchLocal finds symbols by ticker prefix or company-name substring.
func (u *Universe) SearchLocal(query string, limit int) []Instrument {
	q := strings.ToUpper(strings.TrimSpace(query))
	if q == "" || limit <= 0 {
		return nil
	}
	type scored struct {
		inst  Instrument
		score int
	}
	var hits []scored
	for _, inst := range u.bySymbol {
		sym := strings.ToUpper(inst.Symbol)
		name := strings.ToUpper(inst.Name)
		score := 0
		switch {
		case sym == q:
			score = 100
		case strings.HasPrefix(sym, q):
			score = 80
		case strings.Contains(name, q):
			score = 50
		case strings.Contains(sym, q):
			score = 30
		default:
			continue
		}
		if inst.Focus {
			score += 10
		}
		hits = append(hits, scored{inst, score})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].inst.Symbol < hits[j].inst.Symbol
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]Instrument, len(hits))
	for i, hit := range hits {
		out[i] = hit.inst
	}
	return out
}

var errEmptyUniverse = &universeError{"embedded S&P 500 data is empty"}

type universeError struct{ msg string }

func (e *universeError) Error() string { return e.msg }
