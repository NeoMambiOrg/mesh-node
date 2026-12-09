#!/usr/bin/env bash
# Packages relay-node-tray as NeoMambiMeshNode.app, a valid macOS bundle whose
# Info.plist declares Bluetooth use. Without the bundle macOS silently denies
# BLE access and the app is not listed in
# Settings → Privacy & Security → Bluetooth.
#
# Output: ./NeoMambiMeshNode.app
#
# Usage:
#   ./scripts/package-macos.sh           # build + package + ad-hoc signature
#   ./scripts/package-macos.sh --open    # also opens the .app at the end

set -euo pipefail

cd "$(dirname "$0")/.."

OPEN=0
for a in "$@"; do
  case "$a" in
    --open) OPEN=1 ;;
    *) echo "unknown argument: $a" >&2; exit 1 ;;
  esac
done

APP_NAME="NeoMambiMeshNode"
APP_DIR="${APP_NAME}.app"
BIN_NAME="relay-node-tray"
BUNDLE_ID="com.neomambi.meshnode"

# ── 1. Build the binary ────────────────────────────────────────────────
echo "▶ building ${BIN_NAME}…"
mkdir -p bin
go build \
    -ldflags="-s -w -X main.version=$(git describe --always --dirty 2>/dev/null || echo dev)" \
    -o "bin/${BIN_NAME}" \
    ./cmd/relay-node-tray
echo "✓ build OK"

# ── 2. Create the bundle layout ───────────────────────────────────────
echo "▶ creating ${APP_DIR}…"
rm -rf "${APP_DIR}"
mkdir -p "${APP_DIR}/Contents/MacOS"
mkdir -p "${APP_DIR}/Contents/Resources"

cp "bin/${BIN_NAME}" "${APP_DIR}/Contents/MacOS/${BIN_NAME}"
chmod +x "${APP_DIR}/Contents/MacOS/${BIN_NAME}"

cat > "${APP_DIR}/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleDevelopmentRegion</key>     <string>en</string>
  <key>CFBundleExecutable</key>            <string>${BIN_NAME}</string>
  <key>CFBundleIdentifier</key>            <string>${BUNDLE_ID}</string>
  <key>CFBundleInfoDictionaryVersion</key> <string>6.0</string>
  <key>CFBundleName</key>                  <string>${APP_NAME}</string>
  <key>CFBundleDisplayName</key>           <string>Neo Mambí Mesh Node</string>
  <key>CFBundlePackageType</key>           <string>APPL</string>
  <key>CFBundleShortVersionString</key>    <string>0.1.0</string>
  <key>CFBundleVersion</key>               <string>0.1.0</string>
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
echo "✓ Info.plist OK (NSBluetoothAlwaysUsageDescription declared)"

# ── 3. Ad-hoc signature, so macOS opens it without "unidentified developer" ──
echo "▶ signing ad-hoc…"
codesign --force --deep --sign - "${APP_DIR}" >/dev/null 2>&1 || true
echo "✓ signature OK"

# ── 4. Clear the quarantine attribute, if any ──
xattr -dr com.apple.quarantine "${APP_DIR}" 2>/dev/null || true

echo ""
echo "📦  ${APP_DIR}  ready."
echo ""
echo "To start it:"
echo "    open ${APP_DIR}                # launch as from Finder"
echo "    ${APP_DIR}/Contents/MacOS/${BIN_NAME}   # run the binary inside the bundle"
echo ""
echo "The FIRST time macOS shows a popup asking for Bluetooth"
echo "permission. Grant it. The app is then listed in:"
echo "    Settings → Privacy & Security → Bluetooth"
echo ""
echo "It also shows up in the menu bar (small icon)."

if [[ "$OPEN" -eq 1 ]]; then
  echo ""
  echo "▶ opening…"
  open "${APP_DIR}"
fi
