package finnhub

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestLimiterBurstAndStats(t *testing.T) {
	limiter := NewLimiter(55)
	ctx := context.Background()
	var releases []func()
	for i := 0; i < 4; i++ {
		release, err := limiter.Acquire(ctx)
		if err != nil {
			t.Fatalf("acquire %d: %v", i, err)
		}
		releases = append(releases, release)
		time.Sleep(5 * time.Millisecond)
	}
	for _, release := range releases {
		release()
	}
	stats := limiter.Stats()
	if stats.Used != 4 {
		t.Fatalf("used = %d", stats.Used)
	}
	if stats.Limit != 55 || stats.Remaining != 51 {
		t.Fatalf("stats = %+v", stats)
	}
	if stats.Total != 4 {
		t.Fatalf("total = %d", stats.Total)
	}
}

func TestLimiterWaitsWhenEmpty(t *testing.T) {
	limiter := NewLimiter(1)
	ctx := context.Background()
	for i := 0; i < 1; i++ {
		release, err := limiter.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		release()
	}
	timeout, cancel := context.WithTimeout(ctx, 40*time.Millisecond)
	defer cancel()
	_, err := limiter.Acquire(timeout)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline exceeded, got %v", err)
	}
}
