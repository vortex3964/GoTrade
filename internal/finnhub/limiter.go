package finnhub

import (
	"context"
	"sync"
	"time"
)

// RateStats is a snapshot of client-side API budget usage.
type RateStats struct {
	Limit       int
	Used        int
	Remaining   int
	InFlight    int
	Total       uint64
	Errors      uint64
	Cooldown    time.Duration
	LastCall    time.Time
	Burst       int
	RefillDelay time.Duration
}

// Limiter is a context-aware token bucket with a global cooldown. It keeps
// GoTrade comfortably below Finnhub's free-plan ceiling of 60 calls/minute
// and pauses every caller after a 429.
type Limiter struct {
	mu       sync.Mutex
	limit    int
	tokens   float64
	capacity float64
	rate     float64 // tokens per second
	last     time.Time
	cooldown time.Time
	calls    []time.Time
	inFlight int
	total    uint64
	errors   uint64
	lastCall time.Time
}

// NewLimiter creates a limiter for limit calls per minute with a small burst.
func NewLimiter(limit int) *Limiter {
	if limit < 1 {
		limit = 1
	}
	if limit > 60 {
		limit = 60
	}
	// Keep the burst inside the hard 60/minute ceiling: a stored burst plus
	// one minute of refills must never exceed Finnhub's documented limit.
	maxBurst := 60 - limit
	if maxBurst < 0 {
		maxBurst = 0
	}
	burst := 4
	if limit < burst {
		burst = limit
	}
	if burst > maxBurst {
		burst = maxBurst
	}
	return &Limiter{
		limit:    limit,
		tokens:   float64(burst),
		capacity: float64(burst),
		rate:     float64(limit) / 60.0,
		last:     time.Now(),
	}
}

// Acquire waits for a token. The returned function must be called exactly
// once when the request finishes.
func (l *Limiter) Acquire(ctx context.Context) (func(), error) {
	for {
		now := time.Now()
		l.mu.Lock()
		if now.Before(l.cooldown) {
			wait := time.Until(l.cooldown)
			l.mu.Unlock()
			if err := sleepContext(ctx, wait); err != nil {
				return nil, err
			}
			continue
		}
		l.refill(now)
		if l.tokens >= 1 {
			l.tokens--
			l.calls = append(l.calls, now)
			l.lastCall = now
			l.total++
			l.inFlight++
			l.mu.Unlock()
			var once sync.Once
			return func() {
				once.Do(func() {
					l.mu.Lock()
					l.inFlight--
					l.mu.Unlock()
				})
			}, nil
		}
		wait := time.Duration((1 - l.tokens) / l.rate * float64(time.Second))
		if wait < 20*time.Millisecond {
			wait = 20 * time.Millisecond
		}
		l.mu.Unlock()
		if err := sleepContext(ctx, wait); err != nil {
			return nil, err
		}
	}
}

// Penalize applies a global cooldown after a 429 response. The token bucket
// is emptied so retries do not immediately hammer the API.
func (l *Limiter) Penalize(d time.Duration) {
	if d <= 0 {
		d = 10 * time.Second
	}
	if d > 2*time.Minute {
		d = 2 * time.Minute
	}
	now := time.Now()
	l.mu.Lock()
	until := now.Add(d)
	if until.After(l.cooldown) {
		l.cooldown = until
	}
	l.tokens = 0
	l.last = now
	l.mu.Unlock()
}

// RecordError increments the error counter.
func (l *Limiter) RecordError() {
	l.mu.Lock()
	l.errors++
	l.mu.Unlock()
}

// Stats returns current usage. Used is a rolling 60-second count.
func (l *Limiter) Stats() RateStats {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := now.Add(-time.Minute)
	trimmed := l.calls[:0]
	for _, at := range l.calls {
		if at.After(cutoff) {
			trimmed = append(trimmed, at)
		}
	}
	l.calls = trimmed
	used := len(l.calls)
	cooldown := time.Duration(0)
	if now.Before(l.cooldown) {
		cooldown = time.Until(l.cooldown)
	}
	return RateStats{
		Limit:       l.limit,
		Used:        used,
		Remaining:   maxInt(0, l.limit-used),
		InFlight:    l.inFlight,
		Total:       l.total,
		Errors:      l.errors,
		Cooldown:    cooldown,
		LastCall:    l.lastCall,
		Burst:       int(l.capacity),
		RefillDelay: time.Duration(float64(time.Second) / l.rate),
	}
}

func (l *Limiter) refill(now time.Time) {
	if l.tokens >= l.capacity {
		l.last = now
		return
	}
	elapsed := now.Sub(l.last).Seconds()
	if elapsed <= 0 {
		return
	}
	l.tokens += elapsed * l.rate
	if l.tokens > l.capacity {
		l.tokens = l.capacity
	}
	l.last = now
}

func sleepContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
