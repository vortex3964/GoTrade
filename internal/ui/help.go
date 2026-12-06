package ui

import (
	"fmt"
	"strings"

	"github.com/vortex3964/GoTrade/internal/config"
)

func (m *Model) renderHelp(width, height int) string {
	panelW := minInt(98, maxInt(50, width-4))
	panelH := minInt(34, maxInt(12, height-2))
	contentW := panelW - 4
	bodyH := panelH - 2

	lines := make([]string, 0, 80)
	add := func(s string) { lines = append(lines, fitLine(s, contentW)) }
	addWrap := func(prefix, text string, style func(string) string) {
		prefixW := visibleWidth(prefix)
		wrapped := wrapText(text, maxInt(8, contentW-prefixW), 0)
		for i, line := range wrapped {
			p := prefix
			if i > 0 {
				p = strings.Repeat(" ", prefixW)
			}
			rendered := line
			if style != nil {
				rendered = style(line)
			}
			add(p + rendered)
		}
	}
	addBullet := func(text string, style func(string) string) {
		addWrap("  • ", text, style)
	}
	muted := func(s string) string { return styleMuted.Render(s) }

	add(styleAccentBold.Render("GOTRADE") + "  " + styleMuted.Render("terminal market desk · v"+config.Version))
	add("")
	add(sectionLine("NAVIGATION", contentW))
	add(helpRow("tab / shift+tab", "cycle market views", contentW))
	add(helpRow("1 2 3 4", "jump to view", contentW))
	add(helpRow("j/k or ↑/↓", "move selection or scroll detail", contentW))
	add(helpRow("g / G", "jump to top / bottom", contentW))
	add(helpRow("Enter", "open detail", contentW))
	add(helpRow("esc", "back to previous view", contentW))
	add(helpRow("/", "symbol search", contentW))
	add(helpRow("?", "this help", contentW))
	add("")
	add(sectionLine("ACTIONS", contentW))
	add(helpRow("w", "add/remove current symbol from watchlist", contentW))
	add(helpRow("r", "refresh active quote, fundamentals and news", contentW))
	add(helpRow("c / x", "compare another symbol / clear comparison", contentW))
	add(helpRow("o", "open selected article or company website", contentW))
	add(helpRow("m / M", "toggle read / mark every loaded story read", contentW))
	add(helpRow("[ / ]", "cycle news feeds: All, General, M&A, Company", contentW))
	add(helpRow("f / s", "cycle S&P filters / sort modes", contentW))
	add(helpRow("mouse wheel", "scroll the current view", contentW))
	add("")
	add(sectionLine("WHAT YOU ARE LOOKING AT", contentW))
	addWrap("  ", "PULSE — fast focus tape, gainers/losers, volatility radar, sector breadth and a local desk brief.", muted)
	addWrap("  ", "S&P 500 — a slow background scan of the full embedded constituent list. Coverage and quote age stay visible.", muted)
	addWrap("  ", "WATCHLIST — persistent cards for the names you care about.", muted)
	addWrap("  ", "NEWS — general market, M&A and active-company headlines with summaries.", muted)
	addWrap("  ", "DETAIL — live session trace, ranges, fundamentals, facts and side-by-side comparison.", muted)
	add("")
	add(sectionLine("DATA & FREE-TIER ETIQUETTE", contentW))
	addBullet("Finnhub free plan: 60 API calls/minute. GoTrade caps itself below that (default 55/min).", muted)
	addBullet("Polling, not streaming: active 20s · indexes 45s · watchlist 75s · focus 90s; the full S&P scan runs slowly.", muted)
	addBullet("Market news ~4 min · company news ~10 min · profiles 24h · basic metrics 1h.", muted)
	addBullet("No premium endpoints are requested. If one is unavailable it is marked and skipped.", muted)
	addBullet("429 responses trigger a global cooldown and retry. Network failures use circuit-breaker backoff.", muted)
	addBullet("Responses are cached locally and persisted; stale ages are shown rather than hidden.", muted)
	addBullet("Data may be delayed or incomplete. Informational only — not investment advice.", muted)
	add("")
	add(sectionLine("SOURCES & CONFIGURATION", contentW))
	addBullet("Quotes, profiles, basic financials and news: Finnhub (finnhub.io).", muted)
	addBullet("S&P 500 constituents: datasets/s-and-p-500-companies, CC BY-SA 4.0.", muted)
	addBullet("TUI built with Charm Bubble Tea, Bubbles and Lip Gloss.", muted)
	addBullet("Set FINNHUB_API_KEY in .env or environment. Optional polling knobs are documented in README.md.", muted)
	add("")
	add(sectionLine("CURRENT API SESSION", contentW))
	add(fmt.Sprintf("  %s requests sent  ·  %s errors  ·  %s in the last 60s (limit %s)",
		styleText.Render(fmt.Sprintf("%d", m.snap.Rate.Total)),
		styleText.Render(fmt.Sprintf("%d", m.snap.Rate.Errors)),
		styleText.Render(fmt.Sprintf("%d", m.snap.Rate.Used)),
		styleText.Render(fmt.Sprintf("%d", m.snap.Rate.Limit)),
	))

	maxScroll := maxInt(0, len(lines)-bodyH)
	m.helpScroll = clampInt(m.helpScroll, 0, maxScroll)
	visible := lines[m.helpScroll:]
	if len(visible) > bodyH {
		visible = visible[:bodyH]
	}
	for len(visible) < bodyH {
		visible = append(visible, "")
	}

	box := panel("HELP & DATA NOTES", "ESC CLOSE", strings.Join(visible, "\n"), panelW, panelH, true)
	return centerBlock(box, width, height)
}

func helpRow(key, label string, width int) string {
	keyCol := 18
	if width < 64 {
		keyCol = 14
	}
	key = alignCell(styleKey.Render(key), keyCol, false)
	labelW := maxInt(4, width-keyCol-2)
	return "  " + key + styleMuted.Render(alignCell(label, labelW, false))
}
