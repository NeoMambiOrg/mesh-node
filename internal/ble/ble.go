// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2024-2026 Neo Mambi, LLC

// Package ble defines the Transport abstraction and the canonical BLE
// constants of the Neo Mambí mesh. The implementation uses
// tinygo.org/x/bluetooth (see tinygo_transport.go).
package ble

import "context"

// Service / characteristic / descriptor UUIDs. Identical to the mobile app's.
// Do NOT change them.
const (
	ServiceUUID = "6e400001-b5a3-f393-e0a9-e50e24dcca9e" // Nordic UART
	TxCharUUID  = "6e400002-b5a3-f393-e0a9-e50e24dcca9e" // server→client notify
	RxCharUUID  = "6e400003-b5a3-f393-e0a9-e50e24dcca9e" // client→server write
	CccdUUID    = "00002902-0000-1000-8000-00805f9b34fb" // standard CCCD
)

// Frame is what a Transport receives over the air: opaque bytes plus an opaque
// link identifying the origin. The relay uses LinkID to exclude the origin on
// broadcast, so a packet is never sent back to its immediate sender.
type Frame struct {
	LinkID string
	Bytes  []byte
}

// Transport is the replaceable piece. There is one implementation today
// (tinygo); the interface allows fakes in tests or other implementations (a
// different library, an in-memory transport).
type Transport interface {
	// Incoming delivers every Frame received over the air (central notify +
	// peripheral RX write). The channel closes when Stop completes.
	Incoming() <-chan Frame

	// Links lists the active LinkIDs. It is a snapshot that may change right
	// after.
	Links() []string

	// Broadcast sends `bytes` to every active link except `excludeLinkID`
	// (usually the origin of the relayed packet). Best effort: errors on one
	// link are logged and ignored and do not stop the fan-out.
	Broadcast(bytes []byte, excludeLinkID string)

	// Start begins scanning and advertising. It returns once the adapter is
	// ready and the roles are active, or an error if the adapter is
	// unavailable.
	Start(ctx context.Context) error

	// Stop shuts down cleanly: disconnects centrals, stops advertising and
	// closes Incoming. Idempotent.
	Stop()
}

// LinkID conventions of the tinygo implementation:
//
//	"c:<mac-or-uuid>"  — link as a central (we connected to the peer)
//	"p:<mac-or-uuid>"  — link as a peripheral (the peer connected to us)
//
// The relay does not interpret the prefix; it uses the whole string as the
// exclusion key.
const (
	LinkCentralPrefix    = "c:"
	LinkPeripheralPrefix = "p:"
)
