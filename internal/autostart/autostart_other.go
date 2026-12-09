//go:build !darwin

// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2024-2026 Neo Mambi, LLC

package autostart

import "errors"

// New returns a stub Controller outside macOS. Linux (systemd user units) and
// Windows (registry Run key) are planned for v0.2; the node still runs, the
// tray just cannot toggle start at login.
func New() Controller { return stubController{} }

type stubController struct{}

func (stubController) Describe() string { return "autostart (no soportado en este SO)" }
func (stubController) IsEnabled() (bool, error) {
	return false, nil
}
func (stubController) Enable(string) error {
	return errors.New("autostart no implementado para este SO en v0.1")
}
func (stubController) Disable() error { return nil }
