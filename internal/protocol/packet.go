// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2024-2026 Neo Mambi, LLC

package protocol

import (
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
)

// Packet is a decoded BitchatPacket. It is logically immutable: to relay it
// with TTL-1, make a copy.
type Packet struct {
	Version     byte
	Type        MessageType
	TTL         byte
	TimestampMs int64

	// Raw flags. HasRecipient/HasSignature/etc. check the bits. Encode
	// recomputes the flags from the optional fields present, so callers do
	// not need to maintain them.
	Flags byte

	SenderID    PeerID
	RecipientID *PeerID  // nil without HAS_RECIPIENT
	Route       []PeerID // empty without HAS_ROUTE
	Payload     []byte   // always decompressed (after zlib when IS_COMPRESSED was set)
	Signature   []byte   // nil without HAS_SIGNATURE; SignatureSize bytes when present
}

// Decoding errors.
var (
	ErrShortBuffer      = errors.New("protocol: buffer too short")
	ErrUnsupportedVer   = errors.New("protocol: unsupported version")
	ErrPayloadTooLarge  = errors.New("protocol: payload too large for v1 header")
	ErrInvalidSignature = errors.New("protocol: signature wrong size")
	ErrTruncated        = errors.New("protocol: truncated body")
	ErrRouteOnV1        = errors.New("protocol: HAS_ROUTE flag is v2-only")
)

// HasRecipient reports whether the packet has a direct RecipientID.
func (p Packet) HasRecipient() bool { return p.RecipientID != nil }

// HasSignature reports whether 64 bytes of Ed25519 follow the payload.
func (p Packet) HasSignature() bool { return len(p.Signature) == SignatureSize }

// HasRoute reports whether the packet carries an explicit route.
func (p Packet) HasRoute() bool { return len(p.Route) > 0 }

// IsBroadcast reports whether the packet has no explicit recipient.
func (p Packet) IsBroadcast() bool { return !p.HasRecipient() }

// DecrementTTL returns a copy with TTL = max(TTL-1, 0).
func (p Packet) DecrementTTL() Packet {
	if p.TTL == 0 {
		return p
	}
	p.TTL--
	return p
}

// ComputePacketID computes the opaque deduplication id:
//
//	packet_id = SHA-256(type || sender || ts(8 BE) || payload)[:16]
//
// IMPORTANT: the hashed payload is the DECOMPRESSED one (Packet.Payload is
// already decompressed after Decode), so relays with different compression
// choices deduplicate the same way.
func ComputePacketID(p Packet) PacketID {
	var tsBuf [8]byte
	binary.BigEndian.PutUint64(tsBuf[:], uint64(p.TimestampMs))

	h := sha256.New()
	h.Write([]byte{byte(p.Type)})
	h.Write(p.SenderID[:])
	h.Write(tsBuf[:])
	h.Write(p.Payload)
	sum := h.Sum(nil)

	var id PacketID
	copy(id[:], sum[:PacketIDSize])
	return id
}

// Encode serialises a Packet to the wire format. It applies zlib when the
// payload is above the threshold and compression saves bytes (bit-compatible
// with the reference Kotlin implementation).
func Encode(p Packet) ([]byte, error) {
	rawPayload := p.Payload
	didCompress := false
	if len(rawPayload) >= PayloadCompressionMin {
		if compressed := tryCompress(rawPayload); len(compressed) < len(rawPayload) {
			rawPayload = compressed
			didCompress = true
		}
	}

	flags := p.Flags
	if didCompress {
		flags |= FlagIsCompressed
	} else {
		flags &^= FlagIsCompressed
	}
	if p.RecipientID != nil {
		flags |= FlagHasRecipient
	}
	if len(p.Route) > 0 {
		flags |= FlagHasRoute
	}
	if p.Signature != nil {
		flags |= FlagHasSignature
	}

	version := p.Version
	if version == 0 {
		version = ProtocolVersionCurrent
	}
	isV2 := version == ProtocolVersionV2

	if !isV2 && len(rawPayload) > 0xFFFF {
		return nil, ErrPayloadTooLarge
	}
	if p.Signature != nil && len(p.Signature) != SignatureSize {
		return nil, ErrInvalidSignature
	}

	buf := bytes.NewBuffer(make([]byte, 0, 64+len(rawPayload)))
	buf.WriteByte(version)
	buf.WriteByte(byte(p.Type))
	buf.WriteByte(p.TTL)
	_ = binary.Write(buf, binary.BigEndian, uint64(p.TimestampMs))
	buf.WriteByte(flags)
	if isV2 {
		_ = binary.Write(buf, binary.BigEndian, uint32(len(rawPayload)))
	} else {
		_ = binary.Write(buf, binary.BigEndian, uint16(len(rawPayload)))
	}

	buf.Write(p.SenderID[:])
	if flags&FlagHasRecipient != 0 {
		if p.RecipientID == nil {
			return nil, errors.New("protocol: HAS_RECIPIENT set but RecipientID nil")
		}
		buf.Write(p.RecipientID[:])
	}
	if flags&FlagHasRoute != 0 {
		if !isV2 {
			return nil, ErrRouteOnV1
		}
		if len(p.Route) > 255 {
			return nil, errors.New("protocol: route too long")
		}
		buf.WriteByte(byte(len(p.Route)))
		for _, hop := range p.Route {
			buf.Write(hop[:])
		}
	}
	buf.Write(rawPayload)
	if flags&FlagHasSignature != 0 {
		buf.Write(p.Signature)
	}
	return buf.Bytes(), nil
}

// Decode parses bytes into a Packet. It accepts v1 and v2, decompresses the
// payload when IS_COMPRESSED is set and clears that flag in the result (the
// returned Packet holds the plain payload).
func Decode(b []byte) (Packet, error) {
	var p Packet
	if len(b) < HeaderLenV1 {
		return p, ErrShortBuffer
	}
	r := &reader{buf: b}

	version, _ := r.readByte()
	typeByte, _ := r.readByte()
	ttl, _ := r.readByte()
	tsRaw, err := r.readUint64()
	if err != nil {
		return p, err
	}
	flags, _ := r.readByte()

	var payloadLen uint32
	switch version {
	case ProtocolVersionV1:
		v, err := r.readUint16()
		if err != nil {
			return p, err
		}
		payloadLen = uint32(v)
	case ProtocolVersionV2:
		v, err := r.readUint32()
		if err != nil {
			return p, err
		}
		payloadLen = v
	default:
		return p, ErrUnsupportedVer
	}

	if r.remaining() < PeerIDSize {
		return p, ErrTruncated
	}
	var sender PeerID
	copy(sender[:], r.readN(PeerIDSize))

	var recipient *PeerID
	if flags&FlagHasRecipient != 0 {
		if r.remaining() < PeerIDSize {
			return p, ErrTruncated
		}
		var rid PeerID
		copy(rid[:], r.readN(PeerIDSize))
		recipient = &rid
	}

	var route []PeerID
	if flags&FlagHasRoute != 0 {
		if version != ProtocolVersionV2 {
			return p, ErrRouteOnV1
		}
		nByte, err := r.readByte()
		if err != nil {
			return p, ErrTruncated
		}
		n := int(nByte)
		if r.remaining() < n*PeerIDSize {
			return p, ErrTruncated
		}
		route = make([]PeerID, n)
		for i := 0; i < n; i++ {
			copy(route[i][:], r.readN(PeerIDSize))
		}
	}

	if r.remaining() < int(payloadLen) {
		return p, ErrTruncated
	}
	rawPayload := r.readN(int(payloadLen))

	payload := rawPayload
	resultingFlags := flags
	if flags&FlagIsCompressed != 0 {
		decompressed, err := decompress(rawPayload)
		if err != nil {
			return p, err
		}
		payload = decompressed
		resultingFlags &^= FlagIsCompressed
	}

	var sig []byte
	if flags&FlagHasSignature != 0 {
		if r.remaining() < SignatureSize {
			return p, ErrTruncated
		}
		sig = make([]byte, SignatureSize)
		copy(sig, r.readN(SignatureSize))
	}

	return Packet{
		Version:     version,
		Type:        MessageType(typeByte),
		TTL:         ttl,
		TimestampMs: int64(tsRaw),
		Flags:       resultingFlags,
		SenderID:    sender,
		RecipientID: recipient,
		Route:       route,
		Payload:     payload,
		Signature:   sig,
	}, nil
}

// ---------- internal helpers ----------

type reader struct {
	buf []byte
	off int
}

func (r *reader) remaining() int { return len(r.buf) - r.off }

func (r *reader) readByte() (byte, error) {
	if r.remaining() < 1 {
		return 0, ErrTruncated
	}
	b := r.buf[r.off]
	r.off++
	return b, nil
}

func (r *reader) readN(n int) []byte {
	out := r.buf[r.off : r.off+n]
	r.off += n
	return out
}

func (r *reader) readUint16() (uint16, error) {
	if r.remaining() < 2 {
		return 0, ErrTruncated
	}
	v := binary.BigEndian.Uint16(r.buf[r.off:])
	r.off += 2
	return v, nil
}

func (r *reader) readUint32() (uint32, error) {
	if r.remaining() < 4 {
		return 0, ErrTruncated
	}
	v := binary.BigEndian.Uint32(r.buf[r.off:])
	r.off += 4
	return v, nil
}

func (r *reader) readUint64() (uint64, error) {
	if r.remaining() < 8 {
		return 0, ErrTruncated
	}
	v := binary.BigEndian.Uint64(r.buf[r.off:])
	r.off += 8
	return v, nil
}

func tryCompress(p []byte) []byte {
	var buf bytes.Buffer
	w := zlib.NewWriter(&buf)
	if _, err := w.Write(p); err != nil {
		return p
	}
	if err := w.Close(); err != nil {
		return p
	}
	return buf.Bytes()
}

func decompress(p []byte) ([]byte, error) {
	zr, err := zlib.NewReader(bytes.NewReader(p))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	out, err := io.ReadAll(zr)
	if err != nil {
		return nil, err
	}
	return out, nil
}
