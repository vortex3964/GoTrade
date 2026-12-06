package market

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"

	"github.com/vortex3964/GoTrade/internal/config"
	"github.com/vortex3964/GoTrade/internal/finnhub"
	"github.com/vortex3964/GoTrade/internal/store"
)

var (
	errNoQuoteData = errors.New("no quote data")
	newYork        = loadNewYork()
)

var (
	indexTickers         = []string{"SPY", "QQQ", "DIA", "IWM"}
	marketNewsCategories = []string{"general", "merger"}
)

// Service owns polling, caching and all Finnhub access.
type Service struct {
	cfg      config.Config
	client   *finnhub.Client
	universe *Universe
	logger   *log.Logger

	mu sync.RWMutex

	quotes        map[string]quoteEntry
	histories     map[string][]Point
	profiles      map[string]profileEntry
	metrics       map[string]finnhub.Metrics
	news          map[string]categoryNews
	companyNews   map[string]companyNewsEntry
	market        finnhub.MarketStatus
	marketAt      time.Time
	marketRetryAt time.Time

	dynamic    map[string]Instrument
	watchOrder []string
	watchSet   map[string]bool
	active     string
	compare    string
	readNews   map[string]int64

	inflight map[string]bool

	fatalErr         string
	lastErr          string
	lastErrAt        time.Time
	lastSuccess      time.Time
	errorStreak      int
	offlineUntil     time.Time
	interactiveUntil time.Time

	cacheSavedAt time.Time
	hasCache     bool
	dirtyCache   bool
	dirtyState   bool
	startedAt    time.Time

	focusSymbols []string
	sp500Symbols []string

	events    chan Event
	ctx       context.Context
	cancel    context.CancelFunc
	wg        sync.WaitGroup
	closeOnce sync.Once

	searchMu    sync.Mutex
	searchCache map[string]searchEntry
}

type searchEntry struct {
	results []finnhub.SearchResult
	at      time.Time
}

// New constructs the data service and loads state/cache from disk.
func New(cfg config.Config, logger *log.Logger) (*Service, error) {
	u, err := NewUniverse()
	if err != nil {
		return nil, fmt.Errorf("load universe: %w", err)
	}
	state, exists, err := store.LoadState(cfg.StatePath)
	if err != nil {
		// A corrupt preferences file should not make the app unusable.
		if logger != nil {
			logger.Printf("state load failed: %v", err)
		}
		state = store.State{Version: 1, Watchlist: store.DefaultWatchlist(), ReadNews: map[string]int64{}}
		exists = false
	}

	s := &Service{
		cfg:          cfg,
		client:       finnhub.NewClient(cfg.FinnhubKey, cfg.APILimit),
		universe:     u,
		logger:       logger,
		quotes:       make(map[string]quoteEntry),
		histories:    make(map[string][]Point),
		profiles:     make(map[string]profileEntry),
		metrics:      make(map[string]finnhub.Metrics),
		news:         make(map[string]categoryNews),
		companyNews:  make(map[string]companyNewsEntry),
		dynamic:      make(map[string]Instrument),
		watchSet:     make(map[string]bool),
		readNews:     make(map[string]int64),
		inflight:     make(map[string]bool),
		events:       make(chan Event, 96),
		searchCache:  make(map[string]searchEntry),
		startedAt:    time.Now(),
		focusSymbols: make([]string, 0, len(u.focus)),
		sp500Symbols: make([]string, 0, len(u.sp500)),
	}
	for _, inst := range u.focus {
		s.focusSymbols = append(s.focusSymbols, inst.Symbol)
	}
	for _, inst := range u.sp500 {
		s.sp500Symbols = append(s.sp500Symbols, inst.Symbol)
	}

	if cache, ok := loadCache(cfg.CachePath); ok {
		s.applyCache(cache)
	}
	s.applyState(state)
	if !exists {
		s.dirtyState = true
	}
	if len(s.readNews) > 1500 {
		s.readNews = store.PruneReadIDs(s.readNews, 1500)
	}
	return s, nil
}

func (s *Service) applyCache(cache *cacheFile) {
	if cache == nil {
		return
	}
	if cache.Quotes != nil {
		s.quotes = cache.Quotes
	}
	if cache.Histories != nil {
		s.histories = cache.Histories
	}
	if cache.Profiles != nil {
		s.profiles = cache.Profiles
	}
	if cache.Metrics != nil {
		s.metrics = cache.Metrics
	}
	if cache.News != nil {
		s.news = cache.News
	}
	if cache.CompanyNews != nil {
		s.companyNews = cache.CompanyNews
	}
	if cache.Market != nil {
		s.market = cache.Market.Status
		s.marketAt = cache.Market.At
	}
	s.cacheSavedAt = cache.SavedAt
	s.hasCache = true
}

func (s *Service) applyState(state store.State) {
	for _, raw := range state.Watchlist {
		sym := normalizeTicker(raw)
		if sym == "" || s.watchSet[sym] {
			continue
		}
		s.registerInstrumentLocked(Instrument{Symbol: sym, Name: sym, Sector: "Other"})
		s.watchOrder = append(s.watchOrder, sym)
		s.watchSet[sym] = true
	}

	active := normalizeTicker(state.Active)
	if active == "" || !s.knownSymbolLocked(active) {
		active = "AAPL"
	}
	if !s.knownSymbolLocked(active) {
		active = s.focusSymbols[0]
	}
	s.registerInstrumentLocked(Instrument{Symbol: active, Name: active, Sector: "Other"})
	s.active = active

	compare := normalizeTicker(state.Compare)
	if compare == "" || compare == active {
		compare = ""
	}
	if compare != "" {
		s.registerInstrumentLocked(Instrument{Symbol: compare, Name: compare, Sector: "Other"})
	}
	s.compare = compare

	for id, at := range state.ReadNews {
		if strings.TrimSpace(id) != "" && at > 0 {
			s.readNews[id] = at
		}
	}
}

func (s *Service) knownSymbolLocked(sym string) bool {
	if _, ok := s.universe.Lookup(sym); ok {
		return true
	}
	_, ok := s.dynamic[sym]
	return ok
}

func (s *Service) registerInstrumentLocked(inst Instrument) {
	sym := normalizeTicker(inst.Symbol)
	if sym == "" {
		return
	}
	if _, ok := s.universe.Lookup(sym); ok {
		return
	}
	if existing, ok := s.dynamic[sym]; ok {
		if inst.Name != "" && (existing.Name == "" || existing.Name == sym) {
			existing.Name = inst.Name
		}
		if inst.Sector != "" && (existing.Sector == "" || existing.Sector == "Other") {
			existing.Sector = inst.Sector
		}
		if inst.Industry != "" && existing.Industry == "" {
			existing.Industry = inst.Industry
		}
		s.dynamic[sym] = existing
		return
	}
	if inst.Name == "" {
		inst.Name = sym
	}
	if inst.Sector == "" {
		inst.Sector = "Other"
	}
	inst.Symbol = sym
	inst.Focus = s.universe.focusSet[sym]
	inst.Index = s.universe.index[sym]
	s.dynamic[sym] = inst
}

func (s *Service) instrumentLocked(sym string) Instrument {
	if inst, ok := s.dynamic[sym]; ok {
		return inst
	}
	if inst, ok := s.universe.Lookup(sym); ok {
		return inst
	}
	return Instrument{Symbol: sym, Name: sym, Sector: "Other"}
}

// Start launches quote and background pollers.
func (s *Service) Start(ctx context.Context) {
	s.mu.Lock()
	if s.ctx != nil {
		s.mu.Unlock()
		return
	}
	s.ctx, s.cancel = context.WithCancel(ctx)
	s.startedAt = time.Now()
	s.mu.Unlock()

	s.wg.Add(3)
	go s.quotePoller()
	go s.backgroundPoller()
	go s.persistLoop()
	s.emit(EventMarket, "", "service started")
}

// Close stops polling and persists state/cache.
func (s *Service) Close() {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		cancel := s.cancel
		s.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		done := make(chan struct{})
		go func() {
			s.wg.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		s.saveStateNow()
		s.saveCacheNow()
	})
}

// Events returns update signals for the TUI.
func (s *Service) Events() <-chan Event { return s.events }

// Universe exposes the immutable embedded index data.
func (s *Service) Universe() *Universe { return s.universe }

// RateStats returns the live API-budget snapshot.
func (s *Service) RateStats() finnhub.RateStats { return s.client.RateStats() }

func (s *Service) quotePoller() {
	defer s.wg.Done()
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
		}
		if s.isFatal() {
			return
		}
		now := time.Now()
		s.mu.RLock()
		offlineUntil := s.offlineUntil
		paused := now.Before(s.interactiveUntil)
		s.mu.RUnlock()
		if now.Before(offlineUntil) || paused {
			continue
		}
		sym, ok := s.nextQuoteCandidate(now)
		if !ok {
			continue
		}
		err := s.fetchQuoteGuarded(s.ctx, sym, false)
		if err != nil {
			s.handleAPIError(sym, err)
		}
	}
}

func (s *Service) backgroundPoller() {
	defer s.wg.Done()
	s.backgroundTick()
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			s.backgroundTick()
		}
	}
}

func (s *Service) backgroundTick() {
	if s.isFatal() {
		return
	}
	now := time.Now()

	s.mu.RLock()
	paused := now.Before(s.interactiveUntil)
	statusDue := s.marketAt.IsZero() || now.Sub(s.marketAt) >= s.cfg.MarketStatusRefresh
	if now.Before(s.marketRetryAt) {
		statusDue = false
	}
	active := s.active
	compare := s.compare
	s.mu.RUnlock()
	if paused {
		return
	}

	if statusDue {
		if err := s.refreshMarketStatus(s.ctx); err != nil {
			s.handleAPIError("", err)
			if s.isFatal() {
				return
			}
		}
	}
	for _, category := range marketNewsCategories {
		if s.marketNewsDue(category, now, false) {
			if err := s.refreshMarketNews(s.ctx, category, false); err != nil {
				s.handleAPIError("", err)
				if s.isFatal() {
					return
				}
			}
		}
	}
	for _, sym := range []string{active, compare} {
		if sym == "" {
			continue
		}
		if s.companyNewsDue(sym, now, false) {
			if err := s.refreshCompanyNews(s.ctx, sym, false); err != nil {
				s.handleAPIError(sym, err)
				if s.isFatal() {
					return
				}
			}
		}
	}
}

// nextQuoteCandidate implements priority tiers: focused stock, compare,
// indexes, watchlist, curated focus, then the long S&P 500 scan.
func (s *Service) nextQuoteCandidate(now time.Time) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.fatalErr != "" {
		return "", false
	}
	tiers := [][]string{
		{s.active},
		{s.compare},
		indexTickers,
		s.watchOrder,
		s.focusSymbols,
		s.sp500Symbols,
	}
	for _, tier := range tiers {
		best := ""
		bestRatio := -1.0
		for _, sym := range tier {
			if sym == "" || s.inflight["quote:"+sym] {
				continue
			}
			entry := s.quotes[sym]
			last := entry.LastAttempt
			if last.IsZero() {
				last = entry.At
			}
			interval := s.pollIntervalLocked(sym, now)
			if last.IsZero() {
				return sym, true
			}
			elapsed := now.Sub(last)
			if elapsed < 0 {
				elapsed = 0
			}
			if elapsed >= interval {
				ratio := elapsed.Seconds() / interval.Seconds()
				if ratio > bestRatio {
					best = sym
					bestRatio = ratio
				}
			}
		}
		if best != "" {
			return best, true
		}
	}
	return "", false
}

func (s *Service) pollIntervalLocked(sym string, now time.Time) time.Duration {
	role := "scan"
	base := s.cfg.SP500Refresh
	switch {
	case sym == s.active:
		role, base = "active", s.cfg.ActiveRefresh
	case sym == s.compare:
		role, base = "compare", s.cfg.CompareRefresh
	case s.universe.index[sym]:
		role, base = "index", s.cfg.IndexRefresh
	case s.watchSet[sym]:
		role, base = "watch", s.cfg.WatchlistRefresh
	case s.universe.focusSet[sym]:
		role, base = "focus", s.cfg.FocusRefresh
	}
	if s.isTradingLocked(now) {
		return base
	}
	switch role {
	case "active", "compare", "index":
		if base < 10*time.Minute {
			return 10 * time.Minute
		}
	case "watch", "focus":
		if base < 30*time.Minute {
			return 30 * time.Minute
		}
	case "scan":
		if base < 6*time.Hour {
			return 6 * time.Hour
		}
	}
	return base
}

func (s *Service) fetchQuoteGuarded(ctx context.Context, sym string, force bool) error {
	sym = normalizeTicker(sym)
	if sym == "" {
		return errors.New("empty symbol")
	}
	key := "quote:" + sym
	if !s.beginInflight(key) {
		return nil
	}
	defer s.endInflight(key)
	if !force {
		s.mu.RLock()
		entry, ok := s.quotes[sym]
		s.mu.RUnlock()
		if ok && !entry.At.IsZero() && time.Since(entry.At) < 12*time.Second {
			return nil
		}
	}
	return s.fetchQuote(ctx, sym)
}

func (s *Service) fetchQuote(ctx context.Context, sym string) error {
	q, err := s.client.Quote(ctx, sym)
	now := time.Now()
	if err != nil {
		s.markQuoteAttempt(sym, now)
		return err
	}
	if !q.Valid() {
		s.markQuoteAttempt(sym, now)
		return fmt.Errorf("%w for %s", errNoQuoteData, sym)
	}
	s.mu.Lock()
	entry := s.quotes[sym]
	entry.Quote = q
	entry.At = now
	entry.LastAttempt = now
	s.quotes[sym] = entry
	s.appendHistoryLocked(sym, q, now)
	s.dirtyCache = true
	s.lastSuccess = now
	s.lastErr = ""
	s.lastErrAt = time.Time{}
	s.errorStreak = 0
	s.offlineUntil = time.Time{}
	s.mu.Unlock()
	s.emit(EventQuotes, sym, "")
	return nil
}

func (s *Service) markQuoteAttempt(sym string, at time.Time) {
	s.mu.Lock()
	entry := s.quotes[sym]
	entry.LastAttempt = at
	s.quotes[sym] = entry
	s.mu.Unlock()
}

func (s *Service) appendHistoryLocked(sym string, q finnhub.Quote, now time.Time) {
	points := s.histories[sym]
	if n := len(points); n > 0 {
		last := points[n-1]
		if last.P == q.Current && now.Unix()-last.T < 45 {
			return
		}
	}
	points = append(points, Point{T: now.Unix(), P: q.Current})
	if len(points) > maxHistory {
		points = append([]Point(nil), points[len(points)-maxHistory:]...)
	}
	s.histories[sym] = points
}

func (s *Service) refreshMarketStatus(ctx context.Context) error {
	if !s.beginInflight("market") {
		return nil
	}
	defer s.endInflight("market")
	status, err := s.client.MarketStatus(ctx, "US")
	now := time.Now()
	if err != nil {
		s.mu.Lock()
		s.marketRetryAt = now.Add(time.Minute)
		s.mu.Unlock()
		return err
	}
	s.mu.Lock()
	changed := s.market.Session != status.Session || s.market.IsOpen != status.IsOpen || s.market.Holiday != status.Holiday
	s.market = status
	s.marketAt = now
	s.marketRetryAt = time.Time{}
	s.dirtyCache = true
	s.mu.Unlock()
	if changed {
		s.emit(EventMarket, "", status.SessionLabel())
	}
	return nil
}

func (s *Service) marketNewsDue(category string, now time.Time, force bool) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entry, ok := s.news[category]
	if force {
		return true
	}
	if !entry.RetryAt.IsZero() && now.Before(entry.RetryAt) {
		return false
	}
	return !ok || entry.At.IsZero() || now.Sub(entry.At) >= s.cfg.NewsRefresh
}

func (s *Service) refreshMarketNews(ctx context.Context, category string, force bool) error {
	key := "news:" + category
	if !s.beginInflight(key) {
		return nil
	}
	defer s.endInflight(key)

	now := time.Now()
	s.mu.RLock()
	existing := s.news[category]
	s.mu.RUnlock()
	if !force {
		if !existing.RetryAt.IsZero() && now.Before(existing.RetryAt) {
			return nil
		}
		if !existing.At.IsZero() && now.Sub(existing.At) < s.cfg.NewsRefresh {
			// A second check closes the race between due-check and inflight.
			return nil
		}
	}
	minID := int64(0)
	if !force {
		minID = existing.MaxID
	}
	items, err := s.client.MarketNews(ctx, category, minID)
	now = time.Now()
	if err != nil {
		s.mu.Lock()
		entry := s.news[category]
		if errors.Is(err, finnhub.ErrForbidden) {
			entry.Unavailable = true
			entry.RetryAt = now.Add(30 * time.Minute)
		} else {
			entry.RetryAt = now.Add(45 * time.Second)
		}
		s.news[category] = entry
		s.mu.Unlock()
		return err
	}
	for i := range items {
		items[i].Feed = category
	}
	s.mu.Lock()
	entry := s.news[category]
	merged := finnhub.DedupeNews(items, entry.Items)
	if len(merged) > maxNewsPerFeed {
		merged = merged[:maxNewsPerFeed]
	}
	entry.Items = merged
	entry.At = now
	entry.RetryAt = time.Time{}
	entry.Unavailable = false
	for _, item := range items {
		if item.ID > entry.MaxID {
			entry.MaxID = item.ID
		}
	}
	s.news[category] = entry
	s.dirtyCache = true
	s.mu.Unlock()
	s.emit(EventNews, "", category)
	return nil
}

func (s *Service) companyNewsDue(sym string, now time.Time, force bool) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entry, ok := s.companyNews[sym]
	if force {
		return true
	}
	if !entry.RetryAt.IsZero() && now.Before(entry.RetryAt) {
		return false
	}
	return !ok || entry.At.IsZero() || now.Sub(entry.At) >= s.cfg.CompanyNewsRefresh
}

func (s *Service) refreshCompanyNews(ctx context.Context, sym string, force bool) error {
	sym = normalizeTicker(sym)
	if sym == "" {
		return nil
	}
	key := "company-news:" + sym
	if !s.beginInflight(key) {
		return nil
	}
	defer s.endInflight(key)

	now := time.Now()
	if !force {
		s.mu.RLock()
		entry := s.companyNews[sym]
		s.mu.RUnlock()
		if !entry.RetryAt.IsZero() && now.Before(entry.RetryAt) {
			return nil
		}
		if !entry.At.IsZero() && now.Sub(entry.At) < s.cfg.CompanyNewsRefresh {
			return nil
		}
	}
	from := now.AddDate(0, 0, -7)
	items, err := s.client.CompanyNews(ctx, sym, from, now)
	now = time.Now()
	if err != nil {
		s.mu.Lock()
		entry := s.companyNews[sym]
		if errors.Is(err, finnhub.ErrForbidden) {
			entry.Unavailable = true
			entry.RetryAt = now.Add(30 * time.Minute)
		} else {
			entry.RetryAt = now.Add(45 * time.Second)
		}
		s.companyNews[sym] = entry
		s.mu.Unlock()
		return err
	}
	for i := range items {
		items[i].Feed = "company"
	}
	items = pruneNews(finnhub.DedupeNews(items), now)
	if len(items) > maxCompanyNews {
		items = items[:maxCompanyNews]
	}
	s.mu.Lock()
	entry := s.companyNews[sym]
	entry.Items = items
	entry.At = now
	entry.RetryAt = time.Time{}
	entry.Unavailable = false
	s.companyNews[sym] = entry
	s.dirtyCache = true
	s.mu.Unlock()
	s.emit(EventNews, sym, sym)
	return nil
}

func (s *Service) ensureProfile(ctx context.Context, sym string, force bool) {
	if !s.beginInflight("profile:" + sym) {
		return
	}
	defer s.endInflight("profile:" + sym)
	now := time.Now()
	s.mu.RLock()
	entry, ok := s.profiles[sym]
	s.mu.RUnlock()
	if !force && ok {
		if entry.Unavailable && now.Sub(entry.At) < 6*time.Hour {
			return
		}
		if !entry.Unavailable && now.Sub(entry.At) < 24*time.Hour {
			return
		}
	}
	profile, err := s.client.Profile(ctx, sym)
	now = time.Now()
	if err != nil {
		s.mu.Lock()
		if errors.Is(err, finnhub.ErrForbidden) {
			entry := s.profiles[sym]
			entry.Unavailable = true
			entry.At = now
			s.profiles[sym] = entry
		}
		s.mu.Unlock()
		if !errors.Is(err, finnhub.ErrForbidden) {
			s.handleAPIError(sym, err)
		}
		return
	}
	s.mu.Lock()
	entry = profileEntry{Profile: profile, At: now}
	if !profile.Valid() {
		entry.Unavailable = true
	}
	s.profiles[sym] = entry
	if profile.Valid() {
		inst := s.instrumentLocked(sym)
		if profile.Name != "" {
			inst.Name = profile.Name
		}
		if profile.Industry != "" {
			inst.Sector = profile.Industry
		}
		s.registerInstrumentLocked(inst)
	}
	s.dirtyCache = true
	s.mu.Unlock()
	s.emit(EventFundamentals, sym, "")
}

func (s *Service) ensureMetrics(ctx context.Context, sym string, force bool) {
	if !s.beginInflight("metrics:" + sym) {
		return
	}
	defer s.endInflight("metrics:" + sym)
	now := time.Now()
	s.mu.RLock()
	entry, ok := s.metrics[sym]
	s.mu.RUnlock()
	if !force && ok && !entry.FetchedAt.IsZero() {
		ttl := time.Hour
		if entry.Unavailable {
			ttl = 6 * time.Hour
		}
		if now.Sub(entry.FetchedAt) < ttl {
			return
		}
	}
	metrics, err := s.client.Metrics(ctx, sym)
	now = time.Now()
	if err != nil {
		s.handleAPIError(sym, err)
		return
	}
	if metrics.FetchedAt.IsZero() {
		metrics.FetchedAt = now
	}
	s.mu.Lock()
	s.metrics[sym] = metrics
	s.dirtyCache = true
	s.mu.Unlock()
	s.emit(EventFundamentals, sym, "")
}

func (s *Service) warmSymbol(ctx context.Context, sym string, force bool) {
	sym = normalizeTicker(sym)
	if sym == "" || s.isFatal() {
		return
	}
	// A quote is the fastest useful paint; fundamentals follow.
	s.mu.RLock()
	entry, hasQuote := s.quotes[sym]
	s.mu.RUnlock()
	stale := !hasQuote || entry.At.IsZero() || time.Since(entry.At) > 12*time.Second
	if force || stale {
		if err := s.fetchQuoteGuarded(ctx, sym, force); err != nil {
			s.handleAPIError(sym, err)
			if errors.Is(err, finnhub.ErrUnauthorized) {
				return
			}
		}
	}
	s.ensureProfile(ctx, sym, force)
	s.ensureMetrics(ctx, sym, force)
	if err := s.refreshCompanyNews(ctx, sym, force); err != nil {
		s.handleAPIError(sym, err)
	}
}

// reserveInteractiveLocked briefly mutes background polling so an explicit
// user action can use the next API tokens ahead of the S&P scan.
func (s *Service) reserveInteractiveLocked() {
	until := time.Now().Add(6 * time.Second)
	if until.After(s.interactiveUntil) {
		s.interactiveUntil = until
	}
}

func (s *Service) beginInflight(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.inflight[key] {
		return false
	}
	s.inflight[key] = true
	return true
}

func (s *Service) endInflight(key string) {
	s.mu.Lock()
	delete(s.inflight, key)
	s.mu.Unlock()
}

func (s *Service) isFatal() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.fatalErr != ""
}

func (s *Service) setFatal(message string) {
	s.mu.Lock()
	if s.fatalErr != "" {
		s.mu.Unlock()
		return
	}
	s.fatalErr = message
	s.mu.Unlock()
	if s.logger != nil {
		s.logger.Printf("fatal: %s", message)
	}
	s.emit(EventFatal, "", message)
}

func (s *Service) handleAPIError(sym string, err error) {
	if err == nil {
		return
	}
	if errors.Is(err, context.Canceled) {
		return
	}
	if errors.Is(err, finnhub.ErrUnauthorized) {
		s.setFatal("Finnhub rejected the API key (401). Update FINNHUB_API_KEY and restart GoTrade.")
		return
	}
	if sym != "" {
		if s.logger != nil {
			s.logger.Printf("%s: %v", sym, err)
		}
	} else if s.logger != nil {
		s.logger.Printf("%v", err)
	}

	now := time.Now()
	s.mu.Lock()
	s.lastErr = friendlyError(err)
	s.lastErrAt = now
	if !errors.Is(err, finnhub.ErrRateLimited) && !errors.Is(err, finnhub.ErrForbidden) && !errors.Is(err, errNoQuoteData) {
		s.errorStreak++
		if s.errorStreak >= 3 {
			s.offlineUntil = now.Add(20 * time.Second)
			s.errorStreak = 0
		}
	}
	s.mu.Unlock()
}

func friendlyError(err error) string {
	switch {
	case errors.Is(err, finnhub.ErrRateLimited):
		return "Rate limited by Finnhub — backing off."
	case errors.Is(err, finnhub.ErrForbidden):
		return "This endpoint is not included in the current Finnhub plan."
	case errors.Is(err, errNoQuoteData):
		return "No quote data for that symbol."
	case errors.Is(err, context.DeadlineExceeded):
		return "Finnhub request timed out; will retry."
	default:
		return "Connection issue with Finnhub; retrying with backoff."
	}
}

func (s *Service) emit(kind EventKind, symbol, message string) {
	select {
	case s.events <- Event{Kind: kind, Symbol: symbol, Message: message, At: time.Now()}:
	default:
	}
}

// OpenSymbol registers a symbol (including search-only tickers) and makes it
// the fast-polled detail symbol.
func (s *Service) OpenSymbol(inst Instrument) {
	sym := normalizeTicker(inst.Symbol)
	if sym == "" {
		return
	}
	inst.Symbol = sym
	s.mu.Lock()
	s.registerInstrumentLocked(inst)
	s.active = sym
	if s.compare == sym {
		s.compare = ""
	}
	s.reserveInteractiveLocked()
	s.dirtyState = true
	ctx := s.ctx
	s.mu.Unlock()
	s.emit(EventNotice, sym, "opened")
	if ctx != nil {
		go s.warmSymbol(ctx, sym, false)
	}
}

// SetActive opens a symbol by ticker.
func (s *Service) SetActive(symbol string) {
	sym := normalizeTicker(symbol)
	if sym == "" {
		return
	}
	inst := Instrument{Symbol: sym, Name: sym, Sector: "Other"}
	s.mu.RLock()
	inst = s.instrumentLocked(sym)
	s.mu.RUnlock()
	s.OpenSymbol(inst)
}

// SetCompare adds a comparison symbol to the detail view.
func (s *Service) SetCompare(inst Instrument) {
	sym := normalizeTicker(inst.Symbol)
	if sym == "" {
		return
	}
	inst.Symbol = sym
	s.mu.Lock()
	s.registerInstrumentLocked(inst)
	if sym == s.active {
		s.mu.Unlock()
		return
	}
	s.compare = sym
	s.reserveInteractiveLocked()
	s.dirtyState = true
	ctx := s.ctx
	s.mu.Unlock()
	s.emit(EventFundamentals, sym, "compare")
	if ctx != nil {
		go s.warmSymbol(ctx, sym, false)
	}
}

// ClearCompare removes the secondary comparison.
func (s *Service) ClearCompare() {
	s.mu.Lock()
	s.compare = ""
	s.dirtyState = true
	s.mu.Unlock()
	s.emit(EventFundamentals, "", "compare cleared")
}

// ToggleWatch adds or removes a symbol, returning whether it is now watched.
func (s *Service) ToggleWatch(symbol string) bool {
	sym := normalizeTicker(symbol)
	if sym == "" {
		return false
	}
	s.mu.Lock()
	watched := !s.watchSet[sym]
	if watched {
		s.registerInstrumentLocked(Instrument{Symbol: sym, Name: sym, Sector: "Other"})
		s.watchSet[sym] = true
		s.watchOrder = append(s.watchOrder, sym)
	} else {
		delete(s.watchSet, sym)
		out := s.watchOrder[:0]
		for _, item := range s.watchOrder {
			if item != sym {
				out = append(out, item)
			}
		}
		s.watchOrder = out
	}
	s.reserveInteractiveLocked()
	s.dirtyState = true
	ctx := s.ctx
	s.mu.Unlock()
	s.emit(EventNotice, sym, "watchlist updated")
	if watched && ctx != nil {
		go s.warmSymbol(ctx, sym, false)
	}
	return watched
}

// MarkNewsRead updates the read ledger for one story ID.
func (s *Service) MarkNewsRead(id string, read bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return
	}
	s.mu.Lock()
	if read {
		s.readNews[id] = time.Now().Unix()
	} else {
		delete(s.readNews, id)
	}
	if len(s.readNews) > 1800 {
		s.readNews = store.PruneReadIDs(s.readNews, 1800)
	}
	s.dirtyState = true
	s.mu.Unlock()
	s.emit(EventNews, "", "read")
}

// MarkAllNewsRead marks every currently loaded story as read.
func (s *Service) MarkAllNewsRead() {
	now := time.Now().Unix()
	s.mu.Lock()
	for _, feed := range s.news {
		for _, item := range feed.Items {
			s.readNews[strconv.FormatInt(item.ID, 10)] = now
		}
	}
	if entry, ok := s.companyNews[s.active]; ok {
		for _, item := range entry.Items {
			s.readNews[strconv.FormatInt(item.ID, 10)] = now
		}
	}
	s.readNews = store.PruneReadIDs(s.readNews, 1800)
	s.dirtyState = true
	s.mu.Unlock()
	s.emit(EventNews, "", "all read")
}

// Refresh forces a refresh of the active symbol, comparison and news.
func (s *Service) Refresh() {
	if s.isFatal() {
		return
	}
	s.mu.Lock()
	s.reserveInteractiveLocked()
	ctx := s.ctx
	active, compare := s.active, s.compare
	s.mu.Unlock()
	if ctx == nil {
		return
	}
	if active != "" {
		go s.warmSymbol(ctx, active, true)
	}
	if compare != "" {
		go s.warmSymbol(ctx, compare, true)
	}
	for _, category := range marketNewsCategories {
		go func(cat string) {
			if err := s.refreshMarketNews(ctx, cat, true); err != nil {
				s.handleAPIError("", err)
			}
		}(category)
	}
}

// Search queries Finnhub symbol lookup with a short-lived cache. The UI
// separately offers instant local universe matches.
func (s *Service) Search(ctx context.Context, query string) ([]finnhub.SearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	key := strings.ToLower(query)
	now := time.Now()
	s.searchMu.Lock()
	if entry, ok := s.searchCache[key]; ok && now.Sub(entry.at) < 10*time.Minute {
		out := append([]finnhub.SearchResult(nil), entry.results...)
		s.searchMu.Unlock()
		return out, nil
	}
	s.searchMu.Unlock()
	if s.isFatal() {
		return nil, errors.New("API authentication failed")
	}
	s.mu.Lock()
	s.reserveInteractiveLocked()
	s.mu.Unlock()
	results, err := s.client.Search(ctx, query)
	if err != nil {
		if errors.Is(err, finnhub.ErrUnauthorized) {
			s.setFatal("Finnhub rejected the API key (401). Update FINNHUB_API_KEY and restart GoTrade.")
		}
		return nil, err
	}
	seen := make(map[string]bool, len(results))
	filtered := make([]finnhub.SearchResult, 0, len(results))
	for _, res := range results {
		sym := normalizeTicker(res.Symbol)
		if sym == "" || seen[sym] {
			continue
		}
		if strings.Contains(sym, ":") {
			continue
		}
		seen[sym] = true
		res.Symbol = sym
		if res.DisplaySymbol == "" {
			res.DisplaySymbol = sym
		}
		filtered = append(filtered, res)
		if len(filtered) >= 24 {
			break
		}
	}
	s.searchMu.Lock()
	if len(s.searchCache) > 48 {
		s.searchCache = make(map[string]searchEntry)
	}
	s.searchCache[key] = searchEntry{results: append([]finnhub.SearchResult(nil), filtered...), at: now}
	s.searchMu.Unlock()
	return filtered, nil
}

// Snapshot builds an immutable copy for rendering.
func (s *Service) Snapshot() Snapshot {
	now := time.Now()
	s.mu.RLock()
	snap := Snapshot{
		Now:              now,
		Quotes:           make(map[string]QuoteView, len(s.quotes)),
		Profiles:         make(map[string]finnhub.Profile, len(s.profiles)),
		Metrics:          make(map[string]finnhub.Metrics, len(s.metrics)),
		History:          make(map[string][]Point, len(s.histories)),
		Watchlist:        append([]string(nil), s.watchOrder...),
		Active:           s.active,
		Compare:          s.compare,
		Dynamic:          make(map[string]Instrument, len(s.dynamic)),
		ReadNews:         make(map[string]bool, len(s.readNews)),
		Market:           s.effectiveMarketLocked(now),
		MarketAt:         s.marketAt,
		CacheSavedAt:     s.cacheSavedAt,
		HasCache:         s.hasCache,
		StartedAt:        s.startedAt,
		LastSuccess:      s.lastSuccess,
		LastError:        s.lastErr,
		LastErrorAt:      s.lastErrAt,
		FatalError:       s.fatalErr,
		Focus:            s.universe.Focus(),
		ActiveInstrument: s.instrumentLocked(s.active),
		CompanyNewsFor:   s.active,
	}
	if s.compare != "" {
		snap.CompareInstrument = s.instrumentLocked(s.compare)
	}
	for sym, entry := range s.quotes {
		snap.Quotes[sym] = QuoteView{Quote: entry.Quote, At: entry.At, LastAttempt: entry.LastAttempt}
	}
	for sym, entry := range s.profiles {
		if entry.Profile.Valid() {
			snap.Profiles[sym] = entry.Profile
		}
	}
	for sym, metrics := range s.metrics {
		snap.Metrics[sym] = metrics
	}
	for sym, points := range s.histories {
		snap.History[sym] = append([]Point(nil), points...)
	}
	for sym, inst := range s.dynamic {
		snap.Dynamic[sym] = inst
	}
	for id := range s.readNews {
		snap.ReadNews[id] = true
	}

	var all []finnhub.News
	for _, category := range marketNewsCategories {
		feed := s.news[category]
		all = append(all, feed.Items...)
		if feed.At.After(snap.MarketNewsAt) {
			snap.MarketNewsAt = feed.At
		}
	}
	combined := finnhub.DedupeNews(all)
	for _, item := range combined {
		snap.News = append(snap.News, NewsView{
			News: item,
			Read: s.readNews[strconv.FormatInt(item.ID, 10)] > 0,
		})
	}
	if entry, ok := s.companyNews[s.active]; ok {
		items := relevantCompanyNews(s.active, s.instrumentLocked(s.active), s.profiles[s.active].Profile, entry.Items)
		if len(items) > maxCompanyNews {
			items = items[:maxCompanyNews]
		}
		for _, item := range items {
			snap.CompanyNews = append(snap.CompanyNews, NewsView{
				News:    item,
				Read:    s.readNews[strconv.FormatInt(item.ID, 10)] > 0,
				Company: true,
			})
			if entry.At.After(snap.CompanyNewsAt) {
				snap.CompanyNewsAt = entry.At
			}
		}
	}

	snap.Scan.Total = len(s.sp500Symbols)
	for _, sym := range s.sp500Symbols {
		entry, ok := s.quotes[sym]
		if !ok || !entry.Quote.Valid() {
			continue
		}
		snap.Scan.Quoted++
		if !entry.At.IsZero() && now.Sub(entry.At) <= 24*time.Hour {
			snap.Scan.Fresh++
		}
	}
	snap.Scan.StartedAt = s.startedAt
	s.mu.RUnlock()

	snap.Rate = s.client.RateStats()
	snap.Now = time.Now()
	return snap
}

func (s *Service) saveStateNow() {
	s.mu.Lock()
	if !s.dirtyState {
		s.mu.Unlock()
		return
	}
	state := store.State{
		Version:   1,
		Watchlist: append([]string(nil), s.watchOrder...),
		Active:    s.active,
		Compare:   s.compare,
		ReadNews:  make(map[string]int64, len(s.readNews)),
	}
	for id, at := range s.readNews {
		state.ReadNews[id] = at
	}
	s.dirtyState = false
	s.mu.Unlock()
	if err := store.SaveState(s.cfg.StatePath, state); err != nil {
		if s.logger != nil {
			s.logger.Printf("save state: %v", err)
		}
	}
}

func (s *Service) saveCacheNow() {
	s.mu.Lock()
	if !s.dirtyCache {
		s.mu.Unlock()
		return
	}
	cache := cacheFile{
		Version:     cacheVersion,
		SavedAt:     time.Now(),
		Quotes:      make(map[string]quoteEntry, len(s.quotes)),
		Histories:   make(map[string][]Point, len(s.histories)),
		Profiles:    make(map[string]profileEntry, len(s.profiles)),
		Metrics:     make(map[string]finnhub.Metrics, len(s.metrics)),
		News:        make(map[string]categoryNews, len(s.news)),
		CompanyNews: make(map[string]companyNewsEntry, len(s.companyNews)),
	}
	for sym, entry := range s.quotes {
		cache.Quotes[sym] = entry
	}
	for sym, points := range s.histories {
		cache.Histories[sym] = append([]Point(nil), points...)
	}
	for sym, entry := range s.profiles {
		cache.Profiles[sym] = entry
	}
	for sym, metrics := range s.metrics {
		cache.Metrics[sym] = metrics
	}
	for category, entry := range s.news {
		entry.Items = append([]finnhub.News(nil), entry.Items...)
		cache.News[category] = entry
	}
	for sym, entry := range s.companyNews {
		entry.Items = append([]finnhub.News(nil), entry.Items...)
		cache.CompanyNews[sym] = entry
	}
	if !s.marketAt.IsZero() {
		cache.Market = &marketEntry{Status: s.market, At: s.marketAt}
	}
	s.cacheSavedAt = cache.SavedAt
	s.dirtyCache = false
	s.mu.Unlock()

	if err := store.SaveJSON(s.cfg.CachePath, cache, 0o600); err != nil {
		if s.logger != nil {
			s.logger.Printf("save cache: %v", err)
		}
	}
}

func (s *Service) persistLoop() {
	// This loop is started lazily by Start in a dedicated goroutine slot.
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	lastCache := time.Now()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
		}
		s.saveStateNow()
		if time.Since(lastCache) >= 30*time.Second {
			s.saveCacheNow()
			lastCache = time.Now()
		}
	}
}

func (s *Service) effectiveMarketLocked(now time.Time) finnhub.MarketStatus {
	if !s.marketAt.IsZero() && now.Sub(s.marketAt) < 10*time.Minute && s.market.Exchange != "" {
		return s.market
	}
	et := now.In(newYork)
	status := finnhub.MarketStatus{
		Exchange:  "US",
		Timezone:  "America/New_York",
		Timestamp: now.Unix(),
		Holiday:   s.market.Holiday,
	}
	if et.Weekday() == time.Saturday || et.Weekday() == time.Sunday {
		return status
	}
	minutes := et.Hour()*60 + et.Minute()
	switch {
	case minutes >= 4*60 && minutes < 9*60+30:
		status.Session = "pre-market"
	case minutes >= 9*60+30 && minutes < 16*60:
		status.Session = "regular"
		status.IsOpen = true
	case minutes >= 16*60 && minutes < 20*60:
		status.Session = "post-market"
	default:
		status.Session = ""
	}
	return status
}

func (s *Service) isTradingLocked(now time.Time) bool {
	status := s.effectiveMarketLocked(now)
	return status.IsOpen || status.Session == "pre-market" || status.Session == "post-market" || status.Session == "regular"
}

func normalizeTicker(symbol string) string {
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	if symbol == "" || len(symbol) > 15 {
		return ""
	}
	for _, r := range symbol {
		switch {
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case r == '.', r == '-', r == '^', r == '/':
		default:
			return ""
		}
	}
	return symbol
}

func loadNewYork() *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		return time.FixedZone("ET", -5*60*60)
	}
	return loc
}

// NewYork exposes the market timezone to the UI.
func NewYork() *time.Location { return newYork }

var companyNameNoise = map[string]bool{
	"THE": true, "AND": true, "OF": true, "INC": true, "INCORPORATED": true,
	"CORP": true, "CORPORATION": true, "COMPANY": true, "HOLDINGS": true,
	"GROUP": true, "CLASS": true, "COMMON": true, "STOCK": true, "TRUST": true,
	"ETF": true, "PLC": true, "LTD": true, "LIMITED": true, "LP": true,
	"NEW": true, "AMERICAN": true, "DEPOSITARY": true, "SHARES": true,
}

var companyAliases = map[string][]string{
	"AAPL":  {"Apple", "iPhone"},
	"GOOGL": {"Google", "Alphabet"},
	"GOOG":  {"Google", "Alphabet"},
	"META":  {"Meta", "Facebook", "Instagram", "WhatsApp"},
	"MSFT":  {"Microsoft", "Azure"},
	"NVDA":  {"Nvidia"},
	"AMZN":  {"Amazon", "AWS"},
	"TSLA":  {"Tesla"},
	"NFLX":  {"Netflix"},
	"AVGO":  {"Broadcom"},
	"ORCL":  {"Oracle"},
	"JPM":   {"JPMorgan"},
	"BRK.B": {"Berkshire", "Buffett"},
	"LLY":   {"Eli Lilly", "Lilly"},
	"V":     {"Visa"},
	"MA":    {"Mastercard"},
	"WMT":   {"Walmart"},
	"XOM":   {"Exxon"},
	"AMD":   {"Advanced Micro Devices"},
	"INTC":  {"Intel"},
	"TSM":   {"Taiwan Semiconductor", "TSMC"},
	"UBER":  {"Uber"},
	"DIS":   {"Disney"},
	"BA":    {"Boeing"},
	"GS":    {"Goldman"},
	"MS":    {"Morgan Stanley"},
	"CRWD":  {"CrowdStrike"},
	"PLTR":  {"Palantir"},
	"COIN":  {"Coinbase"},
	"MSTR":  {"MicroStrategy", "Strategy"},
	"SMCI":  {"Super Micro", "Supermicro"},
	"SOFI":  {"SoFi"},
	"HOOD":  {"Robinhood"},
	"RIVN":  {"Rivian"},
	"MU":    {"Micron"},
	"T":     {"AT&T"},
	"F":     {"Ford"},
	"GM":    {"General Motors"},
	"ABBV":  {"AbbVie"},
	"KO":    {"Coca-Cola"},
	"PEP":   {"Pepsi"},
	"MCD":   {"McDonald"},
	"NKE":   {"Nike"},
	"CVX":   {"Chevron"},
	"BAC":   {"Bank of America"},
	"WFC":   {"Wells Fargo"},
	"C":     {"Citigroup"},
}

// relevantCompanyNews removes Yahoo/Finnhub headlines that merely carry a
// symbol tag but never mention the company. The full feed remains cached;
// this is a display-quality filter for the detail page and Company news tab.
func relevantCompanyNews(symbol string, inst Instrument, profile finnhub.Profile, items []finnhub.News) []finnhub.News {
	if len(items) == 0 {
		return items
	}
	needles := make(map[string]bool)
	addNeedle := func(s string) {
		s = strings.ToUpper(strings.TrimSpace(s))
		s = strings.Trim(s, ".,()&/")
		if len(s) < 2 || companyNameNoise[s] {
			return
		}
		needles[s] = true
	}
	sym := strings.ToUpper(symbol)
	if len(sym) >= 3 {
		addNeedle(sym)
	}
	for _, alias := range companyAliases[sym] {
		addNeedle(alias)
	}
	name := profile.Name
	if name == "" {
		name = inst.Name
	}
	if name == "" || strings.EqualFold(name, symbol) {
		return items
	}
	for _, token := range strings.FieldsFunc(name, func(r rune) bool {
		return !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	}) {
		addNeedle(token)
	}
	if len(needles) == 0 {
		return items
	}
	filtered := make([]finnhub.News, 0, len(items))
	for _, item := range items {
		text := strings.ToUpper(item.Headline + " " + item.Summary)
		for needle := range needles {
			if strings.Contains(text, needle) {
				filtered = append(filtered, item)
				break
			}
		}
	}
	return filtered
}
