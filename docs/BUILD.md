# Build, deployment and operation

## Local build

Requirements:

- Go ≥ 1.22
- BlueZ ≥ 5.50 (Linux only)
- Xcode command line tools (macOS)

```bash
make build                  # ./bin/relay-node and ./bin/relay-node-tray (native)
make test                   # unit tests
make lint                   # go vet (+ staticcheck when installed)
```

## Cross-compiling

```bash
make build-all              # bin/relay-node-{linux-amd64,linux-arm64,darwin-arm64,windows-amd64}
./build.sh                  # full release set in ./dist (see README)
```

Linux and Windows builds are pure Go and cross-compile from any host. macOS
needs cgo with CoreBluetooth, so build it on a Mac. On a Raspberry Pi you can
also build on the device itself:

```bash
git clone https://github.com/NeoMambiOrg/mesh-node
cd mesh-node
make build-cli
```

## Raspberry Pi (recommended for permanent nodes)

1. Flash Raspberry Pi OS Lite (64-bit).
2. Enable Bluetooth and turn off forced pairing:
   ```bash
   sudo bluetoothctl
   > pairable off
   > discoverable on
   > quit
   ```
3. Download `relay-node-<version>-linux-arm64` from the releases (or build it)
   and place it at `/opt/mesh-node/relay-node`.
4. Install a systemd unit:

```ini
# /etc/systemd/system/mesh-node.service
[Unit]
Description=Freedom Mesh BLE relay node
After=bluetooth.target
Requires=bluetooth.target

[Service]
Type=simple
ExecStart=/opt/mesh-node/relay-node
Restart=on-failure
RestartSec=5
User=pi
AmbientCapabilities=CAP_NET_RAW CAP_NET_ADMIN
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=read-only

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now mesh-node
sudo systemctl status mesh-node
journalctl -u mesh-node -f      # follow the logs
```

## macOS

Occasional use:

```bash
./scripts/package-macos.sh --open    # tray app with dashboard
# or the headless CLI:
make build-cli && ./bin/relay-node
```

The tray app has a "start at login" toggle (a LaunchAgent). To run the CLI
24/7 instead, create `~/Library/LaunchAgents/org.neomambi.meshnode.plist`:

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>org.neomambi.meshnode</string>
  <key>ProgramArguments</key>
  <array>
    <string>/Users/USERNAME/path/to/relay-node</string>
  </array>
  <key>KeepAlive</key><true/>
  <key>RunAtLoad</key><true/>
  <key>StandardOutPath</key><string>/tmp/meshnode.out.log</string>
  <key>StandardErrorPath</key><string>/tmp/meshnode.err.log</string>
</dict>
</plist>
```

```bash
launchctl load ~/Library/LaunchAgents/org.neomambi.meshnode.plist
```

Grant the Bluetooth permission once by running it interactively first.

## Windows

On Windows the node only works as a central (see `docs/BLE.md`). To run it:

```powershell
.\relay-node.exe
```

As a 24/7 service, [nssm](https://nssm.cc/) works:

```powershell
nssm install MeshNode "C:\path\to\relay-node.exe"
nssm start MeshNode
```

## Configuration

Environment variables, all optional:

| Variable | Default | Description |
|---|---|---|
| `RELAY_NODE_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `RELAY_NODE_DASHBOARD_ADDR` | `127.0.0.1:8088` | Dashboard bind address. Empty disables it |
| `RELAY_NODE_DEDUP_TTL` | `90s` | How long packet ids are remembered |
| `RELAY_NODE_DEDUP_CAP` | `5000` | Maximum entries in the dedup LRU |
| `RELAY_NODE_MAX_PEERS` | `8` | Simultaneous connections as a central |
| `RELAY_NODE_RECONNECT_BACKOFF` | `2s` | Minimum time between reconnection attempts to a device |
| `RELAY_NODE_SCAN_INTERVAL` | `30s` | Restarts the scan after this time |
| `RELAY_NODE_NODE_ID` | random | 16 hex characters (8 bytes) |

## Operation

### Health check

```bash
curl -fsS http://127.0.0.1:8088/healthz       # 200 OK while the process is alive
curl -s   http://127.0.0.1:8088/api/v1/stats  # every counter as JSON
```

### Logs

Structured JSON on stdout. At `debug` level every relayed packet is logged
with its type, the sender's ephemeral peer id (it rotates per BLE session),
TTLs and size; at the default `info` level packets are not logged
individually. For example:

```json
{"time":"2026-05-15T10:11:34Z","level":"DEBUG","msg":"mesh: relayed",
 "type":17,"sender":"5ec221f70058a1c0","ttl_in":7,"ttl_out":6,"size":98}
```

### Metrics

`/api/v1/stats` returns, for example:

```json
{
  "uptime_seconds": 12834,
  "packets_rx_total": 14201,
  "packets_relay_total": 13988,
  "packets_dup_drop": 78,
  "packets_malformed": 0,
  "packets_ttl_expired": 135,
  "bytes_rx_total": 1432019,
  "bytes_relay_total": 1410882,
  "links_central": 3,
  "links_peripheral": 2
}
```

### Clean shutdown

`SIGINT` (Ctrl-C) or `SIGTERM` stops scanning, disconnects peers and stops the
dashboard, with a 5-second timeout before a forced exit.

### Common errors

| Symptom | Likely cause | Fix |
|---|---|---|
| `ble: adapter not enabled` | Bluetooth is off | Turn Bluetooth on |
| `ble: failed to advertise (permission denied)` | Missing `CAP_NET_RAW` | Use the systemd unit above or run as root |
| `ble: failed to register service: org.bluez.Error.Failed` | Another process advertises the same UUID | Stop it or restart `bluetoothd` |
| `web: bind: address already in use` | Port 8088 is taken | Change `RELAY_NODE_DASHBOARD_ADDR` |
| Logs full of dedup hits | A loop caused by a high TTL and many peers | Check the default TTL of the apps; should not happen |

## Release

Push a `vX.Y.Z` tag: the release workflow runs the tests, builds every binary
and the macOS app bundles, and attaches them to the GitHub release with
`SHA256SUMS`.
