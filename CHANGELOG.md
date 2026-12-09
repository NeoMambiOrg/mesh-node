# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

## [0.1.0] - 2026-12-09

First public release.

### Added
- BitchatPacket v1/v2 codec, byte-compatible with the Neo Mambí apps.
- Relay loop: decode → deduplicate → TTL−1 → broadcast to every other link.
- BLE central role on Linux (BlueZ), macOS (CoreBluetooth) and Windows (WinRT);
  the peripheral role is planned for v0.2.
- `relay-node` headless CLI and `relay-node-tray` menu bar app for macOS, with
  a local dashboard and `GET /api/v1/stats`.
- Release binaries for Linux (amd64, arm64), macOS (arm64, amd64, universal,
  `.app` bundles) and Windows (amd64).

[0.1.0]: https://github.com/NeoMambiOrg/mesh-node/releases/tag/v0.1.0
