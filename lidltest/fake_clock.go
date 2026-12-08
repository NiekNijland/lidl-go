package lidltest

import (
	"context"
	"fmt"
	"sync"
	"time"
)

const defaultNowUnix = 1_800_000_000

// DefaultNow is where NewFakeClock starts (2027-01-15 08:00:00 UTC).
var DefaultNow = time.Unix(defaultNowUnix, 0).UTC() //nolint:gochecknoglobals // fixed test instant

// FakeClock is a lidl.Clock that records the requested sleeps instead of sleeping and advances its
// time by them, so retry and spacing tests never wait. It is safe for concurrent use.
type FakeClock struct {
	mu     sync.Mutex
	now    time.Time
	sleeps []time.Duration
}

// NewFakeClock creates a clock that starts at DefaultNow.
func NewFakeClock() *FakeClock {
	return NewFakeClockAt(DefaultNow)
}

// NewFakeClockAt creates a clock that starts at the given time.
func NewFakeClockAt(now time.Time) *FakeClock {
	return &FakeClock{now: now}
}

// SetNow sets the current time.
func (c *FakeClock) SetNow(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.now = now
}

// Advance moves the time forward without recording a sleep, for example the duration of a slow request.
func (c *FakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.now = c.now.Add(d)
}

// Sleeps returns the requested sleeps in order.
func (c *FakeClock) Sleeps() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()

	return append([]time.Duration(nil), c.sleeps...)
}

// Sleep records d and advances the time by it. It returns the context error when ctx is done.
func (c *FakeClock) Sleep(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("fake sleep: %w", err)
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	c.sleeps = append(c.sleeps, d)
	c.now = c.now.Add(d)

	return nil
}

// Now returns the current fake time.
func (c *FakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.now
}
