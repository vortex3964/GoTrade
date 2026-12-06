// Package finnhub is a small, rate-limit-aware client for the free Finnhub
// endpoints used by GoTrade.
package finnhub

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Quote is Finnhub's /quote payload. Timestamp is Unix seconds.
type Quote struct {
	Open      float64 `json:"o"`
	High      float64 `json:"h"`
	Low       float64 `json:"l"`
	Current   float64 `json:"c"`
	PrevClose float64 `json:"pc"`
	Change    float64 `json:"d"`
	Percent   float64 `json:"dp"`
	Timestamp int64   `json:"t"`
}

// Valid reports whether the response contains a usable price.
func (q Quote) Valid() bool { return q.Current > 0 && q.PrevClose >= 0 }

// RangePercent is the intraday high-low range as a percentage of the
// previous close. It is the volatility measure used by the UI.
func (q Quote) RangePercent() float64 {
	if q.PrevClose <= 0 || q.High <= 0 || q.Low <= 0 || q.High < q.Low {
		return 0
	}
	return (q.High - q.Low) / q.PrevClose * 100
}

// GapPercent is the opening gap versus the previous close.
func (q Quote) GapPercent() float64 {
	if q.PrevClose <= 0 || q.Open <= 0 {
		return 0
	}
	return (q.Open - q.PrevClose) / q.PrevClose * 100
}

// RangePosition is 0 at the daily low and 1 at the daily high. Values are
// clamped when a quote sits outside the reported range (which happens with
// delayed or consolidated feeds).
func (q Quote) RangePosition() float64 {
	if q.High <= q.Low {
		return 0.5
	}
	p := (q.Current - q.Low) / (q.High - q.Low)
	return clamp(p, 0, 1)
}

// Profile is a subset of /stock/profile2.
type Profile struct {
	Country              string  `json:"country"`
	Currency             string  `json:"currency"`
	Exchange             string  `json:"exchange"`
	Name                 string  `json:"name"`
	Ticker               string  `json:"ticker"`
	IPO                  string  `json:"ipo"`
	MarketCapitalization float64 `json:"marketCapitalization"` // millions USD
	ShareOutstanding     float64 `json:"shareOutstanding"`
	Logo                 string  `json:"logo"`
	Phone                string  `json:"phone"`
	WebURL               string  `json:"weburl"`
	Industry             string  `json:"finnhubIndustry"`
}

// Valid reports whether the profile holds a company name.
func (p Profile) Valid() bool { return p.Name != "" }

// Metrics is a normalized view of /stock/metric?metric=all.
type Metrics struct {
	Symbol      string             `json:"symbol"`
	Values      map[string]float64 `json:"values,omitempty"`
	FetchedAt   time.Time          `json:"fetched_at"`
	Unavailable bool               `json:"unavailable,omitempty"` // e.g. endpoint not part of the free plan
}

// Get returns a metric and whether it was present.
func (m Metrics) Get(key string) (float64, bool) {
	if m.Values == nil {
		return 0, false
	}
	v, ok := m.Values[key]
	return v, ok
}

// Metric keys used by the UI. Finnhub occasionally changes or omits these;
// missing values are always rendered as an em dash.
const (
	MetricPE              = "peTTM"
	MetricForwardPE       = "forwardPE"
	MetricPB              = "pbAnnual"
	MetricPS              = "psTTM"
	MetricBeta            = "beta"
	MetricDividendYield   = "dividendYieldIndicatedAnnual"
	MetricEPS             = "epsTTM"
	MetricEPSGrowth       = "epsGrowthTTMYoy"
	MetricRevenueGrowth   = "revenueGrowthTTMYoy"
	MetricGrossMargin     = "grossMarginTTM"
	MetricOperatingMargin = "operatingMarginTTM"
	MetricNetMargin       = "netProfitMarginTTM"
	MetricROE             = "roeTTM"
	MetricROA             = "roaTTM"
	Metric52WeekHigh      = "52WeekHigh"
	Metric52WeekLow       = "52WeekLow"
	MetricAvgVol10D       = "10DayAverageTradingVolume"
	MetricAvgVol3M        = "3MonthAverageTradingVolume"
	MetricYTDReturn       = "yearToDatePriceReturnDaily"
	MetricMonthReturn     = "monthToDatePriceReturnDaily"
	Metric52WeekReturn    = "52WeekPriceReturnDaily"
	MetricMarketCap       = "marketCapitalization"
	MetricCurrentRatio    = "currentRatioAnnual"
	MetricDebtEquity      = "totalDebt/totalEquityAnnual"
)

// MetricDate returns date-like metrics that Finnhub sends as strings. They
// are not part of Values because they cannot be plotted.
func MetricDate(raw map[string]any, key string) string {
	if raw == nil {
		return ""
	}
	if value, ok := raw[key].(string); ok {
		return value
	}
	return ""
}

// ParseMetrics converts Finnhub's free-form metric map into finite numbers.
func ParseMetrics(symbol string, raw map[string]any) Metrics {
	values := make(map[string]float64, len(raw))
	for key, value := range raw {
		switch v := value.(type) {
		case float64:
			if finite(v) {
				values[key] = v
			}
		case float32:
			f := float64(v)
			if finite(f) {
				values[key] = f
			}
		case int:
			values[key] = float64(v)
		case int64:
			values[key] = float64(v)
		case string:
			if f, err := strconv.ParseFloat(v, 64); err == nil && finite(f) {
				values[key] = f
			}
		}
	}
	return Metrics{Symbol: symbol, Values: values}
}

// RawMetrics mirrors the /stock/metric response body.
type RawMetrics struct {
	Symbol     string         `json:"symbol"`
	MetricType string         `json:"metricType"`
	Metric     map[string]any `json:"metric"`
}

// SearchResult is one /search match.
type SearchResult struct {
	Description   string `json:"description"`
	DisplaySymbol string `json:"displaySymbol"`
	Symbol        string `json:"symbol"`
	Type          string `json:"type"`
}

// SearchResponse mirrors /search.
type SearchResponse struct {
	Count  int            `json:"count"`
	Result []SearchResult `json:"result"`
}

// MarketStatus mirrors /stock/market-status.
type MarketStatus struct {
	Exchange  string `json:"exchange"`
	Timezone  string `json:"timezone"`
	Session   string `json:"session"`
	Holiday   string `json:"holiday"`
	IsOpen    bool   `json:"isOpen"`
	Timestamp int64  `json:"t"`
}

// SessionLabel returns a compact display label.
func (m MarketStatus) SessionLabel() string {
	if m.Holiday != "" && !m.IsOpen {
		return "HOLIDAY"
	}
	if m.IsOpen {
		if m.Session == "regular" || m.Session == "" {
			return "MARKET OPEN"
		}
		return "MARKET OPEN"
	}
	switch m.Session {
	case "pre-market":
		return "PRE-MARKET"
	case "post-market":
		return "AFTER HOURS"
	case "regular":
		return "MARKET OPEN"
	default:
		return "MARKET CLOSED"
	}
}

// News is a unified market/company news item. Feed is GoTrade-local: it
// records which request produced the story (general, merger, company) while
// Category preserves Finnhub's provider section such as "TOP NEWS".
type News struct {
	Category string `json:"category"`
	Feed     string `json:"feed,omitempty"`
	Datetime int64  `json:"datetime"`
	Headline string `json:"headline"`
	ID       int64  `json:"id"`
	Image    string `json:"image"`
	Related  string `json:"related"`
	Source   string `json:"source"`
	Summary  string `json:"summary"`
	URL      string `json:"url"`
}

// Age returns how long ago the story was published.
func (n News) Age(now time.Time) time.Duration {
	if n.Datetime <= 0 {
		return 0
	}
	age := now.Sub(time.Unix(n.Datetime, 0))
	if age < 0 {
		return 0
	}
	return age
}

// DedupeNews combines story lists and removes duplicate IDs and syndicated
// headlines while preserving newest-first order.
func DedupeNews(lists ...[]News) []News {
	seen := make(map[int64]bool)
	seenTitles := make(map[string]bool)
	var out []News
	for _, list := range lists {
		for _, item := range list {
			if item.Headline == "" || seen[item.ID] {
				continue
			}
			titleKey := strings.ToLower(strings.TrimSpace(item.Headline)) + "|" + strings.ToLower(strings.TrimSpace(item.Source))
			if seenTitles[titleKey] {
				continue
			}
			seen[item.ID] = true
			seenTitles[titleKey] = true
			out = append(out, item)
		}
	}
	SortNews(out)
	return out
}

// SortNews orders newest first.
func SortNews(items []News) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Datetime == items[j].Datetime {
			return items[i].ID > items[j].ID
		}
		return items[i].Datetime > items[j].Datetime
	})
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
