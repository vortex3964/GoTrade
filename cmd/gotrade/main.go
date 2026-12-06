package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vortex3964/GoTrade/internal/config"
	"github.com/vortex3964/GoTrade/internal/finnhub"
	"github.com/vortex3964/GoTrade/internal/market"
	"github.com/vortex3964/GoTrade/internal/ui"
)

func main() {
	if len(os.Args) > 1 {
		switch strings.ToLower(strings.TrimSpace(os.Args[1])) {
		case "upgrade":
			os.Exit(runUpgrade(os.Args[2:]))
		case "help":
			usage()
			return
		}
	}

	var (
		check   = flag.Bool("check", false, "validate the Finnhub key and print a data-source report, then exit")
		version = flag.Bool("version", false, "print version and exit")
	)
	flag.Usage = usage
	flag.Parse()

	if *version {
		fmt.Printf("GoTrade %s\n", config.Version)
		return
	}

	cfg, err := config.Load()
	if err != nil {
		if errors.Is(err, config.ErrMissingKey) {
			fmt.Fprintln(os.Stderr, missingKeyMessage())
			os.Exit(2)
		}
		fmt.Fprintf(os.Stderr, "GoTrade: %v\n", err)
		os.Exit(1)
	}

	if *check {
		os.Exit(runCheck(cfg))
	}

	logger, closeLog := openLogger(cfg.LogPath)
	defer closeLog()

	svc, err := market.New(cfg, logger)
	if err != nil {
		fmt.Fprintf(os.Stderr, "GoTrade: %v\n", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	svc.Start(ctx)
	defer svc.Close()

	model := ui.New(svc)
	program := tea.NewProgram(
		model,
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)
	go func() {
		<-ctx.Done()
		program.Quit()
	}()
	if _, err := program.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "GoTrade: %v\n", err)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `GoTrade %s — a polling-first stock terminal for the Finnhub free plan.

Usage:
  GoTrade              launch the terminal UI
  GoTrade --check      verify the API key and endpoint availability
  GoTrade --version    print the version
  GoTrade upgrade      pull the latest GitHub changes and rebuild

Setup:
  1. Copy .env.example to .env
  2. Set FINNHUB_API_KEY (never commit .env)
  3. Run GoTrade

One-command launchers:
  Linux/macOS: ./run.sh          install: ./install.sh  (then: GoTrade)
  Windows:     .\run.ps1         install: .\install.ps1 (then: GoTrade)

The primary installed command is GoTrade. The updater never discards local
tracked changes: it requires a clean checkout, fast-forwards when behind, and
rebuilds from the checkout when local commits are ahead.

Optional environment tuning:
  GOTRADE_API_LIMIT             self-imposed calls/minute cap (default %d, max 60)
  GOTRADE_ACTIVE_REFRESH        active symbol quote interval (default 20s)
  GOTRADE_FOCUS_REFRESH         focus-universe quote interval (default 90s)
  GOTRADE_SP500_REFRESH         full scan interval (default 30m)
  GOTRADE_NEWS_REFRESH          market news interval (default 4m)
  GOTRADE_CONFIG_DIR            state location
  GOTRADE_CACHE_DIR             cache/log location

GoTrade never prints or persists the API key. Data via Finnhub's free plan.
`, config.Version, config.DefaultAPILimit)
}

func missingKeyMessage() string {
	return `GoTrade needs a Finnhub API key.

  1. cp .env.example .env
  2. Put your free key in FINNHUB_API_KEY (the app also accepts API_KEY)
  3. Run: GoTrade --check

The key is read at runtime from .env or the environment and is never printed.
Get a free key at https://finnhub.io/register — the free plan allows 60 calls/min.
GoTrade defaults to a 55 calls/min self-cap and caches aggressively.`
}

func openLogger(path string) (*log.Logger, func()) {
	if path == "" {
		return log.New(io.Discard, "", 0), func() {}
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	if info, err := os.Stat(path); err == nil && info.Size() > 1<<20 {
		_ = os.Rename(path, path+".old")
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return log.New(io.Discard, "", 0), func() {}
	}
	return log.New(file, "", log.LstdFlags), func() { _ = file.Close() }
}

func runCheck(cfg config.Config) int {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	client := finnhub.NewClient(cfg.FinnhubKey, cfg.APILimit)

	fmt.Printf("GoTrade %s · Finnhub connectivity check\n", config.Version)
	fmt.Printf("Self-imposed rate cap: %d calls/min (free plan ceiling: 60)\n\n", cfg.APILimit)

	type result struct {
		name string
		ok   bool
		note string
	}
	var results []result
	failures := 0

	quote, err := client.Quote(ctx, "AAPL")
	if err != nil {
		results = append(results, result{"Quote AAPL", false, friendlyCheckError(err)})
		failures++
	} else {
		results = append(results, result{"Quote AAPL", true, fmt.Sprintf("$%.2f  %+.2f%%", quote.Current, quote.Percent)})
	}

	status, err := client.MarketStatus(ctx, "US")
	if err != nil {
		results = append(results, result{"US market status", false, friendlyCheckError(err)})
		failures++
	} else {
		results = append(results, result{"US market status", true, fmt.Sprintf("%s · session=%q", status.SessionLabel(), status.Session)})
	}

	profile, err := client.Profile(ctx, "AAPL")
	if err != nil {
		results = append(results, result{"Company profile", false, friendlyCheckError(err)})
	} else if !profile.Valid() {
		results = append(results, result{"Company profile", false, "empty response"})
	} else {
		results = append(results, result{"Company profile", true, profile.Name + " · " + profile.Exchange})
	}

	metrics, err := client.Metrics(ctx, "AAPL")
	if err != nil {
		results = append(results, result{"Basic financials", false, friendlyCheckError(err)})
	} else if metrics.Unavailable {
		results = append(results, result{"Basic financials", true, "not included in this plan (handled gracefully)"})
	} else {
		results = append(results, result{"Basic financials", true, fmt.Sprintf("%d fields returned", len(metrics.Values))})
	}

	news, err := client.MarketNews(ctx, "general", 0)
	if err != nil {
		results = append(results, result{"General news", false, friendlyCheckError(err)})
	} else {
		results = append(results, result{"General news", true, fmt.Sprintf("%d stories", len(news))})
	}

	companyNews, err := client.CompanyNews(ctx, "AAPL", time.Now().AddDate(0, 0, -7), time.Now())
	if err != nil {
		results = append(results, result{"Company news", false, friendlyCheckError(err)})
	} else {
		results = append(results, result{"Company news", true, fmt.Sprintf("%d AAPL stories", len(companyNews))})
	}

	search, err := client.Search(ctx, "AAPL")
	if err != nil {
		results = append(results, result{"Symbol search", false, friendlyCheckError(err)})
	} else {
		results = append(results, result{"Symbol search", true, fmt.Sprintf("%d matches", len(search))})
	}

	for _, res := range results {
		mark := "✓"
		if !res.ok {
			mark = "✕"
		}
		fmt.Printf("  %s  %-20s %s\n", mark, res.name, res.note)
	}
	stats := client.RateStats()
	fmt.Printf("\nAPI use this minute: %d/%d · total requests: %d · errors: %d\n", stats.Used, stats.Limit, stats.Total, stats.Errors)
	if failures > 0 {
		fmt.Println("\nCritical checks failed. Verify FINNHUB_API_KEY and network access.")
		return 1
	}
	fmt.Println("\nReady. Run `GoTrade` to open the terminal UI.")
	return 0
}

func friendlyCheckError(err error) string {
	switch {
	case errors.Is(err, finnhub.ErrUnauthorized):
		return "API key rejected (401)"
	case errors.Is(err, finnhub.ErrForbidden):
		return "endpoint forbidden (403)"
	case errors.Is(err, finnhub.ErrRateLimited):
		return "rate limited (429)"
	case errors.Is(err, context.DeadlineExceeded):
		return "timed out"
	default:
		return err.Error()
	}
}
