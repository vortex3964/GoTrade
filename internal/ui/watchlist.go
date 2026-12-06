package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vortex3964/GoTrade/internal/format"
	"github.com/vortex3964/GoTrade/internal/market"
)

func (m *Model) updateWatchlistKey(key string) (tea.Model, tea.Cmd) {
	n := len(m.snap.Watchlist)
	switch key {
	case "j", "down", "l", "right":
		m.watchCursor = clampInt(m.watchCursor+1, 0, maxInt(0, n-1))
	case "k", "up", "h", "left":
		m.watchCursor = clampInt(m.watchCursor-1, 0, maxInt(0, n-1))
	case "g", "home":
		m.watchCursor = 0
	case "G", "end":
		m.watchCursor = maxInt(0, n-1)
	case "pgdown", "ctrl+d":
		m.watchCursor = clampInt(m.watchCursor+6, 0, maxInt(0, n-1))
	case "pgup", "ctrl+u":
		m.watchCursor = clampInt(m.watchCursor-6, 0, maxInt(0, n-1))
	case "enter":
		if n > 0 {
			m.openDetail(m.instrument(m.snap.Watchlist[m.watchCursor]))
		}
	}
	return m, nil
}

func (m *Model) instrument(symbol string) market.Instrument {
	if inst, ok := m.universe.Lookup(symbol); ok {
		return inst
	}
	if inst, ok := m.snap.Dynamic[symbol]; ok {
		return inst
	}
	return market.Instrument{Symbol: symbol, Name: symbol, Sector: "Other"}
}

func (m *Model) renderWatchlist(width, height int) string {
	if len(m.snap.Watchlist) == 0 {
		return m.renderEmptyWatchlist(width, height)
	}
	summaryH := 0
	if height >= 22 {
		summaryH = 4
	}
	gridHeight := height
	if summaryH > 0 {
		gridHeight = height - summaryH - 1
	}
	summary := ""
	if summaryH > 0 {
		summary = m.renderWatchSummary(width, summaryH)
	}
	grid := m.renderWatchGrid(width, gridHeight)
	if summaryH == 0 {
		return grid
	}
	return fitBlock(joinV(summary, grid), width, height)
}

func (m *Model) renderWatchGrid(width, height int) string {
	if len(m.snap.Watchlist) == 0 {
		return m.renderEmptyWatchlist(width, height)
	}
	columns := 2
	if width >= 154 {
		columns = 3
	}
	if width < 88 {
		columns = 1
	}
	gap := 1
	minCardH := 6
	cardH := 7
	totalRows := (len(m.snap.Watchlist) + columns - 1) / columns
	maxRowsThatFit := maxInt(1, (height+gap)/(minCardH+gap))
	rowsVisible := minInt(totalRows, maxRowsThatFit)
	if totalRows <= maxRowsThatFit && rowsVisible > 0 {
		// With a short watchlist, let cards breathe and fill the page instead
		// of leaving a large dead zone below the grid.
		cardH = (height - gap*(rowsVisible-1)) / rowsVisible
		if cardH > 12 {
			cardH = 12
		}
		if cardH < minCardH {
			cardH = minCardH
		}
	}
	selectedRow := m.watchCursor / columns
	m.watchScroll = ensureVisible(selectedRow, m.watchScroll, rowsVisible, totalRows)

	widths := distributeWidths(width, columns, gap)
	var allRows []string
	endRow := minInt(totalRows, m.watchScroll+rowsVisible)
	for row := m.watchScroll; row < endRow; row++ {
		var cards []string
		for col := 0; col < columns; col++ {
			idx := row*columns + col
			if idx >= len(m.snap.Watchlist) {
				cards = append(cards, fitBlock("", widths[col], cardH))
				continue
			}
			inst := m.instrument(m.snap.Watchlist[idx])
			cards = append(cards, m.renderWatchCard(inst, widths[col], cardH, idx == m.watchCursor))
		}
		line := cards[0]
		for i := 1; i < len(cards); i++ {
			line = joinHorizontal(line, cards[i], gap)
		}
		allRows = append(allRows, line)
	}
	grid := strings.Join(allRows, "\n\n")
	return fitBlock(grid, width, height)
}

func (m *Model) renderWatchSummary(width, height int) string {
	insts := make([]market.Instrument, 0, len(m.snap.Watchlist))
	for _, sym := range m.snap.Watchlist {
		insts = append(insts, m.instrument(sym))
	}
	movers := market.BuildMovers(insts, m.snap)
	up, down := 0, 0
	avg := 0.0
	var leader, laggard *market.Mover
	for i := range movers {
		mover := &movers[i]
		avg += mover.Change
		if mover.Change > 0 {
			up++
		} else if mover.Change < 0 {
			down++
		}
		if leader == nil || mover.Change > leader.Change {
			leader = mover
		}
		if laggard == nil || mover.Change < laggard.Change {
			laggard = mover
		}
	}
	if len(movers) > 0 {
		avg /= float64(len(movers))
	}
	internalW := maxInt(20, width-4)
	barW := minInt(30, maxInt(8, internalW/4))
	breadthColor := colRed
	if up >= down {
		breadthColor = colGreen
	}
	breadth := progressBar(percentOf(up, maxInt(1, len(movers))), barW, breadthColor)
	line1 := styleMuted.Render("BREADTH ") + breadth + " " +
		styleGreen.Render(fmt.Sprintf("%d up", up)) + "  " +
		styleRed.Render(fmt.Sprintf("%d down", down)) + "  " +
		styleMuted.Render("avg ") + pctCell(avg)
	line2 := styleMuted.Render("Waiting for watchlist quotes…")
	if leader != nil && laggard != nil {
		line2 = styleMuted.Render("BEST ") + styleBold.Render(leader.Instrument.Symbol) + " " + pctCell(leader.Change) +
			styleMuted.Render("   WORST ") + styleText.Render(laggard.Instrument.Symbol) + " " + pctCell(laggard.Change) +
			styleMuted.Render("   refreshed in the normal poll cycle")
	}
	return panel("WATCHLIST PULSE", fmt.Sprintf("%d NAMES", len(m.snap.Watchlist)), line1+"\n"+line2, width, height, false)
}

func (m *Model) renderWatchCard(inst market.Instrument, width, height int, selected bool) string {
	internalW := maxInt(10, width-4)
	qv, ok := m.snap.QuoteFor(inst.Symbol)
	lines := make([]string, 0, height-2)
	name := inst.Name
	if name == "" {
		name = inst.Symbol
	}
	lines = append(lines, styleMuted.Render(truncate(name, internalW)))
	if !ok {
		lines = append(lines, styleBold.Render("$—")+"  "+styleMuted.Render("waiting for quote"))
		lines = append(lines, styleBorder.Render(strings.Repeat("─", internalW)))
		lines = append(lines, styleMuted.Render("Polling Finnhub…"))
		if height > 6 {
			lines = append(lines, styleMuted.Render("Press Enter for detail"))
		}
	} else {
		q := qv.Quote
		lines = append(lines, styleBold.Render("$"+format.Price(q.Current))+"  "+pctCell(q.Percent))
		points := m.snap.History[inst.Symbol]
		if len(points) >= 2 {
			lines = append(lines, sparkline(points, internalW))
		} else {
			lines = append(lines, rangeBar(q.Low, q.High, q.Current, internalW))
		}
		lines = append(lines, styleMuted.Render(fmt.Sprintf("rng %s · %s – %s",
			format.PercentUnsigned(q.RangePercent()), format.Price(q.Low), format.Price(q.High))))
		if height > 6 {
			vs, vsChange := "—", 0.0
			if spy, ok := m.snap.QuoteFor("SPY"); ok {
				vsChange = q.Percent - spy.Quote.Percent
				vs = format.Points(vsChange)
			}
			lines = append(lines, styleMuted.Render("vs S&P ")+alignCell(styleForChange(vsChange).Render(vs), 7, false)+
				styleMuted.Render("  ·  "+compactAge(qv.At, m.now)))
		}
		bodyLimit := maxInt(1, height-2)
		if len(lines) < bodyLimit {
			lines = append(lines, styleMuted.Render("OPEN ")+styleText.Render(format.Price(q.Open))+
				styleMuted.Render("  PREV ")+styleText.Render(format.Price(q.PrevClose)))
		}
		if len(lines) < bodyLimit {
			lines = append(lines, styleMuted.Render("GAP ")+styleForChange(q.GapPercent()).Render(format.Percent(q.GapPercent()))+
				styleMuted.Render("  HOD ")+styleText.Render(format.Price(q.High)))
		}
		if len(lines) < bodyLimit {
			lines = append(lines, "")
		}
		if len(lines) < bodyLimit {
			lines = append(lines, styleMuted.Render("w remove  ·  enter detail"))
		}
	}
	badge := compactSector(inst.Sector, 16)
	if badge == "" || badge == "Other" {
		badge = "WATCH"
	}
	return panel(inst.Symbol, badge, strings.Join(lines, "\n"), width, height, selected)
}

func (m *Model) renderEmptyWatchlist(width, height int) string {
	panelW := minInt(88, width-4)
	panelH := minInt(14, height-2)
	body := []string{
		styleMuted.Render("No saved symbols yet."),
		"",
		styleText.Render("Start with the names you actually follow."),
		"",
		styleKey.Render("/") + " " + styleMuted.Render("search any US ticker or company"),
		styleKey.Render("w") + " " + styleMuted.Render("toggle the current symbol from any market view"),
		styleKey.Render("r") + " " + styleMuted.Render("refresh the active quote and news"),
		"",
		styleMuted.Render("Watchlist symbols get faster polling (75s) than the broad S&P scan."),
	}
	box := panel("WATCHLIST", "EMPTY", strings.Join(body, "\n"), panelW, panelH, true)
	return centerBlock(box, width, height)
}
