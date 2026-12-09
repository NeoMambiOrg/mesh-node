// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2024-2026 Neo Mambi, LLC

// Package web serves a local HTTP dashboard with live statistics. It has no
// authentication and binds to 127.0.0.1 by default.
//
// The HTML is self-contained (no CDN, no JavaScript framework), so it works on
// an isolated network without internet.
package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/NeoMambiOrg/mesh-node/assets"
	"github.com/NeoMambiOrg/mesh-node/internal/stats"
)

type Server struct {
	addr  string
	stats *stats.Stats
	log   *slog.Logger
	http  *http.Server
}

func NewServer(addr string, st *stats.Stats, log *slog.Logger) *Server {
	return &Server{addr: addr, stats: st, log: log}
}

func (s *Server) Start() error {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.HandleFunc("/api/v1/stats", s.handleStatsJSON)
	mux.HandleFunc("/logo.png", s.handleLogo)
	mux.HandleFunc("/favicon.ico", s.handleLogo)
	mux.HandleFunc("/", s.handleIndex)

	s.http = &http.Server{
		Addr:              s.addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		if err := s.http.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.log.Error("web: server error", "err", err)
		}
	}()
	s.log.Info("web: dashboard listening", "addr", s.addr)
	return nil
}

func (s *Server) Stop(ctx context.Context) error {
	if s.http == nil {
		return nil
	}
	return s.http.Shutdown(ctx)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

func (s *Server) handleStatsJSON(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(s.stats.Snapshot())
}

func (s *Server) handleLogo(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeContent(w, r, "logo.png", time.Time{}, bytes.NewReader(assets.Logo))
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(indexHTML))
}

// indexHTML is self-contained, without external dependencies. Dark mode follows
// `prefers-color-scheme`; system fonts, generous spacing and an inline SVG
// throughput chart.
const indexHTML = `<!doctype html>
<html lang="es">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Neo Mambí Offline Chat - Mesh Node</title>
<link rel="icon" type="image/png" href="/logo.png">
<style>
  :root {
    color-scheme: light dark;
    --bg: #f6f7f9;
    --bg-card: #ffffff;
    --border: rgba(0,0,0,0.08);
    --text: #1a1f2c;
    --text-muted: #5e6677;
    --accent: #4a6cf7;
    --accent-soft: rgba(74,108,247,0.10);
    --ok: #16a34a;
    --warn: #d97706;
    --err: #dc2626;
    --grid-fg: rgba(0,0,0,0.05);
  }
  @media (prefers-color-scheme: dark) {
    :root {
      --bg: #0e1117;
      --bg-card: #161b22;
      --border: rgba(255,255,255,0.08);
      --text: #e6e8eb;
      --text-muted: #8b95a7;
      --accent: #7c9cff;
      --accent-soft: rgba(124,156,255,0.14);
      --ok: #22c55e;
      --warn: #f59e0b;
      --err: #ef4444;
      --grid-fg: rgba(255,255,255,0.05);
    }
  }
  * { box-sizing: border-box; }
  html, body { margin: 0; padding: 0; background: var(--bg); color: var(--text); }
  body {
    font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto,
                 Helvetica, Arial, sans-serif;
    font-size: 14px;
    line-height: 1.5;
    -webkit-font-smoothing: antialiased;
  }
  .container { max-width: 1100px; margin: 0 auto; padding: 32px 28px 64px; }

  header {
    display: flex; align-items: center; justify-content: space-between;
    margin-bottom: 24px;
  }
  .brand {
    display: flex; align-items: center; gap: 12px;
  }
  .logo {
    width: 40px; height: 40px; border-radius: 8px;
    object-fit: contain; display: block;
    background: #f1f3f7; padding: 4px;
    border: 1px solid var(--border);
  }
  @media (prefers-color-scheme: dark) {
    .logo { background: #e6e8ee; }
  }
  .title { font-size: 18px; font-weight: 600; letter-spacing: -0.2px; }
  .subtitle { font-size: 12px; color: var(--text-muted); margin-top: 1px; }

  .status-pill {
    display: inline-flex; align-items: center; gap: 8px;
    padding: 6px 12px; border-radius: 999px;
    background: var(--accent-soft); color: var(--accent);
    font-weight: 500; font-size: 12px;
  }
  .status-pill .dot {
    width: 8px; height: 8px; border-radius: 50%;
    background: var(--ok); box-shadow: 0 0 8px var(--ok);
    animation: pulse 2s infinite;
  }
  @keyframes pulse {
    0%, 100% { opacity: 1; }
    50% { opacity: 0.5; }
  }

  /* hero strip: uptime and total traffic */
  .hero {
    display: grid; grid-template-columns: 1.5fr 1fr 1fr; gap: 16px;
    margin-bottom: 24px;
  }
  .hero-card {
    background: var(--bg-card); border: 1px solid var(--border);
    border-radius: 12px; padding: 20px 22px;
  }
  .hero-card .label {
    font-size: 11px; color: var(--text-muted);
    text-transform: uppercase; letter-spacing: 0.6px; margin-bottom: 6px;
  }
  .hero-card .value {
    font-size: 28px; font-weight: 700; letter-spacing: -1px;
    font-variant-numeric: tabular-nums;
  }
  .hero-card .sub {
    font-size: 12px; color: var(--text-muted); margin-top: 4px;
  }

  /* 4-column metrics grid */
  section h2 {
    font-size: 13px; font-weight: 600; text-transform: uppercase;
    letter-spacing: 0.5px; color: var(--text-muted);
    margin: 32px 0 12px;
  }
  .grid {
    display: grid; grid-template-columns: repeat(4, 1fr); gap: 12px;
  }
  .card {
    background: var(--bg-card); border: 1px solid var(--border);
    border-radius: 10px; padding: 14px 16px;
    transition: transform 0.15s ease, border-color 0.15s ease;
  }
  .card:hover { border-color: var(--accent); transform: translateY(-1px); }
  .card .v {
    font-size: 22px; font-weight: 600; font-variant-numeric: tabular-nums;
    letter-spacing: -0.5px;
  }
  .card .l {
    font-size: 11px; color: var(--text-muted);
    text-transform: uppercase; letter-spacing: 0.5px;
    margin-top: 4px;
  }
  .card.success .v { color: var(--ok); }
  .card.warn    .v { color: var(--warn); }
  .card.err     .v { color: var(--err); }

  /* throughput micro-chart (SVG inline, ultra-simple) */
  .chart-wrap {
    background: var(--bg-card); border: 1px solid var(--border);
    border-radius: 12px; padding: 18px 20px;
    margin-top: 12px;
  }
  .chart-wrap header {
    margin: 0 0 8px; display: flex; align-items: baseline;
    justify-content: space-between;
  }
  .chart-wrap .label {
    font-size: 11px; color: var(--text-muted);
    text-transform: uppercase; letter-spacing: 0.6px;
  }
  .chart-wrap .now {
    font-size: 13px; font-variant-numeric: tabular-nums; color: var(--text);
  }
  #chart { width: 100%; height: 80px; }
  #chart .grid-line { stroke: var(--grid-fg); stroke-width: 1; }
  #chart .line { stroke: var(--accent); stroke-width: 2; fill: none; }
  #chart .area { fill: var(--accent-soft); }

  footer {
    margin-top: 32px; font-size: 11px; color: var(--text-muted);
    display: flex; justify-content: space-between; align-items: center;
  }
  footer a { color: var(--text-muted); text-decoration: none; border-bottom: 1px dotted var(--text-muted); }
  footer a:hover { color: var(--accent); border-color: var(--accent); }

  @media (max-width: 720px) {
    .grid { grid-template-columns: repeat(2, 1fr); }
    .hero { grid-template-columns: 1fr; }
  }
</style>
</head>
<body>
<div class="container">
  <header>
    <div class="brand">
      <img class="logo" src="/logo.png" alt="Neo Mambí Mesh">
      <div>
        <div class="title">Neo Mambí Offline Chat - Mesh Node</div>
        <div class="subtitle">Repetidor BLE local · sin descifrar · pasa-through</div>
      </div>
    </div>
    <div class="status-pill"><span class="dot"></span> activo</div>
  </header>

  <div class="hero">
    <div class="hero-card">
      <div class="label">Uptime</div>
      <div class="value" id="uptime">—</div>
      <div class="sub" id="uptime-sub">desde el arranque del proceso</div>
    </div>
    <div class="hero-card">
      <div class="label">Tráfico relayed</div>
      <div class="value" id="bytes-relay">—</div>
      <div class="sub" id="packets-relay-sub">paquetes retransmitidos a la mesh</div>
    </div>
    <div class="hero-card">
      <div class="label">Conexiones BLE</div>
      <div class="value" id="links">—</div>
      <div class="sub">centrals + peripheral subscribers</div>
    </div>
  </div>

  <div class="chart-wrap">
    <header>
      <span class="label">Throughput de salida (últimos 60 s)</span>
      <span class="now" id="rate-now">— B/s</span>
    </header>
    <svg id="chart" viewBox="0 0 600 80" preserveAspectRatio="none">
      <line class="grid-line" x1="0" y1="20" x2="600" y2="20"/>
      <line class="grid-line" x1="0" y1="40" x2="600" y2="40"/>
      <line class="grid-line" x1="0" y1="60" x2="600" y2="60"/>
      <path id="area" class="area" d=""/>
      <path id="line" class="line" d=""/>
    </svg>
  </div>

  <section>
    <h2>Contadores</h2>
    <div class="grid">
      <div class="card"><div class="v" id="packets-rx">—</div><div class="l">recibidos</div></div>
      <div class="card success"><div class="v" id="packets-relay">—</div><div class="l">retransmitidos</div></div>
      <div class="card warn"><div class="v" id="packets-dup">—</div><div class="l">duplicados</div></div>
      <div class="card warn"><div class="v" id="packets-ttl">—</div><div class="l">TTL expirado</div></div>
      <div class="card err"><div class="v" id="packets-mal">—</div><div class="l">malformados</div></div>
      <div class="card warn"><div class="v" id="packets-window">—</div><div class="l">fuera de ventana</div></div>
      <div class="card"><div class="v" id="bytes-rx">—</div><div class="l">bytes recibidos</div></div>
      <div class="card"><div class="v" id="dedup">—</div><div class="l">dedup activo</div></div>
    </div>
  </section>

  <footer>
    <span>Auto-refresh cada 2 s · datos en <a href="/api/v1/stats">/api/v1/stats</a></span>
    <span id="last-update">—</span>
  </footer>
</div>

<script>
  function fmtBytes(b) {
    if (b < 1024) return b + ' B';
    if (b < 1024*1024) return (b/1024).toFixed(1) + ' KB';
    if (b < 1024*1024*1024) return (b/(1024*1024)).toFixed(2) + ' MB';
    return (b/(1024*1024*1024)).toFixed(2) + ' GB';
  }
  function fmtNum(n) {
    return n.toLocaleString('es');
  }
  function fmtUptime(secs) {
    const d = Math.floor(secs/86400);
    const h = Math.floor((secs%86400)/3600);
    const m = Math.floor((secs%3600)/60);
    const s = secs%60;
    if (d > 0) return d + 'd ' + h + 'h';
    if (h > 0) return h + 'h ' + m + 'm';
    if (m > 0) return m + 'm ' + s + 's';
    return s + 's';
  }

  const N_SAMPLES = 60;
  const samples = new Array(N_SAMPLES).fill(0);
  let lastBytes = null;

  function pushSample(bytesRelay) {
    if (lastBytes !== null) {
      const dt = bytesRelay - lastBytes;
      samples.shift();
      samples.push(Math.max(0, dt));
    }
    lastBytes = bytesRelay;
    drawChart();
    const now = samples[samples.length-1] || 0;
    document.getElementById('rate-now').textContent = fmtBytes(now) + '/s';
  }
  function drawChart() {
    const max = Math.max.apply(null, samples) || 1;
    const w = 600, h = 80;
    const step = w / (N_SAMPLES-1);
    let line = '', area = '';
    for (let i=0; i<N_SAMPLES; i++) {
      const x = i * step;
      const y = h - (samples[i] / max) * (h - 6) - 3;
      line += (i === 0 ? 'M' : 'L') + x.toFixed(1) + ' ' + y.toFixed(1) + ' ';
    }
    area = line + 'L' + w + ' ' + h + ' L0 ' + h + ' Z';
    document.getElementById('line').setAttribute('d', line);
    document.getElementById('area').setAttribute('d', area);
  }

  async function tick() {
    try {
      const r = await fetch('/api/v1/stats');
      const s = await r.json();
      document.getElementById('uptime').textContent = fmtUptime(s.uptime_seconds);
      document.getElementById('bytes-relay').textContent = fmtBytes(s.bytes_relay_total);
      document.getElementById('packets-relay-sub').textContent =
        fmtNum(s.packets_relay_total) + ' paquetes retransmitidos';
      document.getElementById('links').textContent =
        (s.links_central + s.links_peripheral);
      document.getElementById('packets-rx').textContent = fmtNum(s.packets_rx_total);
      document.getElementById('packets-relay').textContent = fmtNum(s.packets_relay_total);
      document.getElementById('packets-dup').textContent = fmtNum(s.packets_dup_drop);
      document.getElementById('packets-ttl').textContent = fmtNum(s.packets_ttl_expired);
      document.getElementById('packets-mal').textContent = fmtNum(s.packets_malformed);
      document.getElementById('packets-window').textContent = fmtNum(s.packets_out_of_window);
      document.getElementById('bytes-rx').textContent = fmtBytes(s.bytes_rx_total);
      document.getElementById('dedup').textContent = fmtNum(s.dedup_size);
      document.getElementById('last-update').textContent =
        'actualizado ' + new Date().toLocaleTimeString('es');
      pushSample(s.bytes_relay_total);
    } catch (e) {
      document.getElementById('last-update').textContent = 'sin conexión con el nodo';
    }
  }
  tick(); setInterval(tick, 2000);
</script>
</body>
</html>
`
