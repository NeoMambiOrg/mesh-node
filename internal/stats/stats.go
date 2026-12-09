// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2024-2026 Neo Mambi, LLC

// Package stats exposes atomic counters for the dashboard: monotonic totals
// since start, without time aggregation.
package stats

import (
	"sync/atomic"
	"time"
)

type Stats struct {
	StartedAt time.Time

	PacketsRxTotal     atomic.Uint64
	PacketsRelayTotal  atomic.Uint64
	PacketsDupDrop     atomic.Uint64
	PacketsMalformed   atomic.Uint64
	PacketsTTLExpired  atomic.Uint64
	PacketsOutOfWindow atomic.Uint64

	BytesRxTotal    atomic.Uint64
	BytesRelayTotal atomic.Uint64

	LinksCentral    atomic.Int64 // gauges
	LinksPeripheral atomic.Int64
	DedupSize       atomic.Int64
}

func New() *Stats { return &Stats{StartedAt: time.Now()} }

// Snapshot returns the current counters as a JSON-serialisable struct, served
// by the dashboard at /api/v1/stats.
type Snapshot struct {
	UptimeSeconds      int64  `json:"uptime_seconds"`
	PacketsRxTotal     uint64 `json:"packets_rx_total"`
	PacketsRelayTotal  uint64 `json:"packets_relay_total"`
	PacketsDupDrop     uint64 `json:"packets_dup_drop"`
	PacketsMalformed   uint64 `json:"packets_malformed"`
	PacketsTTLExpired  uint64 `json:"packets_ttl_expired"`
	PacketsOutOfWindow uint64 `json:"packets_out_of_window"`
	BytesRxTotal       uint64 `json:"bytes_rx_total"`
	BytesRelayTotal    uint64 `json:"bytes_relay_total"`
	LinksCentral       int64  `json:"links_central"`
	LinksPeripheral    int64  `json:"links_peripheral"`
	DedupSize          int64  `json:"dedup_size"`
}

func (s *Stats) Snapshot() Snapshot {
	return Snapshot{
		UptimeSeconds:      int64(time.Since(s.StartedAt).Seconds()),
		PacketsRxTotal:     s.PacketsRxTotal.Load(),
		PacketsRelayTotal:  s.PacketsRelayTotal.Load(),
		PacketsDupDrop:     s.PacketsDupDrop.Load(),
		PacketsMalformed:   s.PacketsMalformed.Load(),
		PacketsTTLExpired:  s.PacketsTTLExpired.Load(),
		PacketsOutOfWindow: s.PacketsOutOfWindow.Load(),
		BytesRxTotal:       s.BytesRxTotal.Load(),
		BytesRelayTotal:    s.BytesRelayTotal.Load(),
		LinksCentral:       s.LinksCentral.Load(),
		LinksPeripheral:    s.LinksPeripheral.Load(),
		DedupSize:          s.DedupSize.Load(),
	}
}
