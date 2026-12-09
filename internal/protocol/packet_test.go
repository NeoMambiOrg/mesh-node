// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2024-2026 Neo Mambi, LLC

package protocol

import (
	"bytes"
	"testing"
)

func TestRoundTrip_MinimalBroadcast(t *testing.T) {
	pkt := Packet{
		Type:        MsgAnnounce,
		TTL:         DefaultTTL,
		TimestampMs: 1_700_000_000_000,
		SenderID:    PeerID{1, 2, 3, 4, 5, 6, 7, 8},
		Payload:     []byte("hello mesh"),
	}
	wire, err := Encode(pkt)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	got, err := Decode(wire)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Type != pkt.Type {
		t.Errorf("type: got %v want %v", got.Type, pkt.Type)
	}
	if got.TTL != pkt.TTL {
		t.Errorf("ttl: got %d want %d", got.TTL, pkt.TTL)
	}
	if got.TimestampMs != pkt.TimestampMs {
		t.Errorf("ts: got %d want %d", got.TimestampMs, pkt.TimestampMs)
	}
	if got.SenderID != pkt.SenderID {
		t.Errorf("sender mismatch")
	}
	if !bytes.Equal(got.Payload, pkt.Payload) {
		t.Errorf("payload: got %x want %x", got.Payload, pkt.Payload)
	}
	if got.RecipientID != nil {
		t.Errorf("recipient should be nil for broadcast")
	}
}

func TestRoundTrip_PrivateWithLargePayloadCompresses(t *testing.T) {
	rid := PeerID{9, 8, 7, 6, 5, 4, 3, 2}
	bigPayload := bytes.Repeat([]byte("AAAA"), 300) // 1200 bytes, comprime mucho
	pkt := Packet{
		Type:        MsgNoiseEncrypted,
		TTL:         5,
		TimestampMs: 1_700_000_000_000,
		SenderID:    PeerID{1, 2, 3, 4, 5, 6, 7, 8},
		RecipientID: &rid,
		Payload:     bigPayload,
	}
	wire, err := Encode(pkt)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if len(wire) >= len(bigPayload) {
		t.Errorf("expected zlib to shrink wire; got %d bytes, raw payload was %d",
			len(wire), len(bigPayload))
	}
	got, err := Decode(wire)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !bytes.Equal(got.Payload, bigPayload) {
		t.Errorf("payload not preserved across zlib round-trip")
	}
	if got.RecipientID == nil || *got.RecipientID != rid {
		t.Errorf("recipient mismatch")
	}
	if got.Flags&FlagIsCompressed != 0 {
		t.Errorf("decode should clear IS_COMPRESSED flag in result")
	}
}

func TestPacketID_StableAcrossTTL(t *testing.T) {
	pkt := Packet{
		Type:        MsgNoiseEncrypted,
		TTL:         7,
		TimestampMs: 1_700_000_000_000,
		SenderID:    PeerID{1, 2, 3, 4, 5, 6, 7, 8},
		Payload:     []byte("opaque"),
	}
	id1 := ComputePacketID(pkt)
	pkt2 := pkt.DecrementTTL()
	id2 := ComputePacketID(pkt2)
	if id1 != id2 {
		t.Errorf("PacketID changed across TTL decrement; should be stable")
	}
}

func TestDecode_RejectsTruncated(t *testing.T) {
	if _, err := Decode([]byte{0x02, 0x01}); err == nil {
		t.Errorf("expected error on truncated header")
	}
}

func TestDecode_RejectsUnknownVersion(t *testing.T) {
	bad := make([]byte, HeaderLenV2)
	bad[0] = 0x99
	if _, err := Decode(bad); err != ErrUnsupportedVer {
		t.Errorf("got %v want ErrUnsupportedVer", err)
	}
}

func TestDecode_AcceptsV1Header(t *testing.T) {
	pkt := Packet{
		Version:     ProtocolVersionV1,
		Type:        MsgMessage,
		TTL:         3,
		TimestampMs: 1_700_000_000_000,
		SenderID:    PeerID{1, 2, 3, 4, 5, 6, 7, 8},
		Payload:     []byte("v1 packet"),
	}
	wire, err := Encode(pkt)
	if err != nil {
		t.Fatalf("encode v1: %v", err)
	}
	got, err := Decode(wire)
	if err != nil {
		t.Fatalf("decode v1: %v", err)
	}
	if got.Version != ProtocolVersionV1 {
		t.Errorf("version: got %d want v1", got.Version)
	}
}
