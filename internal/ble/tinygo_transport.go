// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2024-2026 Neo Mambi, LLC

package ble

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"tinygo.org/x/bluetooth"
)

// TinygoTransport implements Transport with tinygo.org/x/bluetooth.
//
// It keeps two roles active at once:
//   - Central: scans for the ServiceUUID and connects to discovered devices.
//   - Peripheral: registers the GATT service and advertises.
//
// It is safe for concurrent use. Operations on one device are serialised with
// a mutex; the Broadcast fan-out runs in parallel.
type TinygoTransport struct {
	log     *slog.Logger
	adapter *bluetooth.Adapter

	mu          sync.RWMutex
	centrals    map[string]*centralLink    // key = device address
	peripherals map[string]*peripheralLink // key = central id (MAC)
	stopped     bool

	scanInterval     time.Duration
	reconnectBackoff time.Duration
	maxPeers         int

	// reconnectAttempt records the last attempt, for throttling.
	reconnectMu     sync.Mutex
	lastReconnectAt map[string]time.Time

	incoming chan Frame
	stop     chan struct{}
}

// centralLink is an outgoing connection from us to a peer.
type centralLink struct {
	device bluetooth.Device
	tx, rx bluetooth.DeviceCharacteristic
	addr   string
}

// peripheralLink is a central that subscribed to us.
type peripheralLink struct {
	id string
}

// Config controls the transport.
type Config struct {
	Logger           *slog.Logger
	ScanInterval     time.Duration
	ReconnectBackoff time.Duration
	MaxPeers         int
}

// NewTinygoTransport creates the transport without starting BLE; Start does
// that.
func NewTinygoTransport(cfg Config) *TinygoTransport {
	log := cfg.Logger
	if log == nil {
		log = slog.Default()
	}
	if cfg.ScanInterval == 0 {
		cfg.ScanInterval = 30 * time.Second
	}
	if cfg.ReconnectBackoff == 0 {
		cfg.ReconnectBackoff = 2 * time.Second
	}
	if cfg.MaxPeers == 0 {
		cfg.MaxPeers = 8
	}
	return &TinygoTransport{
		log:              log,
		adapter:          bluetooth.DefaultAdapter,
		centrals:         make(map[string]*centralLink),
		peripherals:      make(map[string]*peripheralLink),
		lastReconnectAt:  make(map[string]time.Time),
		scanInterval:     cfg.ScanInterval,
		reconnectBackoff: cfg.ReconnectBackoff,
		maxPeers:         cfg.MaxPeers,
		incoming:         make(chan Frame, 256),
		stop:             make(chan struct{}),
	}
}

// Start begins scanning and advertising. It blocks until the adapter is ready
// and the roles are initialised; scanning and accepting then run in their own
// goroutines until Stop.
func (t *TinygoTransport) Start(ctx context.Context) error {
	if err := t.adapter.Enable(); err != nil {
		return fmt.Errorf("ble: enable adapter: %w", err)
	}

	// Peripheral first: register the service before advertising.
	if err := t.startPeripheral(); err != nil {
		t.log.Warn("ble: peripheral role unavailable (Windows?)", "err", err)
		// Do not abort: on Windows the peripheral role is unavailable and the
		// central role is still useful ("sink" mode).
	}

	// Central: scan loop in its own goroutine.
	go t.scanLoop(ctx)

	return nil
}

// Stop shuts down cleanly.
func (t *TinygoTransport) Stop() {
	t.mu.Lock()
	if t.stopped {
		t.mu.Unlock()
		return
	}
	t.stopped = true
	close(t.stop)
	t.mu.Unlock()

	_ = t.adapter.StopScan()

	// Disconnect centrals.
	t.mu.Lock()
	for addr, link := range t.centrals {
		_ = link.device.Disconnect()
		delete(t.centrals, addr)
	}
	t.mu.Unlock()

	close(t.incoming)
}

// Incoming exposes the channel of incoming frames.
func (t *TinygoTransport) Incoming() <-chan Frame { return t.incoming }

// Links returns a snapshot of the active link ids.
func (t *TinygoTransport) Links() []string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := make([]string, 0, len(t.centrals)+len(t.peripherals))
	for addr := range t.centrals {
		out = append(out, LinkCentralPrefix+addr)
	}
	for id := range t.peripherals {
		out = append(out, LinkPeripheralPrefix+id)
	}
	return out
}

// Broadcast sends bytes to every link except the excluded one. Writes run in
// parallel; individual errors are only logged.
func (t *TinygoTransport) Broadcast(bytes []byte, excludeLinkID string) {
	t.mu.RLock()
	centralsCopy := make(map[string]*centralLink, len(t.centrals))
	for k, v := range t.centrals {
		centralsCopy[k] = v
	}
	t.mu.RUnlock()

	for addr, link := range centralsCopy {
		linkID := LinkCentralPrefix + addr
		if linkID == excludeLinkID {
			continue
		}
		go func(l *centralLink, lid string) {
			if _, err := l.rx.WriteWithoutResponse(bytes); err != nil {
				t.log.Debug("ble: write central failed", "link", lid, "err", err)
			}
		}(link, linkID)
	}

	// Peripheral: notify subscribed centrals. tinygo exposes this through the
	// TX characteristic: in the peripheral role Characteristic.Write([]byte)
	// notifies every subscriber (see startPeripheral).
	t.notifyPeripheralSubscribers(bytes, excludeLinkID)
}

// ---------- Internals ----------

func (t *TinygoTransport) scanLoop(ctx context.Context) {
	defer t.log.Info("ble: scan loop exited")
	for {
		if t.isStopped() {
			return
		}
		// scanInterval bounds how long a scan runs before it is restarted. A
		// separate timer is used instead of WithTimeout because Scan() is
		// synchronous and ends when StopScan() is called from outside.
		stopScan := time.AfterFunc(t.scanInterval, func() {
			_ = t.adapter.StopScan()
		})
		err := t.adapter.Scan(func(adapter *bluetooth.Adapter, dev bluetooth.ScanResult) {
			if !dev.HasServiceUUID(mustParseUUID(ServiceUUID)) {
				return
			}
			addr := dev.Address.String()
			if t.knowsCentral(addr) || !t.canTakeAnotherPeer() {
				return
			}
			if !t.canRetryReconnect(addr) {
				return
			}
			// Connect in a separate goroutine so the scan callback is not
			// blocked.
			go t.connectAndSubscribe(addr, dev)
		})
		stopScan.Stop()
		_ = err // Scan returns an error when cancelled; restart it.

		// Short pause before restarting the scan (avoids thrashing).
		select {
		case <-t.stop:
			return
		case <-ctx.Done():
			return
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func (t *TinygoTransport) connectAndSubscribe(addr string, sr bluetooth.ScanResult) {
	// Safety net: tinygo bluetooth v0.13 can return a Device with nil internal
	// pointers when the peer disconnects between connect and discover (see
	// gap_darwin.go:137). Calling a method on it would crash the process.
	defer func() {
		if r := recover(); r != nil {
			t.log.Warn("ble: panic in connectAndSubscribe; dropping peer", "addr", addr, "panic", r)
			t.mu.Lock()
			delete(t.centrals, addr)
			t.mu.Unlock()
		}
	}()

	t.mu.Lock()
	if _, exists := t.centrals[addr]; exists {
		t.mu.Unlock()
		return
	}
	t.mu.Unlock()

	t.reconnectMu.Lock()
	t.lastReconnectAt[addr] = time.Now()
	t.reconnectMu.Unlock()

	t.log.Debug("ble: connecting", "addr", addr)

	device, err := t.adapter.Connect(sr.Address, bluetooth.ConnectionParams{})
	if err != nil {
		t.log.Debug("ble: connect failed", "addr", addr, "err", err)
		return
	}
	// Workaround: on darwin, Connect can return a zero Device (deviceInternal
	// == nil) without an error when the peer disconnects immediately. See
	// zeroDevice in device_darwin.go.
	if zeroDevice(device) {
		t.log.Debug("ble: connect returned zero Device (peer disconnected mid-connect)", "addr", addr)
		return
	}

	services, err := device.DiscoverServices([]bluetooth.UUID{mustParseUUID(ServiceUUID)})
	if err != nil || len(services) == 0 {
		_ = device.Disconnect()
		t.log.Debug("ble: service discovery failed", "addr", addr, "err", err)
		return
	}

	chars, err := services[0].DiscoverCharacteristics([]bluetooth.UUID{
		mustParseUUID(TxCharUUID),
		mustParseUUID(RxCharUUID),
	})
	if err != nil || len(chars) < 2 {
		_ = device.Disconnect()
		t.log.Debug("ble: char discovery failed", "addr", addr, "err", err)
		return
	}

	var tx, rx bluetooth.DeviceCharacteristic
	for _, c := range chars {
		if c.UUID() == mustParseUUID(TxCharUUID) {
			tx = c
		} else if c.UUID() == mustParseUUID(RxCharUUID) {
			rx = c
		}
	}

	link := &centralLink{device: device, tx: tx, rx: rx, addr: addr}
	t.mu.Lock()
	t.centrals[addr] = link
	t.mu.Unlock()
	t.log.Info("ble: central link ready", "addr", addr)

	// Subscribe to TX notifications.
	err = tx.EnableNotifications(func(buf []byte) {
		// Copy the bytes: tinygo reuses the buffer.
		cp := make([]byte, len(buf))
		copy(cp, buf)
		select {
		case t.incoming <- Frame{LinkID: LinkCentralPrefix + addr, Bytes: cp}:
		default:
			t.log.Warn("ble: incoming channel full, dropping frame", "link", addr)
		}
	})
	if err != nil {
		t.log.Warn("ble: enable notifications failed", "addr", addr, "err", err)
	}
}

// startPeripheral registers the GATT service and starts advertising.
//
// ⚠ Status in v0.1.0: this returns an error. The current tinygo.org/x/bluetooth
// (v0.13) does not expose `AddService` / `DefaultAdvertisement` on the macOS
// adapter — they exist for Linux/BlueZ and microcontrollers, not for
// CoreBluetooth or Windows in this release.
//
// So the node runs **central-only**: it hears every nearby peer and connects
// to it as a client, but does not advertise, so peers cannot connect to it
// first. That is acceptable while the central path works, which is what
// extends the mesh.
//
// Plan:
//
//  1. Move to tinygo bluetooth >= v0.14 (or whichever adds macOS peripheral).
//  2. Or write native wrappers per OS behind build tags:
//     - linux: BlueZ over D-Bus (github.com/godbus/dbus),
//     - macOS: cgo to CoreBluetooth (CBPeripheralManager),
//     - windows: stays central-only (OS limitation).
//  3. Move the peripheral code to files with build tags and keep this stub as
//     the fallback.
//
// See "Platform details" in docs/BLE.md.
func (t *TinygoTransport) startPeripheral() error {
	return fmt.Errorf("peripheral role not implemented in v0.1.0 (central-only mode)")
}

// notifyPeripheralSubscribers sends the bytes through the TX characteristic.
// In tinygo, writing a server-side Characteristic notifies every subscriber,
// so there is no need to iterate.
func (t *TinygoTransport) notifyPeripheralSubscribers(bytes []byte, excludeLinkID string) {
	_ = bytes
	_ = excludeLinkID
	// TODO(v0.2): keep a reference to the server-side TX Characteristic to
	// call Write(). Until then packets are not pushed to subscribed centrals;
	// the main path (relaying through our own central connections) is
	// unaffected.
}

func (t *TinygoTransport) isStopped() bool {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.stopped
}

func (t *TinygoTransport) knowsCentral(addr string) bool {
	t.mu.RLock()
	defer t.mu.RUnlock()
	_, ok := t.centrals[addr]
	return ok
}

func (t *TinygoTransport) canTakeAnotherPeer() bool {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return len(t.centrals) < t.maxPeers
}

func (t *TinygoTransport) canRetryReconnect(addr string) bool {
	t.reconnectMu.Lock()
	defer t.reconnectMu.Unlock()
	last, ok := t.lastReconnectAt[addr]
	if !ok {
		return true
	}
	return time.Since(last) >= t.reconnectBackoff
}

func mustParseUUID(s string) bluetooth.UUID {
	u, err := bluetooth.ParseUUID(s)
	if err != nil {
		panic("ble: invalid hardcoded UUID " + s + ": " + err.Error())
	}
	return u
}
