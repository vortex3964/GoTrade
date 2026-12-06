package ui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vortex3964/GoTrade/internal/finnhub"
	"github.com/vortex3964/GoTrade/internal/format"
	"github.com/vortex3964/GoTrade/internal/market"
)

func (m *Model) updateDetailKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "j", "down":
		m.detailScroll++
	case "k", "up":
		m.detailScroll = maxInt(0, m.detailScroll-1)
	case "pgdown", "ctrl+d":
		m.detailScroll += 8
	case "pgup", "ctrl+u":
		m.detailScroll = maxInt(0, m.detailScroll-8)
	case "g", "home":
		m.detailScroll = 0
	case "G", "end":
		m.detailScroll = 9999
	}
	return m, nil
}

func (m *Model) renderDetail(width, height int) string {
	sym := m.snap.Active
	if sym == "" {
		return fitBlock(panel("STOCK", "", styleMuted.Render("No symbol selected. Press / to search."), width, height, true), width, height)
	}
	inst := m.instrument(sym)
	wide := width >= 120
	var combined string
	if wide {
		leftW := width * 65 / 100
		if leftW < 66 {
			leftW = 66
		}
		rightW := width - leftW - 1
		left := stackBlocks([]string{
			m.renderPricePanel(inst, leftW, 12),
			m.renderMetricsPanel(sym, leftW, 9),
			m.renderCompanyProfilePanel(inst, leftW, 7),
			m.renderCompanyNewsPanel(sym, leftW, 11),
		}, 1)
		right := stackBlocks([]string{
			m.renderTradeCard(inst, rightW, 12),
			m.renderReadPanel(sym, rightW, 12),
			m.renderComparePanel(rightW, 13),
		}, 1)
		combined = joinHorizontal(left, right, 1)
	} else {
		blocks := []string{
			m.renderPricePanel(inst, width, 12),
			m.renderMetricsPanel(sym, width, 9),
			m.renderReadPanel(sym, width, 11),
			m.renderComparePanel(width, 12),
			m.renderCompanyProfilePanel(inst, width, 6),
			m.renderCompanyNewsPanel(sym, width, 10),
		}
		combined = stackBlocks(blocks, 1)
	}
	totalLines := len(splitLines(combined))
	maxScroll := maxInt(0, totalLines-height)
	m.detailScroll = clampInt(m.detailScroll, 0, maxScroll)
	return cropBlock(combined, width, height, m.detailScroll)
}

func (m *Model) renderPricePanel(inst market.Instrument, width, height int) string {
	sym := inst.Symbol
	internalW := maxInt(20, width-4)
	qv, ok := m.snap.QuoteFor(sym)
	profile := m.snap.Profiles[sym]
	name := inst.Name
	if profile.Valid() {
		name = profile.Name
	}
	exchange := shortExchange(profile.Exchange)
	if exchange == "" {
		exchange = inst.Sector
	}
	watchMark := styleMuted.Render("press w to watch")
	if m.snap.WatchSet()[sym] {
		watchMark = styleAccent.Render("● WATCHING")
	}
	lines := make([]string, 0, height-2)
	if !ok {
		lines = append(lines, styleBold.Render("$—")+"  "+styleMuted.Render("waiting for quote"))
		lines = append(lines, styleMuted.Render(truncate(name, internalW)))
		lines = append(lines, styleMuted.Render("Fetching the first quote from Finnhub…"))
		return panel(sym, "CONNECTING", strings.Join(lines, "\n"), width, height, true)
	}
	q := qv.Quote
	vs, vsChange := "—", 0.0
	if spy, ok := m.snap.QuoteFor("SPY"); ok {
		vsChange = q.Percent - spy.Quote.Percent
		vs = format.Points(vsChange)
	}
	priceLine := styleAccentBold.Render("$"+format.Price(q.Current)) + "  " +
		changeIconText(q.Percent) + " " + styleForChange(q.Percent).Bold(true).Render(format.Percent(q.Percent)) +
		styleMuted.Render("  ("+format.SignedMoney(q.Change)+")") +
		styleMuted.Render("   vs S&P ") + styleForChange(vsChange).Render(vs)
	lines = append(lines, fitLine(priceLine, internalW))
	nameLine := styleText.Render(truncate(name, maxInt(10, internalW-24))) +
		styleBorder.Render("  ·  ") + styleMuted.Render(truncate(exchange, 18))
	lines = append(lines, fitLine(nameLine+"  "+watchMark, internalW))
	lines = append(lines, "")

	points := m.snap.History[sym]
	if len(points) >= 2 {
		lines = append(lines, styleMuted.Render("SESSION ")+sparkline(points, maxInt(4, internalW-8)))
	} else {
		lines = append(lines, styleMuted.Render("SESSION · collecting live polled ticks (one point every ~20s)"))
	}
	lines = append(lines, rangeBar(q.Low, q.High, q.Current, internalW))
	lines = append(lines, fitLine(
		styleMuted.Render(format.Price(q.Low))+
			styleMuted.Render("  ·  day range  ·  ")+
			styleMuted.Render(format.Price(q.High)),
		internalW))
	gapLine := styleMuted.Render("OPEN ") + styleText.Render(format.Price(q.Open)) +
		styleMuted.Render("   PREV ") + styleText.Render(format.Price(q.PrevClose)) +
		styleMuted.Render("   GAP ") + styleForChange(q.GapPercent()).Render(format.Percent(q.GapPercent())) +
		styleMuted.Render("   RNG ") + styleText.Render(format.PercentUnsigned(q.RangePercent()))
	lines = append(lines, fitLine(gapLine, internalW))
	if metrics, ok := m.snap.Metrics[sym]; ok && !metrics.Unavailable {
		if hi, okHi := metrics.Get(finnhub.Metric52WeekHigh); okHi {
			if lo, okLo := metrics.Get(finnhub.Metric52WeekLow); okLo && hi > lo {
				lines = append(lines, fitLine(rangeBar(lo, hi, q.Current, internalW), internalW))
				lines = append(lines, fitLine(styleMuted.Render("52W low "+format.Price(lo)+"  ·  high "+format.Price(hi)), internalW))
			}
		}
	}
	lines = append(lines, fitLine(styleMuted.Render("QUOTE "+compactAge(qv.At, m.now)+" old · polled, not streamed"), internalW))
	return panel(sym, truncate(strings.ToUpper(exchange), 20), strings.Join(lines, "\n"), width, height, true)
}

func (m *Model) renderMetricsPanel(sym string, width, height int) string {
	internalW := maxInt(20, width-4)
	metrics, ok := m.snap.Metrics[sym]
	profile, hasProfile := m.snap.Profiles[sym]
	type spec struct {
		label string
		value string
	}
	var specs []spec
	add := func(label string, value string) { specs = append(specs, spec{label, value}) }
	if ok && !metrics.Unavailable {
		if v, ok := metrics.Get(finnhub.MetricPE); ok {
			add("P/E", format.Ratio(v))
		}
		if v, ok := metrics.Get(finnhub.MetricForwardPE); ok {
			add("FWD P/E", format.Ratio(v))
		}
		if v, ok := metrics.Get(finnhub.MetricPB); ok {
			add("P/B", format.Ratio(v))
		}
		if v, ok := metrics.Get(finnhub.MetricBeta); ok {
			add("BETA", format.Ratio(v))
		}
		if v, ok := metrics.Get(finnhub.MetricDividendYield); ok {
			add("DIV YIELD", format.PctRaw(v))
		}
		if v, ok := metrics.Get(finnhub.MetricEPS); ok {
			add("EPS TTM", format.Number(v, 2))
		}
		if v, ok := metrics.Get(finnhub.MetricRevenueGrowth); ok {
			add("REV GROWTH", format.PctRaw(v))
		}
		if v, ok := metrics.Get(finnhub.MetricEPSGrowth); ok {
			add("EPS GROWTH", format.PctRaw(v))
		}
		if v, ok := metrics.Get(finnhub.MetricGrossMargin); ok {
			add("GROSS MARGIN", format.PctRaw(v))
		}
		if v, ok := metrics.Get(finnhub.MetricNetMargin); ok {
			add("NET MARGIN", format.PctRaw(v))
		}
		if v, ok := metrics.Get(finnhub.MetricROE); ok {
			add("ROE", format.PctRaw(v))
		}
		if v, ok := metrics.Get(finnhub.MetricAvgVol3M); ok {
			add("3M AVG VOL", metricVolume(v))
		}
		if hasProfile && profile.MarketCapitalization > 0 {
			add("MARKET CAP", format.MarketCap(profile.MarketCapitalization))
		}
		if v, ok := metrics.Get(finnhub.MetricCurrentRatio); ok {
			add("CURRENT", format.Ratio(v))
		}
		if v, ok := metrics.Get(finnhub.MetricDebtEquity); ok {
			add("DEBT/EQ", format.Ratio(v))
		}
	}
	lines := []string{}
	if !ok {
		lines = append(lines, styleMuted.Render("Loading basic financials…"))
		lines = append(lines, styleMuted.Render("Quote and news are already live."))
	} else if metrics.Unavailable {
		lines = append(lines, styleMuted.Render("Basic financials are not included in this Finnhub plan."))
		lines = append(lines, styleMuted.Render("Quote, day range and news continue to update."))
	} else if len(specs) == 0 {
		lines = append(lines, styleMuted.Render("No metrics returned for this symbol."))
	} else {
		bodyH := maxInt(1, height-2)
		cols := 2
		if internalW < 58 {
			cols = 1
		}
		cellW := (internalW - (cols - 1)) / cols
		maxRows := bodyH
		if cols == 2 {
			maxRows = bodyH
		}
		for i := 0; i < len(specs) && len(lines) < maxRows; i += cols {
			row := ""
			for c := 0; c < cols; c++ {
				if i+c >= len(specs) {
					break
				}
				cell := metricLine(specs[i+c].label, styleText.Render(specs[i+c].value), cellW)
				if c > 0 {
					row += " "
				}
				row += cell
			}
			lines = append(lines, fitLine(row, internalW))
		}
	}
	return panel("KEY METRICS", "BASIC FINANCIALS", strings.Join(lines, "\n"), width, height, false)
}

func (m *Model) renderCompanyProfilePanel(inst market.Instrument, width, height int) string {
	internalW := maxInt(20, width-4)
	profile, ok := m.snap.Profiles[inst.Symbol]
	lines := []string{}
	if !ok || !profile.Valid() {
		lines = append(lines, styleMuted.Render("Loading company profile…"))
	} else {
		name := profile.Name
		industry := profile.Industry
		if industry == "" {
			industry = inst.Sector
		}
		lines = append(lines, styleText.Render(truncate(name, internalW)))
		lines = append(lines, styleMuted.Render(truncate(industry, internalW)))
		geo := strings.TrimSpace(strings.Join(nonEmpty(profile.Exchange, profile.Country), " · "))
		if geo != "" {
			lines = append(lines, styleMuted.Render(truncate(geo, internalW)))
		}
		if profile.IPO != "" {
			lines = append(lines, styleMuted.Render("IPO ")+styleText.Render(profile.IPO)+
				styleMuted.Render("   SHARES ")+styleText.Render(format.Volume(profile.ShareOutstanding*1e6)))
		}
		if profile.WebURL != "" {
			lines = append(lines, styleMuted.Render("WEB ")+styleLink.Render(truncate(profile.WebURL, maxInt(5, internalW-4))))
		}
	}
	return panel("COMPANY", "PROFILE", strings.Join(lines, "\n"), width, height, false)
}

func shortExchange(exchange string) string {
	upper := strings.ToUpper(strings.TrimSpace(exchange))
	switch {
	case upper == "":
		return ""
	case strings.Contains(upper, "NASDAQ"):
		return "NASDAQ"
	case strings.Contains(upper, "NEW YORK") || strings.Contains(upper, "NYSE"):
		return "NYSE"
	case strings.Contains(upper, "AMEX") || strings.Contains(upper, "NYSE AMERICAN"):
		return "AMEX"
	case strings.Contains(upper, "CBOE"):
		return "CBOE"
	case strings.Contains(upper, "OTC"):
		return "OTC"
	default:
		return truncate(exchange, 14)
	}
}

func metricVolume(v float64) string {
	// Finnhub returns average daily volume in millions for most symbols, but
	// some responses use raw shares. Normalize both shapes for display.
	if v > 0 && v < 1e6 {
		v *= 1e6
	}
	return format.Volume(v)
}

func nonEmpty(values ...string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			out = append(out, v)
		}
	}
	return out
}

func (m *Model) renderCompanyNewsPanel(sym string, width, height int) string {
	internalW := maxInt(20, width-4)
	lines := []string{}
	items := m.snap.CompanyNews
	if len(items) == 0 {
		lines = append(lines, styleMuted.Render("No direct company mentions in the latest feed."))
		lines = append(lines, styleMuted.Render("Headlines tagged to this symbol without a name are hidden."))
		lines = append(lines, styleMuted.Render("Refreshed every ~10 minutes. Press 4 for the news desk."))
	} else {
		maxItems := maxInt(1, (height-2)/2)
		for i, item := range items {
			if i >= maxItems {
				break
			}
			mark := styleAccent.Render("●")
			style := styleText
			if item.Read {
				mark = styleBorder.Render("○")
				style = styleMuted
			}
			meta := mark + " " + styleMuted.Render(time.Unix(item.Datetime, 0).In(market.NewYork()).Format("15:04")) +
				" " + styleMuted.Render(truncate(item.Source, 12))
			lines = append(lines, fitLine(meta, internalW))
			lines = append(lines, " "+style.Render(truncate(format.CleanText(item.Headline), maxInt(5, internalW-1))))
		}
	}
	return panel("COMPANY NEWS", strings.ToUpper(sym), strings.Join(lines, "\n"), width, height, false)
}

func (m *Model) renderTradeCard(inst market.Instrument, width, height int) string {
	internalW := maxInt(16, width-4)
	qv, ok := m.snap.QuoteFor(inst.Symbol)
	lines := []string{}
	if !ok {
		lines = append(lines, styleMuted.Render("Waiting for quote…"))
		return panel("TRADE CARD", "LIVE", strings.Join(lines, "\n"), width, height, false)
	}
	q := qv.Quote
	lines = append(lines, styleBold.Render("$"+format.Price(q.Current))+"  "+changeIconText(q.Percent)+" "+pctCell(q.Percent))
	lines = append(lines, styleMuted.Render("DAY RANGE"))
	lines = append(lines, rangeBar(q.Low, q.High, q.Current, internalW))
	lines = append(lines, fitLine(styleMuted.Render(format.Price(q.Low))+
		strings.Repeat(" ", maxInt(1, internalW-visibleWidth(format.Price(q.Low))-visibleWidth(format.Price(q.High))))+
		styleMuted.Render(format.Price(q.High)), internalW))
	if metrics, ok := m.snap.Metrics[inst.Symbol]; ok && !metrics.Unavailable {
		if hi, okHi := metrics.Get(finnhub.Metric52WeekHigh); okHi {
			if lo, okLo := metrics.Get(finnhub.Metric52WeekLow); okLo && hi > lo {
				lines = append(lines, styleMuted.Render("52-WEEK RANGE"))
				lines = append(lines, rangeBar(lo, hi, q.Current, internalW))
				lines = append(lines, fitLine(styleMuted.Render(format.Price(lo))+
					strings.Repeat(" ", maxInt(1, internalW-visibleWidth(format.Price(lo))-visibleWidth(format.Price(hi))))+
					styleMuted.Render(format.Price(hi)), internalW))
			}
		}
	}
	vs, vsChange := "—", 0.0
	if spy, ok := m.snap.QuoteFor("SPY"); ok {
		vsChange = q.Percent - spy.Quote.Percent
		vs = format.Points(vsChange)
	}
	lines = append(lines, styleMuted.Render("OPEN ")+styleText.Render(format.Price(q.Open))+
		styleMuted.Render("   PREV ")+styleText.Render(format.Price(q.PrevClose)))
	lines = append(lines, styleMuted.Render("GAP ")+styleForChange(q.GapPercent()).Render(format.Percent(q.GapPercent()))+
		styleMuted.Render("   VS S&P ")+styleForChange(vsChange).Render(vs))
	lines = append(lines, styleMuted.Render("QUOTE ")+styleText.Render(compactAge(qv.At, m.now))+" old")
	return panel("TRADE CARD", "POLLED", strings.Join(lines, "\n"), width, height, false)
}

func (m *Model) renderReadPanel(sym string, width, height int) string {
	internalW := maxInt(16, width-4)
	lines := []string{}
	insights := market.SymbolBrief(m.snap, sym)
	for _, insight := range insights {
		wrapped := wrapText(insight, internalW-2, 0)
		if len(wrapped) == 0 {
			continue
		}
		lines = append(lines, styleAccent.Render("▸ ")+styleText.Render(wrapped[0]))
		for _, cont := range wrapped[1:] {
			lines = append(lines, "  "+styleMuted.Render(cont))
		}
		lines = append(lines, "")
	}
	lines = append(lines, styleMuted.Render("Facts only. Not investment advice."))
	return panel("THE READ", "FACTUAL", strings.Join(lines, "\n"), width, height, false)
}

func (m *Model) renderComparePanel(width, height int) string {
	internalW := maxInt(16, width-4)
	a := m.snap.Active
	b := m.snap.Compare
	if b == "" {
		lines := []string{
			styleMuted.Render("Compare this stock against another symbol."),
			"",
			styleKey.Render("c") + " " + styleMuted.Render("choose a comparison ticker"),
			"",
		}
		for _, line := range wrapText("Side-by-side momentum, valuation, margins and growth — useful for testing a thesis.", internalW, 4) {
			lines = append(lines, styleMuted.Render(line))
		}
		lines = append(lines, "", styleMuted.Render("Not a recommendation."))
		return panel("COMPARE", "OFF", strings.Join(lines, "\n"), width, height, false)
	}
	lines := []string{}
	header := fmt.Sprintf("%-12s %12s %12s", "METRIC", a, b)
	lines = append(lines, styleMuted.Render(truncate(header, internalW)))
	lines = append(lines, styleBorder.Render(strings.Repeat("─", internalW)))
	qa, okA := m.snap.QuoteFor(a)
	qb, okB := m.snap.QuoteFor(b)
	if okA && okB {
		lines = append(lines, compareRow("DAY", format.Percent(qa.Quote.Percent), format.Percent(qb.Quote.Percent), true, 12, internalW))
		spyPct := 0.0
		hasSpy := false
		if spy, ok := m.snap.QuoteFor("SPY"); ok {
			spyPct, hasSpy = spy.Quote.Percent, true
		}
		if hasSpy {
			lines = append(lines, compareRow("VS S&P", format.Points(qa.Quote.Percent-spyPct), format.Points(qb.Quote.Percent-spyPct), true, 12, internalW))
		}
		lines = append(lines, compareRow("DAY RANGE", format.PercentUnsigned(qa.Quote.RangePercent()), format.PercentUnsigned(qb.Quote.RangePercent()), false, 12, internalW))
	}
	ma := m.snap.Metrics[a]
	mb := m.snap.Metrics[b]
	if mb.Symbol == "" {
		lines = append(lines, styleMuted.Render("Fetching fundamentals for "+b+"…"))
	} else if mb.Unavailable && ma.Unavailable {
		lines = append(lines, styleMuted.Render("Fundamentals unavailable on this plan."))
	} else {
		lines = append(lines, compareMetricRow("P/E", ma, mb, finnhub.MetricPE, metricRatio, 12, internalW))
		lines = append(lines, compareMetricRow("FWD P/E", ma, mb, finnhub.MetricForwardPE, metricRatio, 12, internalW))
		lines = append(lines, compareMetricRow("REV GROWTH", ma, mb, finnhub.MetricRevenueGrowth, metricPercent, 12, internalW))
		lines = append(lines, compareMetricRow("GROSS MARGIN", ma, mb, finnhub.MetricGrossMargin, metricPercent, 12, internalW))
		lines = append(lines, compareMetricRow("BETA", ma, mb, finnhub.MetricBeta, metricRatio, 12, internalW))
		currentA, currentB := 0.0, 0.0
		if okA {
			currentA = qa.Quote.Current
		}
		if okB {
			currentB = qb.Quote.Current
		}
		lines = append(lines, compareWeek52Row("52W POS", currentA, currentB, ma, mb, 12, internalW))
	}
	lines = append(lines, "")
	lines = append(lines, styleMuted.Render("x clear comparison · c choose another"))
	return panel("COMPARE", strings.ToUpper(a)+" / "+strings.ToUpper(b), strings.Join(lines, "\n"), width, height, false)
}

type metricKind int

const (
	metricRatio metricKind = iota
	metricPercent
)

func compareMetricRow(label string, a, b finnhub.Metrics, key string, kind metricKind, labelW, width int) string {
	av, aok := a.Get(key)
	bv, bok := b.Get(key)
	as, bs := "—", "—"
	if aok {
		if kind == metricPercent {
			as = format.PctRaw(av)
		} else {
			as = format.Ratio(av)
		}
	}
	if bok {
		if kind == metricPercent {
			bs = format.PctRaw(bv)
		} else {
			bs = format.Ratio(bv)
		}
	}
	return compareRow(label, as, bs, false, labelW, width)
}

func compareWeek52Row(label string, currentA, currentB float64, ma, mb finnhub.Metrics, labelW, width int) string {
	pa, oka := week52Position(ma, currentA)
	pb, okb := week52Position(mb, currentB)
	as, bs := "—", "—"
	if oka {
		as = fmt.Sprintf("%.0f%%", pa)
	}
	if okb {
		bs = fmt.Sprintf("%.0f%%", pb)
	}
	return compareRow(label, as, bs, false, labelW, width)
}

func week52Position(metrics finnhub.Metrics, current float64) (float64, bool) {
	hi, okHi := metrics.Get(finnhub.Metric52WeekHigh)
	lo, okLo := metrics.Get(finnhub.Metric52WeekLow)
	if !okHi || !okLo || hi <= lo || current <= 0 {
		return 0, false
	}
	return (current - lo) / (hi - lo) * 100, true
}

func compareRow(label, av, bv string, color bool, labelW, width int) string {
	rest := width - labelW - 3
	cell := maxInt(7, rest/2)
	aStyle, bStyle := styleText, styleText
	if color {
		aStyle = styleForChange(parseSignedNumber(av))
		bStyle = styleForChange(parseSignedNumber(bv))
	}
	aCell := alignCell(aStyle.Render(av), cell, true)
	bCell := alignCell(bStyle.Render(bv), cell, true)
	return fitLine(styleMuted.Render(alignCell(label, labelW, false))+"  "+aCell+" "+bCell, width)
}

func parseSignedNumber(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" || s == "—" {
		return 0
	}
	s = strings.TrimSuffix(s, "pp")
	s = strings.TrimSuffix(s, "%")
	var v float64
	_, _ = fmt.Sscanf(s, "%f", &v)
	return v
}
