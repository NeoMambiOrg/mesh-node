# Wire protocol — BitchatPacket

The binary format that travels over BLE in the Neo Mambí mesh. It is the
format implemented by the mobile app (`BinaryProtocol.kt` in
[freedom-mesh](https://github.com/NeoMambiOrg/freedom-mesh)), which follows
[bitchat](https://github.com/permissionlesstech/bitchat). This Go node
reproduces it byte for byte so that it is indistinguishable from a phone doing
relay.

Changing anything here **breaks compatibility with deployed apps**. Any change
has to bump the version (section 1).

---

## 0. Notation

- Multi-byte integers are **big-endian**.
- Sizes are in bytes.
- Hex literals use `0x`. Strings are UTF-8 without BOM.

## 1. Protocol versions

```
PROTOCOL_VERSION_V1 = 0x01    (legacy, decoded only)
PROTOCOL_VERSION_V2 = 0x02    (current, always produced)
```

The only difference is the width of `PayloadLen`:

| Field | v1 | v2 |
|---|---|---|
| `PayloadLen` | `uint16` (2 bytes) | `uint32` (4 bytes) |
| Header size | 13 bytes | 15 bytes |
| `HAS_ROUTE` flag | ❌ | ✅ |

The node **accepts v1 and v2** when decoding and **always emits v2**, like the
current app.

## 2. Header

```
┌──────────┬──────────┬──────────┬─────────────────────────────┬──────────┬─────────────────────┐
│ Version  │ Type     │ TTL      │ Timestamp (ms epoch, 8 BE)  │ Flags    │ PayloadLen (2 or 4) │
│ 1 byte   │ 1 byte   │ 1 byte   │ 8 bytes                     │ 1 byte   │ v1=2 / v2=4 (BE)    │
└──────────┴──────────┴──────────┴─────────────────────────────┴──────────┴─────────────────────┘
```

### 2.1 Type (MessageType)

```
0x01  ANNOUNCE          "I am here, these are my public keys"
0x02  MESSAGE           plain broadcast text (legacy, rarely used)
0x03  LEAVE             "I am leaving"
0x10  NOISE_HANDSHAKE   message 1/2/3 of the Noise XX handshake
0x11  NOISE_ENCRYPTED   Noise-encrypted payload (private chats)
0x20  FRAGMENT          one part of a fragmented large payload
0x21  REQUEST_SYNC      asks a peer for its GCS filter (differential sync)
0x22  FILE_TRANSFER     attachment (image/audio)
```

The node **does not decode the content** of any type; it only routes them. The
type byte is used for logging and metrics.

### 2.2 TTL

`uint8`, remaining hops. Default when emitting: `0x07` (7 hops). Every relay
decrements it by one. At 0 the receiver processes the packet but does **not**
forward it. Together with deduplication it prevents broadcast storms.

### 2.3 Timestamp

`uint64`, milliseconds since the Unix epoch (UTC). Used for:

- drift tolerance: receivers drop packets with `|now - ts|` outside the window
  (120 s in the past, 30 s in the future);
- the `packetId` (section 4).

Keep the node's clock synchronised (NTP/chrony), or it will drop packets.

### 2.4 Flags

```
0x01  HAS_RECIPIENT     a RecipientID(8) follows the SenderID
0x02  HAS_SIGNATURE     64 bytes of Ed25519 signature at the end
0x04  IS_COMPRESSED     the payload is zlib-compressed
0x08  HAS_ROUTE         a Route (count(1) + N*8) follows the recipient
                        (v2 only; set on v1 = error, drop)
0x10..0x80              reserved; set = decoder error
```

### 2.5 PayloadLen

The number of payload bytes **on the wire**: when `IS_COMPRESSED` is set,
these are the compressed bytes. The receiver reads exactly `PayloadLen` bytes
and then decompresses them. v1 uses `uint16` (max 65 535), v2 `uint32`
(limited in practice by the BLE MTU and fragmentation).

## 3. Body (after the header)

In this exact order:

```
1.  SenderID                   8 bytes                    always
2.  RecipientID                8 bytes                    if HAS_RECIPIENT
3.  RouteCount + Hops          1 + N*8 bytes              if HAS_ROUTE (v2)
4.  Payload                    PayloadLen bytes           always
5.  Signature                  64 bytes                   if HAS_SIGNATURE
```

### 3.1 SenderID / RecipientID

8 opaque bytes. In the app the `peer_id` is random per BLE session (it rotates
for privacy). The node has no chat peer id, but it does keep a technical one so
it never relays its own packets back in a loop: 8 random bytes generated at
start (or `RELAY_NODE_NODE_ID`).

### 3.2 Route (HAS_ROUTE, v2 only)

An optional list of intermediate peers:

```
RouteCount  uint8       0..255
Hop[0]      8 bytes     peer_id of the first hop
Hop[1]      8 bytes     peer_id of the second hop
...
```

Not used yet (the mesh broadcasts); reserved for directed routing. The node
decodes it correctly so it does not break packets that carry it, and passes it
through.

### 3.3 Payload

`PayloadLen` bytes; zlib (RFC 1950) when `IS_COMPRESSED` is set. The sender
compresses when the original payload is larger than 256 bytes and the zlib
output is smaller.

### 3.4 Signature

64 bytes of Ed25519. Phones do not verify signatures of packets they only
relay, and neither does the node: it passes the signature through.

## 4. PacketID

A 16-byte opaque identifier used for deduplication:

```
packetId = SHA-256(Type || SenderID || Timestamp(8 BE) || Payload)[0:16]
```

`TTL` and `Flags` are **not** hashed, so two relays that saw the same packet
with different TTLs deduplicate it as the same packet. The hashed `Payload` is
the **decompressed** one, so relays with different compression choices agree.

## 5. Constants

```go
const (
    ProtocolVersionV1      = 0x01
    ProtocolVersionV2      = 0x02
    ProtocolVersionCurrent = ProtocolVersionV2

    HeaderLenV1 = 13
    HeaderLenV2 = 15

    PeerIDSize    = 8
    PacketIDSize  = 16
    SignatureSize = 64

    DefaultTTL = 7

    PayloadCompressionMin = 256

    TimestampPastToleranceMs   = 120_000
    TimestampFutureToleranceMs = 30_000
)

const (
    FlagHasRecipient byte = 0x01
    FlagHasSignature byte = 0x02
    FlagIsCompressed byte = 0x04
    FlagHasRoute     byte = 0x08
)

const (
    MsgAnnounce        byte = 0x01
    MsgMessage         byte = 0x02
    MsgLeave           byte = 0x03
    MsgNoiseHandshake  byte = 0x10
    MsgNoiseEncrypted  byte = 0x11
    MsgFragment        byte = 0x20
    MsgRequestSync     byte = 0x21
    MsgFileTransfer    byte = 0x22
)
```

## 6. BLE transport

An encoded `BitchatPacket` travels over BLE as follows:

- **Service UUID:** `6e400001-b5a3-f393-e0a9-e50e24dcca9e` (Nordic UART).
- **TX characteristic** `6e400002-…`: `notify` — the server sends packets.
- **RX characteristic** `6e400003-…`: `write` (with response) — the client
  sends packets.
- **CCCD descriptor** `00002902-…`: enables notifications.

Each packet goes as **one** GATT write/notify if it fits in `MTU - 3` bytes.
Larger ones are **fragmented** by the sender into `FRAGMENT (0x20)` packets and
reassembled by the receiver. The node does not reassemble: each fragment is an
independent packet with its own deduplication.

Recommended MTU: 512.

## 7. Worked example

Bytes received over BLE (hex):

```
02 10 07 0000019e2bc4c5a4 01 00000020
5ec221f70058a1c0
1db301f87260ec30
df66da59a6c92af755a17de455ee93e2178adcdfdab574e6dce516f81e802371
```

| Offset | Bytes | Field | Value |
|---|---|---|---|
| 0 | `02` | Version | v2 |
| 1 | `10` | Type | NOISE_HANDSHAKE (0x10) |
| 2 | `07` | TTL | 7 hops |
| 3..10 | `0000019e2bc4c5a4` | Timestamp | 1 778 850 764 708 ms (2026-05-15) |
| 11 | `01` | Flags | HAS_RECIPIENT |
| 12..15 | `00000020` | PayloadLen | 32 bytes |
| 16..23 | `5ec221f70058a1c0` | SenderID | |
| 24..31 | `1db301f87260ec30` | RecipientID | (because of HAS_RECIPIENT) |
| 32..63 | `df66…` | Payload | 32 bytes (Noise message 1: just the ephemeral `e`) |

PacketId = `SHA-256(0x10 || sender(8) || ts(8) || payload(32))[:16]`.
