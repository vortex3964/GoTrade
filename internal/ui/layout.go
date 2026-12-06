package ui

import (
	"math"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/vortex3964/GoTrade/internal/format"
)

func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func visibleWidth(s string) int { return ansi.StringWidth(s) }

func truncate(s string, width int) string {
	if width <= 0 {
		return ""
	}
	return ansi.Truncate(s, width, "…")
}

func fitLine(s string, width int) string {
	if width <= 0 {
		return ""
	}
	w := visibleWidth(s)
	if w > width {
		s = ansi.Truncate(s, width, "")
		w = visibleWidth(s)
	}
	if w < width {
		s += strings.Repeat(" ", width-w)
	}
	return s
}

func fitBlock(s string, width, height int) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	lines := splitLines(s)
	out := make([]string, height)
	for i := 0; i < height; i++ {
		line := ""
		if i < len(lines) {
			line = lines[i]
		}
		out[i] = fitLine(line, width)
	}
	return strings.Join(out, "\n")
}

func cropBlock(s string, width, height, offset int) string {
	lines := splitLines(s)
	if offset < 0 {
		offset = 0
	}
	if offset > len(lines) {
		offset = len(lines)
	}
	lines = lines[offset:]
	return fitBlock(strings.Join(lines, "\n"), width, height)
}

func joinHorizontal(left, right string, gap int) string {
	if gap < 0 {
		gap = 0
	}
	lw := 0
	for _, line := range splitLines(left) {
		if w := visibleWidth(line); w > lw {
			lw = w
		}
	}
	rw := 0
	for _, line := range splitLines(right) {
		if w := visibleWidth(line); w > rw {
			rw = w
		}
	}
	ll := splitLines(left)
	rr := splitLines(right)
	h := len(ll)
	if len(rr) > h {
		h = len(rr)
	}
	space := strings.Repeat(" ", gap)
	out := make([]string, h)
	for i := 0; i < h; i++ {
		l, r := "", ""
		if i < len(ll) {
			l = ll[i]
		}
		if i < len(rr) {
			r = rr[i]
		}
		out[i] = fitLine(l, lw) + space + fitLine(r, rw)
	}
	return strings.Join(out, "\n")
}

// panel draws a bordered panel with an embedded title and optional right
// badge. Borders stay subtle; focused panels use the amber accent.
func panel(title, badge, body string, width, height int, focused bool) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	if width < 6 {
		return fitBlock(body, width, height)
	}
	if height == 1 {
		return fitLine(styleTitle.Render(truncate(title, width)), width)
	}
	if height == 2 {
		return fitLine(panelTop(title, badge, width, focused), width) + "\n" +
			fitLine(borderLine(width, focused), width)
	}

	border := styleBorder
	if focused {
		border = styleBorderHot
	}
	titleStyle := styleTitle
	if focused {
		titleStyle = styleTitleHot
	}
	innerW := width - 2
	contentW := innerW - 2
	lines := splitLines(body)
	bodyH := height - 2
	out := make([]string, 0, height)
	out = append(out, panelTopStyled(title, badge, width, border, titleStyle))
	for i := 0; i < bodyH; i++ {
		line := ""
		if i < len(lines) {
			line = lines[i]
		}
		out = append(out, border.Render("│")+" "+fitLine(line, contentW)+" "+border.Render("│"))
	}
	out = append(out, border.Render("╰"+strings.Repeat("─", width-2)+"╯"))
	return strings.Join(out, "\n")
}

func panelTop(title, badge string, width int, focused bool) string {
	border := styleBorder
	titleStyle := styleTitle
	if focused {
		border = styleBorderHot
		titleStyle = styleTitleHot
	}
	return panelTopStyled(title, badge, width, border, titleStyle)
}

func panelTopStyled(title, badge string, width int, border, titleStyle interface{ Render(...string) string }) string {
	maxTitle := width - 6
	if badge != "" {
		maxTitle = width/2 + 2
	}
	if maxTitle < 1 {
		maxTitle = 1
	}
	title = truncate(strings.ToUpper(strings.TrimSpace(title)), maxTitle)
	titleText := " " + title + " "
	tw := visibleWidth(titleText)
	bw := 0
	badgeText := ""
	if badge != "" {
		badge = truncate(badge, maxInt(1, width/3))
		badgeText = " " + badge + " "
		bw = visibleWidth(badgeText)
	}
	fill := width - 3 - tw - bw
	if fill < 0 {
		bw = 0
		badgeText = ""
		fill = width - 3 - tw
	}
	if fill < 0 {
		fill = 0
	}
	return border.Render("╭─") + titleStyle.Render(titleText) +
		border.Render(strings.Repeat("─", fill)) + styleBadge.Render(badgeText) +
		border.Render("╮")
}

func borderLine(width int, focused bool) string {
	style := styleBorder
	if focused {
		style = styleBorderHot
	}
	if width < 2 {
		return style.Render(strings.Repeat("─", maxInt(0, width)))
	}
	return style.Render("╰" + strings.Repeat("─", width-2) + "╯")
}

func keyHint(key, label string) string {
	return styleKey.Render(key) + " " + styleMuted.Render(label)
}

func joinHints(hints []string, width int) string {
	line := strings.Join(hints, styleBorder.Render("  │  "))
	if visibleWidth(line) <= width {
		return line
	}
	// Drop hints from the end until the line fits rather than cutting a
	// styled fragment in half.
	for len(hints) > 0 {
		hints = hints[:len(hints)-1]
		line = strings.Join(hints, styleBorder.Render("  │  "))
		if visibleWidth(line) <= width {
			return line
		}
	}
	return truncate(line, width)
}

func centerBlock(block string, width, height int) string {
	lines := splitLines(block)
	bw := 0
	for _, line := range lines {
		if w := visibleWidth(line); w > bw {
			bw = w
		}
	}
	bh := len(lines)
	left := maxInt(0, (width-bw)/2)
	top := maxInt(0, (height-bh)/2)
	out := make([]string, 0, height)
	for i := 0; i < top; i++ {
		out = append(out, strings.Repeat(" ", width))
	}
	pad := strings.Repeat(" ", left)
	for _, line := range lines {
		out = append(out, fitLine(pad+line, width))
	}
	for len(out) < height {
		out = append(out, strings.Repeat(" ", width))
	}
	return strings.Join(out[:height], "\n")
}

func wrapText(text string, width int, limit int) []string {
	if width <= 0 {
		return nil
	}
	lines := wrapLines(text, width)
	if limit > 0 && len(lines) > limit {
		lines = lines[:limit]
		if len(lines) > 0 {
			last := lines[len(lines)-1]
			if visibleWidth(last)+1 <= width {
				lines[len(lines)-1] = last + "…"
			}
		}
	}
	return lines
}

func wrapLines(text string, width int) []string {
	return format.Wrap(format.CleanText(text), width)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// distributeWidths splits total width into n columns separated by gaps.
func distributeWidths(total, n, gap int) []int {
	if n <= 0 {
		return nil
	}
	usable := total - gap*(n-1)
	if usable < n {
		usable = n
	}
	base := usable / n
	rem := usable % n
	out := make([]int, n)
	for i := range out {
		out[i] = base
		if i < rem {
			out[i]++
		}
	}
	return out
}

func clampInt(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func percentOf(part, total int) float64 {
	if total <= 0 {
		return 0
	}
	return math.Max(0, math.Min(1, float64(part)/float64(total)))
}
