# GoTrade

A fast, dense stock-market terminal for the **Finnhub free plan**, built in Go with
[Charm](https://charm.sh/) Bubble Tea, Bubbles and Lip Gloss.

GoTrade is polling-first and deliberately frugal with API calls: it keeps a live
focus tape, a full S&P 500 radar, a persistent watchlist, a news desk with a
reader, and a stock detail page with session ranges, fundamentals, a local
factual brief and side-by-side comparison.

![GoTrade market pulse](docs/pulse.png)

![GoTrade stock detail](docs/detail.png)

## Why it is different

- **Built for the free tier.** Finnhub's free plan allows 60 calls/minute.
  GoTrade self-caps at 55, caches aggressively, backs off on HTTP 429, and pauses
  background scans while you interact.
- **Polling, not streaming.** Quotes are refreshed in the background with
  priority tiers instead of a websocket. You can always see how old a quote is.
- **Honest charts.** Historical candles are a premium Finnhub endpoint, so
  GoTrade does **not** call them. The session trace is assembled from live polled
  ticks, clearly labelled, and persists across restarts. Day and 52-week range
  bars use fields that are included on the free plan.
- **No hidden paid APIs.** Only free Finnhub endpoints are used. If an endpoint
  is unavailable on a particular plan it is marked and skipped.
- **No API key exposure.** The key is loaded from `.env` or the environment at
  runtime and is never printed, logged, or written to state/cache files.

## Features

### Pulse

Index proxies (SPY, QQQ, DIA, IWM), leaders/laggards, volatility radar, sector
breadth, the focus tape, a locally generated desk brief, and a news rail. Wide
terminals get the right rail; narrow terminals prioritise the tape and cards.

### S&P 500 radar

The full embedded 503-security constituent list is scanned gradually in the
background within the free-tier budget:

- `f` cycles **All → Gainers → Losers → Volatile → Beating S&P**
- `s` cycles sorts including **change, intraday range, relative performance and A–Z**
- `VS S&P` is the stock's move minus SPY's move in percentage points
- quote age and scan coverage are always shown
- cached data paints instantly on restart

The first scan can take roughly 10–30 minutes. It is intentionally slow: the scanner
uses leftover request budget so the focus tape stays fresh.

### Watchlist

Persistent, card-based watchlist with focus polling, session statistics, a
breadth strip and a compact tape. Add or remove symbols from any screen with
`w`; persist across restarts.

### News desk

- general market news and M&A feeds polled with Finnhub's `minId`
- active-company news cached separately and filtered to headlines/summaries
  that directly mention the company (tagged-but-unrelated Yahoo stories are
  hidden; the raw cache is retained)
- the **All** feed is market news (general + M&A); company stories live in the
  **Company** feed and stock detail
- unread state persists
- summaries, category, source, related tickers, original link, and `o` to open
  the article in your browser
- company-feed items occasionally arrive with a Finnhub API URL instead of the
  publisher's URL; those are marked as unavailable rather than opening a broken
  link
- automatic read marking after you dwell on a story

### Stock detail

- live session trace assembled from polls
- day and 52-week range bars
- price, change, gap, open/previous close, relative performance
- P/E, forward P/E, P/B, beta, dividend yield, EPS, growth, margins, ROE,
  average volume, market cap and more when the free plan returns them
- company profile and directly relevant company news
- deterministic "The Read" facts
- comparison mode: momentum, valuation, margins, growth, beta and 52-week
  positioning side-by-side

### Everywhere

- full keyboard control plus mouse-wheel scrolling
- responsive layouts down to 64×18 (100×30+ recommended)
- API-budget meter, cooldown state, stale-age indicators
- local cache and preference persistence
- `--check` endpoint verification
- Linux/macOS and Windows launchers/installers

## Quick start

Requirements: **Go 1.22+**, **Git** (for `GoTrade upgrade`), a terminal, and a
free [Finnhub API key](https://finnhub.io/register).

```bash
git clone https://github.com/vortex3964/GoTrade.git
cd GoTrade
cp .env.example .env
# edit .env and set FINNHUB_API_KEY=...
./run.sh
```

On Windows PowerShell:

```powershell
git clone https://github.com/vortex3964/GoTrade.git
cd GoTrade
Copy-Item .env.example .env
# edit .env and set FINNHUB_API_KEY=...
.\run.ps1
```

`run.sh` / `run.ps1` build into a local `.gotrade/` directory (gitignored) and
launch from the repository root, so the repo `.env` is found. Arguments are
forwarded:

```bash
./run.sh --check
```

### Install as a single command

Linux/macOS:

```bash
./install.sh
# after install and a PATH refresh:
GoTrade
```

Windows:

```powershell
.\install.ps1
# new terminal:
GoTrade
```

Or double-click `install.bat` (bypasses ExecutionPolicy and pauses). The
installer:

- builds a release binary named **GoTrade** into `~/.local/bin` (Linux/macOS)
  or `%LOCALAPPDATA%\GoTrade\bin` (Windows)
- adds that directory to the user PATH on Windows
- records the source checkout and installed binary path in the per-user
  `install.json` so `GoTrade upgrade` can find them
- copies an existing repo `.env` into the per-user GoTrade config directory if
  no config key exists, **without printing its contents**
- prints the exact command to use

Set `GOTRADE_BIN_DIR` to override the Linux/macOS install directory.

The installed command is **`GoTrade`**, with a capital G and T. On
case-sensitive filesystems (Linux), type it exactly that way. Windows is
case-insensitive.

### Verify the key

```bash
GoTrade --check
# or
./run.sh --check
```

This makes seven free-plan calls and reports quote, market status, profile,
basic financials, general news, company news and symbol search availability.

### Upgrade

After installing from a Git checkout:

```bash
GoTrade upgrade
```

The updater:

- fetches the configured `origin`
- refuses to run with uncommitted/untracked checkout changes
- fast-forwards when upstream is ahead; rebuilds locally when the checkout is
  ahead of upstream
- refuses diverged branches and never discards work
- rebuilds and atomically replaces the installed `GoTrade` binary
- on Windows, stages a helper if the running executable is locked, then replaces
  it after the process exits

You can also invoke the updater directly:

```bash
./update.sh          # Linux/macOS
.\update.ps1         # Windows PowerShell
update.bat           # Windows, bypasses ExecutionPolicy
```

If the source checkout has moved, set `GOTRADE_SOURCE_DIR` or reinstall.
`GoTrade upgrade` does not require an API key.

## Keyboard

| Context | Keys |
| --- | --- |
| Global | `tab` / `shift+tab` views · `1`–`4` jump · `/` search · `?` help · `r` refresh · `q` quit |
| Pulse | `j/k` focus selection · `g/G` top/bottom · `enter` detail · `w` watch |
| S&P 500 | `j/k` move · `enter` detail · `w` watch · `f` filter · `s` sort |
| Watchlist | `j/k` move · `enter` detail · `w` remove · `/` add |
| News | `j/k` stories · `[`/`]` feed · `enter` open article · `m` read/unread · `M` all read |
| Detail | `j/k` scroll · `w` watch · `c` compare · `x` clear comparison · `o` website · `esc` back |
| Search | type · `↑/↓` select · `enter` open · `esc` close |
| Help | `j/k` scroll · `esc` close |

Mouse wheel scrolls the active view. `ctrl+c` always quits.

## API etiquette and rate limits

Finnhub's free plan permits **60 API calls/minute**. GoTrade defaults to a
self-imposed **55 calls/minute** token bucket with a small burst, and has a hard
upper bound of 60 even if configured higher.

Default polling schedule:

| Data | Interval |
| --- | --- |
| Active detail symbol | 20s |
| Comparison symbol | 30s |
| Index proxies | 45s |
| Watchlist | 75s |
| Curated focus universe | 90s |
| Full S&P 500 | 30m target, leftover budget |
| US market status | 3m |
| General/M&A news | 4m |
| Company news | 10m |
| Profiles | 24h cache |
| Basic financials | 1h cache |

When the market is closed, polling slows to 10 minutes for the active/index
set, 30 minutes for focus/watchlist, and 6 hours for the scan. A first-run or
post-weekend scan may still fill the S&P table gradually; the header always
shows the session.

Additional safeguards:

- interactive actions pause background polling for 6 seconds
- HTTP 429 honors `Retry-After` and applies a global cooldown
- repeated network failures trigger a short circuit breaker
- only GET requests; no order placement, trading, or authenticated actions
- no premium endpoints are requested
- free endpoints used: quote, profile2, basic financials, market status, general
  and merger news, company news, symbol search
- company news is capped and filtered locally
- all ages are visible; stale data is never presented as fresh

The app consumes the free plan continuously but stays below the documented
ceiling. There is no daily call cap on this plan.

## Configuration

The loader reads `.env` from the working directory, up to four parent
directories while developing, and the per-user config directory:

- Linux: `~/.config/gotrade/.env`
- Windows: `%APPDATA%\gotrade\.env`

`FINNHUB_API_KEY` is preferred. `API_KEY`, `FINNHUB_TOKEN` and `SECRET` are
accepted as backwards-compatible fallbacks.

| Variable | Default | Notes |
| --- | --- | --- |
| `FINNHUB_API_KEY` | — | free Finnhub key |
| `GOTRADE_API_LIMIT` | `55` | self-cap per minute, clamped 1–60 |
| `GOTRADE_ACTIVE_REFRESH` | `20s` | active quote interval |
| `GOTRADE_COMPARE_REFRESH` | `30s` | comparison quote interval |
| `GOTRADE_INDEX_REFRESH` | `45s` | SPY/QQQ/DIA/IWM |
| `GOTRADE_WATCHLIST_REFRESH` | `75s` | watched names |
| `GOTRADE_FOCUS_REFRESH` | `90s` | fast focus universe |
| `GOTRADE_SP500_REFRESH` | `30m` | scanner target |
| `GOTRADE_MARKET_STATUS_REFRESH` | `3m` | exchange session |
| `GOTRADE_NEWS_REFRESH` | `4m` | market feeds |
| `GOTRADE_COMPANY_NEWS_REFRESH` | `10m` | active company |
| `GOTRADE_CONFIG_DIR` | user config root | app appends `/gotrade` |
| `GOTRADE_CACHE_DIR` | user cache root | app appends `/gotrade` |
| `GOTRADE_BIN_DIR` | installer | Linux/macOS install destination |

Intervals are sanity-floored in code so a typo cannot turn the poller into a
rate-limit denial-of-service.

## State, cache, and security

- Preferences: `~/.config/gotrade/state.json` (Linux) or
  `%APPDATA%\gotrade\state.json` (Windows)
- Cache: `~/.cache/gotrade/cache.json` (Linux) or
  `%LOCALAPPDATA%\gotrade\cache.json` (Windows)
- Log: alongside the cache as `gotrade.log`
- Installer metadata: `~/.config/gotrade/install.json` or
  `%APPDATA%\gotrade\install.json` (source and binary paths only, no secrets)
- Update helper path: `~/.config/gotrade/bin-path` (installed binary path only)
- Files are written atomically with owner-only mode where supported
- The API token is sent only in the `X-Finnhub-Token` header, never in a URL
- `.env` is gitignored and is never included in state or cache
- No credential values are committed; the repository contains only variable
  names and an empty `.env.example`
- Browser launches happen only after an explicit `o`/`enter` action

## Project layout

```
cmd/gotrade          CLI entry point, --check and TUI bootstrap
internal/config      .env/environment loading and clamping
internal/finnhub     typed client, token-bucket limiter, retries, free endpoints
internal/market      polling service, embedded S&P 500 universe, cache, analysis
internal/store       atomic JSON state/cache primitives
internal/format      prices, percentages, ages, wrapping
internal/ui          Bubble Tea views, panels, cards and responsive layout
run.sh / run.ps1     one-command local launchers
install.sh / .ps1    install GoTrade, record install.json, copy .env safely
update.sh / .ps1     clean fast-forward, rebuild, and atomically replace
```

The data client and the UI are deliberately separated. Adding another official
free provider would mean implementing its own limiter and normalizing it into
the `market` snapshot; GoTrade currently focuses exclusively on Finnhub so the
free-tier contract is simple and predictable.

## Development

```bash
make test      # go test ./...
make vet       # go vet ./...
make build     # bin/GoTrade
./run.sh       # local build + launch
make upgrade   # direct updater path
```

The test suite covers the API client, rate limiter, universe, analysis
math, formatting, persistence, and terminal layout sizes without making network
calls. `--check` is the live smoke test.

## Data sources and attribution

- Quotes, profiles, basic financials, market status and news: **Finnhub**
  (https://finnhub.io). Free-plan data may be delayed or incomplete.
- S&P 500 constituent snapshot: **datasets/s-and-p-500-companies**, sourced from
  Wikipedia, licensed **CC BY-SA 4.0**. The reduced extract lives at
  `internal/market/data/sp500.csv`; see its attribution file. Membership
  changes over time.
- TUI: **Charm Bubble Tea**, Bubbles, Lip Gloss, and x/ansi.

The local "desk brief" is deterministic software analysis of the quotes shown
on screen. It is not an AI model, a recommendation engine, or investment advice.

## Disclaimer

GoTrade is an informational viewer. It does not place orders, connect to a
brokerage, or manage money. Data can be wrong, delayed, or missing. Nothing in
the app is investment advice. Verify anything important with your broker and
the primary source.
