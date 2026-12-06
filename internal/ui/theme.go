package ui

import (
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/lucasb-eyer/go-colorful"
)

// A restrained, terminal-native palette: near-black neutrals, one amber
// accent, and clearly signed green/red market colors.
var (
	colBg        = lipgloss.Color("#0A0E13")
	colBorder    = lipgloss.Color("#2B3744")
	colBorder2   = lipgloss.Color("#4A5D71")
	colText      = lipgloss.Color("#DCE5EE")
	colTextDim   = lipgloss.Color("#7C8998")
	colMutedReal = lipgloss.Color("#596675")
	colAccent    = lipgloss.Color("#F2A33A")
	colAccent2   = lipgloss.Color("#FFC66D")
	colGreen     = lipgloss.Color("#48D597")
	colRed       = lipgloss.Color("#FF6B7A")
	colBlue      = lipgloss.Color("#78B7F2")
	colPurple    = lipgloss.Color("#C3A6FF")
	colYellow    = lipgloss.Color("#F7D154")
)

var (
	styleText       = lipgloss.NewStyle().Foreground(colText)
	styleDim        = lipgloss.NewStyle().Foreground(colTextDim)
	styleMuted      = lipgloss.NewStyle().Foreground(colMutedReal)
	styleBold       = lipgloss.NewStyle().Foreground(colText).Bold(true)
	styleAccent     = lipgloss.NewStyle().Foreground(colAccent)
	styleAccentBold = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	styleGreen      = lipgloss.NewStyle().Foreground(colGreen)
	styleRed        = lipgloss.NewStyle().Foreground(colRed)
	styleBlue       = lipgloss.NewStyle().Foreground(colBlue)
	stylePurple     = lipgloss.NewStyle().Foreground(colPurple)
	styleYellow     = lipgloss.NewStyle().Foreground(colYellow)
	styleBorder     = lipgloss.NewStyle().Foreground(colBorder)
	styleBorderHot  = lipgloss.NewStyle().Foreground(colBorder2)
	stylePanelBg    = lipgloss.NewStyle().Foreground(colText)
	styleTitle      = lipgloss.NewStyle().Foreground(colTextDim).Bold(true)
	styleTitleHot   = lipgloss.NewStyle().Foreground(colAccent2).Bold(true)
	styleBadge      = lipgloss.NewStyle().Foreground(colMutedReal)
	styleKey        = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	styleLink       = lipgloss.NewStyle().Foreground(colBlue).Underline(true)
	styleSel        = lipgloss.NewStyle().Foreground(colAccent2).Bold(true)
	styleSelBar     = lipgloss.NewStyle().Foreground(colAccent)
	stylePillOn     = lipgloss.NewStyle().Foreground(colAccent2).Background(lipgloss.Color("#2B1E0C")).Bold(true).Padding(0, 1)
	stylePillOff    = lipgloss.NewStyle().Foreground(colTextDim).Padding(0, 1)
	styleDivider    = lipgloss.NewStyle().Foreground(colBorder)
	styleToast      = lipgloss.NewStyle().Foreground(colAccent2)
	styleErr        = lipgloss.NewStyle().Foreground(colRed).Bold(true)
	styleWarn       = lipgloss.NewStyle().Foreground(colYellow)
)

func styleForChange(v float64) lipgloss.Style {
	if v > 0.0005 {
		return styleGreen
	}
	if v < -0.0005 {
		return styleRed
	}
	return styleDim
}

func changeArrow(v float64) string {
	if v > 0.0005 {
		return "▲"
	}
	if v < -0.0005 {
		return "▼"
	}
	return "·"
}

func changeIconText(v float64) string {
	return styleForChange(v).Render(changeArrow(v))
}

func gradientText(text string, from, to lipgloss.Color) string {
	start, err1 := colorful.Hex(string(from))
	end, err2 := colorful.Hex(string(to))
	if err1 != nil || err2 != nil {
		return styleAccentBold.Render(text)
	}
	runes := []rune(text)
	if len(runes) == 0 {
		return ""
	}
	var b strings.Builder
	for i, r := range runes {
		t := 0.0
		if len(runes) > 1 {
			t = float64(i) / float64(len(runes)-1)
		}
		c := start.BlendLuv(end, t)
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(c.Hex())).Bold(true).Render(string(r)))
	}
	return b.String()
}

func gradientRule(width int, from, to lipgloss.Color) string {
	if width <= 0 {
		return ""
	}
	start, err1 := colorful.Hex(string(from))
	end, err2 := colorful.Hex(string(to))
	if err1 != nil || err2 != nil {
		return styleBorder.Render(strings.Repeat("─", width))
	}
	var b strings.Builder
	for i := 0; i < width; i++ {
		t := 0.0
		if width > 1 {
			t = float64(i) / float64(width-1)
		}
		c := start.BlendLuv(end, t)
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(c.Hex())).Render("─"))
	}
	return b.String()
}

func progressBar(ratio float64, width int, fillColor lipgloss.Color) string {
	if width <= 0 {
		return ""
	}
	ratio = math.Max(0, math.Min(1, ratio))
	filled := int(math.Round(ratio * float64(width)))
	if filled > width {
		filled = width
	}
	fill := lipgloss.NewStyle().Foreground(fillColor).Render(strings.Repeat("█", filled))
	empty := styleBorder.Render(strings.Repeat("░", width-filled))
	return fill + empty
}

func usageColor(ratio float64) lipgloss.Color {
	switch {
	case ratio >= 0.9:
		return colRed
	case ratio >= 0.7:
		return colYellow
	default:
		return colGreen
	}
}

func pctColor(v float64) lipgloss.Color {
	switch {
	case v > 0.0005:
		return colGreen
	case v < -0.0005:
		return colRed
	default:
		return colTextDim
	}
}

func dot(color lipgloss.Color) string {
	return lipgloss.NewStyle().Foreground(color).Render("●")
}
