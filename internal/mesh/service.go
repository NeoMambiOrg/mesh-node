// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2024-2026 Neo Mambi, LLC

// Package mesh orchestrates the relay: protocol, dedup, ble and stats in a
// single Run loop. It keeps no state of its own apart from the dedup set.
package mesh

import (
	"context"
	"log/slog"
	"time"

	"github.com/NeoMambiOrg/mesh-node/internal/ble"
	"github.com/NeoMambiOrg/mesh-node/internal/dedup"
	"github.com/NeoMambiOrg/mesh-node/internal/protocol"
	"github.com/NeoMambiOrg/mesh-node/internal/stats"
)

type Service struct {
	log       *slog.Logger
	transport ble.Transport
	dedup     *dedup.Dedup
	stats     *stats.Stats

	pastTolMs   int64
	futureTolMs int64
}

func New(
	log *slog.Logger,
	transport ble.Transport,
	dedup *dedup.Dedup,
	stats *stats.Stats,
) *Service {
	return &Service{
		log:         log,
		transport:   transport,
		dedup:       dedup,
		stats:       stats,
		pastTolMs:   protocol.TimestampPastToleranceMs,
		futureTolMs: protocol.TimestampFutureToleranceMs,
	}
}

// Run consumes `transport.Incoming` and applies the relay policy. It returns
// when ctx is done or Incoming closes (for example after transport.Stop).
func (s *Service) Run(ctx context.Context) {
	s.log.Info("mesh: service starting")
	for {
		select {
		case <-ctx.Done():
			s.log.Info("mesh: context cancelled, exiting")
			return
		case frame, ok := <-s.transport.Incoming():
			if !ok {
				s.log.Info("mesh: incoming closed, exiting")
				return
			}
			s.handle(frame)
		}
	}
}

func (s *Service) handle(frame ble.Frame) {
	s.stats.PacketsRxTotal.Add(1)
	s.stats.BytesRxTotal.Add(uint64(len(frame.Bytes)))

	pkt, err := protocol.Decode(frame.Bytes)
	if err != nil {
		s.stats.PacketsMalformed.Add(1)
		s.log.Debug("mesh: decode failed", "link", frame.LinkID, "err", err, "size", len(frame.Bytes))
		return
	}

	if !s.timestampOK(pkt.TimestampMs) {
		s.stats.PacketsOutOfWindow.Add(1)
		s.log.Debug("mesh: timestamp out of window", "sender", hex8(pkt.SenderID), "ts", pkt.TimestampMs)
		return
	}

	pid := protocol.ComputePacketID(pkt)
	if s.dedup.Seen(pid) {
		s.stats.PacketsDupDrop.Add(1)
		s.log.Debug("mesh: duplicate dropped", "id", hex16(pid), "link", frame.LinkID)
		return
	}
	s.stats.DedupSize.Store(int64(s.dedup.Size()))

	// With TTL 0 the packet is meant for final consumption and nobody should
	// relay it. A relay node consumes nothing (it neither decrypts nor
	// displays), so it only counts it.
	if pkt.TTL == 0 {
		s.stats.PacketsTTLExpired.Add(1)
		s.log.Debug("mesh: ttl=0, not relaying", "type", pkt.Type, "sender", hex8(pkt.SenderID))
		return
	}

	relayed := pkt.DecrementTTL()
	out, err := protocol.Encode(relayed)
	if err != nil {
		s.log.Warn("mesh: re-encode failed", "err", err)
		return
	}
	s.transport.Broadcast(out, frame.LinkID)
	s.stats.PacketsRelayTotal.Add(1)
	s.stats.BytesRelayTotal.Add(uint64(len(out)))

	s.log.Debug("mesh: relayed",
		"type", pkt.Type,
		"sender", hex8(pkt.SenderID),
		"ttl_in", pkt.TTL,
		"ttl_out", relayed.TTL,
		"size", len(out),
		"from_link", frame.LinkID,
		"id", hex16(pid),
	)
}

func (s *Service) timestampOK(tsMs int64) bool {
	nowMs := time.Now().UnixMilli()
	drift := tsMs - nowMs
	if drift > s.futureTolMs || -drift > s.pastTolMs {
		return false
	}
	return true
}

// hex8 formats a PeerID for logs.
func hex8(p protocol.PeerID) string {
	const hex = "0123456789abcdef"
	out := make([]byte, 16)
	for i, b := range p {
		out[i*2] = hex[b>>4]
		out[i*2+1] = hex[b&0x0f]
	}
	return string(out)
}

func hex16(p protocol.PacketID) string {
	const hex = "0123456789abcdef"
	out := make([]byte, 32)
	for i, b := range p {
		out[i*2] = hex[b>>4]
		out[i*2+1] = hex[b&0x0f]
	}
	return string(out)
}
