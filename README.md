# GoTrade

GoTrade is a terminal stock viewer for the Finnhub free API, written in Go with
[Bubble Tea](https://github.com/charmbracelet/bubbletea) and Lip Gloss.

It polls quotes directly, caches responses, and stays within Finnhub's free-plan
rate limits. It does not use a websocket, paid endpoints, or unofficial
market-data providers.

## Features

- **Pulse** — SPY/QQQ/DIA/IWM cards, gainers/losers, volatility ranking, sector breadth, and a focus tape.
- **S&P 500** — embedded 503-constituent list, gradual background quote scan, quote age, coverage, and filters for All, Gainers, Losers, Volatile, and Beating S&P.
- **Watchlist** — persistent stock cards; add or remove any symbol with `w`.
- **News** — general market, M&A, and active-company feeds with summaries, unread state, and browser links.
- **Stock detail** — session trace from polled ticks, day/52-week ranges, quote statistics, free Finnhub fundamentals, company profile, relevant company news, and side-by-side comparison.
- **Interface** — responsive panels, keyboard controls, mouse-wheel scrolling, and local caching.

## Requirements

- Go 1.22 or newer
- Git, for `GoTrade upgrade`
- A free [Finnhub API key](https://finnhub.io/register)
- A terminal at least 80×24; 100×30 or larger is recommended
- Windows Terminal is recommended on Windows

## Run from source

Linux/macOS:

```bash
git clone https://github.com/vortex3964/GoTrade.git
cd GoTrade
cp .env.example .env
# edit .env and set FINNHUB_API_KEY=...
./run.sh
```

Windows PowerShell:

```powershell
git clone https://github.com/vortex3964/GoTrade.git
cd GoTrade
Copy-Item .env.example .env
# edit .env and set FINNHUB_API_KEY=...
.\run.ps1
```

`./run.sh` and `.\run.ps1` build into the gitignored `.gotrade/` directory and
launch the app. Arguments are forwarded, for example:

```bash
./run.sh --check
```

`--check` makes seven free Finnhub calls and tests quote, market status,
profile, financials, news, company news, and symbol search.

## Install

```bash
./install.sh      # Linux/macOS
.\install.ps1     # Windows PowerShell
```

After installation, run:

```bash
GoTrade
```

The installed command is `GoTrade`, capital G and T. On Linux it is
case-sensitive. On Windows, the installer adds its directory to the user PATH;
open a new terminal afterward. If `~/.local/bin` is not on PATH on Linux/macOS,
the installer prints the line to add.

Installers place the binary in `~/.local/bin/GoTrade` (Linux/macOS) or
`%LOCALAPPDATA%\GoTrade\bin\GoTrade.exe` (Windows), record the source checkout
for upgrades, and copy `.env` into the per-user config if needed. The `.env`
contents are never printed.

## Upgrade

```bash
GoTrade upgrade
```

The updater fetches `origin`, fast-forwards when upstream is ahead, and rebuilds
from the checkout when local commits are ahead. It refuses dirty or diverged
trees and never discards changes. The running binary is replaced atomically on
Linux/macOS; Windows stages the replacement until the process exits.

Direct updater scripts:

```bash
./update.sh          # Linux/macOS
.\update.ps1         # Windows
update.bat           # Windows wrapper
```

The updater requires Git and Go and does not require an API key. If the checkout
moved, set `GOTRADE_SOURCE_DIR` or reinstall.

## Keys

| Context | Keys |
| --- | --- |
| Global | `tab` views · `1`–`4` jump · `/` search · `r` refresh · `?` help · `q` quit |
| Pulse / S&P | `j/k` move · `enter` detail · `w` watch · `f` filter · `s` sort |
| Watchlist | `j/k` move · `enter` detail · `w` remove · `/` add |
| News | `j/k` stories · `[`/`]` feed · `enter` open · `m` read/unread · `M` read all |
| Detail | `j/k` scroll · `w` watch · `c` compare · `x` clear compare · `o` website · `esc` back |
| Search | type · `↑/↓` choose · `enter` open · `esc` close |

Mouse wheel scrolls the active view. `ctrl+c` quits.

## API behavior

Finnhub's free plan allows 60 calls/minute. GoTrade caps itself at 55 and uses a
short cooldown on HTTP 429.

Default polling: active symbol 20s, indexes 45s, watchlist 75s, focus list 90s,
market status 3m, market news 4m, company news 10m. The full S&P 500 scan uses
leftover budget and may take 10–30 minutes on first run. Cached data loads
immediately on restart.

Only free endpoints are used. Historical candles are not requested; the session
trace is built from live polled ticks. Profiles are cached for 24 hours and basic
financials for one hour.

## Configuration

The preferred key name is `FINNHUB_API_KEY`; `API_KEY`, `FINNHUB_TOKEN`, and
`SECRET` are accepted as fallbacks. `.env` is read from the working directory,
up to three parent directories, or the per-user config directory.

Optional variables:

| Variable | Default |
| --- | --- |
| `GOTRADE_API_LIMIT` | `55` |
| `GOTRADE_ACTIVE_REFRESH` | `20s` |
| `GOTRADE_FOCUS_REFRESH` | `90s` |
| `GOTRADE_SP500_REFRESH` | `30m` |
| `GOTRADE_NEWS_REFRESH` | `4m` |
| `GOTRADE_CONFIG_DIR` | user config root |
| `GOTRADE_CACHE_DIR` | user cache root |

## Data and security

- Market data and news come from Finnhub and may be delayed or incomplete.
- The S&P 500 constituent snapshot comes from `datasets/s-and-p-500-companies`, sourced from Wikipedia and licensed CC BY-SA 4.0. See `internal/market/data/ATTRIBUTION.md`.
- State is stored in `~/.config/gotrade/state.json` (Linux) or `%APPDATA%\gotrade\state.json` (Windows). Cache and logs are under the user cache directory.
- The API token is sent only in the `X-Finnhub-Token` header. It is not printed, logged, or written to state or cache files. `.env` is gitignored.
- GoTrade is informational only, does not place orders, and is not investment advice.
