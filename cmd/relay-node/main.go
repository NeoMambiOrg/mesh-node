// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2024-2026 Neo Mambi, LLC

// Command relay-node runs the mesh node:
//
//   - initialises BLE (central + peripheral),
//   - starts the mesh.Service goroutine that applies the relay policy
//     (decode → dedup → ttl-1 → broadcast),
//   - starts the local HTTP dashboard,
//   - blocks until SIGINT/SIGTERM and shuts down in order.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/NeoMambiOrg/mesh-node/internal/ble"
	"github.com/NeoMambiOrg/mesh-node/internal/config"
	"github.com/NeoMambiOrg/mesh-node/internal/dedup"
	"github.com/NeoMambiOrg/mesh-node/internal/mesh"
	"github.com/NeoMambiOrg/mesh-node/internal/stats"
	"github.com/NeoMambiOrg/mesh-node/internal/web"
)

// version is injected with -ldflags at build time.
var version = "dev"

func main() {
	cfg := config.Load()
	log := newLogger(cfg.LogLevel)

	log.Info("starting", "version", version, "node_id", cfg.NodeIDHex,
		"dedup_ttl", cfg.DedupTTL, "max_peers", cfg.MaxPeers)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	// --- Stats ---
	st := stats.New()

	// --- Dedup ---
	dd := dedup.New(cfg.DedupTTL, cfg.DedupCap)
	stopJanitor := make(chan struct{})
	go dd.Janitor(stopJanitor, 30*time.Second)

	// --- BLE Transport ---
	transport := ble.NewTinygoTransport(ble.Config{
		Logger:           log,
		ScanInterval:     cfg.ScanInterval,
		ReconnectBackoff: cfg.ReconnectBackoff,
		MaxPeers:         cfg.MaxPeers,
	})
	if err := transport.Start(ctx); err != nil {
		log.Error("ble: failed to start", "err", err)
		os.Exit(1)
	}

	// --- Mesh service (relay loop) ---
	svc := mesh.New(log, transport, dd, st)
	go svc.Run(ctx)

	// --- Periodic stats sync (gauges) ---
	go syncGauges(ctx, st, transport, dd)

	// --- Web dashboard ---
	var webSrv *web.Server
	if cfg.DashboardAddr != "" {
		webSrv = web.NewServer(cfg.DashboardAddr, st, log)
		if err := webSrv.Start(); err != nil {
			log.Error("web: failed to start", "err", err)
		}
	}

	// --- Block until a signal ---
	<-ctx.Done()
	log.Info("shutting down")

	// Orderly shutdown with a hard 5 s timeout.
	shutdownCtx, c2 := context.WithTimeout(context.Background(), 5*time.Second)
	defer c2()

	if webSrv != nil {
		_ = webSrv.Stop(shutdownCtx)
	}
	close(stopJanitor)
	transport.Stop()

	log.Info("bye")
}

func newLogger(level string) *slog.Logger {
	lvl := slog.LevelInfo
	switch level {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lvl}))
}

// syncGauges periodically updates the gauge metrics (active links, dedup
// size) in the dashboard snapshot. mesh.Service updates the monotonic
// counters directly.
func syncGauges(ctx context.Context, st *stats.Stats, transport interface{ Links() []string }, dd *dedup.Dedup) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			centrals, peripherals := 0, 0
			for _, l := range transport.Links() {
				switch {
				case len(l) >= 2 && l[:2] == "c:":
					centrals++
				case len(l) >= 2 && l[:2] == "p:":
					peripherals++
				}
			}
			st.LinksCentral.Store(int64(centrals))
			st.LinksPeripheral.Store(int64(peripherals))
			st.DedupSize.Store(int64(dd.Size()))
		}
	}
}
