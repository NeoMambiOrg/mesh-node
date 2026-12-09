// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2024-2026 Neo Mambi, LLC

// Package autostart controls whether the node starts when the user logs in.
// Each platform uses its native mechanism:
//
//   - macOS:   a LaunchAgent at ~/Library/LaunchAgents/com.neomambi.meshnode.plist
//   - Linux:   a systemd user unit (planned)
//   - Windows: an HKCU Run registry key (planned)
//
// The public interface is the same everywhere; build tags pick the
// implementation.
package autostart

// Controller is the cross-platform abstraction.
type Controller interface {
	IsEnabled() (bool, error)
	Enable(binaryPath string) error
	Disable() error
	// Describe returns a readable label for the mechanism, e.g.
	// "LaunchAgent (macOS)", for the tray menu.
	Describe() string
}
