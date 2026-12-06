package ui

import (
	"fmt"
	"net/url"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vortex3964/GoTrade/internal/finnhub"
	"github.com/vortex3964/GoTrade/internal/format"
	"github.com/vortex3964/GoTrade/internal/market"
)

type viewID int

const (
	viewPulse viewID = iota
	viewSP500
	viewWatchlist
	viewNews
	viewDetail
	viewCount
)

var navViews = []viewID{viewPulse, viewSP500, viewWatchlist, viewNews}

func (v viewID) label() string {
	switch v {
	case viewPulse:
		return "PULSE"
	case viewSP500:
		return "S&P 500"
	case viewWatchlist:
		return "WATCHLIST"
	case viewNews:
		return "NEWS"
	case viewDetail:
		return "DETAIL"
	default:
		return ""
	}
}

type overlayMode int

const (
	overlayNone overlayMode = iota
	overlaySearch
	overlayHelp
)

type searchMode int

const (
	searchSymbol searchMode = iota
	searchCompare
)

type searchItem struct {
	Symbol string
	Name   string
	Detail string
	Local  bool
}

type searchModel struct {
	input      textinput.Model
	mode       searchMode
	items      []searchItem
	remote     []searchItem
	local      []searchItem
	cursor     int
	query      string
	seq        int
	lastRemote string
	loading    bool
	err        string
	hasFocus   bool
}

type toastTone int

const (
	toastInfo toastTone = iota
	toastError
)

// Model is the Bubble Tea application state.
type Model struct {
	svc      *market.Service
	universe *market.Universe
	snap     market.Snapshot
	now      time.Time

	width  int
	height int
	ready  bool

	view     viewID
	prevView viewID

	pulseCursor int
	pulseScroll int

	spCursor   int
	spScroll   int
	spFilter   int
	spSort     market.SortKey
	spSelected string

	watchCursor int
	watchScroll int

	newsFilter   int
	newsCursor   int
	newsScroll   int
	readerScroll int

	detailScroll int

	overlay    overlayMode
	search     searchModel
	helpScroll int

	toast         string
	toastTone     toastTone
	toastUntil    time.Time
	lastErrSeen   string
	lastFatalSeen string

	newsSeenID int64
	newsSeenAt time.Time
	autoMarked map[int64]bool

	mouseEnabled bool
}

type tickMsg time.Time
type eventMsg market.Event
type searchDebounceMsg struct {
	seq   int
	query string
}
type searchResultsMsg struct {
	seq     int
	results []finnhub.SearchResult
	err     error
}
type browserDoneMsg struct{ err error }

// New creates the TUI model. The service may still be loading data.
func New(svc *market.Service) *Model {
	ti := textinput.New()
	ti.Placeholder = "ticker or company name…"
	ti.Prompt = "› "
	ti.CharLimit = 32
	ti.Width = 44
	ti.PromptStyle = styleAccentBold
	ti.TextStyle = styleBold
	ti.PlaceholderStyle = styleMuted
	ti.Cursor.Style = lipgloss.NewStyle().Foreground(colBg).Background(colAccent)
	ti.Cursor.TextStyle = styleText

	m := &Model{
		svc:        svc,
		universe:   svc.Universe(),
		snap:       svc.Snapshot(),
		now:        time.Now(),
		view:       viewPulse,
		prevView:   viewPulse,
		spSort:     market.SortChangeDesc,
		autoMarked: make(map[int64]bool),
	}
	m.search.input = ti
	m.search.local = m.quickOpenItems("")
	m.search.items = m.search.local
	return m
}

func (m *Model) Init() tea.Cmd {
	return tea.Batch(
		m.tickCmd(),
		waitForEvent(m.svc.Events()),
		tea.SetWindowTitle("GoTrade · stock terminal"),
	)
}

func (m *Model) tickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func waitForEvent(ch <-chan market.Event) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return nil
		}
		return eventMsg(ev)
	}
}

// Update implements tea.Model.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.ready = true
		m.search.input.Width = clampInt(m.width-24, 20, 56)
		return m, nil
	case tea.KeyMsg:
		return m.handleKey(msg)
	case tea.MouseMsg:
		return m.handleMouse(msg)
	case tickMsg:
		m.now = time.Now()
		m.refreshSnapshot()
		m.clearExpiredToast()
		m.autoMarkNews()
		return m, m.tickCmd()
	case eventMsg:
		m.refreshSnapshot()
		m.handleEvent(market.Event(msg))
		return m, waitForEvent(m.svc.Events())
	case searchDebounceMsg:
		if m.overlay == overlaySearch && msg.seq == m.search.seq && msg.query == strings.TrimSpace(m.search.input.Value()) {
			return m, m.runRemoteSearch(msg.seq, msg.query)
		}
		return m, nil
	case searchResultsMsg:
		if m.overlay != overlaySearch || msg.seq != m.search.seq {
			return m, nil
		}
		m.search.loading = false
		m.search.err = ""
		if msg.err != nil {
			m.search.err = "Symbol lookup unavailable — showing local matches."
			m.search.remote = nil
		} else {
			m.search.remote = make([]searchItem, 0, len(msg.results))
			for _, res := range msg.results {
				name := strings.TrimSpace(res.Description)
				if name == "" {
					name = res.DisplaySymbol
				}
				m.search.remote = append(m.search.remote, searchItem{
					Symbol: res.Symbol,
					Name:   name,
					Detail: res.Type,
				})
			}
			m.search.lastRemote = m.search.query
		}
		m.rebuildSearchItems()
		return m, nil
	case browserDoneMsg:
		if msg.err != nil {
			m.setToast("Could not open browser", toastError)
		}
		return m, nil
	}

	if m.overlay == overlaySearch {
		var cmd tea.Cmd
		m.search.input, cmd = m.search.input.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m *Model) refreshSnapshot() {
	m.snap = m.svc.Snapshot()
	m.now = time.Now()
	if m.snap.FatalError != "" {
		if m.snap.FatalError != m.lastFatalSeen {
			m.lastFatalSeen = m.snap.FatalError
			m.setToast("Finnhub authentication error — check the API key.", toastError)
		}
	}
	if m.snap.LastError != "" {
		if m.snap.LastError != m.lastErrSeen {
			m.lastErrSeen = m.snap.LastError
			m.setToast(m.snap.LastError, toastError)
		}
	} else {
		m.lastErrSeen = ""
	}
	m.clampCursors()
}

func (m *Model) clampCursors() {
	focusN := len(m.focusList())
	m.pulseCursor = clampInt(m.pulseCursor, 0, maxInt(0, focusN-1))
	m.reconcileSP(m.spMovers())
	watchN := len(m.snap.Watchlist)
	m.watchCursor = clampInt(m.watchCursor, 0, maxInt(0, watchN-1))
	newsN := len(m.visibleNews())
	m.newsCursor = clampInt(m.newsCursor, 0, maxInt(0, newsN-1))
	m.detailScroll = maxInt(0, m.detailScroll)
}

func (m *Model) handleEvent(ev market.Event) {
	switch ev.Kind {
	case market.EventFatal:
		if ev.Message != "" {
			m.setToast(ev.Message, toastError)
		}
	case market.EventNotice:
		// Notices are intentionally quiet; snapshots drive the visible state.
	}
}

func (m *Model) setToast(text string, tone toastTone) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	m.toast = text
	m.toastTone = tone
	m.toastUntil = time.Now().Add(4 * time.Second)
}

func (m *Model) clearExpiredToast() {
	if m.toast != "" && time.Now().After(m.toastUntil) {
		m.toast = ""
	}
}

func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	if m.overlay == overlayHelp {
		switch key {
		case "esc", "?", "q":
			m.overlay = overlayNone
			return m, nil
		case "j", "down":
			m.helpScroll++
			return m, nil
		case "k", "up":
			m.helpScroll = maxInt(0, m.helpScroll-1)
			return m, nil
		case "pgdown", "ctrl+d":
			m.helpScroll += 8
			return m, nil
		case "pgup", "ctrl+u":
			m.helpScroll = maxInt(0, m.helpScroll-8)
			return m, nil
		case "g":
			m.helpScroll = 0
			return m, nil
		case "G":
			m.helpScroll = 999
			return m, nil
		}
		return m, nil
	}
	if m.overlay == overlaySearch {
		return m.handleSearchKey(msg)
	}

	switch key {
	case "q":
		return m, tea.Quit
	case "?":
		m.overlay = overlayHelp
		m.helpScroll = 0
		return m, nil
	case "/":
		m.openSearch(searchSymbol)
		return m, m.search.input.Focus()
	case "r":
		m.svc.Refresh()
		m.setToast("Refreshing quotes and news…", toastInfo)
		return m, nil
	case "w":
		return m.toggleWatch()
	case "o":
		return m.openContextLink()
	case "esc":
		if m.view == viewDetail {
			m.view = m.prevView
			if m.view == viewDetail {
				m.view = viewPulse
			}
			m.detailScroll = 0
		}
		return m, nil
	case "tab":
		m.navigateNext(1)
		return m, nil
	case "shift+tab":
		m.navigateNext(-1)
		return m, nil
	case "1":
		m.view = viewPulse
		return m, nil
	case "2":
		m.view = viewSP500
		return m, nil
	case "3":
		m.view = viewWatchlist
		return m, nil
	case "4":
		m.view = viewNews
		return m, nil
	case "c":
		if m.view == viewDetail {
			m.openSearch(searchCompare)
			return m, m.search.input.Focus()
		}
		return m, nil
	case "x":
		if m.view == viewDetail && m.snap.Compare != "" {
			m.svc.ClearCompare()
			m.setToast("Comparison cleared", toastInfo)
		}
		return m, nil
	}

	switch m.view {
	case viewPulse:
		return m.updatePulseKey(key)
	case viewSP500:
		return m.updateSP500Key(key)
	case viewWatchlist:
		return m.updateWatchlistKey(key)
	case viewNews:
		return m.updateNewsKey(key)
	case viewDetail:
		return m.updateDetailKey(key)
	}
	return m, nil
}

func (m *Model) navigateNext(dir int) {
	base := m.view
	if base == viewDetail {
		base = m.prevView
	}
	idx := 0
	for i, v := range navViews {
		if v == base {
			idx = i
			break
		}
	}
	idx = (idx + dir + len(navViews)) % len(navViews)
	m.view = navViews[idx]
	if m.view == viewDetail {
		m.view = viewPulse
	}
}

func (m *Model) moveCurrent(delta int) {
	switch m.view {
	case viewPulse:
		m.pulseCursor = clampInt(m.pulseCursor+delta, 0, maxInt(0, len(m.focusList())-1))
	case viewSP500:
		m.spMove(delta)
	case viewWatchlist:
		m.watchCursor = clampInt(m.watchCursor+delta, 0, maxInt(0, len(m.snap.Watchlist)-1))
	case viewNews:
		m.newsCursor = clampInt(m.newsCursor+delta, 0, maxInt(0, len(m.visibleNews())-1))
		m.resetNewsSeen()
	case viewDetail:
		m.detailScroll = maxInt(0, m.detailScroll+delta)
	}
}

func (m *Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if m.overlay == overlayHelp {
		switch msg.Button {
		case tea.MouseButtonWheelUp:
			m.helpScroll = maxInt(0, m.helpScroll-3)
		case tea.MouseButtonWheelDown:
			m.helpScroll += 3
		}
		return m, nil
	}
	if m.overlay != overlayNone {
		return m, nil
	}
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		m.moveCurrent(-3)
	case tea.MouseButtonWheelDown:
		m.moveCurrent(3)
	}
	return m, nil
}

func (m *Model) currentSymbol() string {
	switch m.view {
	case viewPulse:
		list := m.focusList()
		if m.pulseCursor >= 0 && m.pulseCursor < len(list) {
			return list[m.pulseCursor].Symbol
		}
	case viewSP500:
		if m.spSelected != "" {
			return m.spSelected
		}
		list := m.spMovers()
		if m.spCursor >= 0 && m.spCursor < len(list) {
			return list[m.spCursor].Instrument.Symbol
		}
	case viewWatchlist:
		if m.watchCursor >= 0 && m.watchCursor < len(m.snap.Watchlist) {
			return m.snap.Watchlist[m.watchCursor]
		}
	case viewDetail:
		return m.snap.Active
	}
	return ""
}

func (m *Model) toggleWatch() (tea.Model, tea.Cmd) {
	sym := m.currentSymbol()
	if sym == "" {
		m.setToast("Select a symbol first", toastInfo)
		return m, nil
	}
	watched := m.svc.ToggleWatch(sym)
	if watched {
		m.setToast(sym+" added to watchlist", toastInfo)
	} else {
		m.setToast(sym+" removed from watchlist", toastInfo)
	}
	m.refreshSnapshot()
	return m, nil
}

func (m *Model) openContextLink() (tea.Model, tea.Cmd) {
	switch m.view {
	case viewNews:
		item := m.currentNews()
		if item == nil || item.URL == "" {
			m.setToast("No article link for this story", toastInfo)
			return m, nil
		}
		return m.openURL(item.URL)
	case viewDetail:
		profile, ok := m.snap.Profiles[m.snap.Active]
		if !ok || profile.WebURL == "" {
			m.setToast("Company website not loaded yet", toastInfo)
			return m, nil
		}
		return m.openURL(profile.WebURL)
	default:
		m.setToast("Open a story or company page to use this", toastInfo)
	}
	return m, nil
}

func (m *Model) openURL(raw string) (tea.Model, tea.Cmd) {
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		m.setToast("Invalid article URL", toastError)
		return m, nil
	}
	if !usableArticleURL(raw) {
		m.setToast("Finnhub did not provide an original link for this story", toastInfo)
		return m, nil
	}
	cmd, err := browserCommand(raw)
	if err != nil {
		m.setToast(err.Error(), toastError)
		return m, nil
	}
	return m, tea.ExecProcess(cmd, func(err error) tea.Msg { return browserDoneMsg{err: err} })
}

func browserCommand(raw string) (*exec.Cmd, error) {
	type candidate struct {
		name string
		args []string
	}
	var candidates []candidate
	switch runtime.GOOS {
	case "darwin":
		candidates = []candidate{{"open", []string{raw}}}
	case "windows":
		candidates = []candidate{{"rundll32", []string{"url.dll,FileProtocolHandler", raw}}}
	default:
		candidates = []candidate{{"xdg-open", []string{raw}}, {"gio", []string{"open", raw}}}
	}
	for _, c := range candidates {
		if _, err := exec.LookPath(c.name); err == nil {
			return exec.Command(c.name, c.args...), nil
		}
	}
	return nil, fmt.Errorf("no browser opener found")
}

func (m *Model) focusList() []market.Instrument {
	if len(m.snap.Focus) > 0 {
		return m.snap.Focus
	}
	return m.universe.Focus()
}

func (m *Model) quickOpenItems(query string) []searchItem {
	var out []searchItem
	if strings.TrimSpace(query) == "" {
		for _, inst := range m.focusList() {
			out = append(out, searchItem{
				Symbol: inst.Symbol,
				Name:   inst.Name,
				Detail: inst.Sector,
				Local:  true,
			})
			if len(out) >= 10 {
				break
			}
		}
		return out
	}
	for _, inst := range m.universe.SearchLocal(query, 12) {
		out = append(out, searchItem{
			Symbol: inst.Symbol,
			Name:   inst.Name,
			Detail: inst.Sector,
			Local:  true,
		})
	}
	return out
}

func (m *Model) filteredSPFilterLabel() string {
	switch m.spFilter {
	case 1:
		return "GAINERS"
	case 2:
		return "LOSERS"
	case 3:
		return "VOLATILE"
	case 4:
		return "BEATING S&P"
	default:
		return "ALL"
	}
}

func (m *Model) sortLabel() string {
	switch m.spSort {
	case market.SortChangeAsc:
		return "CHG ↑"
	case market.SortRangeDesc:
		return "RANGE ↓"
	case market.SortVsSPYDesc:
		return "VS S&P ↓"
	case market.SortSymbol:
		return "A–Z"
	default:
		return "CHG ↓"
	}
}

func (m *Model) newsFilterLabel() string {
	switch m.newsFilter {
	case 1:
		return "GENERAL"
	case 2:
		return "M&A"
	case 3:
		return "COMPANY · " + m.snap.Active
	default:
		return "ALL"
	}
}

func (m *Model) visibleNews() []market.NewsView {
	filter := m.newsFilter
	if filter == 3 {
		return append([]market.NewsView(nil), m.snap.CompanyNews...)
	}
	all := make([]market.NewsView, 0, len(m.snap.News))
	all = append(all, m.snap.News...)
	if filter == 1 || filter == 2 {
		all = all[:0]
		for _, n := range m.snap.News {
			if filter == 1 && n.Feed == "general" {
				all = append(all, n)
			}
			if filter == 2 && n.Feed == "merger" {
				all = append(all, n)
			}
		}
	}
	seen := make(map[int64]bool, len(all))
	out := all[:0]
	for _, item := range all {
		if seen[item.ID] {
			continue
		}
		seen[item.ID] = true
		out = append(out, item)
	}
	sortNewsViews(out)
	return out
}

func sortNewsViews(items []market.NewsView) {
	// Keep this local rather than adding another exported helper.
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && items[j].Datetime > items[j-1].Datetime; j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
}

func (m *Model) currentNews() *market.NewsView {
	items := m.visibleNews()
	if m.newsCursor < 0 || m.newsCursor >= len(items) {
		return nil
	}
	return &items[m.newsCursor]
}

func (m *Model) resetNewsSeen() {
	m.newsSeenID = 0
	m.newsSeenAt = time.Time{}
}

func (m *Model) autoMarkNews() {
	if m.view != viewNews || m.overlay != overlayNone {
		return
	}
	item := m.currentNews()
	if item == nil {
		return
	}
	if item.ID != m.newsSeenID {
		m.newsSeenID = item.ID
		m.newsSeenAt = m.now
		return
	}
	if item.Read || m.autoMarked[item.ID] {
		return
	}
	if m.now.Sub(m.newsSeenAt) >= 1200*time.Millisecond {
		m.autoMarked[item.ID] = true
		m.svc.MarkNewsRead(strconv.FormatInt(item.ID, 10), true)
	}
}

func (m *Model) markNewsRead(toggle bool) {
	item := m.currentNews()
	if item == nil {
		return
	}
	id := strconv.FormatInt(item.ID, 10)
	if toggle {
		m.svc.MarkNewsRead(id, !item.Read)
		m.autoMarked[item.ID] = true
	} else {
		m.svc.MarkNewsRead(id, true)
		m.autoMarked[item.ID] = true
	}
}

func (m *Model) View() string {
	if m.width == 0 || m.height == 0 {
		return "GOTRADE · starting…"
	}
	if m.width < 64 || m.height < 18 {
		msg := styleAccentBold.Render("GOTRADE") + "\n\n" +
			styleText.Render("Terminal is too small.") + "\n" +
			styleMuted.Render("Resize to at least 64 × 18, or 100 × 30 for the full desk.") + "\n\n" +
			styleKey.Render("q") + " " + styleMuted.Render("quit")
		return fitBlock(centerBlock(msg, m.width, m.height), m.width, m.height)
	}

	header := m.renderHeader(m.width)
	nav := m.renderNav(m.width)
	rule := gradientRule(m.width, colAccent, colBorder)
	footer := m.renderFooter(m.width)

	parts := []string{header, nav, rule}
	contentH := m.height - 4
	if m.snap.FatalError != "" && contentH > 2 {
		parts = append(parts, m.renderFatalBanner(m.width))
		contentH--
	}
	content := m.renderContent(m.width, maxInt(1, contentH))
	parts = append(parts, content, footer)
	return fitBlock(strings.Join(parts, "\n"), m.width, m.height)
}

func (m *Model) renderHeader(width int) string {
	brand := styleAccentBold.Render("▌") + " " + gradientText("GOTRADE", lipgloss.Color("#FFD08A"), lipgloss.Color("#E58B1E"))
	if width >= 120 {
		brand += " " + styleMuted.Render("TERMINAL MARKET DESK")
	}
	status, color := marketStatusStyle(m.snap.Market.IsOpen, m.snap.Market.Session, m.snap.Market.Holiday)
	if m.snap.FatalError != "" {
		status, color = "AUTH ERROR", colRed
	}
	statusPart := dot(color) + " " + lipgloss.NewStyle().Foreground(color).Bold(true).Render(status)
	if m.snap.Market.Holiday != "" && !m.snap.Market.IsOpen {
		statusPart += styleMuted.Render(" · " + truncate(m.snap.Market.Holiday, 22))
	} else if !m.snap.Market.IsOpen && m.snap.Market.Session == "" && width >= 130 {
		statusPart += styleMuted.Render(" · last session")
	}
	clock := styleMuted.Render(format.Clock(m.now, market.NewYork(), "ET"))
	api := m.renderAPIMeter()
	sync := ""
	if m.snap.Rate.InFlight > 0 && width >= 96 {
		sync = styleAccent.Render("↻") + " " + styleMuted.Render("SYNC")
	}
	rightParts := []string{statusPart, api, clock}
	if sync != "" {
		rightParts = append(rightParts, sync)
	}
	join := func(parts []string) string { return strings.Join(parts, styleBorder.Render("  ·  ")) }
	right := join(rightParts)
	leftW := visibleWidth(brand)
	for visibleWidth(right)+leftW+2 > width && len(rightParts) > 1 {
		if len(rightParts) == 4 && width < 110 {
			rightParts = rightParts[:3]
		} else {
			rightParts = rightParts[:len(rightParts)-1]
		}
		right = join(rightParts)
	}
	if visibleWidth(right)+leftW+2 > width {
		rightParts = rightParts[:1]
		right = join(rightParts)
	}
	space := maxInt(1, width-leftW-visibleWidth(right))
	line := brand + strings.Repeat(" ", space) + right
	if visibleWidth(line) > width {
		line = truncate(brand, maxInt(0, width-visibleWidth(right)-1)) + " " + right
	}
	return fitLine(line, width)
}

func (m *Model) renderAPIMeter() string {
	rate := m.snap.Rate
	if rate.Limit <= 0 {
		return styleMuted.Render("API —")
	}
	if rate.Cooldown > 0 {
		return styleRed.Render("API PAUSED " + format.Countdown(rate.Cooldown))
	}
	ratio := float64(rate.Used) / float64(rate.Limit)
	meter := progressBar(ratio, 6, usageColor(ratio))
	return styleMuted.Render("API ") + meter + " " + styleMuted.Render(fmt.Sprintf("%d/%d", rate.Used, rate.Limit))
}

func (m *Model) renderNav(width int) string {
	var parts []string
	for _, v := range navViews {
		if v == m.view {
			parts = append(parts, stylePillOn.Render(v.label()))
		} else {
			parts = append(parts, stylePillOff.Render(v.label()))
		}
	}
	if m.view == viewDetail && m.snap.Active != "" {
		parts = append(parts, stylePillOn.Render("● "+m.snap.Active))
	}
	left := " " + strings.Join(parts, " ")
	right := keyHint("/", "search") + "   " + keyHint("?", "help")
	if width < 100 {
		right = keyHint("?", "help")
	}
	space := maxInt(1, width-visibleWidth(left)-visibleWidth(right)-1)
	line := left + strings.Repeat(" ", space) + right
	return fitLine(line, width)
}

func (m *Model) renderFooter(width int) string {
	left := ""
	if m.toast != "" {
		style := styleToast
		mark := "✓"
		if m.toastTone == toastError {
			style = styleErr
			mark = "!"
		}
		left = style.Render(mark + " " + truncate(m.toast, maxInt(10, width-40)))
	} else if m.snap.FatalError != "" {
		left = styleErr.Render("! update FINNHUB_API_KEY and restart")
	} else {
		left = joinHints(m.viewHints(), maxInt(20, width-42))
	}
	right := m.footerRight()
	if visibleWidth(right) > width/2 {
		right = truncate(right, width/2)
	}
	if right == "" {
		return fitLine(left, width)
	}
	leftW := maxInt(0, width-visibleWidth(right)-2)
	return fitLine(fitLine(left, leftW)+"  "+right, width)
}

func (m *Model) viewHints() []string {
	if m.overlay == overlaySearch {
		return []string{keyHint("↑↓", "select"), keyHint("enter", "open"), keyHint("esc", "close")}
	}
	if m.overlay == overlayHelp {
		return []string{keyHint("j/k", "scroll"), keyHint("esc", "close")}
	}
	switch m.view {
	case viewPulse:
		return []string{keyHint("j/k", "focus"), keyHint("enter", "detail"), keyHint("w", "watch"), keyHint("/", "search"), keyHint("tab", "views")}
	case viewSP500:
		return []string{keyHint("j/k", "move"), keyHint("enter", "detail"), keyHint("f", "filter"), keyHint("s", "sort"), keyHint("w", "watch")}
	case viewWatchlist:
		return []string{keyHint("j/k", "move"), keyHint("enter", "detail"), keyHint("w", "remove"), keyHint("/", "add symbol")}
	case viewNews:
		return []string{keyHint("j/k", "stories"), keyHint("[ ]", "feed"), keyHint("enter", "open"), keyHint("m", "read"), keyHint("M", "all read")}
	case viewDetail:
		hints := []string{keyHint("j/k", "scroll"), keyHint("w", "watch"), keyHint("r", "refresh")}
		if m.snap.Compare == "" {
			hints = append(hints, keyHint("c", "compare"))
		} else {
			hints = append(hints, keyHint("x", "clear compare"))
		}
		hints = append(hints, keyHint("o", "website"), keyHint("esc", "back"))
		return hints
	}
	return nil
}

func (m *Model) footerRight() string {
	updated := dataAge(m.now, m.snap.LastSuccess)
	if m.snap.LastSuccess.IsZero() {
		updated = "syncing"
	}
	switch m.view {
	case viewSP500:
		return styleMuted.Render(fmt.Sprintf("S&P %d/%d · updated %s", m.snap.Scan.Fresh, m.snap.Scan.Total, updated))
	case viewNews:
		return styleMuted.Render(fmt.Sprintf("%d stories · updated %s", len(m.visibleNews()), updated))
	case viewWatchlist:
		return styleMuted.Render(fmt.Sprintf("%d names · updated %s", len(m.snap.Watchlist), updated))
	case viewDetail:
		return styleMuted.Render(fmt.Sprintf("%s quote · %s", dataAge(m.now, m.quoteAt(m.snap.Active)), updated))
	case viewPulse:
		return styleMuted.Render(fmt.Sprintf("%d tracked · updated %s", len(m.snap.Focus), updated))
	default:
		return styleMuted.Render("updated " + updated)
	}
}

func (m *Model) quoteAt(sym string) time.Time {
	if qv, ok := m.snap.Quotes[sym]; ok {
		return qv.At
	}
	return time.Time{}
}

func (m *Model) renderFatalBanner(width int) string {
	msg := m.snap.FatalError
	line := styleErr.Render(" ! AUTH ERROR ") + " " + styleText.Render(truncate(msg, maxInt(10, width-32))) +
		styleMuted.Render(" · cached data only · ? help")
	return fitLine(line, width)
}

func (m *Model) renderContent(width, height int) string {
	switch m.overlay {
	case overlaySearch:
		return m.renderSearch(width, height)
	case overlayHelp:
		return m.renderHelp(width, height)
	}
	switch m.view {
	case viewPulse:
		return m.renderPulse(width, height)
	case viewSP500:
		return m.renderSP500(width, height)
	case viewWatchlist:
		return m.renderWatchlist(width, height)
	case viewNews:
		return m.renderNews(width, height)
	case viewDetail:
		return m.renderDetail(width, height)
	default:
		return ""
	}
}

func (m *Model) selectedInstrument() market.Instrument {
	sym := m.currentSymbol()
	if sym == "" {
		return market.Instrument{}
	}
	if inst, ok := m.universe.Lookup(sym); ok {
		return inst
	}
	if inst, ok := m.snap.Dynamic[sym]; ok {
		return inst
	}
	return market.Instrument{Symbol: sym, Name: sym, Sector: "Other"}
}

func usableArticleURL(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	return host != "finnhub.io" && !strings.HasSuffix(host, ".finnhub.io")
}
