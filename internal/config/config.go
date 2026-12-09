// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2024-2026 Neo Mambi, LLC

// Package config loads the node's environment variables into an immutable
// struct, with sensible production defaults.
package config

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"strconv"
	"time"
)

type Config struct {
	LogLevel         string
	DashboardAddr    string // "" disables the dashboard
	DedupTTL         time.Duration
	DedupCap         int
	MaxPeers         int // simultaneous connections as a central
	ReconnectBackoff time.Duration
	ScanInterval     time.Duration
	NodeIDHex        string // 16 hex characters, random when unset
}

func Load() Config {
	c := Config{
		LogLevel:         envStr("RELAY_NODE_LOG_LEVEL", "info"),
		DashboardAddr:    envStr("RELAY_NODE_DASHBOARD_ADDR", "127.0.0.1:8088"),
		DedupTTL:         envDuration("RELAY_NODE_DEDUP_TTL", 90*time.Second),
		DedupCap:         envInt("RELAY_NODE_DEDUP_CAP", 5000),
		MaxPeers:         envInt("RELAY_NODE_MAX_PEERS", 8),
		ReconnectBackoff: envDuration("RELAY_NODE_RECONNECT_BACKOFF", 2*time.Second),
		ScanInterval:     envDuration("RELAY_NODE_SCAN_INTERVAL", 30*time.Second),
		NodeIDHex:        envStr("RELAY_NODE_NODE_ID", ""),
	}
	if c.NodeIDHex == "" {
		c.NodeIDHex = randomNodeID()
	}
	return c
}

func envStr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func envDuration(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}

func randomNodeID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		// Deterministic beats a panic; operators can set RELAY_NODE_NODE_ID.
		return "0000000000000000"
	}
	return hex.EncodeToString(b)
}
