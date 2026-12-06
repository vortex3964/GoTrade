// Package config loads runtime configuration without ever exposing secrets.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

const (
	// Version is the application version.
	Version = "0.2.0"

	// DefaultAPILimit deliberately leaves headroom below Finnhub's free-plan
	// ceiling of 60 requests per minute. The client also treats that ceiling
	// as a hard upper bound.
	DefaultAPILimit = 55
)

// ErrMissingKey is returned when no Finnhub credential can be found.
var ErrMissingKey = errors.New("no Finnhub API key found")

// Config holds everything needed to run GoTrade. Secrets are held in memory
// only and are never written to logs or state files.
type Config struct {
	FinnhubKey string

	APILimit int

	ActiveRefresh       time.Duration
	CompareRefresh      time.Duration
	IndexRefresh        time.Duration
	WatchlistRefresh    time.Duration
	FocusRefresh        time.Duration
	SP500Refresh        time.Duration
	MarketStatusRefresh time.Duration
	NewsRefresh         time.Duration
	CompanyNewsRefresh  time.Duration

	StatePath string
	CachePath string
	LogPath   string
}

// Load reads .env files, environment variables and defaults.
func Load() (Config, error) {
	loadEnvFiles()

	cfg := Config{
		FinnhubKey: firstSecret(
			"FINNHUB_API_KEY",
			"FINNHUB_TOKEN",
			"API_KEY",
			"SECRET",
		),
		APILimit:            envInt("GOTRADE_API_LIMIT", DefaultAPILimit),
		ActiveRefresh:       envDuration("GOTRADE_ACTIVE_REFRESH", 20*time.Second),
		CompareRefresh:      envDuration("GOTRADE_COMPARE_REFRESH", 30*time.Second),
		IndexRefresh:        envDuration("GOTRADE_INDEX_REFRESH", 45*time.Second),
		WatchlistRefresh:    envDuration("GOTRADE_WATCHLIST_REFRESH", 75*time.Second),
		FocusRefresh:        envDuration("GOTRADE_FOCUS_REFRESH", 90*time.Second),
		SP500Refresh:        envDuration("GOTRADE_SP500_REFRESH", 30*time.Minute),
		MarketStatusRefresh: envDuration("GOTRADE_MARKET_STATUS_REFRESH", 3*time.Minute),
		NewsRefresh:         envDuration("GOTRADE_NEWS_REFRESH", 4*time.Minute),
		CompanyNewsRefresh:  envDuration("GOTRADE_COMPANY_NEWS_REFRESH", 10*time.Minute),
	}

	if cfg.APILimit < 1 {
		cfg.APILimit = 1
	}
	if cfg.APILimit > 60 {
		cfg.APILimit = 60
	}
	// Sanity-floor every interval so a typo cannot turn the poller into a
	// rate-limit denial-of-service against the API.
	clampDuration(&cfg.ActiveRefresh, 5*time.Second)
	clampDuration(&cfg.CompareRefresh, 5*time.Second)
	clampDuration(&cfg.IndexRefresh, 10*time.Second)
	clampDuration(&cfg.WatchlistRefresh, 15*time.Second)
	clampDuration(&cfg.FocusRefresh, 20*time.Second)
	clampDuration(&cfg.SP500Refresh, 5*time.Minute)
	clampDuration(&cfg.MarketStatusRefresh, time.Minute)
	clampDuration(&cfg.NewsRefresh, time.Minute)
	clampDuration(&cfg.CompanyNewsRefresh, 2*time.Minute)

	if cfg.FinnhubKey == "" {
		return cfg, fmt.Errorf("%w: set FINNHUB_API_KEY in .env or the environment", ErrMissingKey)
	}

	configDir, err := os.UserConfigDir()
	if err != nil {
		configDir = filepath.Join(os.TempDir(), "gotrade-config")
	}
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		cacheDir = filepath.Join(os.TempDir(), "gotrade-cache")
	}
	if dir := strings.TrimSpace(os.Getenv("GOTRADE_CONFIG_DIR")); dir != "" {
		configDir = dir
	}
	if dir := strings.TrimSpace(os.Getenv("GOTRADE_CACHE_DIR")); dir != "" {
		cacheDir = dir
	}
	appConfigDir := filepath.Join(configDir, "gotrade")
	appCacheDir := filepath.Join(cacheDir, "gotrade")
	if err := os.MkdirAll(appConfigDir, 0o700); err != nil {
		return cfg, fmt.Errorf("create config directory: %w", err)
	}
	if err := os.MkdirAll(appCacheDir, 0o700); err != nil {
		return cfg, fmt.Errorf("create cache directory: %w", err)
	}

	cfg.StatePath = filepath.Join(appConfigDir, "state.json")
	cfg.CachePath = filepath.Join(appCacheDir, "cache.json")
	cfg.LogPath = filepath.Join(appCacheDir, "gotrade.log")
	return cfg, nil
}

// loadEnvFiles tries the working directory and the user config directory.
// Existing process environment variables always win.
func loadEnvFiles() {
	var candidates []string
	// Support running from a subdirectory while developing, then fall back to
	// the per-user config used by the installers.
	if wd, err := os.Getwd(); err == nil {
		dir := wd
		for i := 0; i < 4; i++ {
			candidates = append(candidates, filepath.Join(dir, ".env"))
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	if root := strings.TrimSpace(os.Getenv("GOTRADE_CONFIG_DIR")); root != "" {
		candidates = append(candidates, filepath.Join(root, "gotrade", ".env"))
	}
	if dir, err := os.UserConfigDir(); err == nil {
		candidates = append(candidates, filepath.Join(dir, "gotrade", ".env"))
	}
	for _, path := range candidates {
		if _, err := os.Stat(path); err != nil {
			continue
		}
		// Load does not override variables already present in the process.
		_ = godotenv.Load(path)
	}
}

func firstSecret(names ...string) string {
	for _, name := range names {
		value := strings.TrimSpace(os.Getenv(name))
		value = strings.Trim(value, `"'`)
		if value == "" {
			continue
		}
		lower := strings.ToLower(value)
		if strings.HasPrefix(lower, "your_") || strings.HasPrefix(value, "<") ||
			lower == "changeme" || lower == "replace_me" {
			continue
		}
		return value
	}
	return ""
}

func envInt(name string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	n, err := strconv.Atoi(value)
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}

func envDuration(name string, fallback time.Duration) time.Duration {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	d, err := time.ParseDuration(value)
	if err != nil || d <= 0 {
		return fallback
	}
	return d
}

func clampDuration(d *time.Duration, floor time.Duration) {
	if *d < floor {
		*d = floor
	}
}
