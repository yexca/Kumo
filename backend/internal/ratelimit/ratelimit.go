package ratelimit

import (
	"sync"
	"time"
)

type Limiter struct {
	mu        sync.Mutex
	entries   map[string][]time.Time
	lastSweep time.Time
}

func New() *Limiter {
	return &Limiter{entries: map[string][]time.Time{}}
}

func (l *Limiter) Allow(key string, limit int, window time.Duration) bool {
	if key == "" || limit <= 0 || window <= 0 {
		return true
	}
	now := time.Now()
	cutoff := now.Add(-window)

	l.mu.Lock()
	defer l.mu.Unlock()

	if l.lastSweep.IsZero() || now.Sub(l.lastSweep) > window {
		for entryKey, hits := range l.entries {
			l.entries[entryKey] = trimBefore(hits, cutoff)
			if len(l.entries[entryKey]) == 0 {
				delete(l.entries, entryKey)
			}
		}
		l.lastSweep = now
	}

	hits := trimBefore(l.entries[key], cutoff)
	if len(hits) >= limit {
		l.entries[key] = hits
		return false
	}
	hits = append(hits, now)
	l.entries[key] = hits
	return true
}

func trimBefore(items []time.Time, cutoff time.Time) []time.Time {
	index := 0
	for index < len(items) && items[index].Before(cutoff) {
		index++
	}
	if index == 0 {
		return items
	}
	return append([]time.Time(nil), items[index:]...)
}
