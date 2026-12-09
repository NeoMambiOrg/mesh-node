#!/usr/bin/env bash
# mesh-node — runner for macOS / Linux
#
# Modes:
#   ./run.sh              → tray mode (menu bar icon + dashboard on click)
#   ./run.sh --cli        → headless console mode (no tray)
#   ./run.sh --rebuild    → rebuild before starting
#   ./run.sh --debug      → debug log level (more verbose)
#   ./run.sh --help       → show this help
#
# Flags combine: --cli --debug, --rebuild --cli, etc.
#
# The first run on macOS asks for Bluetooth permission. Grant it in
# Settings → Privacy & Security → Bluetooth and run again.

set -euo pipefail

cd "$(dirname "$0")"

MODE="tray"               # "tray" or "cli"
REBUILD=0
LOG_LEVEL="info"

for arg in "$@"; do
  case "$arg" in
    --cli)      MODE="cli" ;;
    --tray)     MODE="tray" ;;
    --rebuild)  REBUILD=1 ;;
    --debug)    LOG_LEVEL="debug" ;;
    -h|--help)
      grep '^#' "$0" | sed 's/^# \{0,1\}//'
      exit 0
      ;;
    *)
      echo "unknown argument: $arg" >&2
      echo "use --help to see the options" >&2
      exit 1
      ;;
  esac
done

# ── Pre-flight ────────────────────────────────────────────────────────
if ! command -v go >/dev/null 2>&1; then
  echo "✗ Go not found in PATH. Install it, e.g. brew install go" >&2
  exit 1
fi

case "$MODE" in
  tray) BINARY="./bin/relay-node-tray"; PKG="./cmd/relay-node-tray" ;;
  cli)  BINARY="./bin/relay-node";      PKG="./cmd/relay-node" ;;
esac

# ── Build when needed ──────────────────────────────────────────────────
if [[ "$REBUILD" -eq 1 || ! -x "$BINARY" ]]; then
  echo "▶ building $BINARY..."
  mkdir -p bin
  go build -ldflags="-s -w -X main.version=$(git describe --always --dirty 2>/dev/null || echo dev)" \
      -o "$BINARY" "$PKG"
  echo "✓ build OK ($(du -h "$BINARY" | awk '{print $1}'))"
fi

# ── Warn when Bluetooth is off (macOS with blueutil) ─────────────────
if [[ "$(uname)" == "Darwin" ]] && command -v blueutil >/dev/null 2>&1; then
  if [[ "$(blueutil -p)" != "1" ]]; then
    echo "⚠ Bluetooth is off. Turn it on in Settings → Bluetooth."
  fi
fi

# ── Env vars ──────────────────────────────────────────────────────────
export RELAY_NODE_LOG_LEVEL="${RELAY_NODE_LOG_LEVEL:-$LOG_LEVEL}"
export RELAY_NODE_DASHBOARD_ADDR="${RELAY_NODE_DASHBOARD_ADDR:-127.0.0.1:8088}"
export RELAY_NODE_DEDUP_TTL="${RELAY_NODE_DEDUP_TTL:-90s}"
export RELAY_NODE_MAX_PEERS="${RELAY_NODE_MAX_PEERS:-8}"

# ── Banner ────────────────────────────────────────────────────────────
echo ""
case "$MODE" in
  tray)
    echo "▶ mesh-node starting in TRAY mode"
    echo "    → look for the icon in the menu bar"
    echo "    → click → 'Abrir Dashboard' opens http://$RELAY_NODE_DASHBOARD_ADDR"
    echo "    → 'Arrancar al iniciar sesión' installs/removes the LaunchAgent"
    ;;
  cli)
    echo "▶ mesh-node starting in CLI mode (headless)"
    echo "    dashboard         : http://$RELAY_NODE_DASHBOARD_ADDR"
    ;;
esac
echo "    log level          : $RELAY_NODE_LOG_LEVEL"
echo "    dedup TTL          : $RELAY_NODE_DEDUP_TTL"
echo "    max peers          : $RELAY_NODE_MAX_PEERS"
echo ""
echo "  Ctrl-C (CLI) or menu → Salir (tray) to stop cleanly."
echo ""

exec "$BINARY"
