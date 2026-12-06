// Package format contains presentation helpers shared by the TUI.
package format

import (
	"html"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Price renders a stock price with sensible precision.
func Price(v float64) string {
	if !finite(v) || v <= 0 {
		return "—"
	}
	switch {
	case v >= 1000:
		return groupedFixed(v, 2)
	case v >= 1:
		return fmtFloat(v, 2)
	default:
		return fmtFloat(v, 4)
	}
}

// Number renders a generic number with fixed decimals, or an em dash.
func Number(v float64, decimals int) string {
	if !finite(v) {
		return "—"
	}
	return fmtFloat(v, decimals)
}

// Percent renders a signed percentage.
func Percent(v float64) string {
	if !finite(v) {
		return "—"
	}
	if math.Abs(v) < 0.005 {
		v = 0
	}
	sign := ""
	if v > 0 {
		sign = "+"
	}
	return sign + fmtFloat(v, 2) + "%"
}

// PercentUnsigned renders a percentage without a leading plus.
func PercentUnsigned(v float64) string {
	if !finite(v) {
		return "—"
	}
	if math.Abs(v) < 0.005 {
		v = 0
	}
	return fmtFloat(v, 2) + "%"
}

// SignedMoney renders a signed price change.
func SignedMoney(v float64) string {
	if !finite(v) {
		return "—"
	}
	if math.Abs(v) < 0.005 {
		v = 0
	}
	sign := ""
	abs := v
	if v > 0 {
		sign = "+"
	} else if v < 0 {
		sign = "-"
		abs = -v
	}
	if abs >= 1000 {
		return sign + groupedFixed(abs, 2)
	}
	return sign + fmtFloat(abs, 2)
}

// CompactMoney formats a dollar amount using T/B/M/K suffixes.
func CompactMoney(v float64) string {
	if !finite(v) || v == 0 {
		return "—"
	}
	sign := ""
	if v < 0 {
		sign = "-"
		v = -v
	}
	switch {
	case v >= 1e12:
		return sign + "$" + fmtFloat(v/1e12, 2) + "T"
	case v >= 1e9:
		return sign + "$" + fmtFloat(v/1e9, 2) + "B"
	case v >= 1e6:
		return sign + "$" + fmtFloat(v/1e6, 2) + "M"
	case v >= 1e3:
		return sign + "$" + fmtFloat(v/1e3, 1) + "K"
	default:
		return sign + "$" + fmtFloat(v, 2)
	}
}

// MarketCap formats Finnhub's millions-denominated market cap.
func MarketCap(millions float64) string {
	if !finite(millions) || millions <= 0 {
		return "—"
	}
	return CompactMoney(millions * 1e6)
}

// Volume formats a share count.
func Volume(v float64) string {
	if !finite(v) || v <= 0 {
		return "—"
	}
	switch {
	case v >= 1e9:
		return fmtFloat(v/1e9, 2) + "B"
	case v >= 1e6:
		return fmtFloat(v/1e6, 2) + "M"
	case v >= 1e3:
		return fmtFloat(v/1e3, 1) + "K"
	default:
		return fmtFloat(v, 0)
	}
}

// Age renders a compact elapsed time.
func Age(d time.Duration) string {
	if d < 0 {
		return "—"
	}
	switch {
	case d < 2*time.Second:
		return "now"
	case d < time.Minute:
		return strconv.Itoa(int(d.Seconds())) + "s"
	case d < time.Hour:
		return strconv.Itoa(int(d.Minutes())) + "m"
	case d < 24*time.Hour:
		return strconv.Itoa(int(d.Hours())) + "h"
	default:
		return strconv.Itoa(int(d.Hours()/24)) + "d"
	}
}

// Countdown renders a short duration for cooldown messaging.
func Countdown(d time.Duration) string {
	if d <= 0 {
		return "0s"
	}
	if d < time.Second {
		return "1s"
	}
	return strings.TrimSuffix(fmtFloat(math.Ceil(d.Seconds()), 0), ".0") + "s"
}

// Points renders a signed percentage-point difference.
func Points(v float64) string {
	if !finite(v) {
		return "—"
	}
	if math.Abs(v) < 0.005 {
		v = 0
	}
	sign := ""
	if v > 0 {
		sign = "+"
	}
	return sign + fmtFloat(v, 2) + "pp"
}

// Ratio renders one decimal, or an em dash when absent.
func Ratio(v float64) string {
	if !finite(v) {
		return "—"
	}
	return fmtFloat(v, 1)
}

// PctRaw renders an unsigned ratio as a percent. Finnhub margins are already
// expressed in percent, so this is mostly for computed values.
func PctRaw(v float64) string {
	if !finite(v) {
		return "—"
	}
	return fmtFloat(v, 1) + "%"
}

// Clock formats a time in the supplied location as HH:MM:SS TZ.
func Clock(t time.Time, loc *time.Location, zone string) string {
	if loc != nil {
		t = t.In(loc)
	}
	return t.Format("15:04:05") + " " + zone
}

// RelativeAge returns the time since t.
func RelativeAge(t, now time.Time) time.Duration {
	if t.IsZero() {
		return 0
	}
	if now.Before(t) {
		return 0
	}
	return now.Sub(t)
}

// CleanText normalizes API text for terminal display.
func CleanText(s string) string {
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	return strings.Join(strings.Fields(s), " ")
}

// TruncateRunes truncates plain text by rune count and adds an ellipsis.
func TruncateRunes(s string, width int) string {
	if width <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= width {
		return s
	}
	if width == 1 {
		return "…"
	}
	return string(runes[:width-1]) + "…"
}

// Wrap breaks plain text into lines no wider than width. Long URLs are split
// rather than allowed to overflow, and existing newlines are respected.
func Wrap(text string, width int) []string {
	if width < 1 {
		return nil
	}
	text = html.UnescapeString(text)
	var out []string
	for _, paragraph := range strings.Split(text, "\n") {
		words := strings.Fields(paragraph)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		line := ""
		flush := func() {
			if line != "" {
				out = append(out, line)
				line = ""
			}
		}
		for _, word := range words {
			word = strings.Map(func(r rune) rune {
				if r == '\t' || r == '\r' || unicode.IsControl(r) {
					return ' '
				}
				return r
			}, word)
			for runeLen(word) > width {
				if line != "" {
					flush()
				}
				chunk, rest := splitRunes(word, width)
				out = append(out, chunk)
				word = rest
			}
			if word == "" {
				continue
			}
			if line == "" {
				line = word
				continue
			}
			if runeLen(line)+1+runeLen(word) <= width {
				line += " " + word
			} else {
				flush()
				line = word
			}
		}
		flush()
	}
	return out
}

func fmtFloat(v float64, decimals int) string {
	if decimals < 0 {
		decimals = 0
	}
	return strconv.FormatFloat(v, 'f', decimals, 64)
}

func groupedFixed(v float64, decimals int) string {
	raw := strconv.FormatFloat(v, 'f', decimals, 64)
	parts := strings.SplitN(raw, ".", 2)
	integer := parts[0]
	var b strings.Builder
	for i, r := range integer {
		if i > 0 && (len(integer)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	out := b.String()
	if len(parts) == 2 {
		out += "." + parts[1]
	}
	return out
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func runeLen(s string) int { return len([]rune(s)) }

func splitRunes(s string, n int) (string, string) {
	runes := []rune(s)
	if n >= len(runes) {
		return s, ""
	}
	return string(runes[:n]), string(runes[n:])
}
