package market

import (
	"time"

	"github.com/vortex3964/GoTrade/internal/finnhub"
	"github.com/vortex3964/GoTrade/internal/store"
)

const (
	cacheVersion    = 1
	maxHistory      = 260
	maxNewsPerFeed  = 140
	maxCompanyNews  = 40
	cacheMaxAge     = 7 * 24 * time.Hour
	newsCacheMaxAge = 14 * 24 * time.Hour
)

// Point is one live quote observation used to draw an intraday trace.
type Point struct {
	T int64   `json:"t"`
	P float64 `json:"p"`
}

type quoteEntry struct {
	Quote       finnhub.Quote `json:"quote"`
	At          time.Time     `json:"at"`
	LastAttempt time.Time     `json:"last_attempt,omitempty"`
}

type profileEntry struct {
	Profile     finnhub.Profile `json:"profile"`
	At          time.Time       `json:"at"`
	Unavailable bool            `json:"unavailable,omitempty"`
}

type categoryNews struct {
	Items       []finnhub.News `json:"items"`
	At          time.Time      `json:"at"`
	RetryAt     time.Time      `json:"retry_at,omitempty"`
	MaxID       int64          `json:"max_id,omitempty"`
	Unavailable bool           `json:"unavailable,omitempty"`
}

type companyNewsEntry struct {
	Items       []finnhub.News `json:"items"`
	At          time.Time      `json:"at"`
	RetryAt     time.Time      `json:"retry_at,omitempty"`
	Unavailable bool           `json:"unavailable,omitempty"`
}

type marketEntry struct {
	Status finnhub.MarketStatus `json:"status"`
	At     time.Time            `json:"at"`
}

type cacheFile struct {
	Version     int                         `json:"version"`
	SavedAt     time.Time                   `json:"saved_at"`
	Quotes      map[string]quoteEntry       `json:"quotes,omitempty"`
	Histories   map[string][]Point          `json:"histories,omitempty"`
	Profiles    map[string]profileEntry     `json:"profiles,omitempty"`
	Metrics     map[string]finnhub.Metrics  `json:"metrics,omitempty"`
	News        map[string]categoryNews     `json:"news,omitempty"`
	CompanyNews map[string]companyNewsEntry `json:"company_news,omitempty"`
	Market      *marketEntry                `json:"market,omitempty"`
}

func loadCache(path string) (*cacheFile, bool) {
	var cache cacheFile
	exists, err := store.LoadJSON(path, &cache)
	if err != nil || !exists || cache.Version != cacheVersion {
		return nil, false
	}
	now := time.Now()
	if cache.Quotes == nil {
		cache.Quotes = make(map[string]quoteEntry)
	}
	for sym, entry := range cache.Quotes {
		if entry.Quote.Current <= 0 || entry.At.IsZero() || now.Sub(entry.At) > cacheMaxAge {
			delete(cache.Quotes, sym)
			continue
		}
		if entry.LastAttempt.IsZero() {
			entry.LastAttempt = entry.At
			cache.Quotes[sym] = entry
		}
	}
	for sym, points := range cache.Histories {
		clean := trimHistory(points, now)
		if len(clean) == 0 {
			delete(cache.Histories, sym)
			continue
		}
		cache.Histories[sym] = clean
	}
	for sym, entry := range cache.Profiles {
		if !entry.Profile.Valid() || now.Sub(entry.At) > cacheMaxAge {
			delete(cache.Profiles, sym)
		}
	}
	for sym, metrics := range cache.Metrics {
		if metrics.FetchedAt.IsZero() || now.Sub(metrics.FetchedAt) > cacheMaxAge {
			delete(cache.Metrics, sym)
		}
	}
	for category, feed := range cache.News {
		for i := range feed.Items {
			if feed.Items[i].Feed == "" {
				feed.Items[i].Feed = category
			}
		}
		feed.Items = pruneNews(feed.Items, now)
		if len(feed.Items) == 0 && feed.At.IsZero() {
			delete(cache.News, category)
			continue
		}
		cache.News[category] = feed
	}
	for sym, entry := range cache.CompanyNews {
		for i := range entry.Items {
			entry.Items[i].Feed = "company"
		}
		entry.Items = pruneNews(entry.Items, now)
		if len(entry.Items) > maxCompanyNews {
			entry.Items = entry.Items[:maxCompanyNews]
		}
		if len(entry.Items) == 0 && entry.At.IsZero() {
			delete(cache.CompanyNews, sym)
			continue
		}
		cache.CompanyNews[sym] = entry
	}
	return &cache, true
}

func trimHistory(points []Point, now time.Time) []Point {
	if len(points) == 0 {
		return nil
	}
	cutoff := now.Add(-cacheMaxAge).Unix()
	out := make([]Point, 0, len(points))
	for _, p := range points {
		if p.T >= cutoff && p.P > 0 {
			out = append(out, p)
		}
	}
	if len(out) > maxHistory {
		out = out[len(out)-maxHistory:]
	}
	return out
}

func pruneNews(items []finnhub.News, now time.Time) []finnhub.News {
	if len(items) == 0 {
		return nil
	}
	cutoff := now.Add(-newsCacheMaxAge).Unix()
	out := make([]finnhub.News, 0, len(items))
	seen := make(map[int64]bool, len(items))
	for _, item := range items {
		if item.Headline == "" || item.Datetime < cutoff || seen[item.ID] {
			continue
		}
		seen[item.ID] = true
		out = append(out, item)
		if len(out) >= maxNewsPerFeed {
			break
		}
	}
	finnhub.SortNews(out)
	return out
}
