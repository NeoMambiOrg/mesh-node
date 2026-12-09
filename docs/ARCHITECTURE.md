# mesh-node architecture

## One-minute view

```
                  ┌───────────────────────┐
   phone A        │      mesh-node         │       phone C
   ┌─────┐  BLE   │                        │ BLE  ┌─────┐
   │ APP │ ◀──────┼─ Central + Peripheral ─┼────▶ │ APP │
   └─────┘        │      ╱           ╲     │      └─────┘
                  │     ╱ Dedup       ╲    │
                  │    ╱  Relay        ╲   │
                  │   ╱   TTL−1         ╲  │
                  │  ╱    Fan-out        ╲ │
                  └────────────────────────┘
                           │  ▲
                  optional │  │ HTTP /healthz, /api/v1/stats, /
                           ▼  │
                       127.0.0.1:8088  (local dashboard)
```

The node is **invisible** as a chat peer: it does not announce itself, decrypt
anything or take part in Noise sessions. Phones see it as "another device
advertising the SERVICE_UUID" and connect to it or receive from it. It is a
pass-through.

## Components

```
cmd/relay-node/main.go
    ↓ creates
┌──────────────────────────────────────────────────────────────┐
│  internal/mesh.Service                                       │
│  ├─ runs the cycle: receive → dedup → ttl-1 → broadcast      │
│  ├─ keeps the set of seen packets (internal/dedup)           │
│  └─ updates counters (internal/stats)                        │
└──────────────────────────────────────────────────────────────┘
        │              ▲                       │
        ▼              │                       ▼
┌─────────────────┐  ┌───────────────────┐  ┌────────────────────┐
│ internal/ble.   │  │ internal/protocol │  │ internal/web       │
│ Transport       │  │ codec + types     │  │ HTTP dashboard     │
│ (TinyGo)        │  └───────────────────┘  └────────────────────┘
│ - Scan/Connect  │
│ - Advertise +   │
│   GATT server   │
└─────────────────┘
        ▲
        │ syscalls
        ▼
   BlueZ / CoreBluetooth / WinRT
```

### `internal/protocol`

A pure `BitchatPacket` codec. No runtime dependencies beyond the standard
library (`crypto/sha256`, `compress/zlib`, `encoding/binary`). Tested with
byte-for-byte vectors against the output of the Kotlin client.

Exports:
- `Packet` (a struct with every field)
- `Encode(p Packet) ([]byte, error)` and `Decode(b []byte) (Packet, error)`
- `PacketID(p Packet) [16]byte`
- the `MessageType` enum and `IsValidType`
- `Flag*` constants
- `DefaultTTL`, `HeaderLenV2`, etc.

### `internal/dedup`

LRU + TTL. When a packet arrives, `Seen(packetID)` returns `false` the first
time and remembers it for `dedupTTL` (90 s by default). Built on a
`map[[16]byte]time.Time`, a mutex and a periodic janitor, with a bounded
capacity so it cannot grow without limit.

```go
type Dedup struct { ... }
func New(ttl time.Duration, cap int) *Dedup
func (d *Dedup) Seen(id [16]byte) bool   // true = duplicate (drop)
```

### `internal/ble`

A `Transport` abstraction that hides the BLE library:

```go
type Transport interface {
    // Every received BitchatPacket shows up here, with an opaque link that
    // identifies its origin so the relay does not send it back.
    Incoming() <-chan Frame
    // Live list of open links, used to exclude the origin on fan-out.
    Links() []string
    // Broadcast to every link except excludeLinkID.
    Broadcast(bytes []byte, excludeLinkID string)
    Start(ctx context.Context) error
    Stop()
}

type Frame struct {
    LinkID string
    Bytes  []byte
}
```

The implementation (`tinygo_transport.go`) uses
[`tinygo.org/x/bluetooth`](https://github.com/tinygo-org/bluetooth) and keeps two
roles:

- **Central:** scans for the `SERVICE_UUID`, connects to discovered peers,
  subscribes to `TX_CHARACTERISTIC` (notify) and writes to
  `RX_CHARACTERISTIC` to send.
- **Peripheral:** registers the service on the local adapter, advertises,
  turns writes on `RX` into `Frame` events and notifies on `TX`.

### `internal/mesh.Service`

The core loop:

```go
for frame := range transport.Incoming() {
    packet, err := protocol.Decode(frame.Bytes)
    if err != nil          { stats.MalformedInc(); continue }
    if !timestampOK(packet){ stats.OutOfWindowInc(); continue }

    id := protocol.PacketID(packet)
    if dedup.Seen(id)      { stats.DupDropInc(); continue }

    stats.PacketsRxInc(len(frame.Bytes))

    if packet.TTL > 0 {
        packet.TTL--
        out, _ := protocol.Encode(packet)
        transport.Broadcast(out, frame.LinkID)
        stats.PacketsRelayInc(len(out))
    } else {
        stats.TTLExpiredInc()
    }
}
```

There is no separate fan-out buffer (`Transport.Broadcast` absorbs it) and no
store-and-forward: the node assumes that a peer holding a message for someone
absent keeps it. Capping packets at TTL ≤ 7 limits amplification.

### `internal/stats`

Atomic counters for the dashboard, one `atomic.Int64` each, totals since start
(no time series).

```
packets_rx_total      uint64
packets_relay_total   uint64
packets_dup_drop      uint64
packets_malformed     uint64
packets_ttl_expired   uint64
bytes_rx_total        uint64
bytes_relay_total     uint64
links_central         int
links_peripheral      int
uptime_seconds        int64
```

### `internal/web`

A small local HTTP dashboard:

```
GET /              →  static HTML with auto refresh
GET /api/v1/stats  →  JSON with every counter
GET /healthz       →  200 OK, plain text
```

It binds to `127.0.0.1:8088` by default (loopback only). Put a reverse proxy in
front of it for remote access.

## Concurrency

All goroutines hang off a root `context.Context` cancelled by `SIGINT`/`SIGTERM`:

```
main goroutine          ──── control loop ←─── signal handler
    ├─ ble.transport.Start            (scan loop)
    │   ├─ N goroutines per connected device (GATT reads)
    │   └─ M goroutines per pending GATT write
    ├─ mesh.Service.Run               (consumes Incoming, relays)
    ├─ dedup janitor                  (drops old entries every 30 s)
    └─ web.Serve                      (HTTP server)
```

Channels carry the packet flow, `atomic.*` the counters, and a single
`sync.Mutex` guards the dedup LRU.

## Deliberately not implemented

- **GCS sync filter / REQUEST_SYNC:** the node always broadcasts to every
  neighbour. Less efficient in very dense meshes, but simpler. Worth adding if
  a mesh grows past ~20 nodes and saturates.
- **Store-and-forward:** if a packet's direct recipient is not connected at
  that moment, the packet is lost here. The mobile app does keep packets
  (90 s).
- **Per-sender anti-spam:** any `SenderID` can currently flood the node. Add a
  rate limit per sender id if abuse shows up.
- **Prometheus / OpenTelemetry:** the local dashboard covers the basics. Export
  metrics if a fleet of nodes is deployed.

## Explicit design decisions

1. **Opaque pass-through.** The node does not understand content. It keeps
   working when the app changes the `NoisePayload.Type` byte, and it cannot be
   used as a traffic inspection point.
2. **No chat identity.** No ANNOUNCEs, no static Noise key. Peers see a generic
   BLE node that accepts connections — a repeater that adds no noise to users'
   "Nearby" lists.
3. **TinyGo bluetooth as the only BLE library.** Three operating systems
   without native code. The price is a limited peripheral API on Windows (see
   `BLE.md`), acceptable for the target.
4. **Stateless and restartable.** Nothing is persisted except logs. If the
   process dies and restarts, the mesh keeps working; it just loses this relay
   during the downtime.
