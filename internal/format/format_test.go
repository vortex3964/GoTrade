package format

import (
	"strings"
	"testing"
	"time"
)

func TestPriceAndMoney(t *testing.T) {
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"grouped price", Price(1424.07), "1,424.07"},
		{"plain price", Price(654.41), "654.41"},
		{"sub dollar", Price(0.1234), "0.1234"},
		{"invalid", Price(0), "—"},
		{"compact trillion", CompactMoney(3.35e12), "$3.35T"},
		{"compact billion", CompactMoney(12.4e9), "$12.40B"},
		{"market cap millions", MarketCap(3_350_000), "$3.35T"},
		{"volume", Volume(176_300_000), "176.30M"},
		{"signed grouped", SignedMoney(-1424.5), "-1,424.50"},
		{"signed small", SignedMoney(2.5), "+2.50"},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("%s: got %q want %q", tc.name, tc.got, tc.want)
		}
	}
}

func TestPercentAndRatios(t *testing.T) {
	if got := Percent(1.234); got != "+1.23%" {
		t.Fatalf("Percent positive = %q", got)
	}
	if got := Percent(-0.0049); got != "0.00%" {
		t.Fatalf("Percent near zero = %q", got)
	}
	if got := Percent(-1.2); got != "-1.20%" {
		t.Fatalf("Percent negative = %q", got)
	}
	if got := Points(0.5); got != "+0.50pp" {
		t.Fatalf("Points = %q", got)
	}
	if got := Points(-1.2); got != "-1.20pp" {
		t.Fatalf("Points negative = %q", got)
	}
	if got := Ratio(14.82); got != "14.8" {
		t.Fatalf("Ratio = %q", got)
	}
}

func TestAgeAndCountdown(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{900 * time.Millisecond, "now"},
		{65 * time.Second, "1m"},
		{25 * time.Hour, "1d"},
		{-time.Second, "—"},
	}
	for _, tc := range cases {
		if got := Age(tc.d); got != tc.want {
			t.Errorf("Age(%s) = %q want %q", tc.d, got, tc.want)
		}
	}
	if got := Countdown(8 * time.Second); got != "8s" {
		t.Errorf("Countdown = %q", got)
	}
}

func TestTextHelpers(t *testing.T) {
	if got := CleanText("Hello\n\tworld &amp; friends"); got != "Hello world & friends" {
		t.Fatalf("CleanText = %q", got)
	}
	lines := Wrap("one two three four", 9)
	if strings.Join(lines, "/") != "one two/three/four" {
		t.Fatalf("Wrap = %#v", lines)
	}
	long := Wrap("supercalifragilistic", 8)
	if len(long) != 3 {
		t.Fatalf("long word wrap = %#v", long)
	}
	if got := TruncateRunes("hello", 4); got != "hel…" {
		t.Fatalf("TruncateRunes = %q", got)
	}
}
