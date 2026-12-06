package ui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vortex3964/GoTrade/internal/format"
	"github.com/vortex3964/GoTrade/internal/market"
)

func (m *Model) updatePulseKey(key string) (tea.Model, tea.Cmd) {
	list := m.focusList()
	switch key {
	case "j", "down":
		m.pulseCursor = clampInt(m.pulseCursor+1, 0, maxInt(0, len(list)-1))
	case "k", "up":
		m.pulseCursor = clampInt(m.pulseCursor-1, 0, maxInt(0, len(list)-1))
	case "g", "home":
		m.pulseCursor = 0
	case "G", "end":
		m.pulseCursor = maxInt(0, len(list)-1)
	case "pgdown", "ctrl+d":
		m.pulseCursor = clampInt(m.pulseCursor+8, 0, maxInt(0, len(list)-1))
	case "pgup", "ctrl+u":
		m.pulseCursor = clampInt(m.pulseCursor-8, 0, maxInt(0, len(list)-1))
	case "enter":
		if len(list) > 0 {
			m.openDetail(list[m.pulseCursor])
		}
	}
	return m, nil
}

func (m *Model) renderPulse(width, height int) string {
	if height < 10 {
		return fitBlock(styleMuted.Render("Pulse view needs a little more vertical space."), width, height)
	}
	stats := market.AnalyzeFocus(m.snap)
	railW := 0
	if width >= 136 {
		railW = 36
	}
	centerW := width
	if railW > 0 {
		centerW = width - railW - 1
	}
	if height < 24 {
		return m.renderCompactPulse(centerW, height)
	}

	indexH := 6
	moversH := 8
	bottomH := height - indexH - moversH - 2
	if bottomH < 7 {
		moversH = 7
		bottomH = height - indexH - moversH - 2
	}
	if bottomH < 6 {
		return m.renderCompactPulse(centerW, height)
	}

	index := m.renderIndexStrip(centerW, indexH)
	moversW := distributeWidths(centerW, 2, 1)
	movers := joinHorizontal(
		m.renderMoversPanel("TOP GAINERS", "FOCUS", stats.Gainers, moversW[0], moversH, true),
		m.renderMoversPanel("TOP LOSERS", "FOCUS", stats.Losers, moversW[1], moversH, false),
		1,
	)

	var bottom string
	if centerW >= 108 && bottomH >= 8 {
		bw := distributeWidths(centerW, 2, 1)
		focusW := bw[0]
		sectorW := bw[1]
		if centerW >= 130 {
			focusW = centerW * 64 / 100
			sectorW = centerW - focusW - 1
		}
		bottom = joinHorizontal(
			m.renderFocusTable(focusW, bottomH),
			m.renderSectorPanel(stats, sectorW, bottomH),
			1,
		)
	} else {
		bottom = m.renderFocusTable(centerW, bottomH)
	}

	center := fitBlock(stackBlocks([]string{index, movers, bottom}, 1), centerW, height)
	if railW == 0 {
		return center
	}
	briefH := minInt(14, maxInt(10, height/3))
	volH := 0
	if height >= 32 {
		volH = 9
	}
	newsH := height - briefH - volH - 1
	if volH > 0 {
		newsH-- // second gap
	}
	var rail string
	if volH > 0 && newsH >= 6 {
		rail = stackBlocks([]string{
			m.renderBriefPanel(stats, railW, briefH),
			m.renderVolatilityPanel(stats, railW, volH),
			m.renderNewsRail(railW, newsH),
		}, 1)
	} else if newsH >= 6 {
		rail = joinV(
			m.renderBriefPanel(stats, railW, briefH),
			m.renderNewsRail(railW, newsH),
		)
	} else {
		rail = m.renderBriefPanel(stats, railW, height)
	}
	rail = fitBlock(rail, railW, height)
	return joinHorizontal(center, rail, 1)
}

func (m *Model) renderCompactPulse(width, height int) string {
	if height < 8 {
		return m.renderFocusTable(width, height)
	}
	indexH := 5
	if height < 14 {
		indexH = 4
	}
	index := m.renderIndexStrip(width, indexH)
	focusH := height - indexH - 1
	if focusH < 5 {
		return index
	}
	focus := m.renderFocusTable(width, focusH)
	return fitBlock(stackBlocks([]string{index, focus}, 1), width, height)
}

func (m *Model) renderIndexStrip(width, height int) string {
	widths := distributeWidths(width, 4, 1)
	cards := []string{
		m.renderIndexCard("SPY", widths[0], height),
		m.renderIndexCard("QQQ", widths[1], height),
		m.renderIndexCard("DIA", widths[2], height),
		m.renderIndexCard("IWM", widths[3], height),
	}
	row := cards[0]
	for i := 1; i < len(cards); i++ {
		row = joinHorizontal(row, cards[i], 1)
	}
	return row
}

func (m *Model) renderIndexCard(symbol string, width, height int) string {
	focused := m.view == viewDetail && m.snap.Active == symbol
	internalW := maxInt(4, width-4)
	qv, ok := m.snap.QuoteFor(symbol)
	body := make([]string, 0, maxInt(1, height-2))
	if !ok {
		body = append(body, styleBold.Render("$—")+"  "+styleMuted.Render("waiting"))
		body = append(body, styleBorder.Render(strings.Repeat("─", internalW)))
		body = append(body, styleMuted.Render(shortIndexName(symbol)))
		if height > 5 {
			body = append(body, styleMuted.Render("connecting to Finnhub…"))
		}
	} else {
		q := qv.Quote
		price := styleBold.Render("$" + format.Price(q.Current))
		change := pctCell(q.Percent)
		body = append(body, price+"  "+change)
		points := m.snap.History[symbol]
		if len(points) >= 2 {
			body = append(body, sparkline(points, internalW))
		} else {
			body = append(body, rangeBar(q.Low, q.High, q.Current, internalW))
		}
		body = append(body, styleMuted.Render(fmt.Sprintf("rng %s · hi %s", format.PercentUnsigned(q.RangePercent()), format.Price(q.High))))
		if height > 5 {
			body = append(body, styleMuted.Render(fmt.Sprintf("lo %s · %s", format.Price(q.Low), compactAge(qv.At, m.now))))
		}
	}
	badge := shortIndexName(symbol)
	return panel(symbol, badge, strings.Join(body, "\n"), width, height, focused)
}

func (m *Model) renderMoversPanel(title, badge string, movers []market.Mover, width, height int, gainers bool) string {
	bodyH := maxInt(1, height-2)
	internalW := maxInt(10, width-4)
	var lines []string
	if len(movers) == 0 {
		lines = append(lines, styleMuted.Render("No "+strings.ToLower(strings.TrimPrefix(title, "TOP "))+" in the focus set."))
		lines = append(lines, styleMuted.Render("Waiting for the next poll."))
	} else {
		maxAbs := 0.0
		for _, mover := range movers {
			v := mover.Change
			if !gainers {
				v = -v
			}
			if v > maxAbs {
				maxAbs = v
			}
		}
		if maxAbs < 0.01 {
			maxAbs = 1
		}
		maxRows := maxInt(1, bodyH)
		if len(movers) < maxRows {
			maxRows = len(movers)
		}
		for i := 0; i < maxRows; i++ {
			lines = append(lines, m.moverLine(i+1, movers[i], internalW, maxAbs, gainers))
		}
	}
	return panel(title, badge, strings.Join(lines, "\n"), width, height, false)
}

func (m *Model) moverLine(rank int, mover market.Mover, width int, maxAbs float64, gainers bool) string {
	change := mover.Change
	barRatio := change / maxAbs
	color := colGreen
	if !gainers {
		barRatio = -change / maxAbs
		color = colRed
	}
	barRatio = maxFloat64(0, minFloat64(1, barRatio))
	rankText := styleMuted.Render(fmt.Sprintf("%d", rank))
	symW := 6
	changeW := 8
	priceW := 8
	rangeW := 7
	barW := width - 2 - symW - changeW - priceW - rangeW - 5
	if barW < 3 {
		barW = 3
	}
	if barW > 10 {
		barW = 10
	}
	sym := styleBold.Render(alignCell(mover.Instrument.Symbol, symW, false))
	chg := alignCell(pctCell(change), changeW, true)
	bar := progressBar(barRatio, barW, color)
	price := styleText.Render(alignCell(format.Price(mover.Quote.Current), priceW, true))
	rng := styleMuted.Render(alignCell("r "+format.PercentUnsigned(mover.Range), rangeW, true))
	line := rankText + " " + sym + " " + chg + " " + bar + " " + price + " " + rng
	return fitLine(line, width)
}

func (m *Model) renderFocusTable(width, height int) string {
	list := m.focusList()
	internalW := maxInt(20, width-4)
	rowsVisible := maxInt(1, height-4)
	m.pulseScroll = ensureVisible(m.pulseCursor, m.pulseScroll, rowsVisible, len(list))

	showName := internalW >= 76
	nameW := 0
	if showName {
		nameW = internalW - 54
	}
	symW, lastW, chgW, rangeW, vsW, ageW := 7, 9, 8, 7, 8, 5
	if !showName {
		lastW, chgW, rangeW, vsW = 10, 8, 7, 8
	}
	header := "  " + styleMuted.Render(alignCell("SYMBOL", symW, false)) + " "
	if showName {
		header += styleMuted.Render(alignCell("COMPANY", nameW, false)) + " "
	}
	header += styleMuted.Render(alignCell("LAST", lastW, true)) + " " +
		styleMuted.Render(alignCell("CHG%", chgW, true)) + " " +
		styleMuted.Render(alignCell("RANGE", rangeW, true)) + " " +
		styleMuted.Render(alignCell("VS S&P", vsW, true)) + " " +
		styleMuted.Render(alignCell("AGE", ageW, true))
	sep := styleBorder.Render(strings.Repeat("─", internalW))
	lines := []string{fitLine(header, internalW), fitLine(sep, internalW)}

	if len(list) == 0 {
		lines = append(lines, styleMuted.Render("Collecting the focus universe…"))
	} else {
		end := minInt(len(list), m.pulseScroll+rowsVisible)
		for i := m.pulseScroll; i < end; i++ {
			inst := list[i]
			qv, ok := m.snap.QuoteFor(inst.Symbol)
			selected := i == m.pulseCursor
			marker := "  "
			if selected {
				marker = styleSelBar.Render("▌") + " "
			}
			sym := alignCell(inst.Symbol, symW, false)
			if selected {
				sym = styleSel.Render(sym)
			} else {
				sym = styleText.Bold(true).Render(sym)
			}
			row := marker + sym + " "
			if showName {
				row += styleMuted.Render(alignCell(inst.Name, nameW, false)) + " "
			}
			if !ok {
				row += styleMuted.Render(alignCell("—", lastW, true)) + " " +
					styleMuted.Render(alignCell("—", chgW, true)) + " " +
					styleMuted.Render(alignCell("—", rangeW, true)) + " " +
					styleMuted.Render(alignCell("—", vsW, true)) + " " +
					styleMuted.Render(alignCell("—", ageW, true))
			} else {
				q := qv.Quote
				vs := "—"
				if spy, ok := m.snap.QuoteFor("SPY"); ok {
					vs = format.Points(q.Percent - spy.Quote.Percent)
				}
				vsStyle := styleMuted
				if spy, ok := m.snap.QuoteFor("SPY"); ok {
					vsStyle = styleForChange(q.Percent - spy.Quote.Percent)
				}
				row += styleText.Render(alignCell(format.Price(q.Current), lastW, true)) + " " +
					alignCell(pctCell(q.Percent), chgW, true) + " " +
					styleMuted.Render(alignCell(format.PercentUnsigned(q.RangePercent()), rangeW, true)) + " " +
					alignCell(vsStyle.Render(vs), vsW, true) + " " +
					styleMuted.Render(alignCell(compactAge(qv.At, m.now), ageW, true))
			}
			lines = append(lines, fitLine(row, internalW))
		}
	}
	return panel("FOCUS TAPE", fmt.Sprintf("%d NAMES", len(list)), strings.Join(lines, "\n"), width, height, true)
}

func (m *Model) renderSectorPanel(stats market.MarketStats, width, height int) string {
	internalW := maxInt(12, width-4)
	lines := make([]string, 0, height-2)
	if len(stats.Sectors) == 0 {
		lines = append(lines, styleMuted.Render("Waiting for sector data…"))
	}
	nameW := minInt(18, maxInt(8, internalW/2))
	pctW := 8
	barW := internalW - nameW - pctW - 2
	if barW < 4 {
		barW = 4
	}
	for _, sector := range stats.Sectors {
		if len(lines) >= maxInt(1, height-2) {
			break
		}
		color := colGreen
		ratio := sector.AvgChange / 4
		if sector.AvgChange < 0 {
			color = colRed
			ratio = -sector.AvgChange / 4
		}
		ratio = maxFloat64(-1, minFloat64(1, ratio))
		if ratio < 0 {
			ratio = -ratio
		}
		name := styleMuted.Render(alignCell(compactSector(sector.Sector, nameW), nameW, false))
		pct := alignCell(pctCell(sector.AvgChange), pctW, true)
		bar := progressBar(ratio, barW, color)
		lines = append(lines, name+" "+pct+" "+bar)
	}
	return panel("SECTOR PULSE", "EQUAL WEIGHT", strings.Join(lines, "\n"), width, height, false)
}

func (m *Model) renderBriefPanel(stats market.MarketStats, width, height int) string {
	internalW := maxInt(12, width-4)
	lines := make([]string, 0, height-2)
	breadthLabel := "BREADTH"
	breadthCount := fmt.Sprintf("%d/%d", stats.Breadth.Advancing, stats.Breadth.Total)
	barW := maxInt(5, internalW-visibleWidth(breadthLabel)-visibleWidth(breadthCount)-6)
	lines = append(lines, styleMuted.Render(breadthLabel)+" "+
		progressBar(stats.Breadth.PctGreen/100, barW, colGreen)+" "+
		styleText.Render(breadthCount))
	lines = append(lines, "")
	for _, insight := range market.FocusBrief(stats) {
		wrapped := wrapText(insight, internalW-2, 0)
		if len(wrapped) == 0 {
			continue
		}
		lines = append(lines, styleAccent.Render("▸ ")+styleText.Render(wrapped[0]))
		for _, cont := range wrapped[1:] {
			lines = append(lines, "  "+styleMuted.Render(cont))
		}
		if len(lines) >= maxInt(1, height-4) {
			break
		}
		lines = append(lines, "")
	}
	return panel("DESK BRIEF", "FACTS", strings.Join(lines, "\n"), width, height, false)
}

func (m *Model) renderVolatilityPanel(stats market.MarketStats, width, height int) string {
	internalW := maxInt(12, width-4)
	bodyH := maxInt(1, height-2)
	lines := []string{}
	maxRange := 0.0
	for _, mover := range stats.Volatile {
		if mover.Range > maxRange {
			maxRange = mover.Range
		}
	}
	if maxRange < 0.1 {
		maxRange = 1
	}
	for i, mover := range stats.Volatile {
		if i >= maxInt(1, bodyH) {
			break
		}
		symW := 6
		pctW := 7
		priceW := 9
		barW := internalW - symW - pctW - priceW - 3
		if barW < 3 {
			barW = 3
		}
		if barW > 6 {
			barW = 6
		}
		sym := styleBold.Render(alignCell(mover.Instrument.Symbol, symW, false))
		barColor := colGreen
		if mover.Change < 0 {
			barColor = colRed
		}
		bar := progressBar(mover.Range/maxRange, barW, barColor)
		pct := alignCell(styleText.Render(format.PercentUnsigned(mover.Range)), pctW, true)
		price := styleMuted.Render(alignCell("$"+format.Price(mover.Quote.Current), priceW, true))
		lines = append(lines, sym+" "+bar+" "+pct+" "+price)
	}
	if len(lines) == 0 {
		lines = append(lines, styleMuted.Render("Collecting intraday ranges…"))
	}
	return panel("VOLATILITY", "RANGE %", strings.Join(lines, "\n"), width, height, false)
}

func (m *Model) renderNewsRail(width, height int) string {
	internalW := maxInt(12, width-4)
	stories := m.snap.News
	if m.newsFilter == 1 || m.newsFilter == 2 {
		filtered := make([]market.NewsView, 0, len(stories))
		for _, item := range stories {
			if (m.newsFilter == 1 && item.Feed == "general") || (m.newsFilter == 2 && item.Feed == "merger") {
				filtered = append(filtered, item)
			}
		}
		stories = filtered
	}
	lines := make([]string, 0, height-2)
	rendered := 0
	for _, item := range stories {
		if rendered >= 4 {
			break
		}
		headline := wrapText(item.Headline, internalW-1, 2)
		blockHeight := 1 + len(headline) + 1
		if len(lines)+blockHeight > height-2 {
			break
		}
		mark := styleBorder.Render("○")
		if !item.Read {
			mark = styleAccent.Render("●")
		}
		meta := mark + " " + styleMuted.Render(time.Unix(item.Datetime, 0).In(market.NewYork()).Format("15:04")) +
			" " + styleMuted.Render(truncate(item.Source, maxInt(5, internalW-12)))
		lines = append(lines, fitLine(meta, internalW))
		style := styleText
		if item.Read {
			style = styleMuted
		}
		for _, line := range headline {
			lines = append(lines, " "+style.Render(line))
		}
		lines = append(lines, "")
		rendered++
	}
	if rendered == 0 {
		lines = append(lines, styleMuted.Render("Fetching general market news…"))
		lines = append(lines, styleMuted.Render("Refreshes every ~4 minutes."))
	}
	return panel("MARKET NEWS", "FINNHUB", strings.Join(lines, "\n"), width, height, false)
}

func stackBlocks(blocks []string, gap int) string {
	var out []string
	for i, block := range blocks {
		if i > 0 {
			for j := 0; j < gap; j++ {
				out = append(out, "")
			}
		}
		out = append(out, splitLines(block)...)
	}
	return strings.Join(out, "\n")
}

func joinV(blocks ...string) string {
	return stackBlocks(blocks, 1)
}

func maxFloat64(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func minFloat64(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
