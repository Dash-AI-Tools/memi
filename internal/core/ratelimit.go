package core

import (
	"crypto/sha256"
	"encoding/hex"
	"sync"
	"time"
)

// Limiter is an in-memory sliding-window failure counter, used to throttle
// login attempts (10 failures per 15 minutes per key). State is per process.
type Limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	hits   map[string][]time.Time
	now    func() time.Time
}

// NewLimiter blocks a key once it has max failures within window.
func NewLimiter(max int, window time.Duration) *Limiter {
	return &Limiter{max: max, window: window, hits: map[string][]time.Time{}, now: time.Now}
}

// NewLoginLimiter returns the standard login throttle: 10 failures / 15 minutes.
func NewLoginLimiter() *Limiter { return NewLimiter(10, 15*time.Minute) }

// shortKey bounds the memory a key can pin: callers pass client-controlled
// strings (emails, forwarded addresses), so long ones are replaced by a hash.
func shortKey(key string) string {
	if len(key) <= 128 {
		return key
	}
	sum := sha256.Sum256([]byte(key))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// prune drops expired timestamps for key; caller holds mu.
func (l *Limiter) prune(key string) []time.Time {
	cutoff := l.now().Add(-l.window)
	ts := l.hits[key]
	i := 0
	for i < len(ts) && !ts[i].After(cutoff) {
		i++
	}
	ts = ts[i:]
	if len(ts) == 0 {
		delete(l.hits, key)
		return nil
	}
	l.hits[key] = ts
	return ts
}

// Blocked reports whether key has reached the failure limit.
func (l *Limiter) Blocked(key string) bool {
	key = shortKey(key)
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.prune(key)) >= l.max
}

// Fail records a failure for key.
func (l *Limiter) Fail(key string) {
	key = shortKey(key)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.hits[key] = append(l.prune(key), l.now())
	if len(l.hits) > 10000 { // bound memory under attack: sweep stale keys
		for k := range l.hits {
			l.prune(k)
		}
	}
}

// Reset clears key (call after a successful login).
func (l *Limiter) Reset(key string) {
	key = shortKey(key)
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, key)
}
