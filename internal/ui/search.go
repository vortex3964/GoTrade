package ui

import (
	"context"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vortex3964/GoTrade/internal/market"
)

func (m *Model) openSearch(mode searchMode) {
	m.overlay = overlaySearch
	m.search.mode = mode
	m.search.cursor = 0
	m.search.query = ""
	m.search.remote = nil
	m.search.err = ""
	m.search.loading = false
	m.search.lastRemote = ""
	m.search.seq++
	m.search.input.SetValue("")
	m.search.input.CursorEnd()
	m.search.local = m.quickOpenItems("")
	m.search.items = append([]searchItem(nil), m.search.local...)
}

func (m *Model) handleSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.closeSearch()
		return m, nil
	case "enter":
		return m.selectSearch()
	case "up", "ctrl+p":
		m.search.cursor = clampInt(m.search.cursor-1, 0, maxInt(0, len(m.search.items)-1))
		return m, nil
	case "down", "ctrl+n":
		m.search.cursor = clampInt(m.search.cursor+1, 0, maxInt(0, len(m.search.items)-1))
		return m, nil
	}

	before := m.search.input.Value()
	var cmd tea.Cmd
	m.search.input, cmd = m.search.input.Update(msg)
	after := m.search.input.Value()
	if before == after {
		return m, cmd
	}
	m.search.query = strings.TrimSpace(after)
	m.search.local = m.quickOpenItems(m.search.query)
	m.search.remote = nil
	m.search.err = ""
	m.search.loading = false
	m.search.lastRemote = ""
	m.rebuildSearchItems()
	m.search.cursor = 0
	m.search.seq++
	seq := m.search.seq
	query := m.search.query
	if len(query) < 2 {
		return m, cmd
	}
	debounce := tea.Tick(380*time.Millisecond, func(time.Time) tea.Msg {
		return searchDebounceMsg{seq: seq, query: query}
	})
	return m, tea.Batch(cmd, debounce)
}

func (m *Model) closeSearch() {
	m.overlay = overlayNone
	m.search.input.Blur()
	m.search.loading = false
}

func (m *Model) rebuildSearchItems() {
	items := make([]searchItem, 0, len(m.search.remote)+len(m.search.local))
	seen := make(map[string]bool)
	for _, item := range m.search.remote {
		if item.Symbol == "" || seen[item.Symbol] {
			continue
		}
		seen[item.Symbol] = true
		items = append(items, item)
	}
	for _, item := range m.search.local {
		if item.Symbol == "" || seen[item.Symbol] {
			continue
		}
		seen[item.Symbol] = true
		items = append(items, item)
	}
	m.search.items = items
	m.search.cursor = clampInt(m.search.cursor, 0, maxInt(0, len(items)-1))
}

func (m *Model) runRemoteSearch(seq int, query string) tea.Cmd {
	m.search.loading = true
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		results, err := m.svc.Search(ctx, query)
		return searchResultsMsg{seq: seq, results: results, err: err}
	}
}

func (m *Model) selectSearch() (tea.Model, tea.Cmd) {
	var item searchItem
	if len(m.search.items) > 0 {
		item = m.search.items[clampInt(m.search.cursor, 0, len(m.search.items)-1)]
	} else {
		if !looksLikeTicker(m.search.query) {
			m.setToast("No matching symbol", toastInfo)
			return m, nil
		}
		sym := strings.ToUpper(strings.TrimSpace(m.search.query))
		item = searchItem{Symbol: sym, Name: sym, Detail: "direct lookup"}
	}
	inst := market.Instrument{Symbol: item.Symbol, Name: item.Name, Industry: item.Detail}
	if inst.Name == "" {
		inst.Name = item.Symbol
	}
	mode := m.search.mode
	m.closeSearch()
	if mode == searchCompare {
		m.svc.SetCompare(inst)
		m.setToast("Comparing "+m.snap.Active+" with "+inst.Symbol, toastInfo)
		return m, nil
	}
	m.openDetail(inst)
	return m, nil
}

func looksLikeTicker(query string) bool {
	query = strings.TrimSpace(query)
	if query == "" || len(query) > 10 {
		return false
	}
	for _, r := range query {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case r == '.', r == '-', r == '^':
		default:
			return false
		}
	}
	return true
}

func (m *Model) openDetail(inst market.Instrument) {
	if strings.TrimSpace(inst.Symbol) == "" {
		return
	}
	if m.view != viewDetail {
		m.prevView = m.view
	}
	m.view = viewDetail
	m.detailScroll = 0
	m.svc.OpenSymbol(inst)
	m.refreshSnapshot()
}

func (m *Model) renderSearch(width, height int) string {
	panelW := minInt(96, maxInt(40, width-4))
	panelH := minInt(21, maxInt(10, height-2))
	contentW := panelW - 4
	m.search.input.Width = maxInt(10, contentW-4)

	bodyH := panelH - 2
	lines := make([]string, 0, bodyH)
	lines = append(lines, fitLine(m.search.input.View(), contentW))
	lines = append(lines, "")

	visibleRows := maxInt(1, bodyH-4)
	start := 0
	if m.search.cursor >= visibleRows {
		start = m.search.cursor - visibleRows + 1
	}
	if start > len(m.search.items) {
		start = 0
	}

	header := "QUICK OPEN"
	if m.search.query != "" {
		header = "MATCHES"
	}
	if m.search.loading {
		header += "  ·  searching Finnhub…"
	}
	lines = append(lines, styleMuted.Render(header))

	shown := 0
	for i := start; i < len(m.search.items) && shown < visibleRows; i++ {
		item := m.search.items[i]
		selected := i == m.search.cursor
		lines = append(lines, searchResultLine(item, contentW, selected))
		shown++
	}
	if len(m.search.items) == 0 {
		msg := "No local matches."
		if m.search.query != "" {
			msg += " Press Enter to look up “" + strings.ToUpper(m.search.query) + "” directly."
		}
		lines = append(lines, styleMuted.Render(truncate(msg, contentW)))
		shown++
	}
	for shown < visibleRows {
		lines = append(lines, "")
		shown++
	}

	hint := styleMuted.Render("↑↓ select   enter open   esc close")
	switch {
	case m.search.err != "":
		hint = styleWarn.Render(truncate(m.search.err, contentW))
	case m.search.loading:
		hint = styleAccent.Render("searching Finnhub…")
	case m.search.query == "":
		hint = styleMuted.Render("type a ticker or company name · quick open below")
	}
	lines = append(lines, hint)

	title := "SEARCH SYMBOL"
	badge := "FINNHUB"
	if m.search.mode == searchCompare {
		title = "COMPARE WITH"
		badge = "VS " + m.snap.Active
	}
	box := panel(title, badge, strings.Join(lines, "\n"), panelW, panelH, true)
	return centerBlock(box, width, height)
}

func searchResultLine(item searchItem, width int, selected bool) string {
	marker := "  "
	symbolStyle := styleBold
	nameStyle := styleText
	detailStyle := styleMuted
	if selected {
		marker = styleSelBar.Render("▌") + " "
		symbolStyle = styleSel
		nameStyle = styleBold
		detailStyle = styleAccent
	}
	symW := 8
	detailW := minInt(18, maxInt(7, width/4))
	nameW := maxInt(4, width-2-symW-1-detailW-1)
	sym := alignCell(truncate(item.Symbol, symW), symW, false)
	name := alignCell(truncate(item.Name, nameW), nameW, false)
	detail := alignCell(truncate(item.Detail, detailW), detailW, true)
	return marker + symbolStyle.Render(sym) + " " + nameStyle.Render(name) + " " + detailStyle.Render(detail)
}
