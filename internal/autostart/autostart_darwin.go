//go:build darwin

// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2024-2026 Neo Mambi, LLC

package autostart

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	launchAgentLabel = "com.neomambi.meshnode"
)

type macController struct{}

// New returns the macOS Controller.
func New() Controller { return macController{} }

func (macController) Describe() string { return "LaunchAgent (macOS)" }

func (macController) plistPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", launchAgentLabel+".plist"), nil
}

func (c macController) IsEnabled() (bool, error) {
	p, err := c.plistPath()
	if err != nil {
		return false, err
	}
	_, err = os.Stat(p)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (c macController) Enable(binaryPath string) error {
	p, err := c.plistPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	abs, err := filepath.Abs(binaryPath)
	if err != nil {
		return err
	}
	content := fmt.Sprintf(plistTemplate, launchAgentLabel, abs)
	return os.WriteFile(p, []byte(content), 0o644)
}

func (c macController) Disable() error {
	p, err := c.plistPath()
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

const plistTemplate = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>     <string>%s</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
  </array>
  <key>RunAtLoad</key> <true/>
  <key>KeepAlive</key> <true/>
  <key>StandardOutPath</key><string>/tmp/neomambi-meshnode.out.log</string>
  <key>StandardErrorPath</key><string>/tmp/neomambi-meshnode.err.log</string>
</dict>
</plist>
`
