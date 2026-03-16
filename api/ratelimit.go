package api

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/labstack/echo/v4"
)

// authTracker tracks failed authentication attempts per IP and temporarily
// blocks IPs that exceed a threshold within a rolling window.
type authTracker struct {
	mu        sync.Mutex
	failures  map[string][]time.Time
	blocked   map[string]time.Time
	threshold int
	window    time.Duration
	blockDur  time.Duration
}

func newAuthTracker(ctx context.Context, threshold int, window, blockDur time.Duration) *authTracker {
	t := &authTracker{
		failures:  make(map[string][]time.Time),
		blocked:   make(map[string]time.Time),
		threshold: threshold,
		window:    window,
		blockDur:  blockDur,
	}
	go t.cleanupLoop(ctx)
	return t
}

// cleanupLoop evicts expired entries from both maps every 5 minutes.
func (t *authTracker) cleanupLoop(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			t.mu.Lock()
			now := time.Now()
			for ip, until := range t.blocked {
				if now.After(until) {
					delete(t.blocked, ip)
				}
			}
			cutoff := now.Add(-t.window)
			for ip, times := range t.failures {
				recent := times[:0]
				for _, ts := range times {
					if ts.After(cutoff) {
						recent = append(recent, ts)
					}
				}
				if len(recent) == 0 {
					delete(t.failures, ip)
				} else {
					t.failures[ip] = recent
				}
			}
			t.mu.Unlock()
		}
	}
}

// recordFailure records a failed auth attempt and returns true if the IP is now blocked.
func (t *authTracker) recordFailure(ip string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-t.window)

	// Prune old failures.
	recent := t.failures[ip][:0]
	for _, ts := range t.failures[ip] {
		if ts.After(cutoff) {
			recent = append(recent, ts)
		}
	}
	recent = append(recent, now)
	t.failures[ip] = recent

	if len(recent) >= t.threshold {
		t.blocked[ip] = now.Add(t.blockDur)
		delete(t.failures, ip)
		slog.Warn("IP blocked after repeated auth failures", "ip", ip, "failures", len(recent))
		return true
	}
	return false
}

// isBlocked returns true if the IP is currently blocked.
func (t *authTracker) isBlocked(ip string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	until, ok := t.blocked[ip]
	if !ok {
		return false
	}
	if time.Now().After(until) {
		delete(t.blocked, ip)
		return false
	}
	return true
}

// authBlockMiddleware returns 429 for IPs that are currently blocked.
func authBlockMiddleware(tracker *authTracker) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if tracker.isBlocked(c.RealIP()) {
				return c.JSON(http.StatusTooManyRequests, map[string]string{"error": "too many failed attempts, try again later"})
			}
			return next(c)
		}
	}
}
