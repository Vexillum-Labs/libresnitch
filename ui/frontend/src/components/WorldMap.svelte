<script lang="ts">
  import { getBackend, getRuntime } from "../lib/wails";

  let { connections = [], fullscreen = false, staticData = false, ontogglefullscreen }: {
    connections?: any[];
    fullscreen?: boolean;
    staticData?: boolean;
    ontogglefullscreen?: () => void;
  } = $props();

  // own connection store — don't rely solely on prop reactivity
  let ownConnections: any[] = $state([]);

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

  let animFrame: number | null = null;
  let particlePhase = 0;
  let hoveredMarker: { x: number; y: number; conns: any[] } | null = $state(null);
  let mapActive = $state(false);

  const MAX_ANIMATED_MARKERS = 100;
  const MAX_ARC_MARKERS = 80;

  // debug counters (hidden from UI, kept for console)
  let debugTotal = 0;
  let debugPublicIPs = 0;
  let debugPrivateIPs = 0;
  let debugHosts = 0;
  let debugLookupOK = 0;
  let debugLookupFail = 0;

  // persistent geo cache: IP or host -> result
  let geoCache: Map<string, { lat: number; lon: number; city: string; country: string }> = new Map();
  let pendingIPs = new Set<string>();
  let pendingHosts = new Set<string>();
  let batchTimer: number | null = null;
  let processedConnIds = new Set<string>();

  async function init() {
    try {
      const resp = await fetch("/world_map.json");
      countries = await resp.json();
      loaded = true;
      requestAnimationFrame(() => draw());
    } catch {
      loaded = true;
      requestAnimationFrame(() => draw());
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

      if (staticData) {
        // Use the connections prop directly
        ownConnections = connections;
        processAllConnections();
      } else {
        // load history directly
        try {
          const connResp = await api.GetConnections(500);
          const conns = (connResp as any)?.records ?? connResp;
          if (conns && conns.length > 0) {
            ownConnections = conns;
            processAllConnections();
          }
        } catch {}
      }
    }

    if (!staticData) {
      // subscribe to live events
      const rt = getRuntime();
      if (rt) {
        rt.EventsOn("connection:new", (conn: any) => {
          ownConnections = [...ownConnections, conn];
          processNewConnection(conn);
        });
        rt.EventsOn("daemon:status", (s: any) => {
          if (s.connected) {
            const api2 = getBackend();
            if (api2) {
              api2.GetConnections(500).then((resp: any) => {
                const conns = resp?.records ?? resp;
                if (conns && conns.length > 0) {
                  ownConnections = conns;
                  processedConnIds.clear();
                  markers = new Map();
                  allowedCount = 0;
                  blockedCount = 0;
                  processAllConnections();
                }
              }).catch(() => {});
            }
          }
        });
      }
    }
  }

  $effect(() => {
    if (!canvas) return;
    init();
    const obs = new ResizeObserver(() => draw());
    obs.observe(canvas.parentElement!);
    const intObs = new IntersectionObserver((entries) => {
      if (entries[0]?.isIntersecting) {
        requestAnimationFrame(() => draw());
      }
    });
    intObs.observe(canvas);
    startAnimation();
    return () => {
      obs.disconnect();
      intObs.disconnect();
      if (animFrame) cancelAnimationFrame(animFrame);
      if (!staticData) {
        const rt2 = getRuntime();
        if (rt2) {
          rt2.EventsOff("connection:new");
        }
      }
    };
  });

  // Re-process when static connections change (filter/range update)
  $effect(() => {
    if (!staticData || !loaded) return;
    const _ = connections.length;
    ownConnections = connections;
    processedConnIds.clear();
    markers = new Map();
    allowedCount = 0;
    blockedCount = 0;
    processAllConnections();
    ensureAnimation();
    requestAnimationFrame(() => requestAnimationFrame(() => draw()));
  });

  function startAnimation() {
    function tick() {
      if (markers.size > MAX_ANIMATED_MARKERS || markers.size > CLUSTER_THRESHOLD) {
        animFrame = null;
        return;
      }
      particlePhase = (particlePhase + 0.004) % 1;
      draw();
      animFrame = requestAnimationFrame(tick);
    }
    animFrame = requestAnimationFrame(tick);
  }

  function ensureAnimation() {
    if (markers.size <= MAX_ANIMATED_MARKERS && !animFrame) {
      startAnimation();
    }
  }

  function isPrivateIP(ip: string): boolean {
    if (!ip) return true;
    return ip.startsWith("127.") || ip.startsWith("10.") ||
      ip.startsWith("192.168.") || ip.startsWith("0.") ||
      ip.startsWith("169.254.") || ip === "::1" ||
      ip.startsWith("172.") && (() => {
        const second = parseInt(ip.split(".")[1]);
        return second >= 16 && second <= 31;
      })() || ip.startsWith("fd") || ip.startsWith("fe80");
  }

  function processNewConnection(conn: any) {
    if (!loaded) return;
    const ip = conn.dst_ip;
    const host = conn.dst_host;
    const connKey = `${conn.id || ""}:${ip || host}:${conn.timestamp_ms || ""}`;
    if (processedConnIds.has(connKey)) return;

    debugTotal = ownConnections.length;

    const geoByIP = ip ? geoCache.get(ip) : null;
    const geoByHost = host ? geoCache.get(host) : null;
    const geo = geoByIP || geoByHost;

    if (geo) {
      addMarker(conn, geo);
      processedConnIds.add(connKey);
    } else if (ip && !isPrivateIP(ip)) {
      debugPublicIPs++;
      if (!pendingIPs.has(ip)) {
        pendingIPs.add(ip);
        if (!batchTimer) batchTimer = window.setTimeout(flushBatch, 150);
      }
    } else if (host && host !== "unknown") {
      debugHosts++;
      if (!pendingHosts.has(host)) {
        pendingHosts.add(host);
        if (!batchTimer) batchTimer = window.setTimeout(flushBatch, 150);
      }
    } else {
      debugPrivateIPs++;
    }
  }

  function processAllConnections() {
    if (!loaded) return;
    debugPublicIPs = 0;
    debugPrivateIPs = 0;
    debugHosts = 0;
    debugTotal = ownConnections.length;
    let needsLookup = false;
    for (const conn of ownConnections) {
      const ip = conn.dst_ip;
      const host = conn.dst_host;
      const connKey = `${conn.id || ""}:${ip || host}:${conn.timestamp_ms || ""}`;
      if (processedConnIds.has(connKey)) continue;

      const geoByIP = ip ? geoCache.get(ip) : null;
      const geoByHost = host ? geoCache.get(host) : null;
      const geo = geoByIP || geoByHost;

      if (geo) {
        addMarker(conn, geo);
        processedConnIds.add(connKey);
      } else if (ip && !isPrivateIP(ip)) {
        debugPublicIPs++;
        if (!pendingIPs.has(ip)) {
          pendingIPs.add(ip);
          needsLookup = true;
        }
      } else if (host && host !== "unknown") {
        debugHosts++;
        if (!pendingHosts.has(host)) {
          pendingHosts.add(host);
          needsLookup = true;
        }
      } else {
        debugPrivateIPs++;
      }
    }
    if (needsLookup && !batchTimer) {
      batchTimer = window.setTimeout(flushBatch, 150);
    }
    draw();
  }

  function addMarker(conn: any, geo: { lat: number; lon: number; city: string; country: string }) {
    conn._country = geo.country;

    const key = `${geo.lat.toFixed(2)},${geo.lon.toFixed(2)}`;
    const isBlocked = conn.verdict?.toLowerCase().includes("deny") ||
                      conn.verdict?.toLowerCase().includes("drop");
    const color = isBlocked ? "#f38ba8" : "#a6e3a1";

    if (isBlocked) blockedCount++;
    else allowedCount++;

    const info = {
      process: conn.process?.comm || conn.process?.path || "?",
      dst: conn.dst_host || conn.dst_ip,
      action: conn.verdict || "allow",
      ip: conn.dst_ip,
      city: geo.city,
      country: geo.country,
    };

    const existing = markers.get(key);
    if (existing) {
      existing.conns.push(info);
      existing.color = color;
    } else {
      markers.set(key, { lat: geo.lat, lon: geo.lon, color, conns: [info] });
    }
  }

  async function flushBatch() {
    batchTimer = null;
    const api = getBackend();
    if (!api) return;

    // lookup IPs
    const ipBatch = [...pendingIPs].slice(0, 100);
    for (const ip of ipBatch) pendingIPs.delete(ip);
    if (ipBatch.length > 0) {
      try {
        const results = await api.GeoLookupBatch(ipBatch);
        if (results) {
          let count = 0;
          for (const [ip, geo] of Object.entries(results)) {
            if (geo) {
              count++;
              geoCache.set(ip, {
                lat: geo.lat as number,
                lon: geo.lon as number,
                city: (geo.city as string) || "",
                country: (geo.country as string) || "",
              });
            }
          }
          debugLookupOK += count;
          debugLookupFail += ipBatch.length - count;
        } else {
          debugLookupFail += ipBatch.length;
        }
      } catch (e) {
        debugLookupFail += ipBatch.length;
        console.warn("[WorldMap] IP batch lookup failed:", e);
      }
    }

    // lookup hostnames (for connections with private IPs — resolves DNS then looks up IP)
    const hostBatch = [...pendingHosts].slice(0, 100);
    for (const h of hostBatch) pendingHosts.delete(h);
    if (hostBatch.length > 0) {
      try {
        const results = await api.GeoLookupHosts(hostBatch);
        if (results) {
          for (const [host, geo] of Object.entries(results)) {
            if (geo) {
              geoCache.set(host, {
                lat: geo.lat as number,
                lon: geo.lon as number,
                city: (geo.city as string) || "",
                country: (geo.country as string) || "",
              });
            }
          }
        }
      } catch (e) {
        console.warn("[WorldMap] Host batch lookup failed:", e);
      }
    }

    // process connections with newly cached results
    for (const conn of ownConnections) {
      const ip = conn.dst_ip;
      const host = conn.dst_host;
      const connKey = `${conn.id || ""}:${ip || host}:${conn.timestamp_ms || ""}`;
      if (processedConnIds.has(connKey)) continue;
      const geo = (ip ? geoCache.get(ip) : null) || (host ? geoCache.get(host) : null);
      if (geo) {
        addMarker(conn, geo);
        processedConnIds.add(connKey);
      }
    }
    markers = new Map(markers);
    draw();
    ensureAnimation();

    if (pendingIPs.size > 0 || pendingHosts.size > 0) {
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

  const CLUSTER_THRESHOLD = 100;
  const CLUSTER_CELL_SIZE = 35;

  type ClusterMarker = { x: number; y: number; lat: number; lon: number; count: number; color: string; conns: any[] };

  function clusterMarkersForDraw(w: number, h: number): ClusterMarker[] {
    const grid = new Map<string, ClusterMarker>();
    for (const m of markers.values()) {
      const p = lonlatToXY(m.lon, m.lat, w, h);
      const gx = Math.floor(p.x / CLUSTER_CELL_SIZE);
      const gy = Math.floor(p.y / CLUSTER_CELL_SIZE);
      const key = `${gx},${gy}`;
      const existing = grid.get(key);
      if (existing) {
        existing.conns = existing.conns.concat(m.conns);
        existing.count += m.conns.length;
        const hasBlocked = m.color === "#f38ba8";
        if (hasBlocked) existing.color = "#f38ba8";
      } else {
        grid.set(key, { x: p.x, y: p.y, lat: m.lat, lon: m.lon, count: m.conns.length, color: m.color, conns: [...m.conns] });
      }
    }
    return [...grid.values()];
  }

  function draw() {
    if (!canvas) return;
    const rect = canvas.parentElement!.getBoundingClientRect();
    if (rect.width < 10 || rect.height < 10) return;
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
      ctx.beginPath(); ctx.moveTo(0, p.y); ctx.lineTo(w, p.y); ctx.stroke();
    }
    for (let lon = Math.floor(vp.lonMin / gridStep) * gridStep; lon <= vp.lonMax; lon += gridStep) {
      const p = lonlatToXY(lon, 0, w, h);
      ctx.beginPath(); ctx.moveTo(p.x, 0); ctx.lineTo(p.x, h); ctx.stroke();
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
          if (i === 0) ctx.moveTo(p.x, p.y); else ctx.lineTo(p.x, p.y);
        }
        ctx.closePath(); ctx.fill(); ctx.stroke();
      }
    }

    // country labels
    if (zoom >= 1.5) {
      const minSize = zoom >= 8 ? 3 : zoom >= 4 ? 5 : zoom >= 2 ? 10 : 30;
      ctx.font = `${Math.max(7, Math.min(11, 6 + zoom * 0.8))}px sans-serif`;
      ctx.fillStyle = zoom < 3 ? "rgba(166,173,200,0.4)" : "rgba(166,173,200,0.65)";
      ctx.textAlign = "center";
      const placed: { x: number; y: number; w: number; h: number }[] = [];
      const sorted = countries
        .filter((c: any) => c.n && c.c && (c._size || totalPts(c.p)) >= minSize)
        .sort((a: any, b: any) => (b._size || totalPts(b.p)) - (a._size || totalPts(a.p)));
      for (const c of sorted) {
        const p = lonlatToXY(c.c[0], c.c[1], w, h);
        if (p.x < -50 || p.x > w + 50 || p.y < -20 || p.y > h + 20) continue;
        const tw = ctx.measureText(c.n).width;
        const r = { x: p.x - tw / 2 - 4, y: p.y - 8, w: tw + 8, h: 16 };
        if (placed.some(pr => !(r.x > pr.x + pr.w || r.x + r.w < pr.x || r.y > pr.y + pr.h || r.y + r.h < pr.y))) continue;
        placed.push(r);
        ctx.fillText(c.n, p.x, p.y + 4);
      }
    }

    const useClustering = markers.size > CLUSTER_THRESHOLD;
    const clustered = useClustering ? clusterMarkersForDraw(w, h) : null;
    lastClustered = clustered;

    // arcs from home with animated particles (skip for clustered mode)
    if (home && markers.size > 0 && markers.size <= MAX_ARC_MARKERS && !useClustering) {
      const hp = lonlatToXY(home.lon, home.lat, w, h);
      const showParticles = markers.size <= MAX_ANIMATED_MARKERS;
      let arcIdx = 0;
      for (const m of markers.values()) {
        const mp = lonlatToXY(m.lon, m.lat, w, h);
        if (mp.x < -50 || mp.x > w + 50 || mp.y < -50 || mp.y > h + 50) { arcIdx++; continue; }
        const cpx = (hp.x + mp.x) / 2;
        const cpy = Math.min(hp.y, mp.y) - Math.abs(mp.x - hp.x) * 0.15 - 20;

        const grad = ctx.createLinearGradient(hp.x, hp.y, mp.x, mp.y);
        grad.addColorStop(0, "#89b4fa40");
        grad.addColorStop(0.5, m.color + "70");
        grad.addColorStop(1, m.color + "90");
        ctx.strokeStyle = grad;
        ctx.lineWidth = Math.max(1, 1.2 + Math.min(m.conns.length * 0.15, 1.5));
        ctx.beginPath();
        ctx.moveTo(hp.x, hp.y);
        ctx.quadraticCurveTo(cpx, cpy, mp.x, mp.y);
        ctx.stroke();

        if (showParticles) {
          const numParticles = Math.min(3, m.conns.length);
          for (let p = 0; p < numParticles; p++) {
            const t = ((particlePhase + p / numParticles + arcIdx * 0.137) % 1);
            const t1 = 1 - t;
            const px = t1 * t1 * hp.x + 2 * t1 * t * cpx + t * t * mp.x;
            const py = t1 * t1 * hp.y + 2 * t1 * t * cpy + t * t * mp.y;
            const pr = Math.max(2, 3 * Math.min(zoom * 0.4, 1.2));

            ctx.fillStyle = m.color;
            ctx.globalAlpha = 0.9;
            ctx.beginPath(); ctx.arc(px, py, pr, 0, Math.PI * 2); ctx.fill();
            ctx.fillStyle = m.color + "40";
            ctx.beginPath(); ctx.arc(px, py, pr * 2.5, 0, Math.PI * 2); ctx.fill();
            ctx.globalAlpha = 1;
          }
        }

        const at = 0.95;
        const at1 = 1 - at;
        const ax = at1 * at1 * hp.x + 2 * at1 * at * cpx + at * at * mp.x;
        const ay = at1 * at1 * hp.y + 2 * at1 * at * cpy + at * at * mp.y;
        const angle = Math.atan2(mp.y - ay, mp.x - ax);
        const arrLen = Math.max(5, 7 * Math.min(zoom * 0.4, 1.2));
        ctx.fillStyle = m.color + "cc";
        ctx.beginPath();
        ctx.moveTo(mp.x, mp.y);
        ctx.lineTo(mp.x - arrLen * Math.cos(angle - 0.4), mp.y - arrLen * Math.sin(angle - 0.4));
        ctx.lineTo(mp.x - arrLen * Math.cos(angle + 0.4), mp.y - arrLen * Math.sin(angle + 0.4));
        ctx.closePath();
        ctx.fill();

        arcIdx++;
      }
    }

    // destination markers — clustered or individual
    if (useClustering && clustered) {
      for (const cl of clustered) {
        if (cl.x < -20 || cl.x > w + 20 || cl.y < -20 || cl.y > h + 20) continue;
        const r = Math.max(6, Math.min(22, 5 + Math.sqrt(cl.count) * 1.5));

        ctx.fillStyle = cl.color + "25";
        ctx.beginPath(); ctx.arc(cl.x, cl.y, r + 6, 0, Math.PI * 2); ctx.fill();
        ctx.fillStyle = cl.color + "90";
        ctx.beginPath(); ctx.arc(cl.x, cl.y, r, 0, Math.PI * 2); ctx.fill();
        ctx.fillStyle = cl.color;
        ctx.beginPath(); ctx.arc(cl.x, cl.y, r * 0.5, 0, Math.PI * 2); ctx.fill();

        if (cl.count > 1 && r >= 10) {
          ctx.font = `600 ${Math.max(7, Math.min(11, r * 0.7))}px sans-serif`;
          ctx.fillStyle = "#181825";
          ctx.textAlign = "center";
          ctx.fillText(cl.count > 999 ? `${Math.round(cl.count / 1000)}k` : String(cl.count), cl.x, cl.y + (r * 0.25));
        }
      }

      if (home) {
        const hp = lonlatToXY(home.lon, home.lat, w, h);
        const topClusters = clustered.sort((a, b) => b.count - a.count).slice(0, 20);
        for (const cl of topClusters) {
          if (cl.x < -50 || cl.x > w + 50 || cl.y < -50 || cl.y > h + 50) continue;
          ctx.strokeStyle = cl.color + "30";
          ctx.lineWidth = Math.max(0.5, Math.min(2, cl.count * 0.05));
          ctx.beginPath();
          ctx.moveTo(hp.x, hp.y);
          const cpx = (hp.x + cl.x) / 2;
          const cpy = Math.min(hp.y, cl.y) - Math.abs(cl.x - hp.x) * 0.1 - 15;
          ctx.quadraticCurveTo(cpx, cpy, cl.x, cl.y);
          ctx.stroke();
        }
      }
    } else {
      for (const m of markers.values()) {
        const p = lonlatToXY(m.lon, m.lat, w, h);
        if (p.x < -20 || p.x > w + 20 || p.y < -20 || p.y > h + 20) continue;
        const n = Math.min(m.conns.length, 10);
        const r = Math.max(4, (3 + n * 0.5) * Math.min(zoom * 0.5, 2));

        ctx.fillStyle = m.color + "30";
        ctx.beginPath(); ctx.arc(p.x, p.y, r + 5, 0, Math.PI * 2); ctx.fill();
        ctx.fillStyle = m.color;
        ctx.beginPath(); ctx.arc(p.x, p.y, r, 0, Math.PI * 2); ctx.fill();
        ctx.fillStyle = m.color + "cc";
        ctx.beginPath(); ctx.arc(p.x, p.y, r * 0.4, 0, Math.PI * 2); ctx.fill();
      }
    }

    // home marker
    if (home) {
      const hp = lonlatToXY(home.lon, home.lat, w, h);
      const r = Math.max(5, 7 * Math.min(zoom * 0.4, 1.5));
      ctx.fillStyle = "#89b4fa";
      ctx.strokeStyle = "#181825";
      ctx.lineWidth = 2;
      ctx.beginPath(); ctx.arc(hp.x, hp.y, r, 0, Math.PI * 2); ctx.fill(); ctx.stroke();
      // label
      ctx.font = "600 8px sans-serif";
      ctx.fillStyle = "#89b4fa";
      ctx.textAlign = "center";
      ctx.fillText("You", hp.x, hp.y - r - 4);
    }

    // stats panel
    ctx.fillStyle = "rgba(24,24,37,0.88)";
    roundRect(ctx, 12, h - 60, 190, 50, 6); ctx.fill();
    ctx.font = "600 9px sans-serif";
    ctx.textAlign = "left";
    ctx.fillStyle = "#cdd6f4";
    ctx.fillText(`Destinations: ${markers.size}`, 20, h - 42);
    ctx.fillStyle = "#a6e3a1";
    ctx.fillText(`Allowed: ${allowedCount}`, 20, h - 28);
    ctx.fillStyle = "#f38ba8";
    ctx.fillText(`Blocked: ${blockedCount}`, 20, h - 14);

    // marker tooltip
    if (hoveredMarker && hoveredMarker.conns.length > 0) {
      const tt = hoveredMarker;
      // aggregate by process+destination
      const aggMap = new Map<string, { process: string; dst: string; action: string; count: number }>();
      for (const c of tt.conns) {
        const key = `${c.process}|${c.dst}`;
        const existing = aggMap.get(key);
        if (existing) { existing.count++; }
        else { aggMap.set(key, { process: c.process, dst: c.dst, action: c.action, count: 1 }); }
      }
      const agg = [...aggMap.values()].sort((a, b) => b.count - a.count);
      const lines = agg.slice(0, 5).map(a =>
        `${a.process} → ${a.dst}${a.count > 1 ? ` (${a.count})` : ""}`
      );
      if (agg.length > 5) lines.push(`...and ${agg.length - 5} more`);
      const loc = tt.conns[0]?.city ? `${tt.conns[0].city}, ${tt.conns[0].country}` : tt.conns[0]?.country || "";
      if (loc) lines.unshift(`${loc} — ${tt.conns.length} connections`);

      ctx.font = "600 12px sans-serif";
      const lineH = 18;
      const pad = 10;
      const maxW = Math.max(...lines.map(l => ctx.measureText(l).width));
      const tw = maxW + pad * 2;
      const th = lines.length * lineH + pad * 2;
      let tx = tt.x + 12;
      let ty = tt.y - th - 8;
      if (tx + tw > w - 10) tx = tt.x - tw - 12;
      if (ty < 10) ty = tt.y + 16;

      ctx.fillStyle = "rgba(17,17,27,0.94)";
      ctx.strokeStyle = "#45475a";
      ctx.lineWidth = 0.5;
      roundRect(ctx, tx, ty, tw, th, 6); ctx.fill(); ctx.stroke();

      ctx.fillStyle = "#cdd6f4";
      ctx.textAlign = "left";
      for (let i = 0; i < lines.length; i++) {
        ctx.fillStyle = i === 0 && loc ? "#89b4fa" : "#cdd6f4";
        ctx.fillText(lines[i], tx + pad, ty + pad + (i + 1) * lineH - 3);
      }
    }

    // zoom controls
    const btnSize = 28;
    const btnX = w - 12 - btnSize;
    const btns = [
      { y: h - 12 - btnSize * 4 - 12, label: "+", act: "in" },
      { y: h - 12 - btnSize * 3 - 8, label: "−", act: "out" },
      { y: h - 12 - btnSize * 2 - 4, label: "↺", act: "reset" },
      { y: h - 12 - btnSize, label: fullscreen ? "⊟" : "⊞", act: "fullscreen" },
    ];
    for (const btn of btns) {
      ctx.fillStyle = "rgba(30,30,46,0.88)";
      ctx.strokeStyle = "rgba(69,71,90,0.5)";
      ctx.lineWidth = 0.5;
      roundRect(ctx, btnX, btn.y, btnSize, btnSize, 6); ctx.fill(); ctx.stroke();
      ctx.fillStyle = "#a6adc8";
      ctx.font = btn.act === "reset" ? "500 10px sans-serif" : "bold 14px sans-serif";
      ctx.textAlign = "center";
      ctx.fillText(btn.label, btnX + btnSize / 2, btn.y + btnSize / 2 + (btn.act === "reset" ? 4 : 5));
    }
    if (zoom > 1.05) {
      ctx.font = "7px sans-serif";
      ctx.fillStyle = "#585b70";
      ctx.textAlign = "center";
      ctx.fillText(`${zoom.toFixed(1)}x`, btnX + btnSize / 2, btns[0].y - 6);
    }
  }

  function computeBBox(polys: number[][][]) {
    let a = Infinity, b = -Infinity, c = Infinity, d = -Infinity;
    for (const poly of polys) for (const [lon, lat] of poly) {
      if (lon < a) a = lon; if (lon > b) b = lon;
      if (lat < c) c = lat; if (lat > d) d = lat;
    }
    return [a, b, c, d];
  }

  function totalPts(polys: number[][][] | undefined) {
    return polys ? polys.reduce((s, p) => s + p.length, 0) : 0;
  }

  function roundRect(ctx: CanvasRenderingContext2D, x: number, y: number, w: number, h: number, r: number) {
    ctx.beginPath();
    ctx.moveTo(x + r, y); ctx.lineTo(x + w - r, y); ctx.arcTo(x + w, y, x + w, y + r, r);
    ctx.lineTo(x + w, y + h - r); ctx.arcTo(x + w, y + h, x + w - r, y + h, r);
    ctx.lineTo(x + r, y + h); ctx.arcTo(x, y + h, x, y + h - r, r);
    ctx.lineTo(x, y + r); ctx.arcTo(x, y, x + r, y, r);
    ctx.closePath();
  }

  function handleWheel(e: WheelEvent) {
    if (!mapActive) return;
    e.preventDefault();
    const r = canvas.getBoundingClientRect();
    const before = xyToLonlat(e.clientX - r.left, e.clientY - r.top, r.width, r.height);
    zoom = e.deltaY < 0 ? Math.min(20, zoom * 1.25) : Math.max(1, zoom / 1.25);
    const after = xyToLonlat(e.clientX - r.left, e.clientY - r.top, r.width, r.height);
    centerLon -= after.lon - before.lon;
    centerLat -= after.lat - before.lat;
    clamp(); draw();
  }

  function handleMouseDown(e: MouseEvent) {
    if (e.button !== 0) return;
    mapActive = true;
    const r = canvas.getBoundingClientRect();
    const mx = e.clientX - r.left, my = e.clientY - r.top;
    const btnSize = 28, btnX = r.width - 12 - btnSize;
    const btns = [
      { y: r.height - 12 - btnSize * 4 - 12, act: "in" },
      { y: r.height - 12 - btnSize * 3 - 8, act: "out" },
      { y: r.height - 12 - btnSize * 2 - 4, act: "reset" },
      { y: r.height - 12 - btnSize, act: "fullscreen" },
    ];
    for (const b of btns) {
      if (mx >= btnX && mx <= btnX + btnSize && my >= b.y && my <= b.y + btnSize) {
        if (b.act === "in") zoom = Math.min(20, zoom * 1.5);
        else if (b.act === "out") zoom = Math.max(1, zoom / 1.5);
        else if (b.act === "reset") { zoom = 1; centerLon = 0; centerLat = 20; }
        else if (b.act === "fullscreen" && ontogglefullscreen) { ontogglefullscreen(); return; }
        clamp(); draw(); return;
      }
    }
    dragging = true;
    dragStart = { x: mx, y: my };
    dragCenter = { lon: centerLon, lat: centerLat };
    canvas.style.cursor = "grabbing";
  }

  let lastClustered: ClusterMarker[] | null = null;

  function handleMouseMove(e: MouseEvent) {
    if (dragging && dragStart && dragCenter) {
      const r = canvas.getBoundingClientRect();
      const vp2 = viewport();
      centerLon = dragCenter.lon - ((e.clientX - r.left) - dragStart.x) * (vp2.lonMax - vp2.lonMin) / r.width;
      centerLat = dragCenter.lat + ((e.clientY - r.top) - dragStart.y) * (vp2.latMax - vp2.latMin) / r.height;
      clamp();
      return;
    }
    const r = canvas.getBoundingClientRect();
    const mx = e.clientX - r.left;
    const my = e.clientY - r.top;
    let found = false;

    if (markers.size > CLUSTER_THRESHOLD && lastClustered) {
      for (const cl of lastClustered) {
        const dist = Math.hypot(cl.x - mx, cl.y - my);
        const hitR = Math.max(15, Math.min(25, 5 + Math.sqrt(cl.count) * 1.5));
        if (dist < hitR) {
          hoveredMarker = { x: cl.x, y: cl.y, conns: cl.conns };
          found = true;
          canvas.style.cursor = "pointer";
          break;
        }
      }
    } else {
      for (const m of markers.values()) {
        const p = lonlatToXY(m.lon, m.lat, r.width, r.height);
        const dist = Math.hypot(p.x - mx, p.y - my);
        if (dist < 15) {
          hoveredMarker = { x: p.x, y: p.y, conns: m.conns };
          found = true;
          canvas.style.cursor = "pointer";
          break;
        }
      }
    }
    if (!found) {
      hoveredMarker = null;
      if (!dragging) canvas.style.cursor = "default";
    }
  }

  function handleMouseUp() { dragging = false; if (canvas) canvas.style.cursor = "default"; }

  function handleMouseLeave() { dragging = false; mapActive = false; if (canvas) canvas.style.cursor = "default"; }

  function handleDblClick(e: MouseEvent) {
    const r = canvas.getBoundingClientRect();
    const ll = xyToLonlat(e.clientX - r.left, e.clientY - r.top, r.width, r.height);
    centerLon = ll.lon; centerLat = ll.lat;
    zoom = Math.min(20, zoom * 2);
    clamp(); draw();
  }

  function clamp() {
    const latSpan = 180 / zoom;
    const halfLat = latSpan / 2;
    const minLat = -90 + halfLat;
    const maxLat = 90 - halfLat;
    centerLat = Math.max(Math.min(minLat, maxLat), Math.min(Math.max(minLat, maxLat), centerLat));

    const lonSpan = 360 / zoom;
    const halfLon = lonSpan / 2;
    const minLon = -180 + halfLon;
    const maxLon = 180 - halfLon;
    if (minLon < maxLon) {
      centerLon = Math.max(minLon, Math.min(maxLon, centerLon));
    } else {
      centerLon = 0;
    }
  }
</script>

<div class="map-wrap">
  <canvas
    bind:this={canvas}
    onwheel={handleWheel}
    onmousedown={handleMouseDown}
    onmousemove={handleMouseMove}
    onmouseup={handleMouseUp}
    onmouseleave={handleMouseLeave}
    ondblclick={handleDblClick}
  ></canvas>
  {#if !mapActive}
    <div class="scroll-hint">Click to interact</div>
  {/if}
</div>

<style>
  .map-wrap {
    width: 100%;
    height: 100%;
    min-height: 250px;
    max-height: min(100%, 50vw);
    position: relative;
    border-radius: 8px;
    overflow: hidden;
    background: #1a1a2e;
    aspect-ratio: 2 / 1;
    margin: 0 auto;
  }
  canvas { display: block; width: 100%; height: 100%; }

  .scroll-hint {
    position: absolute;
    bottom: 8px;
    left: 50%;
    transform: translateX(-50%);
    background: rgba(24, 24, 37, 0.85);
    color: #a6adc8;
    font-size: 0.65rem;
    padding: 3px 10px;
    border-radius: 4px;
    pointer-events: none;
    opacity: 0.7;
  }
</style>
