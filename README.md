# mesh-node

A fixed relay node for the Bluetooth LE mesh of
[Neo Mambí Mesh Chat](https://github.com/NeoMambiOrg/mesh-chat) and
[Freedom Mesh](https://github.com/NeoMambiOrg/freedom-mesh), written in Go and
running as a native binary on **Linux, macOS and Windows**.

Its only job is to stay switched on in a fixed place (a laptop, a mini-PC, a
Raspberry Pi) and **extend the reach** of the mesh. It receives BLE packets
from nearby phones, deduplicates them, decrements their TTL and forwards them
to the other connected peers — without decrypting anything, without storing
content and without identifying itself as a chat user.

> New to the Neo Mambí mesh? Start with [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md).
> Working on the wire format? Go straight to [`docs/PROTOCOL.md`](docs/PROTOCOL.md).

## What is included

Two binaries and a packaged app:

| Binary | Platform | Use |
|---|---|---|
| `relay-node` | Linux, macOS, Windows | Headless CLI with JSON logs on stdout. Fits systemd, launchd or a Windows service. |
| `relay-node-tray` | macOS (Linux/Windows planned) | Menu bar icon, dashboard on click, start-at-login toggle. |
| `NeoMambiMeshNode.app` | macOS | Ad-hoc signed bundle with the `Info.plist` macOS needs to ask for Bluetooth permission. |

A local web dashboard (light and dark themes) shows a live throughput chart and
every relay counter.

## Download

Prebuilt binaries for every platform are attached to each
[release](https://github.com/NeoMambiOrg/mesh-node/releases), with a
`SHA256SUMS` file.

## Quick start (macOS)

```bash
# Recommended: package as an .app (macOS only shows the Bluetooth
# permission prompt for bundles) and open it:
./scripts/package-macos.sh --open

# Accept the Bluetooth permission the first time. After that the app is
# listed in Settings → Privacy & Security → Bluetooth and lives in the
# menu bar.
```

Other ways to run it:

```bash
./run.sh             # tray + dashboard (recommended on a desktop)
./run.sh --cli       # headless CLI, JSON logs on stdout
./run.sh --rebuild   # force a rebuild before starting
./run.sh --debug     # debug log level
```

The live dashboard is at `http://127.0.0.1:8088`.

## Building every platform

From a Mac with the Xcode command line tools, `./build.sh` produces all
binaries in `./dist/`:

```
darwin-arm64/        relay-node, relay-node-tray, NeoMambiMeshNode.app
darwin-amd64/        relay-node, relay-node-tray, NeoMambiMeshNode.app
darwin-universal/    relay-node, relay-node-tray  (lipo arm64 + amd64)
linux-amd64/         relay-node
linux-arm64/         relay-node  (Raspberry Pi 4/5, 64-bit)
windows-amd64/       relay-node.exe
checksums.txt        SHA-256
```

Selective builds:

```bash
./build.sh --macos                # macOS only
./build.sh --linux --windows      # cross-compile Linux + Windows from a Mac
./build.sh --version=0.1.0        # explicit version (default: git describe)
```

> **Technical note:** macOS needs cgo and CoreBluetooth, so it only builds
> natively. Linux and Windows are **pure Go** (the BLE library uses godbus on
> Linux and WinRT syscalls on Windows), so they cross-compile cleanly from any
> host. A tray binary for Linux and Windows is planned: `fyne.io/systray` needs
> cgo with GTK/AppIndicator (Linux) or win32 (Windows) there. On those systems
> the CLI covers headless and systemd use.

See [`docs/BUILD.md`](docs/BUILD.md) for systemd and launchd setups.

## Platform support

| Platform | Central (scan/connect) | Peripheral (advertise + GATT) | Verdict |
|---|---|---|---|
| **Linux** (BlueZ ≥ 5.50) | ✅ | ⚠️ planned for v0.2 — native D-Bus implementation | Recommended for fixed deployments (Raspberry Pi 4/5, mini-PC) |
| **macOS** (CoreBluetooth) | ✅ | ⚠️ planned for v0.2 — newer tinygo bluetooth or cgo CoreBluetooth | Good for development and always-on Mac laptops. Relays between two or more phones connected to the Mac. |
| **Windows 10/11** | ✅ | ❌ OS limitation (no GATT server outside UWP apps) | The laptop hears the mesh but does not advertise. |

Details in [`docs/BLE.md`](docs/BLE.md).

Even without the peripheral role the node **is useful**: as soon as it
discovers nearby phones it connects to them as a central and can:

- receive their packets (notifications on the TX characteristic),
- send them packets (writes to their RX characteristic),
- bridge two or more phones connected to it at the same time.

The only thing lost in central-only mode is that phones cannot initiate the
connection. The node finds them first, so in practice the link is established
anyway.

## Configuration (environment variables)

| Variable | Default | Description |
|---|---|---|
| `RELAY_NODE_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `RELAY_NODE_DASHBOARD_ADDR` | `127.0.0.1:8088` | Dashboard bind address. Empty disables it |
| `RELAY_NODE_DEDUP_TTL` | `90s` | How long packet ids are remembered for deduplication |
| `RELAY_NODE_DEDUP_CAP` | `5000` | Maximum entries in the deduplication LRU |
| `RELAY_NODE_MAX_PEERS` | `8` | Simultaneous connections as a central |
| `RELAY_NODE_RECONNECT_BACKOFF` | `2s` | Minimum time between reconnection attempts to a device |
| `RELAY_NODE_SCAN_INTERVAL` | `30s` | Restarts the scan after this time (avoids OS throttling) |
| `RELAY_NODE_NODE_ID` | random | 16 hex characters (8 bytes). Random at start by default |

## Dashboard

`http://127.0.0.1:8088` is self-contained HTML, CSS and JavaScript (no CDN, no
external dependencies), with automatic light/dark theme.

It shows:

- **Overview:** uptime, relayed traffic, active BLE connections.
- **Throughput chart:** outgoing bytes per second over the last 60 s.
- **Counters:** received, retransmitted, duplicates dropped, TTL expired,
  malformed, out of window, bytes received, active dedup entries.
- **Auto refresh** every 2 seconds.
- **JSON API:** `GET /api/v1/stats` returns everything in machine-readable form.

## Repository layout

```
mesh-node/
├── run.sh                         launcher (tray | cli)
├── build.sh                       multi-OS release builds
├── scripts/package-macos.sh       packages an ad-hoc signed .app
├── Makefile                       build, build-cli, build-tray, bundle, test, …
├── cmd/
│   ├── relay-node/                headless CLI (JSON logs on stdout)
│   └── relay-node-tray/           tray app (macOS); icon.go draws the icon at runtime
├── internal/
│   ├── protocol/                  BitchatPacket codec, MessageType, flags, packet id
│   ├── dedup/                     LRU + TTL against broadcast storms
│   ├── ble/                       Transport abstraction + tinygo.org/x/bluetooth implementation
│   ├── mesh/                      orchestrator: decode → dedup → ttl-1 → broadcast
│   ├── stats/                     atomic counters for the dashboard
│   ├── web/                       HTTP dashboard (self-contained HTML)
│   ├── config/                    environment variables
│   └── autostart/                 start-at-login toggle (macOS LaunchAgent)
└── docs/
    ├── PROTOCOL.md                BitchatPacket wire format, byte by byte
    ├── ARCHITECTURE.md            components, flow, concurrency
    ├── BLE.md                     library, per-OS support, deployment
    └── BUILD.md                   build, cross-compile, systemd, launchd
```

## What the node does not do (by design)

- **It does not decrypt messages.** It only sees `BitchatPacket`s with opaque
  payloads. The Noise XX layer lives only between the two phones.
- **It has no chat identity.** It never starts a `NOISE_HANDSHAKE`, never
  announces itself as a peer and never appears in anyone's "Nearby" list.
- **It keeps no history.** It only remembers `packetId`s, in memory, for the
  deduplication window (90 s by default). A restart starts clean.
- **It does not talk to the internet relay.** That is a separate component,
  [mesh-relay](https://github.com/NeoMambiOrg/mesh-relay). This node is pure BLE.

The simplicity is deliberate: it does one thing and does it well.

## Status

Version **0.1.0**. Works on macOS in central-only mode. Manual test: open the
mobile app nearby, the node discovers the phone and starts counting packets in
the dashboard.

Roadmap:

- v0.2: peripheral role (native BlueZ on Linux, newer tinygo bluetooth on macOS).
- v0.2: native tray binaries for Linux and Windows.
- v0.3: REQUEST_SYNC to cut redundant traffic in dense meshes.
- v0.4: a ready-to-flash Raspberry Pi Imager image.

## Credits

The packet format and mesh behaviour follow
[bitchat](https://github.com/permissionlesstech/bitchat) and
[bitchat-android](https://github.com/permissionlesstech/bitchat-android). See
[CREDITS.md](CREDITS.md).

## License

Copyright (C) 2024-2026 Neo Mambi, LLC.

mesh-node is free software: you can redistribute it and/or modify it under the
terms of the GNU General Public License as published by the Free Software
Foundation, either version 3 of the License, or (at your option) any later
version. See [LICENSE](LICENSE).

Maintainer: OrelvisL &lt;orelvis15@gmail.com&gt;. Security reports:
[SECURITY.md](SECURITY.md).
