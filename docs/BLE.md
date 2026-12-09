# BLE: library, roles and per-platform limits

## Library

[`tinygo.org/x/bluetooth`](https://github.com/tinygo-org/bluetooth) v0.13+.

Why it was chosen:

| Library | Pros | Cons | Verdict |
|---|---|---|---|
| `tinygo.org/x/bluetooth` | Covers all three OSes with one API, maintained | Native wrappers tied to Go / BlueZ versions | ✅ chosen |
| `github.com/go-ble/ble` | First-class Linux, central + peripheral on Linux | No Windows, slow on macOS | ❌ |
| `github.com/muka/go-bluetooth` | Complete native BlueZ D-Bus | Linux only | ❌ |
| Own native wrappers (cgo + Swift/WinRT/C++ BlueZ) | Full control | Three code bases to keep in sync | ❌ |

## Identifiers

The same as the mobile app. **Do not change them** — compatibility with the
deployed apps depends on these exact UUIDs.

```
Service UUID:       6e400001-b5a3-f393-e0a9-e50e24dcca9e   (Nordic UART)
TX characteristic:  6e400002-b5a3-f393-e0a9-e50e24dcca9e   (notify)
RX characteristic:  6e400003-b5a3-f393-e0a9-e50e24dcca9e   (write with response)
CCCD descriptor:    00002902-0000-1000-8000-00805f9b34fb   (standard)
```

## BLE roles

The node takes two roles at once, like every phone.

### Central (discovers and connects)

Continuously, while running:

1. `Adapter.Scan(filter=SERVICE_UUID)` with `CALLBACK_TYPE_ALL_MATCHES`.
2. For each discovered `Device` that is not connected yet:
   1. `Device.Connect(ctx)`.
   2. `Device.DiscoverServices([]uuid{SERVICE_UUID})`.
   3. `Service.DiscoverCharacteristics([]uuid{TX, RX})`.
   4. `TX.EnableNotifications(handler)` — packets come in from here.
   5. The connection stays up until `Disconnect()`.
3. To send: `RX.WriteWithoutResponse(packet)` to every connected device except
   the origin of the packet.

### Peripheral (GATT server)

Once, at start:

1. Register the `Service` with both characteristics (TX notify, RX write).
2. `Adapter.StartAdvertising(AdvertisementOptions{ServiceUUIDs: [SERVICE_UUID]})`.
3. A write on RX is emitted on the `Incoming` channel.
4. To notify: `TX.Notify(packet)` to every subscribed central.

## Platform details

### Linux

**Requirements:** BlueZ ≥ 5.50 and a kernel with BLE enabled.

**Permissions:** advertising needs `CAP_NET_RAW` (or root). Recommended: a
systemd unit with `AmbientCapabilities=CAP_NET_RAW` (see `BUILD.md`).

**BlueZ configuration:** BlueZ may ask for a PIN for some operations. The node
does not pair — every connection is "Just Works" without MITM protection; the
real encryption is Noise XX at the application layer. Make sure `bluetoothd`
allows connections without pairing.

**Hardware:** any USB adapter supported by BlueZ. Recommended: a Bluetooth 5.0
USB adapter (Realtek RTL8761B, ASUS BT500, Intel AX200).

### macOS

**Requirements:** macOS 11+ with Bluetooth on. The node runs as a foreground
app or as an agent.

**Permissions:** Privacy & Security → Bluetooth → allow the app. macOS asks the
first time. To run it in the background, launch it interactively once so the
permission is granted.

**Hardware:** the built-in Bluetooth of modern Macs works. An M-series Mac mini
makes a good always-on node.

### Windows

⚠️ **Important limitation:** Windows 10/11 does **not allow non-UWP apps to
publish a GATT service as a peripheral**. Only the central role fully works.

So on Windows:

- the node **hears** every BLE packet from nearby phones as a central,
- the node **does not advertise** — phones cannot discover it,
- in practice it is a **sink**, not a true repeater: it sees the mesh but does
  not extend it.

Extending the mesh from Windows would require packaging it as a UWP app or a
system service with special permissions — out of scope for now.

**Recommendation:** to extend the mesh, deploy on Linux or macOS. To monitor
traffic from a Windows laptop, Windows works.

## Recommended hardware

- **Raspberry Pi 4** with built-in Bluetooth on Raspberry Pi OS Lite: about
  €35 and ~3 W, a good 24/7 anchor for a room.
- **Mac mini** if you already have one as a home server.
- **Any Linux laptop** with Bluetooth 5.0+ (the battery will suffer).
- **Not:** old Bluetooth 4.0 devices without advertising extensions, or
  classic-only Bluetooth. The full role needs BLE peripheral support.

## Known caveats

### Simultaneous connections

Typical consumer BLE chips handle **7–10 simultaneous connections** as a
central. Beyond that the node stops connecting to new peers (it reports an
error without dropping existing links). It favours peers seen active recently.

### MTU

The node asks for MTU 512 when connecting; some older adapters only give 247.
BitchatPacket supports fragmentation (`MessageType.FRAGMENT 0x20`), so larger
packets still work, just more slowly.

### Scan throttling

BlueZ and macOS do not throttle scanning like Android, so a desktop node can
scan continuously — another reason to prefer a desktop relay over a phone.

### Reconnection after a dropout

When a peer disconnects without notice (out of range, Bluetooth off), tinygo
bluetooth fires `OnDisconnect`. The node removes it from its centrals and
reconnects when the peer shows up in the scan again, at most once per address
every 2 seconds by default (`RELAY_NODE_RECONNECT_BACKOFF`).

## Testing

### Unit tests

`internal/protocol` and `internal/dedup` are tested with deterministic vectors,
without BLE: `make test` or `go test ./...`.

### Integration with real BLE

A smoke test that runs two node instances against each other needs two
physical Bluetooth adapters on the same machine (a USB dongle plus the built-in
one, for example). Planned for v0.2.

### Checking from the mobile app

Open the app and go to Settings → Statistics: "Relayed packets" goes up when a
node nearby is extending the mesh.
