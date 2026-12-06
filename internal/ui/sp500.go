package ui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vortex3964/GoTrade/internal/format"
	"github.com/vortex3964/GoTrade/internal/market"
)

func (m *Model) spMovers() []market.Mover {
	list := market.BuildMovers(m.universe.SP500(), m.snap)
	switch m.spFilter {
	case 1:
		filtered := list[:0]
		for _, mover := range list {
			if mover.Change > 0.0005 {
				filtered = append(filtered, mover)
			}
		}
		list = filtered
	case 2:
		filtered := list[:0]
		for _, mover := range list {
			if mover.Change < -0.0005 {
				filtered = append(filtered, mover)
			}
		}
		list = filtered
	case 3:
		// volatility filter is the full quoted set
	case 4:
		if _, ok := m.snap.QuoteFor("SPY"); !ok {
			return nil
		}
		filtered := list[:0]
		for _, mover := range list {
			if mover.VsSPY > 0.0005 {
				filtered = append(filtered, mover)
			}
		}
		list = filtered
	}
	market.SortBy(list, m.spSort)
	return list
}

func (m *Model) reconcileSP(list []market.Mover) {
	if len(list) == 0 {
		m.spCursor = 0
		return
	}
	if m.spSelected != "" {
		for i := range list {
			if list[i].Instrument.Symbol == m.spSelected {
				m.spCursor = i
				return
			}
		}
		m.spSelected = ""
	}
	m.spCursor = clampInt(m.spCursor, 0, len(list)-1)
	m.spSelected = list[m.spCursor].Instrument.Symbol
}

func (m *Model) spMove(delta int) {
	list := m.spMovers()
	m.reconcileSP(list)
	if len(list) == 0 {
		return
	}
	m.spCursor = clampInt(m.spCursor+delta, 0, len(list)-1)
	m.spSelected = list[m.spCursor].Instrument.Symbol
}

func (m *Model) updateSP500Key(key string) (tea.Model, tea.Cmd) {
	list := m.spMovers()
	m.reconcileSP(list)
	switch key {
	case "j", "down":
		m.spMove(1)
	case "k", "up":
		m.spMove(-1)
	case "g", "home":
		if len(list) > 0 {
			m.spCursor = 0
			m.spSelected = list[0].Instrument.Symbol
		}
	case "G", "end":
		if len(list) > 0 {
			m.spCursor = len(list) - 1
			m.spSelected = list[m.spCursor].Instrument.Symbol
		}
	case "pgdown", "ctrl+d":
		m.spMove(10)
	case "pgup", "ctrl+u":
		m.spMove(-10)
	case "f":
		m.spFilter = (m.spFilter + 1) % 5
		m.spCursor = 0
		m.spScroll = 0
		m.spSelected = ""
		switch m.spFilter {
		case 3:
			m.spSort = market.SortRangeDesc
		case 4:
			m.spSort = market.SortVsSPYDesc
		default:
			m.spSort = market.SortChangeDesc
		}
		m.setToast("S&P filter: "+m.filteredSPFilterLabel()+" · "+m.sortLabel(), toastInfo)
	case "s":
		switch m.spSort {
		case market.SortChangeDesc:
			m.spSort = market.SortChangeAsc
		case market.SortChangeAsc:
			m.spSort = market.SortRangeDesc
		case market.SortRangeDesc:
			m.spSort = market.SortVsSPYDesc
		case market.SortVsSPYDesc:
			m.spSort = market.SortSymbol
		default:
			m.spSort = market.SortChangeDesc
		}
		m.setToast("S&P sort: "+m.sortLabel(), toastInfo)
	case "enter":
		list = m.spMovers()
		m.reconcileSP(list)
		if len(list) > 0 {
			m.openDetail(list[m.spCursor].Instrument)
		}
	}
	return m, nil
}

func (m *Model) renderSP500(width, height int) string {
	if height < 12 {
		return m.renderSPTable(width, height)
	}
	summaryH := 5
	tableH := height - summaryH - 1
	if tableH < 6 {
		return m.renderSPTable(width, height)
	}
	return fitBlock(joinV(m.renderSPSummary(width, summaryH), m.renderSPTable(width, tableH)), width, height)
}

func (m *Model) renderSPSummary(width, height int) string {
	list := market.BuildMovers(m.universe.SP500(), m.snap)
	up, down, unchanged := 0, 0, 0
	avg := 0.0
	leader := ""
	leaderPct := 0.0
	drag := ""
	dragPct := 0.0
	for _, mover := range list {
		avg += mover.Change
		switch {
		case mover.Change > 0.0005:
			up++
			if leader == "" || mover.Change > leaderPct {
				leader, leaderPct = mover.Instrument.Symbol, mover.Change
			}
		case mover.Change < -0.0005:
			down++
			if drag == "" || mover.Change < dragPct {
				drag, dragPct = mover.Instrument.Symbol, mover.Change
			}
		default:
			unchanged++
		}
	}
	if len(list) > 0 {
		avg /= float64(len(list))
	}
	internalW := maxInt(20, width-4)
	lines := make([]string, 0, maxInt(1, height-2))
	// Panel body is height-2; keep exactly that many lines for a tight strip.
	lines = append(lines, progressLine("S&P QUOTED", m.snap.Scan.Quoted, m.snap.Scan.Total, internalW, colAccent))
	if len(list) == 0 {
		lines = append(lines, styleMuted.Render("Waiting for the first background scan quotes. Focus names arrive first."))
		lines = append(lines, styleMuted.Render("Polling respects the free plan: ~55 requests/minute."))
	} else {
		breadth := fmt.Sprintf("%s %d up  %s %d down  %s %d flat",
			styleGreen.Render("▲"), up,
			styleRed.Render("▼"), down,
			styleMuted.Render("·"), unchanged,
		)
		breadth += styleMuted.Render(fmt.Sprintf("   avg %s", format.Percent(avg)))
		lines = append(lines, fitLine(breadth, internalW))
		extra := ""
		if m.snap.Scan.Fresh != m.snap.Scan.Quoted {
			extra = styleMuted.Render(fmt.Sprintf("  ·  %d fresh", m.snap.Scan.Fresh))
		}
		lines = append(lines, fitLine(
			styleMuted.Render("LEADER ")+styleBold.Render(leader)+" "+pctCell(leaderPct)+
				styleMuted.Render("   DRAG ")+styleText.Render(drag)+" "+pctCell(dragPct)+extra,
			internalW,
		))
	}
	badge := fmt.Sprintf("%d/%d", m.snap.Scan.Quoted, m.snap.Scan.Total)
	return panel("S&P 500 RADAR", badge, strings.Join(lines, "\n"), width, height, true)
}

func (m *Model) renderSPTable(width, height int) string {
	list := m.spMovers()
	m.reconcileSP(list)
	internalW := maxInt(20, width-4)
	bodyH := maxInt(1, height-2)
	rowsVisible := maxInt(1, bodyH-2)
	m.spScroll = ensureVisible(m.spCursor, m.spScroll, rowsVisible, len(list))

	showName := internalW >= 72
	nameW := 0
	if showName {
		nameW = internalW - 56
	}
	symW, lastW, chgW, rangeW, vsW, ageW := 7, 10, 9, 8, 9, 5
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
		lines = append(lines, styleMuted.Render("No quoted names match this filter yet."))
		lines = append(lines, styleMuted.Render("The background scan will add rows as Finnhub returns quotes."))
	} else {
		end := minInt(len(list), m.spScroll+rowsVisible)
		for i := m.spScroll; i < end; i++ {
			mover := list[i]
			selected := i == m.spCursor
			marker := "  "
			if selected {
				marker = styleSelBar.Render("▌") + " "
			}
			sym := alignCell(mover.Instrument.Symbol, symW, false)
			if selected {
				sym = styleSel.Render(sym)
			} else {
				sym = styleText.Bold(true).Render(sym)
			}
			row := marker + sym + " "
			if showName {
				name := alignCell(mover.Instrument.Name, nameW, false)
				row += styleMuted.Render(name) + " "
			}
			age := compactAge(mover.At, m.now)
			ageStyle := styleMuted
			if m.now.Sub(mover.At) > 30*time.Minute {
				ageStyle = styleWarn
			}
			vs := format.Points(mover.VsSPY)
			row += styleText.Render(alignCell(format.Price(mover.Quote.Current), lastW, true)) + " " +
				alignCell(pctCell(mover.Change), chgW, true) + " " +
				styleMuted.Render(alignCell(format.PercentUnsigned(mover.Range), rangeW, true)) + " " +
				alignCell(styleForChange(mover.VsSPY).Render(vs), vsW, true) + " " +
				ageStyle.Render(alignCell(age, ageW, true))
			lines = append(lines, fitLine(row, internalW))
		}
	}
	badge := m.filteredSPFilterLabel() + " · " + m.sortLabel()
	return panel("S&P 500 MOVERS", badge, strings.Join(lines, "\n"), width, height, false)
}
