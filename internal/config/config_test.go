package config

import (
	"testing"
	"time"
)

func TestSecretPrecedence(t *testing.T) {
	t.Setenv("FINNHUB_API_KEY", "")
	t.Setenv("FINNHUB_TOKEN", "")
	t.Setenv("API_KEY", "second")
	t.Setenv("SECRET", "third")
	if got := firstSecret("FINNHUB_API_KEY", "FINNHUB_TOKEN", "API_KEY", "SECRET"); got != "second" {
		t.Fatalf("got %q", got)
	}
	t.Setenv("FINNHUB_API_KEY", "first")
	if got := firstSecret("FINNHUB_API_KEY", "API_KEY"); got != "first" {
		t.Fatalf("got %q", got)
	}
}

func TestPlaceholderIsRejected(t *testing.T) {
	t.Setenv("GOTRADE_TEST_SECRET", "your_api_key_here")
	if got := firstSecret("GOTRADE_TEST_SECRET"); got != "" {
		t.Fatalf("placeholder accepted: %q", got)
	}
}

func TestEnvHelpers(t *testing.T) {
	t.Setenv("GOTRADE_TEST_DURATION", "45s")
	if got := envDuration("GOTRADE_TEST_DURATION", time.Minute); got != 45*time.Second {
		t.Fatalf("duration = %s", got)
	}
	t.Setenv("GOTRADE_TEST_DURATION", "nonsense")
	if got := envDuration("GOTRADE_TEST_DURATION", time.Minute); got != time.Minute {
		t.Fatalf("fallback duration = %s", got)
	}
	t.Setenv("GOTRADE_TEST_INT", "7")
	if got := envInt("GOTRADE_TEST_INT", 55); got != 7 {
		t.Fatalf("int = %d", got)
	}
	d := 2 * time.Second
	clampDuration(&d, 10*time.Second)
	if d != 10*time.Second {
		t.Fatalf("clamp = %s", d)
	}
}
