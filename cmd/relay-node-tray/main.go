// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2024-2026 Neo Mambi, LLC

// Command relay-node-tray runs the mesh node with a menu bar icon (macOS) or
// system tray icon. Its menu offers:
//
//   - Open dashboard        → opens the default browser on /
//   - Stats: <summary>      → live text refreshed every 2 s
//   - Start at login        → LaunchAgent toggle (macOS)
//   - Quit                  → clean shutdown
//
// It is an alternative to the `relay-node` CLI, with the same environment
// variables and internals: handy to leave the node running on a Mac as a menu
// bar app.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"runtime"
	"time"

	"fyne.io/systray"

	"github.com/NeoMambiOrg/mesh-node/internal/autostart"
	"github.com/NeoMambiOrg/mesh-node/internal/ble"
	"github.com/NeoMambiOrg/mesh-node/internal/config"
	"github.com/NeoMambiOrg/mesh-node/internal/dedup"
	"github.com/NeoMambiOrg/mesh-node/internal/mesh"
	"github.com/NeoMambiOrg/mesh-node/internal/stats"
	"github.com/NeoMambiOrg/mesh-node/internal/web"
)

var version = "dev"

func main() {
	systray.Run(onReady, onExit)
}

// Minimal global state: only what the tray needs to update the menu and shut
// down cleanly.
type appState struct {
	log        *slog.Logger
	cfg        config.Config
	stats      *stats.Stats
	transport  *ble.TinygoTransport
	cancelMain context.CancelFunc
	webSrv     *web.Server
	autostart  autostart.Controller

	mItem struct {
		stats     *systray.MenuItem
		open      *systray.MenuItem
		autostart *systray.MenuItem
		quit      *systray.MenuItem
	}
}

var state appState

func onReady() {
	systray.SetIcon(trayIconBytes())
	systray.SetTitle("")
	systray.SetTooltip("Neo Mambí Mesh Node")

	state.cfg = config.Load()
	state.log = newLogger(state.cfg.LogLevel)
	state.log.Info("starting (tray mode)", "version", version)

	state.stats = stats.New()
	state.autostart = autostart.New()

	// Menu layout.
	state.mItem.stats = systray.AddMenuItem("Cargando estadísticas…", "")
	state.mItem.stats.Disable()
	systray.AddSeparator()
	state.mItem.open = systray.AddMenuItem("Abrir Dashboard", "Abre el panel web en tu navegador")
	systray.AddSeparator()
	state.mItem.autostart = systray.AddMenuItemCheckbox(
		"Arrancar al iniciar sesión",
		"Configura "+state.autostart.Describe(),
		false,
	)
	systray.AddSeparator()
	state.mItem.quit = systray.AddMenuItem("Salir", "Apaga el nodo")

	// Initial checkbox state.
	if enabled, err := state.autostart.IsEnabled(); err == nil && enabled {
		state.mItem.autostart.Check()
	}

	// Start the full stack (BLE + mesh + web).
	ctx, cancel := context.WithCancel(context.Background())
	state.cancelMain = cancel
	go runStack(ctx)

	// Menu handlers.
	go handleMenu()
	// Refresh the stats text every 2 s.
	go refreshStatsLabel(ctx)
}

func onExit() {
	state.log.Info("tray exited, shutting down")
	if state.cancelMain != nil {
		state.cancelMain()
	}
}

func runStack(ctx context.Context) {
	dd := dedup.New(state.cfg.DedupTTL, state.cfg.DedupCap)
	stopJanitor := make(chan struct{})
	go dd.Janitor(stopJanitor, 30*time.Second)

	state.transport = ble.NewTinygoTransport(ble.Config{
		Logger:           state.log,
		ScanInterval:     state.cfg.ScanInterval,
		ReconnectBackoff: state.cfg.ReconnectBackoff,
		MaxPeers:         state.cfg.MaxPeers,
	})
	if err := state.transport.Start(ctx); err != nil {
		state.log.Error("ble start failed", "err", err)
		systray.Quit()
		return
	}

	svc := mesh.New(state.log, state.transport, dd, state.stats)
	go svc.Run(ctx)
	go syncGauges(ctx, state.stats, state.transport, dd)

	if state.cfg.DashboardAddr != "" {
		state.webSrv = web.NewServer(state.cfg.DashboardAddr, state.stats, state.log)
		_ = state.webSrv.Start()
	}

	<-ctx.Done()
	state.log.Info("shutting down stack")
	if state.webSrv != nil {
		shutCtx, c2 := context.WithTimeout(context.Background(), 5*time.Second)
		_ = state.webSrv.Stop(shutCtx)
		c2()
	}
	close(stopJanitor)
	state.transport.Stop()
}

func handleMenu() {
	for {
		select {
		case <-state.mItem.open.ClickedCh:
			openBrowser("http://" + state.cfg.DashboardAddr)
		case <-state.mItem.autostart.ClickedCh:
			toggleAutostart()
		case <-state.mItem.quit.ClickedCh:
			systray.Quit()
			return
		}
	}
}

func toggleAutostart() {
	enabled, _ := state.autostart.IsEnabled()
	if enabled {
		if err := state.autostart.Disable(); err != nil {
			state.log.Error("autostart disable", "err", err)
			return
		}
		state.mItem.autostart.Uncheck()
		state.log.Info("autostart disabled")
	} else {
		bin, err := os.Executable()
		if err != nil {
			state.log.Error("autostart enable: cannot resolve executable", "err", err)
			return
		}
		if err := state.autostart.Enable(bin); err != nil {
			state.log.Error("autostart enable", "err", err)
			return
		}
		state.mItem.autostart.Check()
		state.log.Info("autostart enabled", "path", bin)
	}
}

func refreshStatsLabel(ctx context.Context) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s := state.stats.Snapshot()
			label := fmt.Sprintf("⚡ %s relayed · %d peers · %s up",
				fmtBytes(s.BytesRelayTotal),
				s.LinksCentral+s.LinksPeripheral,
				fmtUptime(s.UptimeSeconds),
			)
			state.mItem.stats.SetTitle(label)
		}
	}
}

// ----------- helpers -----------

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

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default: // linux and others
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

func fmtBytes(b uint64) string {
	switch {
	case b < 1<<10:
		return fmt.Sprintf("%d B", b)
	case b < 1<<20:
		return fmt.Sprintf("%.1f KB", float64(b)/(1<<10))
	case b < 1<<30:
		return fmt.Sprintf("%.2f MB", float64(b)/(1<<20))
	default:
		return fmt.Sprintf("%.2f GB", float64(b)/(1<<30))
	}
}

func fmtUptime(s int64) string {
	d := s / 86400
	h := (s % 86400) / 3600
	m := (s % 3600) / 60
	switch {
	case d > 0:
		return fmt.Sprintf("%dd %dh", d, h)
	case h > 0:
		return fmt.Sprintf("%dh %dm", h, m)
	case m > 0:
		return fmt.Sprintf("%dm", m)
	default:
		return fmt.Sprintf("%ds", s)
	}
}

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
