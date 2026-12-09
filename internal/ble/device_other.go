//go:build !darwin

// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2024-2026 Neo Mambi, LLC

package ble

import "tinygo.org/x/bluetooth"

// zeroDevice is only needed on darwin; elsewhere Connect reports the error.
func zeroDevice(bluetooth.Device) bool { return false }
