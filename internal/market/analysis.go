package market

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/vortex3964/GoTrade/internal/finnhub"
	"github.com/vortex3964/GoTrade/internal/format"
)

// Mover is a quote enriched with the relative and volatility measures used
// throughout the UI.
type Mover struct {
	Instrument Instrument
	Quote      finnhub.Quote
	At         time.Time
	Change     float64
	Range      float64
	Gap        float64
	VsSPY      float64
}

// Breadth summarizes tracked advancers and decliners.
type Breadth struct {
	Total      int
	Advancing  int
	Declining  int
	Unchanged  int
	PctGreen   float64
	AvgChange  float64
	Outperform int
}

// SectorPerf is an equal-weight view of the focus list by GICS sector.
type SectorPerf struct {
	Sector    string
	AvgChange float64
	Count     int
	Up        int
	Down      int
}

// MarketStats contains all derived pulse-view numbers.
type MarketStats struct {
	Movers       []Mover
	BySymbol     map[string]Mover
	Gainers      []Mover
	Losers       []Mover
	Volatile     []Mover
	Breadth      Breadth
	Sectors      []SectorPerf
	Leader       *Mover
	Laggard      *Mover
	SpyChange    float64
	SpyAvailable bool
	AvgRange     float64
}

// BuildMovers joins instruments with cached quotes. Invalid/missing quotes
// are skipped so every returned mover has displayable data.
func BuildMovers(instruments []Instrument, snap Snapshot) []Mover {
	spy, spyOK := snap.QuoteFor("SPY")
	spyChange := 0.0
	if spyOK {
		spyChange = spy.Quote.Percent
	}
	out := make([]Mover, 0, len(instruments))
	for _, inst := range instruments {
		qv, ok := snap.QuoteFor(inst.Symbol)
		if !ok {
			continue
		}
		q := qv.Quote
		out = append(out, Mover{
			Instrument: inst,
			Quote:      q,
			At:         qv.At,
			Change:     q.Percent,
			Range:      q.RangePercent(),
			Gap:        q.GapPercent(),
			VsSPY:      q.Percent - spyChange,
		})
	}
	return out
}

// AnalyzeFocus computes breadth, leaders, volatility and sector rotation for
// the fast-polling universe.
func AnalyzeFocus(snap Snapshot) MarketStats {
	movers := BuildMovers(snap.Focus, snap)
	stats := MarketStats{
		Movers:   movers,
		BySymbol: make(map[string]Mover, len(movers)),
	}
	spy, spyOK := snap.QuoteFor("SPY")
	if spyOK {
		stats.SpyChange = spy.Quote.Percent
		stats.SpyAvailable = true
	}
	for _, m := range movers {
		stats.BySymbol[m.Instrument.Symbol] = m
		if m.Instrument.Index {
			continue
		}
		stats.Breadth.Total++
		stats.Breadth.AvgChange += m.Change
		switch {
		case m.Change > 0.0005:
			stats.Breadth.Advancing++
		case m.Change < -0.0005:
			stats.Breadth.Declining++
		default:
			stats.Breadth.Unchanged++
		}
		if stats.SpyAvailable && m.Change > stats.SpyChange+0.0005 {
			stats.Breadth.Outperform++
		}
		stats.AvgRange += m.Range
	}
	if stats.Breadth.Total > 0 {
		stats.Breadth.AvgChange /= float64(stats.Breadth.Total)
		stats.Breadth.PctGreen = float64(stats.Breadth.Advancing) / float64(stats.Breadth.Total) * 100
		stats.AvgRange /= float64(stats.Breadth.Total)
	}

	stockMovers := make([]Mover, 0, len(movers))
	for _, mover := range movers {
		if !mover.Instrument.Index {
			stockMovers = append(stockMovers, mover)
		}
	}
	gainers := append([]Mover(nil), stockMovers...)
	sort.SliceStable(gainers, func(i, j int) bool { return gainers[i].Change > gainers[j].Change })
	for _, m := range gainers {
		if m.Change > 0 && len(stats.Gainers) < 5 {
			stats.Gainers = append(stats.Gainers, m)
		}
	}
	losers := append([]Mover(nil), stockMovers...)
	sort.SliceStable(losers, func(i, j int) bool { return losers[i].Change < losers[j].Change })
	for _, m := range losers {
		if m.Change < 0 && len(stats.Losers) < 5 {
			stats.Losers = append(stats.Losers, m)
		}
	}

	volatile := append([]Mover(nil), stockMovers...)
	sort.SliceStable(volatile, func(i, j int) bool { return volatile[i].Range > volatile[j].Range })
	stats.Volatile = volatile

	best, worst := bestWorst(movers)
	stats.Leader = best
	stats.Laggard = worst
	stats.Sectors = sectorPerformance(movers)
	return stats
}

func bestWorst(movers []Mover) (*Mover, *Mover) {
	var best, worst *Mover
	for i := range movers {
		m := &movers[i]
		if m.Instrument.Index {
			continue
		}
		if best == nil || m.Change > best.Change {
			best = m
		}
		if worst == nil || m.Change < worst.Change {
			worst = m
		}
	}
	return best, worst
}

func sectorPerformance(movers []Mover) []SectorPerf {
	type acc struct {
		sum float64
		n   int
		up  int
		dn  int
	}
	bySector := make(map[string]*acc)
	for _, m := range movers {
		if m.Instrument.Index {
			continue
		}
		sector := m.Instrument.Sector
		if sector == "" {
			sector = "Other"
		}
		a := bySector[sector]
		if a == nil {
			a = &acc{}
			bySector[sector] = a
		}
		a.sum += m.Change
		a.n++
		if m.Change > 0 {
			a.up++
		}
		if m.Change < 0 {
			a.dn++
		}
	}
	out := make([]SectorPerf, 0, len(bySector))
	for sector, a := range bySector {
		out = append(out, SectorPerf{
			Sector:    sector,
			AvgChange: float64(a.sum) / float64(a.n),
			Count:     a.n,
			Up:        a.up,
			Down:      a.dn,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].AvgChange == out[j].AvgChange {
			return out[i].Sector < out[j].Sector
		}
		return out[i].AvgChange > out[j].AvgChange
	})
	return out
}

// FocusBrief produces short, factual observations for the right rail. It
// deliberately avoids predictions or advice.
func FocusBrief(stats MarketStats) []string {
	var lines []string
	if stats.Breadth.Total == 0 {
		return []string{"Collecting the first quotes from the focus universe."}
	}
	lines = append(lines, fmt.Sprintf(
		"%d of %d tracked names are green (%.0f%%); average move %s.",
		stats.Breadth.Advancing, stats.Breadth.Total, stats.Breadth.PctGreen,
		format.Percent(stats.Breadth.AvgChange),
	))

	if stats.SpyAvailable {
		lines = append(lines, fmt.Sprintf(
			"SPY proxy is %s; %d tracked names are outperforming it.",
			format.Percent(stats.SpyChange), stats.Breadth.Outperform,
		))
	}
	if stats.Leader != nil && stats.Laggard != nil && stats.Leader.Instrument.Symbol != stats.Laggard.Instrument.Symbol {
		lines = append(lines, fmt.Sprintf(
			"%s leads at %s; %s lags at %s.",
			stats.Leader.Instrument.Symbol, format.Percent(stats.Leader.Change),
			stats.Laggard.Instrument.Symbol, format.Percent(stats.Laggard.Change),
		))
	}
	if len(stats.Volatile) > 0 && stats.Volatile[0].Range > 0 {
		v := stats.Volatile[0]
		lines = append(lines, fmt.Sprintf(
			"%s has the widest intraday range: %.1f%% (low %s / high %s).",
			v.Instrument.Symbol, v.Range, format.Price(v.Quote.Low), format.Price(v.Quote.High),
		))
	}
	if len(stats.Sectors) > 0 {
		best := stats.Sectors[0]
		worst := stats.Sectors[len(stats.Sectors)-1]
		if best.Sector != worst.Sector {
			lines = append(lines, fmt.Sprintf(
				"Sector tape: %s %s, %s %s.",
				best.Sector, format.Percent(best.AvgChange),
				worst.Sector, format.Percent(worst.AvgChange),
			))
		}
	}
	return lines
}

// SymbolBrief produces factual context for a stock detail page.
func SymbolBrief(snap Snapshot, symbol string) []string {
	qv, ok := snap.QuoteFor(symbol)
	if !ok {
		return []string{"Waiting for a valid quote from Finnhub."}
	}
	q := qv.Quote
	var lines []string
	if spy, ok := snap.QuoteFor("SPY"); ok {
		rel := q.Percent - spy.Quote.Percent
		lines = append(lines, fmt.Sprintf(
			"%s is %s versus SPY at %s — a %s relative move.",
			displaySymbol(symbol), format.Percent(q.Percent), format.Percent(spy.Quote.Percent), format.Points(rel),
		))
	} else {
		lines = append(lines, fmt.Sprintf("%s is %s on the day.", displaySymbol(symbol), format.Percent(q.Percent)))
	}
	position := q.RangePosition() * 100
	where := "middle third"
	if position >= 66.7 {
		where = "upper third"
	} else if position <= 33.3 {
		where = "lower third"
	}
	lines = append(lines, fmt.Sprintf(
		"Price sits at %.0f%% of today's range (%s–%s), in the %s.",
		position, format.Price(q.Low), format.Price(q.High), where,
	))
	if metrics, ok := snap.Metrics[symbol]; ok && !metrics.Unavailable {
		if high, ok := metrics.Get(finnhub.Metric52WeekHigh); ok {
			if low, ok := metrics.Get(finnhub.Metric52WeekLow); ok && high > 0 {
				lines = append(lines, fmt.Sprintf(
					"52-week envelope: %s–%s; current price is %.1f%% below the high.",
					format.Price(low), format.Price(high), maxFloat(0, (high-q.Current)/high*100),
				))
			}
		}
		var facts []string
		if pe, ok := metrics.Get(finnhub.MetricPE); ok {
			facts = append(facts, "P/E "+format.Ratio(pe))
		}
		if beta, ok := metrics.Get(finnhub.MetricBeta); ok {
			facts = append(facts, "beta "+format.Ratio(beta))
		}
		if grow, ok := metrics.Get(finnhub.MetricRevenueGrowth); ok {
			facts = append(facts, "revenue growth "+format.PctRaw(grow))
		}
		if len(facts) > 0 {
			lines = append(lines, strings.Join(facts, " · ")+".")
		}
	} else if metrics, ok := snap.Metrics[symbol]; ok && metrics.Unavailable {
		lines = append(lines, "Company metrics are not included in this Finnhub plan; quote and news remain live.")
	}
	if len(lines) > 4 {
		lines = lines[:4]
	}
	return lines
}

func displaySymbol(symbol string) string { return strings.ToUpper(strings.TrimSpace(symbol)) }

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

// SortMovers sorts in place by the requested key.
type SortKey int

const (
	SortChangeDesc SortKey = iota
	SortChangeAsc
	SortRangeDesc
	SortVsSPYDesc
	SortSymbol
)

// SortBy applies a stable sort to movers.
func SortBy(movers []Mover, key SortKey) {
	sort.SliceStable(movers, func(i, j int) bool {
		a, b := movers[i], movers[j]
		switch key {
		case SortChangeAsc:
			return a.Change < b.Change
		case SortRangeDesc:
			return a.Range > b.Range
		case SortVsSPYDesc:
			return a.VsSPY > b.VsSPY
		case SortSymbol:
			return a.Instrument.Symbol < b.Instrument.Symbol
		default:
			return a.Change > b.Change
		}
	})
}
