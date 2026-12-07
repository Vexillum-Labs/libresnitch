<script lang="ts">
  import { getBackend } from "../lib/wails";

  let { connections = [] }: {
    connections?: any[];
  } = $props();

  let canvas: HTMLCanvasElement;
  let countries: any[] = [];
  let loaded = false;

  let home: { lat: number; lon: number } | null = $state(null);
  let markers: Map<string, { lat: number; lon: number; color: string; conns: any[] }> = $state(new Map());
  let allowedCount = $state(0);
  let blockedCount = $state(0);

  let zoom = $state(1);
  let centerLon = $state(0);
  let centerLat = $state(20);
  let dragging = false;
  let dragStart: { x: number; y: number } | null = null;
  let dragCenter: { lon: number; lat: number } | null = null;

  let resolvedIPs = new Set<string>();
  let pendingBatch: string[] = [];
  let batchTimer: number | null = null;

  async function init() {
    try {
      const resp = await fetch("/world_map.json");
      countries = await resp.json();
      loaded = true;
      draw();
    } catch {
      loaded = true;
      draw();
    }

    const api = getBackend();
    if (api) {
      try {
        const h = await api.GeoLookupHome();
        if (h) {
          home = { lat: h.lat as number, lon: h.lon as number };
          draw();
        }
      } catch {}
    }
  }

  $effect(() => {
    if (!canvas) return;
    init();
    const obs = new ResizeObserver(() => draw());
    obs.observe(canvas.parentElement!);
    return () => obs.disconnect();
  });

  $effect(() => {
    if (!loaded) return;
    const newIPs: string[] = [];
    for (const conn of connections) {
      const ip = conn.dst_ip;
      if (ip && !resolvedIPs.has(ip)) {
        resolvedIPs.add(ip);
        newIPs.push(ip);
      }
    }
    if (newIPs.length > 0) {
      pendingBatch.push(...newIPs);
      if (!batchTimer) {
        batchTimer = window.setTimeout(flushBatch, 200);
      }
    }
  });

  async function flushBatch() {
    batchTimer = null;
    if (pendingBatch.length === 0) return;
    const batch = pendingBatch.splice(0, 100);
    const api = getBackend();
    if (!api) return;
    try {
      const results = await api.GeoLookupBatch(batch);
      if (!results) return;
      for (const conn of connections) {
        const ip = conn.dst_ip;
        const geo = results[ip];
        if (!geo) continue;
        const lat = geo.lat as number;
        const lon = geo.lon as number;
        const key = `${lat.toFixed(2)},${lon.toFixed(2)}`;
        const isBlocked = conn.verdict?.toLowerCase().includes("deny") ||
                          conn.verdict?.toLowerCase().includes("drop");
        const color = isBlocked ? "#f38ba8" : "#a6e3a1";

        if (isBlocked) blockedCount++;
        else allowedCount++;

        const existing = markers.get(key);
        if (existing) {
          existing.conns.push({
            process: conn.process?.comm || conn.process?.path || "?",
            dst: conn.dst_host || ip,
            action: conn.verdict || "allow",
            ip,
            city: geo.city || "",
            country: geo.country || "",
          });
          existing.color = color;
        } else {
          markers.set(key, {
            lat, lon, color,
            conns: [{
              process: conn.process?.comm || conn.process?.path || "?",
              dst: conn.dst_host || ip,
              action: conn.verdict || "allow",
              ip,
              city: geo.city || "",
              country: geo.country || "",
            }],
          });
        }
      }
      markers = markers;
      draw();
    } catch {}
    if (pendingBatch.length > 0) {
      batchTimer = window.setTimeout(flushBatch, 200);
    }
  }

  function viewport() {
    const lonSpan = 360 / zoom;
    const latSpan = 180 / zoom;
    return {
      lonMin: centerLon - lonSpan / 2,
      lonMax: centerLon + lonSpan / 2,
      latMin: centerLat - latSpan / 2,
      latMax: centerLat + latSpan / 2,
    };
  }

  function lonlatToXY(lon: number, lat: number, w: number, h: number) {
    const vp = viewport();
    const x = ((lon - vp.lonMin) / (vp.lonMax - vp.lonMin)) * w;
    const y = ((vp.latMax - lat) / (vp.latMax - vp.latMin)) * h;
    return { x, y };
  }

  function xyToLonlat(x: number, y: number, w: number, h: number) {
    const vp = viewport();
    const lon = vp.lonMin + (x / w) * (vp.lonMax - vp.lonMin);
    const lat = vp.latMax - (y / h) * (vp.latMax - vp.latMin);
    return { lon, lat };
  }

  function draw() {
    if (!canvas) return;
    const rect = canvas.parentElement!.getBoundingClientRect();
    const dpr = window.devicePixelRatio || 1;
    const w = rect.width;
    const h = rect.height;
    canvas.width = w * dpr;
    canvas.height = h * dpr;
    canvas.style.width = w + "px";
    canvas.style.height = h + "px";

    const ctx = canvas.getContext("2d")!;
    ctx.scale(dpr, dpr);

    // ocean
    ctx.fillStyle = "#1a1a2e";
    ctx.fillRect(0, 0, w, h);

    const vp = viewport();

    // grid
    ctx.strokeStyle = "rgba(69,71,90,0.15)";
    ctx.lineWidth = 0.5;
    const gridStep = zoom >= 6 ? 5 : zoom >= 3 ? 10 : 30;
    for (let lat = Math.floor(vp.latMin / gridStep) * gridStep; lat <= vp.latMax; lat += gridStep) {
      const p = lonlatToXY(0, lat, w, h);
      ctx.beginPath();
      ctx.moveTo(0, p.y);
      ctx.lineTo(w, p.y);
      ctx.stroke();
    }
    for (let lon = Math.floor(vp.lonMin / gridStep) * gridStep; lon <= vp.lonMax; lon += gridStep) {
      const p = lonlatToXY(lon, 0, w, h);
      ctx.beginPath();
      ctx.moveTo(p.x, 0);
      ctx.lineTo(p.x, h);
      ctx.stroke();
    }

    // countries
    ctx.fillStyle = "#2a2a3c";
    ctx.strokeStyle = "#45475a";
    ctx.lineWidth = zoom < 4 ? 0.4 : 0.7;
    for (const country of countries) {
      const bbox = country._bbox || (country.p?.length ? computeBBox(country.p) : null);
      if (bbox && (bbox[1] < vp.lonMin || bbox[0] > vp.lonMax || bbox[3] < vp.latMin || bbox[2] > vp.latMax)) continue;

      for (const poly of country.p || []) {
        ctx.beginPath();
        for (let i = 0; i < poly.length; i++) {
          const p = lonlatToXY(poly[i][0], poly[i][1], w, h);
          if (i === 0) ctx.moveTo(p.x, p.y);
          else ctx.lineTo(p.x, p.y);
        }
        ctx.closePath();
        ctx.fill();
        ctx.stroke();
      }
    }

    // country labels at higher zoom
    if (zoom >= 1.5) {
      const minSize = zoom >= 8 ? 3 : zoom >= 4 ? 5 : zoom >= 2 ? 10 : 30;
      ctx.font = `${Math.max(7, Math.min(11, 6 + zoom * 0.8))}px sans-serif`;
      ctx.fillStyle = zoom < 3 ? "rgba(166,173,200,0.4)" : "rgba(166,173,200,0.65)";
      ctx.textAlign = "center";

      const placed: { x: number; y: number; w: number; h: number }[] = [];
      const sorted = countries
        .filter((c: any) => c.n && c.c && (c._size || totalPoints(c.p)) >= minSize)
        .sort((a: any, b: any) => (b._size || totalPoints(b.p)) - (a._size || totalPoints(a.p)));

      for (const c of sorted) {
        const p = lonlatToXY(c.c[0], c.c[1], w, h);
        if (p.x < -50 || p.x > w + 50 || p.y < -20 || p.y > h + 20) continue;
        const tw = ctx.measureText(c.n).width;
        const rect = { x: p.x - tw / 2 - 4, y: p.y - 8, w: tw + 8, h: 16 };
        if (placed.some(r => !(rect.x > r.x + r.w || rect.x + rect.w < r.x || rect.y > r.y + r.h || rect.y + rect.h < r.y))) continue;
        placed.push(rect);
        ctx.fillText(c.n, p.x, p.y + 4);
      }
      ctx.fillStyle = "#2a2a3c";
    }

    // arcs from home
    if (home) {
      const hp = lonlatToXY(home.lon, home.lat, w, h);
      for (const m of markers.values()) {
        const mp = lonlatToXY(m.lon, m.lat, w, h);
        ctx.strokeStyle = m.color + "40";
        ctx.lineWidth = 1;
        ctx.setLineDash([4, 6]);
        ctx.beginPath();
        ctx.moveTo(hp.x, hp.y);
        const cx = (hp.x + mp.x) / 2;
        const cy = Math.min(hp.y, mp.y) - Math.abs(mp.x - hp.x) * 0.1;
        ctx.quadraticCurveTo(cx, cy, mp.x, mp.y);
        ctx.stroke();
      }
      ctx.setLineDash([]);
    }

    // markers
    for (const m of markers.values()) {
      const p = lonlatToXY(m.lon, m.lat, w, h);
      if (p.x < -20 || p.x > w + 20 || p.y < -20 || p.y > h + 20) continue;
      const n = Math.min(m.conns.length, 10);
      const r = (3 + n * 0.4) * Math.min(zoom * 0.5, 2);

      // glow
      ctx.fillStyle = m.color + "30";
      ctx.beginPath();
      ctx.arc(p.x, p.y, r + 4, 0, Math.PI * 2);
      ctx.fill();

      ctx.fillStyle = m.color;
      ctx.beginPath();
      ctx.arc(p.x, p.y, r, 0, Math.PI * 2);
      ctx.fill();
    }

    // home marker
    if (home) {
      const hp = lonlatToXY(home.lon, home.lat, w, h);
      const r = 7 * Math.min(zoom * 0.4, 1.5);
      ctx.fillStyle = "#89b4fa";
      ctx.strokeStyle = "#181825";
      ctx.lineWidth = 2;
      ctx.beginPath();
      ctx.arc(hp.x, hp.y, r, 0, Math.PI * 2);
      ctx.fill();
      ctx.stroke();
    }

    // stats panel
    ctx.fillStyle = "rgba(24,24,37,0.88)";
    roundRect(ctx, 12, h - 60, 180, 50, 6);
    ctx.fill();
    ctx.font = "600 9px sans-serif";
    ctx.fillStyle = "#cdd6f4";
    ctx.textAlign = "left";
    ctx.fillText(`Destinations: ${markers.size}`, 20, h - 42);
    ctx.fillStyle = "#a6e3a1";
    ctx.fillText(`Allowed: ${allowedCount}`, 20, h - 28);
    ctx.fillStyle = "#f38ba8";
    ctx.fillText(`Blocked: ${blockedCount}`, 20, h - 14);

    // zoom controls
    const btnSize = 28;
    const btnX = w - 12 - btnSize;
    const btns = [
      { y: h - 12 - btnSize * 3 - 8, label: "+", action: "in" },
      { y: h - 12 - btnSize * 2 - 4, label: "−", action: "out" },
      { y: h - 12 - btnSize, label: "↺", action: "reset" },
    ];
    for (const btn of btns) {
      ctx.fillStyle = "rgba(30,30,46,0.88)";
      ctx.strokeStyle = "rgba(69,71,90,0.5)";
      ctx.lineWidth = 0.5;
      roundRect(ctx, btnX, btn.y, btnSize, btnSize, 6);
      ctx.fill();
      ctx.stroke();
      ctx.fillStyle = "#a6adc8";
      ctx.font = btn.action === "reset" ? "500 10px sans-serif" : "bold 14px sans-serif";
      ctx.textAlign = "center";
      ctx.fillText(btn.label, btnX + btnSize / 2, btn.y + btnSize / 2 + (btn.action === "reset" ? 4 : 5));
    }

    if (zoom > 1.05) {
      ctx.font = "7px sans-serif";
      ctx.fillStyle = "#585b70";
      ctx.textAlign = "center";
      ctx.fillText(`${zoom.toFixed(1)}x`, btnX + btnSize / 2, btns[2].y + btnSize + 12);
    }
  }

  function computeBBox(polys: number[][][]) {
    let minLon = Infinity, maxLon = -Infinity, minLat = Infinity, maxLat = -Infinity;
    for (const poly of polys) {
      for (const [lon, lat] of poly) {
        if (lon < minLon) minLon = lon;
        if (lon > maxLon) maxLon = lon;
        if (lat < minLat) minLat = lat;
        if (lat > maxLat) maxLat = lat;
      }
    }
    return [minLon, maxLon, minLat, maxLat];
  }

  function totalPoints(polys: number[][][] | undefined) {
    if (!polys) return 0;
    return polys.reduce((sum, p) => sum + p.length, 0);
  }

  function roundRect(ctx: CanvasRenderingContext2D, x: number, y: number, w: number, h: number, r: number) {
    ctx.beginPath();
    ctx.moveTo(x + r, y);
    ctx.lineTo(x + w - r, y);
    ctx.arcTo(x + w, y, x + w, y + r, r);
    ctx.lineTo(x + w, y + h - r);
    ctx.arcTo(x + w, y + h, x + w - r, y + h, r);
    ctx.lineTo(x + r, y + h);
    ctx.arcTo(x, y + h, x, y + h - r, r);
    ctx.lineTo(x, y + r);
    ctx.arcTo(x, y, x + r, y, r);
    ctx.closePath();
  }

  function handleWheel(e: WheelEvent) {
    e.preventDefault();
    const rect = canvas.getBoundingClientRect();
    const mx = e.clientX - rect.left;
    const my = e.clientY - rect.top;
    const before = xyToLonlat(mx, my, rect.width, rect.height);

    if (e.deltaY < 0) zoom = Math.min(20, zoom * 1.25);
    else zoom = Math.max(1, zoom / 1.25);

    const after = xyToLonlat(mx, my, rect.width, rect.height);
    centerLon -= after.lon - before.lon;
    centerLat -= after.lat - before.lat;
    clamp();
    draw();
  }

  function handleMouseDown(e: MouseEvent) {
    if (e.button !== 0) return;
    const rect = canvas.getBoundingClientRect();
    const mx = e.clientX - rect.left;
    const my = e.clientY - rect.top;
    const w = rect.width;
    const h = rect.height;

    // check zoom button hits
    const btnSize = 28;
    const btnX = w - 12 - btnSize;
    const btns = [
      { y: h - 12 - btnSize * 3 - 8, action: "in" },
      { y: h - 12 - btnSize * 2 - 4, action: "out" },
      { y: h - 12 - btnSize, action: "reset" },
    ];
    for (const btn of btns) {
      if (mx >= btnX && mx <= btnX + btnSize && my >= btn.y && my <= btn.y + btnSize) {
        if (btn.action === "in") zoom = Math.min(20, zoom * 1.5);
        else if (btn.action === "out") zoom = Math.max(1, zoom / 1.5);
        else { zoom = 1; centerLon = 0; centerLat = 20; }
        clamp();
        draw();
        return;
      }
    }

    dragging = true;
    dragStart = { x: mx, y: my };
    dragCenter = { lon: centerLon, lat: centerLat };
    canvas.style.cursor = "grabbing";
  }

  function handleMouseMove(e: MouseEvent) {
    if (!dragging || !dragStart || !dragCenter) return;
    const rect = canvas.getBoundingClientRect();
    const dx = (e.clientX - rect.left) - dragStart.x;
    const dy = (e.clientY - rect.top) - dragStart.y;
    const vp = viewport();
    const lonPerPx = (vp.lonMax - vp.lonMin) / rect.width;
    const latPerPx = (vp.latMax - vp.latMin) / rect.height;
    centerLon = dragCenter.lon - dx * lonPerPx;
    centerLat = dragCenter.lat + dy * latPerPx;
    clamp();
    draw();
  }

  function handleMouseUp() {
    dragging = false;
    if (canvas) canvas.style.cursor = "default";
  }

  function handleDblClick(e: MouseEvent) {
    const rect = canvas.getBoundingClientRect();
    const ll = xyToLonlat(e.clientX - rect.left, e.clientY - rect.top, rect.width, rect.height);
    centerLon = ll.lon;
    centerLat = ll.lat;
    zoom = Math.min(20, zoom * 2);
    clamp();
    draw();
  }

  function clamp() {
    centerLon = Math.max(-180, Math.min(180, centerLon));
    centerLat = Math.max(-85, Math.min(85, centerLat));
  }
</script>

<div class="map-wrap">
  <canvas
    bind:this={canvas}
    onwheel={handleWheel}
    onmousedown={handleMouseDown}
    onmousemove={handleMouseMove}
    onmouseup={handleMouseUp}
    onmouseleave={handleMouseUp}
    ondblclick={handleDblClick}
  ></canvas>
</div>

<style>
  .map-wrap {
    width: 100%;
    height: 100%;
    min-height: 250px;
    position: relative;
    border-radius: 8px;
    overflow: hidden;
    background: #1a1a2e;
  }

  canvas {
    display: block;
    width: 100%;
    height: 100%;
  }
</style>
