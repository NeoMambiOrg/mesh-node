//go:build darwin

// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2024-2026 Neo Mambi, LLC

package ble

import "tinygo.org/x/bluetooth"

// zeroDevice reports whether Connect returned an empty Device. On darwin a
// valid Device always carries the address passed to Connect, so a zero UUID
// means the peer disconnected mid-connect.
func zeroDevice(d bluetooth.Device) bool {
	return d.Address.UUID == (bluetooth.UUID{})
}
