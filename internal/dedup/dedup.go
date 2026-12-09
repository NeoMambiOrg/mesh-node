// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2024-2026 Neo Mambi, LLC

// Package dedup keeps the set of recently seen packet ids to reject duplicates
// arriving over several paths. It is the first line of defence against
// broadcast storms in a mesh.
package dedup

import (
	"sync"
	"time"
)

// Dedup is safe for concurrent use.
type Dedup struct {
	mu      sync.Mutex
	entries map[[16]byte]int64 // value = expiry, unix millis
	ttl     time.Duration
	cap     int
	now     func() time.Time
}

// New creates a deduplicator with a TTL and a maximum number of entries. When
// the cap is reached, the oldest entries are evicted.
//
// Sensible defaults: ttl=90s, cap=5000.
func New(ttl time.Duration, cap int) *Dedup {
	if cap <= 0 {
		cap = 5000
	}
	return &Dedup{
		entries: make(map[[16]byte]int64),
		ttl:     ttl,
		cap:     cap,
		now:     time.Now,
	}
}

// Seen returns true if the id was already known (a duplicate: drop it) and
// false the first time (it is recorded and should be processed).
func (d *Dedup) Seen(id [16]byte) bool {
	d.mu.Lock()
	defer d.mu.Unlock()

	nowMs := d.now().UnixMilli()
	expiry, present := d.entries[id]
	if present && expiry > nowMs {
		return true
	}
	// new or expired: record it
	d.entries[id] = nowMs + d.ttl.Milliseconds()
	if len(d.entries) > d.cap {
		d.evictStale(nowMs)
	}
	return false
}

// Size returns the current number of entries, for metrics.
func (d *Dedup) Size() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.entries)
}

// Janitor runs in its own goroutine and periodically removes expired entries.
// Call it as `go d.Janitor(stop, 30*time.Second)`.
func (d *Dedup) Janitor(stop <-chan struct{}, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			d.mu.Lock()
			d.evictStale(d.now().UnixMilli())
			d.mu.Unlock()
		}
	}
}

// evictStale removes expired entries. The caller holds the lock.
func (d *Dedup) evictStale(nowMs int64) {
	for id, exp := range d.entries {
		if exp <= nowMs {
			delete(d.entries, id)
		}
	}
}
