#!/usr/bin/env bash
# Multi-platform release build of mesh-node.
#
# Output goes to ./dist/<os>-<arch>/. macOS also gets the .app bundle and,
# when both architectures build (arm64 + amd64), a universal binary via `lipo`.
#
# Usage:
#   ./build.sh                      # everything this host can build
#   ./build.sh --macos              # macOS only (native host)
#   ./build.sh --linux              # Linux only (cross, no cgo)
#   ./build.sh --windows            # Windows only (cross, no cgo)
#   ./build.sh --version=0.1.0      # explicit version in the binary
#
# Flags combine: ./build.sh --macos --windows
#
# Technical notes:
#   • macOS needs cgo (CoreBluetooth through cbgo), so it only builds on a Mac
#     with the Xcode command line tools.
#   • Linux/Windows need no cgo: tinygo bluetooth uses godbus (Linux) and
#     syscalls (Windows) there, so they cross-compile from any host.
#   • The *tray* binary is macOS-only in this release: `fyne.io/systray` needs
#     cgo and OS headers on Linux/Windows. Build `cmd/relay-node-tray` natively
#     there to get a tray.

set -euo pipefail
cd "$(dirname "$0")"

# ── Parse flags ───────────────────────────────────────────────────────
DO_MACOS=0
DO_LINUX=0
DO_WINDOWS=0
SPECIFIC=0
VERSION="$(git describe --always --dirty 2>/dev/null || echo dev)"

for arg in "$@"; do
  case "$arg" in
    --macos)    DO_MACOS=1; SPECIFIC=1 ;;
    --linux)    DO_LINUX=1; SPECIFIC=1 ;;
    --windows)  DO_WINDOWS=1; SPECIFIC=1 ;;
    --version=*) VERSION="${arg#--version=}" ;;
    -h|--help)
      grep '^#' "$0" | sed 's/^# \{0,1\}//'
      exit 0
      ;;
    *)
      echo "unknown argument: $arg" >&2
      echo "  use --help to see the options" >&2
      exit 1
      ;;
  esac
done

# Without an explicit OS, build everything this host can.
if [[ "$SPECIFIC" -eq 0 ]]; then
  DO_MACOS=1
  DO_LINUX=1
  DO_WINDOWS=1
fi

# ── Pre-flight ────────────────────────────────────────────────────────
if ! command -v go >/dev/null 2>&1; then
  echo "✗ Go not found. Install it, e.g. brew install go" >&2
  exit 1
fi
HOST_OS="$(go env GOOS)"
HOST_ARCH="$(go env GOARCH)"
LDFLAGS="-s -w -X main.version=${VERSION}"

DIST="./dist"
rm -rf "$DIST"
mkdir -p "$DIST"

echo "▶ Building mesh-node ${VERSION}"
echo "    host       : ${HOST_OS}/${HOST_ARCH}"
echo "    dist dir   : $DIST"
echo ""

# ── helpers ───────────────────────────────────────────────────────────

# build_pure <goos> <goarch> <outfile> <pkg>
# Pure-Go cross-compile (no cgo). Works from any host.
build_pure() {
  local goos="$1" goarch="$2" out="$3" pkg="$4"
  echo "  ▸ $goos/$goarch  →  $(basename "$out")"
  GOOS="$goos" GOARCH="$goarch" CGO_ENABLED=0 \
    go build -ldflags="$LDFLAGS" -o "$out" "$pkg"
}

# build_native_macos <goarch> <outdir>
# Builds both binaries (CLI + tray) into $outdir/. Needs a macOS host.
build_native_macos() {
  local goarch="$1" outdir="$2"
  echo "  ▸ darwin/$goarch  →  relay-node, relay-node-tray"
  mkdir -p "$outdir"
  GOOS=darwin GOARCH="$goarch" CGO_ENABLED=1 \
    go build -ldflags="$LDFLAGS" -o "$outdir/relay-node" ./cmd/relay-node
  GOOS=darwin GOARCH="$goarch" CGO_ENABLED=1 \
    go build -ldflags="$LDFLAGS" -o "$outdir/relay-node-tray" ./cmd/relay-node-tray
}

# bundle_app <outdir-with-binary> <arch-label>
# Creates NeoMambiMeshNode.app in $outdir/ from the existing
# `relay-node-tray` binary, signed ad hoc.
bundle_app() {
  local outdir="$1" arch="$2"
  local app="$outdir/NeoMambiMeshNode.app"
  rm -rf "$app"
  mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
  cp "$outdir/relay-node-tray" "$app/Contents/MacOS/relay-node-tray"
  chmod +x "$app/Contents/MacOS/relay-node-tray"
  cat > "$app/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleDevelopmentRegion</key>     <string>en</string>
  <key>CFBundleExecutable</key>            <string>relay-node-tray</string>
  <key>CFBundleIdentifier</key>            <string>com.neomambi.meshnode</string>
  <key>CFBundleInfoDictionaryVersion</key> <string>6.0</string>
  <key>CFBundleName</key>                  <string>NeoMambiMeshNode</string>
  <key>CFBundleDisplayName</key>           <string>Neo Mambí Mesh Node</string>
  <key>CFBundlePackageType</key>           <string>APPL</string>
  <key>CFBundleShortVersionString</key>    <string>${VERSION}</string>
  <key>CFBundleVersion</key>               <string>${VERSION}</string>
  <key>LSMinimumSystemVersion</key>        <string>11.0</string>
  <key>LSUIElement</key>                   <true/>
  <key>NSHighResolutionCapable</key>       <true/>
  <key>NSBluetoothAlwaysUsageDescription</key>
    <string>Neo Mambí Mesh Node usa Bluetooth Low Energy para descubrir teléfonos cercanos con la app Neo Mambí y retransmitir sus mensajes cifrados, extendiendo el alcance de la malla local.</string>
  <key>NSBluetoothPeripheralUsageDescription</key>
    <string>Neo Mambí Mesh Node usa Bluetooth para anunciarse como nodo relay y aceptar conexiones de teléfonos cercanos.</string>
</dict>
</plist>
EOF
  codesign --force --deep --sign - "$app" >/dev/null 2>&1 || \
    echo "  ⚠ ad-hoc codesign failed (are the Xcode command line tools installed?)"
  echo "  ▸ bundle $app  ($arch)"
}

# ── macOS ─────────────────────────────────────────────────────────────
if [[ "$DO_MACOS" -eq 1 ]]; then
  if [[ "$HOST_OS" != "darwin" ]]; then
    echo "▶ macOS: ⏭  skipped (needs a darwin host for cgo + CoreBluetooth)"
  else
    echo "▶ macOS"
    OUT_ARM64="$DIST/darwin-arm64"
    OUT_AMD64="$DIST/darwin-amd64"

    build_native_macos arm64 "$OUT_ARM64"
    bundle_app           "$OUT_ARM64" arm64

    # darwin-amd64 also builds on Apple Silicon: the SDK usually ships both
    # slices; if it does not, this fails cleanly.
    if build_native_macos amd64 "$OUT_AMD64" 2>/dev/null; then
      bundle_app "$OUT_AMD64" amd64
      # Universal binary (arm64 + amd64) when both exist
      if command -v lipo >/dev/null 2>&1; then
        echo "  ▸ creating universal relay-node (lipo arm64 + amd64)"
        mkdir -p "$DIST/darwin-universal"
        lipo -create \
          "$OUT_ARM64/relay-node" "$OUT_AMD64/relay-node" \
          -output "$DIST/darwin-universal/relay-node"
        lipo -create \
          "$OUT_ARM64/relay-node-tray" "$OUT_AMD64/relay-node-tray" \
          -output "$DIST/darwin-universal/relay-node-tray"
      fi
    else
      echo "  ⚠ darwin/amd64 failed (x86_64 SDK slices probably missing)"
    fi
  fi
  echo ""
fi

# ── Linux ─────────────────────────────────────────────────────────────
if [[ "$DO_LINUX" -eq 1 ]]; then
  echo "▶ Linux (cross, no cgo)"
  mkdir -p "$DIST/linux-amd64" "$DIST/linux-arm64"
  build_pure linux amd64 "$DIST/linux-amd64/relay-node" ./cmd/relay-node
  build_pure linux arm64 "$DIST/linux-arm64/relay-node" ./cmd/relay-node
  # A Linux tray needs cgo (gtk libappindicator). This release ships the CLI;
  # build the tray natively on Linux with: go build ./cmd/relay-node-tray
  echo "  ℹ relay-node-tray for Linux: build natively on Linux (cgo + libappindicator)"
  echo ""
fi

# ── Windows ───────────────────────────────────────────────────────────
if [[ "$DO_WINDOWS" -eq 1 ]]; then
  echo "▶ Windows (cross, no cgo)"
  mkdir -p "$DIST/windows-amd64"
  build_pure windows amd64 "$DIST/windows-amd64/relay-node.exe" ./cmd/relay-node
  # A Windows tray needs cgo in most versions. This release ships the CLI;
  # build the tray natively on Windows.
  echo "  ℹ relay-node-tray for Windows: build natively on Windows (cgo + win32)"
  echo ""
fi

# ── Checksums + summary ──────────────────────────────────────────────
echo "▶ Checksums"
(
  cd "$DIST"
  find . -type f -not -name 'checksums.txt' -print0 |
    sort -z |
    xargs -0 shasum -a 256 > checksums.txt
)

echo ""
echo "✓ Build finished. Contents of $DIST:"
echo ""
( cd "$DIST" && find . -maxdepth 3 -type f -o -type d | sort | sed 's|^\./|    |' )
echo ""
echo "Total: $(find "$DIST" -type f | wc -l | tr -d ' ') files."
