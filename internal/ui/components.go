package ui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/vortex3964/GoTrade/internal/format"
	"github.com/vortex3964/GoTrade/internal/market"
)

var sparkGlyphs = []rune("▁▂▃▄▅▆▇█")

// sparkline renders a compact, width-accurate line chart from live points.
func sparkline(points []market.Point, width int) string {
	if width <= 0 || len(points) < 2 {
		return ""
	}
	values := make([]float64, 0, width)
	last := len(points) - 1
	for i := 0; i < width; i++ {
		pos := float64(i) * float64(last) / float64(maxInt(1, width-1))
		lo := int(math.Floor(pos))
		hi := int(math.Ceil(pos))
		if hi > last {
			hi = last
		}
		frac := pos - float64(lo)
		v := points[lo].P
		if hi != lo {
			v = v + (points[hi].P-v)*frac
		}
		values = append(values, v)
	}
	return sparklineValues(values, width, true)
}

func sparklineValues(values []float64, width int, useChangeColor bool) string {
	if width <= 0 || len(values) < 2 {
		return ""
	}
	if len(values) > width {
		values = values[len(values)-width:]
	}
	lo, hi := values[0], values[0]
	for _, v := range values[1:] {
		if v < lo {
			lo = v
		}
		if v > hi {
			hi = v
		}
	}
	span := hi - lo
	if span < 1e-9 {
		return styleMuted.Render(strings.Repeat("·", width))
	}
	color := colTextDim
	if useChangeColor {
		switch {
		case values[len(values)-1] > values[0]:
			color = colGreen
		case values[len(values)-1] < values[0]:
			color = colRed
		}
	}
	style := lipgloss.NewStyle().Foreground(color)
	var b strings.Builder
	for _, v := range values {
		idx := 0
		if span > 0 {
			idx = int(math.Round((v - lo) / span * float64(len(sparkGlyphs)-1)))
		} else {
			idx = 3
		}
		idx = clampInt(idx, 0, len(sparkGlyphs)-1)
		b.WriteString(style.Render(string(sparkGlyphs[idx])))
	}
	return b.String()
}

// rangeBar shows where the current price sits between the low and high.
func rangeBar(low, high, current float64, width int) string {
	if width <= 0 {
		return ""
	}
	if !(high > low) || low <= 0 {
		return styleBorder.Render(strings.Repeat("─", width))
	}
	pos := clampInt(int(math.Round((current-low)/(high-low)*float64(width-1))), 0, width-1)
	var b strings.Builder
	for i := 0; i < width; i++ {
		if i == pos {
			b.WriteString(styleAccentBold.Render("●"))
		} else {
			b.WriteString(styleBorder.Render("─"))
		}
	}
	return b.String()
}

func pctCell(v float64) string {
	return styleForChange(v).Render(format.Percent(v))
}

func signedChange(qChange, qPercent float64) string {
	return styleForChange(qPercent).Render(fmt.Sprintf("%s %s", format.SignedMoney(qChange), format.Percent(qPercent)))
}

func compactAge(at, now time.Time) string {
	if at.IsZero() {
		return "—"
	}
	return format.Age(now.Sub(at))
}

func alignCell(s string, width int, right bool) string {
	if width <= 0 {
		return ""
	}
	w := visibleWidth(s)
	if w > width {
		s = ansiTruncate(s, width)
		w = visibleWidth(s)
	}
	padding := width - w
	if padding <= 0 {
		return s
	}
	if right {
		return strings.Repeat(" ", padding) + s
	}
	return s + strings.Repeat(" ", padding)
}

func ansiTruncate(s string, width int) string {
	return truncate(s, width)
}

func ensureVisible(cursor, offset, visible, total int) int {
	if visible <= 0 || total <= 0 {
		return 0
	}
	if cursor < 0 {
		cursor = 0
	}
	if cursor >= total {
		cursor = total - 1
	}
	if cursor < offset {
		offset = cursor
	}
	if cursor >= offset+visible {
		offset = cursor - visible + 1
	}
	maxOffset := total - visible
	if maxOffset < 0 {
		maxOffset = 0
	}
	return clampInt(offset, 0, maxOffset)
}

func bar(ratio float64, width int, color lipgloss.Color) string {
	return progressBar(ratio, width, color)
}

func marketStatusStyle(open bool, session string, holiday string) (string, lipgloss.Color) {
	switch {
	case holiday != "" && !open:
		return "HOLIDAY · CLOSED", colRed
	case open && (session == "regular" || session == ""):
		return "MARKET OPEN", colGreen
	case open && session == "pre-market":
		return "PRE-MARKET", colYellow
	case open && session == "post-market":
		return "AFTER HOURS", colYellow
	case session == "pre-market":
		return "PRE-MARKET", colYellow
	case session == "post-market":
		return "AFTER HOURS", colYellow
	default:
		return "MARKET CLOSED", colTextDim
	}
}

func sectionLine(title string, width int) string {
	if width <= 0 {
		return ""
	}
	title = strings.ToUpper(title)
	label := title + " "
	used := visibleWidth(label)
	if used >= width {
		return truncate(label, width)
	}
	return styleMuted.Render(label) + styleBorder.Render(strings.Repeat("─", width-used))
}

func metricLine(label, value string, width int) string {
	label = truncate(label, maxInt(1, width-8))
	pad := width - visibleWidth(label) - visibleWidth(value)
	if pad < 1 {
		pad = 1
	}
	return styleMuted.Render(label) + strings.Repeat(" ", pad) + value
}

func dataAge(now, at time.Time) string {
	if at.IsZero() {
		return "never"
	}
	return format.Age(now.Sub(at))
}

func progressLine(label string, current, total, width int, color lipgloss.Color) string {
	if width < 12 {
		return truncate(label, width)
	}
	labelW := visibleWidth(label) + 2
	barW := width - labelW - 10
	if barW > 30 {
		barW = 30
	}
	if barW < 4 {
		barW = 4
	}
	ratio := 0.0
	if total > 0 {
		ratio = float64(current) / float64(total)
	}
	count := fmt.Sprintf("%d/%d", current, total)
	return styleMuted.Render(label) + "  " + progressBar(ratio, barW, color) + "  " + styleText.Render(count)
}

func shortIndexName(symbol string) string {
	switch symbol {
	case "SPY":
		return "S&P 500"
	case "QQQ":
		return "Nasdaq"
	case "DIA":
		return "Dow 30"
	case "IWM":
		return "Russell"
	default:
		return "Index"
	}
}

func compactSector(s string, width int) string {
	if width <= 3 {
		return truncate(s, width)
	}
	replacements := map[string]string{
		"Information Technology": "Tech",
		"Communication Services": "Comm Svcs",
		"Consumer Discretionary": "Cons Disc",
		"Consumer Staples":       "Cons Staples",
		"Health Care":            "Health Care",
		"Financials":             "Financials",
		"Industrials":            "Industrials",
		"Materials":              "Materials",
		"Utilities":              "Utilities",
		"Real Estate":            "Real Estate",
		"Energy":                 "Energy",
	}
	if v, ok := replacements[s]; ok {
		s = v
	}
	return truncate(s, width)
}
