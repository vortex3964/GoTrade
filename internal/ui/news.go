package ui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vortex3964/GoTrade/internal/format"
	"github.com/vortex3964/GoTrade/internal/market"
)

func (m *Model) updateNewsKey(key string) (tea.Model, tea.Cmd) {
	n := len(m.visibleNews())
	switch key {
	case "j", "down":
		m.newsCursor = clampInt(m.newsCursor+1, 0, maxInt(0, n-1))
		m.resetNewsSeen()
	case "k", "up":
		m.newsCursor = clampInt(m.newsCursor-1, 0, maxInt(0, n-1))
		m.resetNewsSeen()
	case "g", "home":
		m.newsCursor = 0
		m.resetNewsSeen()
	case "G", "end":
		m.newsCursor = maxInt(0, n-1)
		m.resetNewsSeen()
	case "pgdown", "ctrl+d":
		m.newsCursor = clampInt(m.newsCursor+8, 0, maxInt(0, n-1))
		m.resetNewsSeen()
	case "pgup", "ctrl+u":
		m.newsCursor = clampInt(m.newsCursor-8, 0, maxInt(0, n-1))
		m.resetNewsSeen()
	case "[", "h", "left":
		m.newsFilter = (m.newsFilter + 3) % 4
		m.newsCursor = 0
		m.newsScroll = 0
		m.resetNewsSeen()
		m.setToast("News feed: "+m.newsFilterLabel(), toastInfo)
	case "]", "l", "right":
		m.newsFilter = (m.newsFilter + 1) % 4
		m.newsCursor = 0
		m.newsScroll = 0
		m.resetNewsSeen()
		m.setToast("News feed: "+m.newsFilterLabel(), toastInfo)
	case "m":
		m.markNewsRead(true)
		return m, nil
	case "M":
		m.svc.MarkAllNewsRead()
		m.setToast("All loaded stories marked read", toastInfo)
		return m, nil
	case "enter", "o":
		item := m.currentNews()
		if item == nil {
			return m, nil
		}
		if !item.Read {
			m.svc.MarkNewsRead(strconv.FormatInt(item.ID, 10), true)
			m.autoMarked[item.ID] = true
		}
		if !usableArticleURL(item.URL) {
			m.setToast("No original article link for this story", toastInfo)
			return m, nil
		}
		return m.openURL(item.URL)
	}
	return m, nil
}

func (m *Model) renderNews(width, height int) string {
	items := m.visibleNews()
	wide := width >= 120
	if wide {
		listW := width * 46 / 100
		if listW < 44 {
			listW = 44
		}
		readerW := width - listW - 1
		list := m.renderNewsList(items, listW, height)
		reader := m.renderNewsReader(listW+1, readerW, height)
		return joinHorizontal(list, reader, 1)
	}

	listH := maxInt(7, height*55/100)
	readerH := height - listH - 1
	if readerH < 5 {
		return m.renderNewsList(items, width, height)
	}
	return fitBlock(joinV(
		m.renderNewsList(items, width, listH),
		m.renderNewsReader(0, width, readerH),
	), width, height)
}

func (m *Model) renderNewsList(items []market.NewsView, width, height int) string {
	internalW := maxInt(16, width-4)
	bodyH := maxInt(1, height-2)
	linesPer := 3
	visibleStories := maxInt(1, bodyH/linesPer)
	m.newsScroll = ensureVisible(m.newsCursor, m.newsScroll, visibleStories, len(items))
	lines := make([]string, 0, bodyH)
	if len(items) == 0 {
		lines = append(lines, styleMuted.Render("No stories in this feed yet."))
		lines = append(lines, "")
		if m.newsFilter == 3 {
			lines = append(lines, styleMuted.Render("Only headlines that directly mention the active company are shown."))
			lines = append(lines, styleMuted.Render("Open a detail page to load its company feed."))
		} else {
			lines = append(lines, styleMuted.Render("General news refreshes every ~4 minutes."))
		}
	} else {
		end := minInt(len(items), m.newsScroll+visibleStories)
		for i := m.newsScroll; i < end; i++ {
			lines = append(lines, m.newsBlock(items[i], internalW, i == m.newsCursor)...)
		}
	}
	badge := fmt.Sprintf("%s · %d", m.newsFilterLabel(), len(items))
	return panel("NEWS FEED", badge, strings.Join(lines, "\n"), width, height, true)
}

func (m *Model) newsBlock(item market.NewsView, width int, selected bool) []string {
	marker := "  "
	if selected {
		marker = styleSelBar.Render("▌") + " "
	}
	readDot := styleBorder.Render("○")
	if !item.Read {
		readDot = styleAccent.Render("●")
	}
	when := time.Unix(item.Datetime, 0).In(market.NewYork()).Format("15:04")
	category := strings.ToUpper(item.Category)
	if item.Company {
		category = "COMPANY"
	}
	catStyle := styleBlue
	switch item.Feed {
	case "merger":
		catStyle = stylePurple
	case "company":
		catStyle = styleAccent
	default:
		catStyle = styleBlue
	}
	meta := marker + readDot + " " +
		styleMuted.Render(when) + "  " +
		styleMuted.Render(truncate(item.Source, 12)) + "  " +
		catStyle.Render(category)
	headlineStyle := styleText
	if item.Read {
		headlineStyle = styleMuted
	}
	if selected {
		headlineStyle = styleBold
	}
	headline := wrapText(item.Headline, width-2, 2)
	out := []string{
		fitLine(meta, width),
		" " + headlineStyle.Render(truncate(headlineOrEmpty(headline, 0), width-2)),
		" " + headlineStyle.Render(truncate(headlineOrEmpty(headline, 1), width-2)),
	}
	return out
}

func headlineOrEmpty(lines []string, idx int) string {
	if idx < len(lines) {
		return lines[idx]
	}
	return ""
}

func (m *Model) renderNewsReader(offsetX, width, height int) string {
	item := m.currentNews()
	internalW := maxInt(16, width-4)
	if item == nil {
		body := []string{
			styleMuted.Render("Select a story from the feed."),
			"",
			styleKey.Render("j/k") + styleMuted.Render(" move through headlines"),
			styleKey.Render("[ ]") + styleMuted.Render(" switch feed"),
			styleKey.Render("Enter") + styleMuted.Render(" open the article"),
		}
		return panel("STORY", "—", strings.Join(body, "\n"), width, height, false)
	}
	category := strings.ToUpper(item.Category)
	if item.Company {
		category = "COMPANY · " + m.snap.Active
	}
	when := time.Unix(item.Datetime, 0).In(market.NewYork()).Format("Mon 15:04 ET")
	body := make([]string, 0, height-2)
	catStyle := styleBlue
	switch item.Feed {
	case "merger":
		catStyle = stylePurple
	case "company":
		catStyle = styleAccent
	}
	meta := styleMuted.Render(item.Source) + styleBorder.Render("  ·  ") + styleMuted.Render(when) + styleBorder.Render("  ·  ") + catStyle.Render(category)
	body = append(body, fitLine(meta, internalW))
	body = append(body, "")
	for _, line := range wrapText(item.Headline, internalW, 4) {
		body = append(body, styleBold.Render(line))
	}
	body = append(body, "")
	summary := format.CleanText(item.Summary)
	if summary == "" {
		summary = "No summary was provided by Finnhub. Open the original article for the full story."
	}
	remaining := maxInt(4, height-2-len(body)-4)
	for _, line := range wrapText(summary, internalW, remaining) {
		body = append(body, styleText.Render(line))
	}
	body = append(body, "")
	if item.Related != "" {
		body = append(body, styleMuted.Render("RELATED  ")+styleText.Render(truncate(item.Related, internalW-10)))
	}
	if usableArticleURL(item.URL) {
		body = append(body, styleMuted.Render("LINK     ")+styleLink.Render(truncate(item.URL, internalW-10)))
	} else {
		body = append(body, styleMuted.Render("LINK     original source not supplied by Finnhub"))
	}
	readState := styleAccent.Render("● unread")
	if item.Read {
		readState = styleMuted.Render("○ read")
	}
	body = append(body, styleMuted.Render("STATUS   ")+readState)
	badge := truncate(strings.ToUpper(item.Source), 18)
	return panel("STORY", badge, strings.Join(body, "\n"), width, height, false)
}
