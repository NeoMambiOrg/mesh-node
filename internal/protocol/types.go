// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2024-2026 Neo Mambi, LLC

// Package protocol implements the BitchatPacket wire format used by Neo Mambí
// Mesh Chat. It is meant to be byte-for-byte identical to the reference Kotlin
// implementation (BinaryProtocol in freedom-mesh).
//
// The package is pure: it depends only on the standard library and keeps no
// state.
package protocol

// Protocol versions in use.
const (
	ProtocolVersionV1      byte = 0x01 // legacy: decoded, never produced
	ProtocolVersionV2      byte = 0x02 // current
	ProtocolVersionCurrent      = ProtocolVersionV2
)

// Header and field sizes.
const (
	HeaderLenV1 = 13 // version+type+ttl+timestamp+flags+payloadLen(uint16)
	HeaderLenV2 = 15 // version+type+ttl+timestamp+flags+payloadLen(uint32)

	PeerIDSize    = 8  // a BLE peer_id is 8 bytes (ephemeral, rotates per session)
	PacketIDSize  = 16 // packet_id is SHA-256[0:16] over type||sender||ts||payload
	SignatureSize = 64 // Ed25519
)

// DefaultTTL is the TTL of a new BitchatPacket. Every relay decrements it by one.
const DefaultTTL byte = 7

// Smallest payload the codec considers compressing with zlib.
const PayloadCompressionMin = 256

// Receiver tolerance to clock drift, in milliseconds. Packets whose
// timestamp falls outside [now - past, now + future] are dropped.
const (
	TimestampPastToleranceMs   int64 = 120_000
	TimestampFutureToleranceMs int64 = 30_000
)

// Flags (8-bit mask). Only the four low bits are defined today.
const (
	FlagHasRecipient byte = 0x01
	FlagHasSignature byte = 0x02
	FlagIsCompressed byte = 0x04
	FlagHasRoute     byte = 0x08
)

// MessageType says what the payload carries. The values are canonical and
// must NOT change: they travel on the wire.
type MessageType byte

const (
	MsgAnnounce       MessageType = 0x01
	MsgMessage        MessageType = 0x02
	MsgLeave          MessageType = 0x03
	MsgNoiseHandshake MessageType = 0x10
	MsgNoiseEncrypted MessageType = 0x11
	MsgFragment       MessageType = 0x20
	MsgRequestSync    MessageType = 0x21
	MsgFileTransfer   MessageType = 0x22
)

// String returns the readable name of the type, for logs and the dashboard.
func (m MessageType) String() string {
	switch m {
	case MsgAnnounce:
		return "ANNOUNCE"
	case MsgMessage:
		return "MESSAGE"
	case MsgLeave:
		return "LEAVE"
	case MsgNoiseHandshake:
		return "NOISE_HANDSHAKE"
	case MsgNoiseEncrypted:
		return "NOISE_ENCRYPTED"
	case MsgFragment:
		return "FRAGMENT"
	case MsgRequestSync:
		return "REQUEST_SYNC"
	case MsgFileTransfer:
		return "FILE_TRANSFER"
	default:
		return "UNKNOWN(0x" + hexByte(byte(m)) + ")"
	}
}

// IsKnown reports whether the type is defined by the protocol. Unknown types
// are still relayed (not dropped) for forward compatibility with future
// clients; they are only logged.
func (m MessageType) IsKnown() bool {
	switch m {
	case MsgAnnounce, MsgMessage, MsgLeave,
		MsgNoiseHandshake, MsgNoiseEncrypted,
		MsgFragment, MsgRequestSync, MsgFileTransfer:
		return true
	}
	return false
}

// PeerID is opaque: 8 bytes identifying a peer in its current BLE session.
type PeerID [PeerIDSize]byte

// PacketID is opaque: 16 bytes, a deterministic hash of the content.
type PacketID [PacketIDSize]byte

// hexByte avoids importing fmt only for an error String().
func hexByte(b byte) string {
	const hex = "0123456789abcdef"
	return string([]byte{hex[b>>4], hex[b&0x0f]})
}
