package auth

import (
	"sync"
	"time"
)

type LoginRateLimiter struct {
	mu          sync.Mutex
	attempts    map[string][]time.Time
	maxFailures int
	window      time.Duration
}

func NewLoginRateLimiter(maxFailures int, window time.Duration) *LoginRateLimiter {
	return &LoginRateLimiter{
		attempts:    make(map[string][]time.Time),
		maxFailures: maxFailures,
		window:      window,
	}
}

func (l *LoginRateLimiter) IsLimited(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-l.window)
	list := l.attempts[key]
	pruned := list[:0]
	for _, ts := range list {
		if ts.After(cutoff) {
			pruned = append(pruned, ts)
		}
	}
	if len(pruned) == 0 {
		delete(l.attempts, key)
		return false
	}
	l.attempts[key] = pruned
	return len(pruned) >= l.maxFailures
}

func (l *LoginRateLimiter) RecordFailure(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-l.window)
	list := l.attempts[key]
	pruned := make([]time.Time, 0, len(list)+1)
	for _, ts := range list {
		if ts.After(cutoff) {
			pruned = append(pruned, ts)
		}
	}
	pruned = append(pruned, now)
	l.attempts[key] = pruned
}

func (l *LoginRateLimiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.attempts, key)
}
