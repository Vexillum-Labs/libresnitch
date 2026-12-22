<script lang="ts">
  import { getBackend } from "../lib/wails";
  import Tooltip from "../components/Tooltip.svelte";
  import WorldMap from "../components/WorldMap.svelte";

  type TimeRange = "1h" | "6h" | "24h" | "7d" | "30d";

  const RANGE_MS: Record<TimeRange, number> = {
    "1h": 3600_000,
    "6h": 21600_000,
    "24h": 86400_000,
    "7d": 604800_000,
    "30d": 2592000_000,
  };

  const BUCKET_COUNTS: Record<TimeRange, number> = {
    "1h": 30,
    "6h": 36,
    "24h": 48,
    "7d": 42,
    "30d": 30,
  };

  const PORT_NAMES: Record<string, string> = {
    "443": "HTTPS", "80": "HTTP", "53": "DNS", "22": "SSH",
    "993": "IMAPS", "587": "SMTP", "853": "DoT", "8443": "HTTPS-alt",
    "5353": "mDNS", "8080": "HTTP-alt", "8009": "Cast",
  };

  let range: TimeRange = $state("24h");
  let loading = $state(true);
  let connections: any[] = $state([]);
  let processFilter = $state("");
  let destFilter = $state("");

  // Chart data
  let timeBuckets: { label: string; allowed: number; denied: number; total: number }[] = $state([]);
  let topApps: { name: string; count: number; pct: number }[] = $state([]);
  let topDests: { name: string; count: number; pct: number }[] = $state([]);
  let topPorts: { name: string; count: number; pct: number }[] = $state([]);
  let protocolSplit: { tcp: number; udp: number; other: number } = $state({ tcp: 0, udp: 0, other: 0 });
  let ipVersionSplit: { v4: number; v6: number } = $state({ v4: 0, v6: 0 });
  let verdictSplit: { allowed: number; denied: number } = $state({ allowed: 0, denied: 0 });
  let totalInRange = $state(0);

  // Hover state
  let hoverInfo: { x: number; y: number; lines: string[] } | null = $state(null);

  function filtered(): any[] {
    let items = connections;
    if (processFilter) {
      const q = processFilter.toLowerCase();
      items = items.filter(c => (c.process?.comm || "").toLowerCase().includes(q) || (c.process?.path || "").toLowerCase().includes(q));
    }
    if (destFilter) {
      const q = destFilter.toLowerCase();
      items = items.filter(c => (c.dst_host || "").toLowerCase().includes(q) || (c.dst_ip || "").toLowerCase().includes(q));
    }
    return items;
  }

  function buildCharts() {
    const data = filtered();
    totalInRange = data.length;
    const bucketCount = BUCKET_COUNTS[range];
    const now = Date.now();
    const rangeMs = RANGE_MS[range];
    const start = now - rangeMs;
    const bucketSize = rangeMs / bucketCount;

    // Time buckets
    const buckets: { label: string; allowed: number; denied: number; total: number }[] = [];
    for (let i = 0; i < bucketCount; i++) {
      const t = new Date(start + i * bucketSize);
      let label: string;
      if (range === "1h" || range === "6h") {
        label = t.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", hour12: false });
      } else if (range === "24h") {
        label = t.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", hour12: false });
      } else {
        label = t.toLocaleDateString([], { month: "short", day: "numeric" });
      }
      buckets.push({ label, allowed: 0, denied: 0, total: 0 });
    }

    const appMap = new Map<string, number>();
    const destMap = new Map<string, number>();
    const portMap = new Map<string, number>();
    let tcp = 0, udp = 0, other = 0;
    let v4 = 0, v6 = 0;
    let allowed = 0, denied = 0;

    for (const c of data) {
      const ts = c.timestamp_ms || 0;
      if (ts >= start) {
        const idx = Math.min(Math.floor((ts - start) / bucketSize), bucketCount - 1);
        const isBlocked = c.verdict?.includes("DENY") || c.verdict?.includes("deny");
        if (isBlocked) { buckets[idx].denied++; denied++; }
        else { buckets[idx].allowed++; allowed++; }
        buckets[idx].total++;
      }

      const app = c.process?.comm || "unknown";
      appMap.set(app, (appMap.get(app) || 0) + 1);

      const dest = c.dst_host || c.dst_ip || "unknown";
      destMap.set(dest, (destMap.get(dest) || 0) + 1);

      const port = String(c.dst_port || "?");
      const portLabel = PORT_NAMES[port] ? `${port} ${PORT_NAMES[port]}` : port;
      portMap.set(portLabel, (portMap.get(portLabel) || 0) + 1);

      const proto = (c.protocol || "TCP").toUpperCase();
      if (proto === "TCP") tcp++;
      else if (proto === "UDP") udp++;
      else other++;

      const ip = c.dst_ip || "";
      if (ip.includes(":")) v6++;
      else if (ip) v4++;
    }

    timeBuckets = buckets;
    const total = data.length || 1;
    topApps = [...appMap.entries()].sort((a, b) => b[1] - a[1]).slice(0, 10).map(([name, count]) => ({ name, count, pct: Math.round(count / total * 100) }));
    topDests = [...destMap.entries()].sort((a, b) => b[1] - a[1]).slice(0, 10).map(([name, count]) => ({ name, count, pct: Math.round(count / total * 100) }));
    topPorts = [...portMap.entries()].sort((a, b) => b[1] - a[1]).slice(0, 10).map(([name, count]) => ({ name, count, pct: Math.round(count / total * 100) }));
    protocolSplit = { tcp, udp, other };
    ipVersionSplit = { v4, v6 };
    verdictSplit = { allowed, denied };
  }

  let loadProgress = $state("");

  async function loadData() {
    loading = true;
    loadProgress = "Loading...";
    const api = getBackend();
    if (!api) { loading = false; return; }
    try {
      const now = Date.now();
      const since = now - RANGE_MS[range];
      const batchSize = 10000;
      let all: any[] = [];
      let offset = 0;
      while (true) {
        loadProgress = all.length > 0 ? `Loaded ${all.length.toLocaleString()} connections...` : "Loading...";
        const resp = await api.GetConnectionsFiltered(batchSize, offset, "", "", "", 0, "", "", "", since, now);
        const batch = (resp as any)?.records ?? resp;
        if (!batch || batch.length === 0) break;
        all = all.concat(batch);
        offset += batch.length;
        if (batch.length < batchSize) break;
      }
      connections = all;
    } catch {
      connections = [];
    }
    buildCharts();
    loading = false;
  }

  function setRange(r: TimeRange) {
    range = r;
    loadData();
  }

  function applyFilters() {
    buildCharts();
  }

  function clickApp(name: string) {
    processFilter = processFilter === name ? "" : name;
    buildCharts();
  }

  function clickDest(name: string) {
    destFilter = destFilter === name ? "" : name;
    buildCharts();
  }

  function showHover(e: MouseEvent, lines: string[]) {
    hoverInfo = { x: e.clientX, y: e.clientY, lines };
  }

  function hideHover() {
    hoverInfo = null;
  }

  function donutArc(pct: number, r: number = 32, cx: number = 40, cy: number = 40): string {
    if (pct <= 0) return "";
    if (pct >= 100) return `M${cx},${cy - r} A${r},${r} 0 1,1 ${cx - 0.01},${cy - r}`;
    const angle = (pct / 100) * 2 * Math.PI;
    const x = cx + r * Math.sin(angle);
    const y = cy - r * Math.cos(angle);
    const large = pct > 50 ? 1 : 0;
    return `M${cx},${cy - r} A${r},${r} 0 ${large},1 ${x.toFixed(2)},${y.toFixed(2)}`;
  }

  let protoPct = $derived(protocolSplit.tcp + protocolSplit.udp > 0 ? Math.round(protocolSplit.tcp / (protocolSplit.tcp + protocolSplit.udp) * 100) : 50);
  let ipPct = $derived(ipVersionSplit.v4 + ipVersionSplit.v6 > 0 ? Math.round(ipVersionSplit.v4 / (ipVersionSplit.v4 + ipVersionSplit.v6) * 100) : 50);

  let timeMax = $derived(Math.max(1, ...timeBuckets.map(b => b.total)));
  let appMax = $derived(topApps.length > 0 ? topApps[0].count : 1);
  let destMax = $derived(topDests.length > 0 ? topDests[0].count : 1);
  let portMax = $derived(topPorts.length > 0 ? topPorts[0].count : 1);

  let mapConnections = $derived(filtered().slice(0, 500));
  let mapFullscreen = $state(false);

  if (typeof window !== "undefined") {
    loadData();
  }
</script>

<div class="analytics">
  <div class="header">
    <h2>Analytics</h2>
    <span class="total-badge">{totalInRange.toLocaleString()} connections</span>
  </div>

  <div class="controls">
    <div class="range-btns">
      {#each (["1h", "6h", "24h", "7d", "30d"] as TimeRange[]) as r}
        <button class="range-btn" class:active={range === r} onclick={() => setRange(r)}>{r}</button>
      {/each}
    </div>
    <div class="filter-inputs">
      <input class="filter-input" type="text" placeholder="Filter by process..." bind:value={processFilter} oninput={applyFilters} />
      <input class="filter-input" type="text" placeholder="Filter by destination..." bind:value={destFilter} oninput={applyFilters} />
    </div>
    <button class="refresh-btn" onclick={loadData}>Refresh</button>
  </div>

  {#if processFilter || destFilter}
    <div class="active-filters">
      {#if processFilter}
        <span class="filter-tag">Process: {processFilter} <button onclick={() => { processFilter = ""; buildCharts(); }}>&times;</button></span>
      {/if}
      {#if destFilter}
        <span class="filter-tag">Dest: {destFilter} <button onclick={() => { destFilter = ""; buildCharts(); }}>&times;</button></span>
      {/if}
    </div>
  {/if}

  {#if loading}
    <div class="loading-state">
      <div class="spinner"></div>
      <span>{loadProgress}</span>
    </div>
  {:else}

  <!-- Summary tiles -->
  <div class="tiles-row">
    <div class="tile">
      <span class="tile-value" style:color="#89b4fa">{totalInRange.toLocaleString()}</span>
      <span class="tile-label">Total</span>
    </div>
    <div class="tile">
      <span class="tile-value" style:color="#a6e3a1">{verdictSplit.allowed.toLocaleString()}</span>
      <span class="tile-label">Allowed</span>
    </div>
    <div class="tile">
      <span class="tile-value" style:color="#f38ba8">{verdictSplit.denied.toLocaleString()}</span>
      <span class="tile-label">Blocked</span>
    </div>
    <div class="tile tile-donut">
      <Tooltip text="TCP is used for reliable connections (web, email). UDP is used for fast, lightweight traffic (DNS, streaming).">
        <div class="donut-row">
          <svg class="mini-donut" viewBox="0 0 80 80">
            <circle cx="40" cy="40" r="32" fill="none" stroke="#313244" stroke-width="8" />
            {#if protocolSplit.tcp > 0}
              <path d={donutArc(protoPct)} fill="none" stroke="#89dceb" stroke-width="8" stroke-linecap="round" />
            {/if}
            {#if protocolSplit.udp > 0 && protoPct < 100}
              <path d={donutArc(100 - protoPct)} fill="none" stroke="#f5c2e7" stroke-width="8" stroke-linecap="round" transform="rotate({protoPct * 3.6} 40 40)" />
            {/if}
            <text x="40" y="37" text-anchor="middle" fill="#cdd6f4" font-size="13" font-weight="700">{protoPct}%</text>
            <text x="40" y="50" text-anchor="middle" fill="#585b70" font-size="8">TCP</text>
          </svg>
          <div class="donut-legend">
            <div><span class="legend-dot" style:background="#89dceb"></span> TCP <strong>{protocolSplit.tcp.toLocaleString()}</strong></div>
            <div><span class="legend-dot" style:background="#f5c2e7"></span> UDP <strong>{protocolSplit.udp.toLocaleString()}</strong></div>
          </div>
        </div>
      </Tooltip>
      <span class="tile-label">Protocols</span>
    </div>
    <div class="tile tile-donut">
      <Tooltip text="IPv4 uses 32-bit addresses (most common today). IPv6 uses 128-bit addresses (the newer standard).">
        <div class="donut-row">
          <svg class="mini-donut" viewBox="0 0 80 80">
            <circle cx="40" cy="40" r="32" fill="none" stroke="#313244" stroke-width="8" />
            {#if ipVersionSplit.v4 > 0}
              <path d={donutArc(ipPct)} fill="none" stroke="#89dceb" stroke-width="8" stroke-linecap="round" />
            {/if}
            {#if ipVersionSplit.v6 > 0 && ipPct < 100}
              <path d={donutArc(100 - ipPct)} fill="none" stroke="#f5c2e7" stroke-width="8" stroke-linecap="round" transform="rotate({ipPct * 3.6} 40 40)" />
            {/if}
            <text x="40" y="37" text-anchor="middle" fill="#cdd6f4" font-size="13" font-weight="700">{ipPct}%</text>
            <text x="40" y="50" text-anchor="middle" fill="#585b70" font-size="8">IPv4</text>
          </svg>
          <div class="donut-legend">
            <div><span class="legend-dot" style:background="#89dceb"></span> IPv4 <strong>{ipVersionSplit.v4.toLocaleString()}</strong></div>
            <div><span class="legend-dot" style:background="#f5c2e7"></span> IPv6 <strong>{ipVersionSplit.v6.toLocaleString()}</strong></div>
          </div>
        </div>
      </Tooltip>
      <span class="tile-label">IP Version</span>
    </div>
  </div>

  <!-- Timeline chart -->
  <div class="chart-panel">
    <div class="chart-header">
      <span class="chart-title">Connections Over Time</span>
      <div class="chart-legend">
        <span class="legend-dot" style:background="#a6e3a1"></span> Allowed
        <span class="legend-dot" style:background="#f38ba8"></span> Blocked
      </div>
    </div>
    <div class="timeline-chart">
      {#each timeBuckets as bucket, i}
        {@const pct = bucket.total / timeMax * 100}
        {@const allowPct = bucket.total > 0 ? bucket.allowed / bucket.total * pct : 0}
        {@const denyPct = pct - allowPct}
        <div class="time-col"
          onmouseenter={(e) => showHover(e, [bucket.label, `${bucket.total} total`, `${bucket.allowed} allowed`, `${bucket.denied} blocked`])}
          onmouseleave={hideHover}
        >
          <div class="time-stack" style:height="{Math.max(pct, bucket.total > 0 ? 2 : 0)}%">
            {#if denyPct > 0}
              <div class="time-seg deny" style:height="{denyPct / pct * 100}%"></div>
            {/if}
            <div class="time-seg allow" style:height="{allowPct / pct * 100}%"></div>
          </div>
          {#if i % Math.ceil(timeBuckets.length / 8) === 0}
            <span class="time-label">{bucket.label}</span>
          {/if}
        </div>
      {/each}
    </div>
  </div>

  <!-- Horizontal bar charts -->
  <div class="bars-grid">
    <div class="chart-panel">
      <div class="chart-header">
        <span class="chart-title">Top Applications</span>
        <Tooltip text="Click a bar to filter all charts by that application">
          <span class="chart-hint">click to filter</span>
        </Tooltip>
      </div>
      {#each topApps as app}
        <div class="hbar-row" class:active-filter={processFilter === app.name} onclick={() => clickApp(app.name)}
          onmouseenter={(e) => showHover(e, [app.name, `${app.count} connections`, `${app.pct}% of total`])}
          onmouseleave={hideHover}
        >
          <span class="hbar-label">{app.name}</span>
          <div class="hbar-track">
            <div class="hbar-fill" style:width="{app.count / appMax * 100}%"></div>
          </div>
          <span class="hbar-count">{app.count}</span>
        </div>
      {/each}
      {#if topApps.length === 0}
        <div class="chart-empty">No data</div>
      {/if}
    </div>

    <div class="chart-panel">
      <div class="chart-header">
        <span class="chart-title">Top Destinations</span>
        <Tooltip text="Click a bar to filter all charts by that destination">
          <span class="chart-hint">click to filter</span>
        </Tooltip>
      </div>
      {#each topDests as dest}
        <div class="hbar-row" class:active-filter={destFilter === dest.name} onclick={() => clickDest(dest.name)}
          onmouseenter={(e) => showHover(e, [dest.name, `${dest.count} connections`, `${dest.pct}% of total`])}
          onmouseleave={hideHover}
        >
          <span class="hbar-label">{dest.name}</span>
          <div class="hbar-track">
            <div class="hbar-fill dest" style:width="{dest.count / destMax * 100}%"></div>
          </div>
          <span class="hbar-count">{dest.count}</span>
        </div>
      {/each}
      {#if topDests.length === 0}
        <div class="chart-empty">No data</div>
      {/if}
    </div>
  </div>

  <div class="bars-grid">
    <div class="chart-panel">
      <div class="chart-header">
        <span class="chart-title">Port Distribution</span>
      </div>
      {#each topPorts as port}
        <div class="hbar-row"
          onmouseenter={(e) => showHover(e, [port.name, `${port.count} connections`, `${port.pct}% of total`])}
          onmouseleave={hideHover}
        >
          <span class="hbar-label">{port.name}</span>
          <div class="hbar-track">
            <div class="hbar-fill port" style:width="{port.count / portMax * 100}%"></div>
          </div>
          <span class="hbar-count">{port.count}</span>
        </div>
      {/each}
      {#if topPorts.length === 0}
        <div class="chart-empty">No data</div>
      {/if}
    </div>

    <div class="chart-panel">
      <div class="chart-header">
        <span class="chart-title">Breakdown</span>
      </div>
      <div class="breakdown-bars">
        <div class="breakdown-item">
          <span class="breakdown-label">Verdict</span>
          <div class="breakdown-bar">
            {#if verdictSplit.allowed + verdictSplit.denied > 0}
              <div class="seg allow" style:width="{verdictSplit.allowed / (verdictSplit.allowed + verdictSplit.denied) * 100}%"
                onmouseenter={(e) => showHover(e, ["Allowed", `${verdictSplit.allowed} (${Math.round(verdictSplit.allowed / (verdictSplit.allowed + verdictSplit.denied) * 100)}%)`])}
                onmouseleave={hideHover}
              ></div>
              <div class="seg deny" style:width="{verdictSplit.denied / (verdictSplit.allowed + verdictSplit.denied) * 100}%"
                onmouseenter={(e) => showHover(e, ["Blocked", `${verdictSplit.denied} (${Math.round(verdictSplit.denied / (verdictSplit.allowed + verdictSplit.denied) * 100)}%)`])}
                onmouseleave={hideHover}
              ></div>
            {:else}
              <div class="seg empty"></div>
            {/if}
          </div>
        </div>
        <div class="breakdown-item">
          <span class="breakdown-label">Protocol</span>
          <div class="breakdown-bar">
            {#if protocolSplit.tcp + protocolSplit.udp + protocolSplit.other > 0}
              {@const ptotal = protocolSplit.tcp + protocolSplit.udp + protocolSplit.other}
              <div class="seg tcp" style:width="{protocolSplit.tcp / ptotal * 100}%"
                onmouseenter={(e) => showHover(e, ["TCP", `${protocolSplit.tcp} (${Math.round(protocolSplit.tcp / ptotal * 100)}%)`])}
                onmouseleave={hideHover}
              ></div>
              <div class="seg udp" style:width="{protocolSplit.udp / ptotal * 100}%"
                onmouseenter={(e) => showHover(e, ["UDP", `${protocolSplit.udp} (${Math.round(protocolSplit.udp / ptotal * 100)}%)`])}
                onmouseleave={hideHover}
              ></div>
              {#if protocolSplit.other > 0}
                <div class="seg other" style:width="{protocolSplit.other / ptotal * 100}%"></div>
              {/if}
            {:else}
              <div class="seg empty"></div>
            {/if}
          </div>
        </div>
        <div class="breakdown-item">
          <span class="breakdown-label">IP Version</span>
          <div class="breakdown-bar">
            {#if ipVersionSplit.v4 + ipVersionSplit.v6 > 0}
              {@const itotal = ipVersionSplit.v4 + ipVersionSplit.v6}
              <div class="seg v4" style:width="{ipVersionSplit.v4 / itotal * 100}%"
                onmouseenter={(e) => showHover(e, ["IPv4", `${ipVersionSplit.v4} (${Math.round(ipVersionSplit.v4 / itotal * 100)}%)`])}
                onmouseleave={hideHover}
              ></div>
              <div class="seg v6" style:width="{ipVersionSplit.v6 / itotal * 100}%"
                onmouseenter={(e) => showHover(e, ["IPv6", `${ipVersionSplit.v6} (${Math.round(ipVersionSplit.v6 / itotal * 100)}%)`])}
                onmouseleave={hideHover}
              ></div>
            {:else}
              <div class="seg empty"></div>
            {/if}
          </div>
        </div>
      </div>
      <div class="breakdown-legend">
        <span><span class="legend-dot" style:background="#a6e3a1"></span> Allowed</span>
        <span><span class="legend-dot" style:background="#f38ba8"></span> Blocked</span>
        <span><span class="legend-dot" style:background="#89dceb"></span> TCP / IPv4</span>
        <span><span class="legend-dot" style:background="#f5c2e7"></span> UDP / IPv6</span>
      </div>
    </div>
  </div>

  <!-- Geographic Map -->
  <div class="chart-panel map-panel">
    <div class="chart-header">
      <span class="chart-title">Geographic Distribution</span>
      <Tooltip text="Shows where your connections went during the selected time range (up to 500 most recent). Click the map first, then scroll to zoom and drag to pan.">
        <span class="chart-hint">{mapConnections.length.toLocaleString()} connections mapped</span>
      </Tooltip>
    </div>
    <div class="map-container">
      <WorldMap connections={mapConnections} staticData={true} fullscreen={mapFullscreen} ontogglefullscreen={() => mapFullscreen = !mapFullscreen} />
    </div>
  </div>

  {/if}
</div>

{#if mapFullscreen}
  <div class="map-fullscreen-overlay">
    <div class="map-fullscreen-inner">
      <div class="map-fullscreen-header">
        <span class="chart-title">Geographic Distribution — {range}</span>
        <button class="close-btn" onclick={() => mapFullscreen = false}>&times;</button>
      </div>
      <div class="map-fullscreen-body">
        <WorldMap connections={mapConnections} staticData={true} fullscreen={true} ontogglefullscreen={() => mapFullscreen = false} />
      </div>
    </div>
  </div>
{/if}

{#if hoverInfo}
  <div class="hover-tooltip" style:top="{hoverInfo.y - 10}px" style:left="{hoverInfo.x + 12}px">
    {#each hoverInfo.lines as line, i}
      <div class:hover-title={i === 0} class:hover-detail={i > 0}>{line}</div>
    {/each}
  </div>
{/if}

<style>
  .analytics {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .header {
    display: flex;
    justify-content: space-between;
    align-items: center;
  }

  h2 { margin: 0; font-weight: 600; font-size: 1.1rem; color: #cdd6f4; }

  .total-badge {
    font-size: 0.75rem;
    color: #585b70;
    background: #1e1e2e;
    padding: 2px 10px;
    border-radius: 10px;
    border: 1px solid #313244;
  }

  .controls {
    display: flex;
    gap: 10px;
    align-items: center;
    flex-wrap: wrap;
  }

  .range-btns {
    display: flex;
    gap: 2px;
    background: #1e1e2e;
    border-radius: 6px;
    padding: 2px;
    border: 1px solid #313244;
  }

  .range-btn {
    background: transparent;
    color: #6c7086;
    border: none;
    border-radius: 4px;
    padding: 4px 10px;
    font-size: 0.75rem;
    cursor: pointer;
    font-weight: 600;
  }

  .range-btn:hover { background: #313244; color: #cdd6f4; }
  .range-btn.active { background: #45475a; color: #cdd6f4; }

  .filter-inputs {
    display: flex;
    gap: 6px;
    flex: 1;
  }

  .filter-input {
    flex: 1;
    min-width: 120px;
    background: #0d1117;
    border: 1px solid #30363d;
    border-radius: 6px;
    padding: 4px 10px;
    color: #e1e4e8;
    font-size: 0.8rem;
  }

  .filter-input:focus { outline: none; border-color: #58a6ff; }
  .filter-input::placeholder { color: #484f58; }

  .refresh-btn {
    background: #21262d;
    color: #e1e4e8;
    border: 1px solid #30363d;
    border-radius: 6px;
    padding: 4px 12px;
    font-size: 0.8rem;
    cursor: pointer;
  }

  .refresh-btn:hover { background: #30363d; }

  .active-filters {
    display: flex;
    gap: 6px;
  }

  .filter-tag {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    background: rgba(137, 180, 250, 0.15);
    color: #89b4fa;
    padding: 2px 10px;
    border-radius: 12px;
    font-size: 0.72rem;
  }

  .filter-tag button {
    background: none;
    border: none;
    color: #89b4fa;
    cursor: pointer;
    font-size: 0.9rem;
    padding: 0 2px;
    line-height: 1;
  }

  .loading-state {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 10px;
    padding: 4rem;
    color: #585b70;
  }

  .spinner {
    width: 24px;
    height: 24px;
    border: 2px solid #21262d;
    border-top-color: #58a6ff;
    border-radius: 50%;
    animation: spin 0.8s linear infinite;
  }

  @keyframes spin { to { transform: rotate(360deg); } }

  /* Tiles */
  .tiles-row {
    display: grid;
    grid-template-columns: repeat(5, 1fr);
    gap: 8px;
  }

  .tile {
    background: #1e1e2e;
    border: 1px solid #313244;
    border-radius: 8px;
    padding: 14px 10px;
    text-align: center;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    min-height: 90px;
  }

  .tile-value {
    display: block;
    font-size: 1.5rem;
    font-weight: 700;
    line-height: 1.2;
  }

  .tile-label {
    font-size: 0.6rem;
    color: #585b70;
    text-transform: uppercase;
    letter-spacing: 0.03em;
    margin-top: 6px;
  }

  .tile-donut {
    padding: 10px 14px;
  }

  .donut-row {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 14px;
  }

  .mini-donut {
    width: 72px;
    height: 72px;
    flex-shrink: 0;
  }

  .donut-legend {
    display: flex;
    flex-direction: column;
    gap: 5px;
    font-size: 0.75rem;
    color: #a6adc8;
    text-align: left;
  }

  .donut-legend strong {
    color: #cdd6f4;
    font-weight: 600;
  }

  /* Charts */
  .chart-panel {
    background: #1e1e2e;
    border: 1px solid #313244;
    border-radius: 8px;
    padding: 12px;
  }

  .chart-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 10px;
  }

  .chart-title {
    font-size: 0.75rem;
    font-weight: 700;
    color: #cdd6f4;
    text-transform: uppercase;
  }

  .chart-hint {
    font-size: 0.6rem;
    color: #585b70;
    border-bottom: 1px dotted #45475a;
  }

  .chart-legend {
    display: flex;
    align-items: center;
    gap: 4px;
    font-size: 0.6rem;
    color: #a6adc8;
  }

  .legend-dot {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    display: inline-block;
    margin-left: 6px;
  }

  .chart-empty {
    color: #585b70;
    font-size: 0.8rem;
    padding: 1.5rem 0;
    text-align: center;
  }

  /* Timeline */
  .timeline-chart {
    display: flex;
    align-items: flex-end;
    gap: 2px;
    height: 140px;
    padding-bottom: 18px;
    position: relative;
  }

  .time-col {
    flex: 1;
    height: 100%;
    display: flex;
    flex-direction: column;
    justify-content: flex-end;
    align-items: center;
    position: relative;
    cursor: crosshair;
  }

  .time-col:hover .time-stack {
    filter: brightness(1.2);
  }

  .time-stack {
    width: 100%;
    display: flex;
    flex-direction: column;
    border-radius: 2px 2px 0 0;
    overflow: hidden;
    transition: height 0.2s;
  }

  .time-seg.allow { background: #a6e3a1; flex: 1; }
  .time-seg.deny { background: #f38ba8; }

  .time-label {
    position: absolute;
    bottom: -16px;
    font-size: 0.55rem;
    color: #585b70;
    white-space: nowrap;
  }

  /* Horizontal bars */
  .bars-grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 10px;
  }

  .hbar-row {
    display: grid;
    grid-template-columns: 130px 1fr 42px;
    align-items: center;
    gap: 8px;
    padding: 4px 6px;
    border-radius: 4px;
    cursor: pointer;
  }

  .hbar-row:hover {
    background: #313244;
  }

  .hbar-row.active-filter {
    background: rgba(137, 180, 250, 0.1);
    outline: 1px solid rgba(137, 180, 250, 0.3);
  }

  .hbar-label {
    font-size: 0.72rem;
    color: #a6adc8;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-family: "SF Mono", "Fira Code", monospace;
    text-align: right;
  }

  .hbar-track {
    height: 14px;
    background: #181825;
    border-radius: 3px;
    overflow: hidden;
  }

  .hbar-fill {
    height: 100%;
    background: #89b4fa;
    border-radius: 3px;
    transition: width 0.3s;
  }

  .hbar-fill.dest { background: #cba6f7; }
  .hbar-fill.port { background: #89dceb; }

  .hbar-count {
    font-size: 0.65rem;
    color: #585b70;
    text-align: right;
  }

  /* Breakdown bars */
  .breakdown-bars {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .breakdown-item {
    display: flex;
    align-items: center;
    gap: 10px;
  }

  .breakdown-label {
    font-size: 0.7rem;
    color: #585b70;
    min-width: 60px;
  }

  .breakdown-bar {
    flex: 1;
    height: 20px;
    background: #181825;
    border-radius: 4px;
    overflow: hidden;
    display: flex;
  }

  .seg { transition: width 0.3s; cursor: crosshair; }
  .seg.allow { background: #a6e3a1; }
  .seg.deny { background: #f38ba8; }
  .seg.tcp { background: #89dceb; }
  .seg.udp { background: #f5c2e7; }
  .seg.v4 { background: #89dceb; }
  .seg.v6 { background: #f5c2e7; }
  .seg.other { background: #585b70; }
  .seg.empty { background: #313244; flex: 1; }

  .seg:hover { filter: brightness(1.2); }

  .breakdown-legend {
    display: flex;
    gap: 12px;
    margin-top: 10px;
    font-size: 0.6rem;
    color: #585b70;
  }

  /* Hover tooltip */
  .hover-tooltip {
    position: fixed;
    background: #1e1e2e;
    border: 1px solid #45475a;
    border-radius: 6px;
    padding: 6px 10px;
    z-index: 10000;
    pointer-events: none;
    box-shadow: 0 4px 12px rgba(0, 0, 0, 0.5);
    max-width: 240px;
  }

  .hover-title {
    font-size: 0.75rem;
    font-weight: 600;
    color: #cdd6f4;
    margin-bottom: 2px;
  }

  .hover-detail {
    font-size: 0.68rem;
    color: #a6adc8;
  }

  /* Map */
  .map-panel {
    padding: 12px 12px 0;
    display: flex;
    flex-direction: column;
  }

  .map-container {
    border-radius: 6px;
    overflow: hidden;
    aspect-ratio: 2 / 1;
    max-height: 50vw;
    width: 100%;
  }

  .map-fullscreen-overlay {
    position: fixed;
    inset: 0;
    z-index: 100;
    background: rgba(15, 17, 23, 0.92);
    display: flex;
    align-items: center;
    justify-content: center;
  }

  .map-fullscreen-inner {
    background: #1e1e2e;
    border: 1px solid #313244;
    border-radius: 10px;
    width: 94%;
    max-width: 1400px;
    max-height: 92vh;
    display: flex;
    flex-direction: column;
  }

  .map-fullscreen-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 12px 16px;
    border-bottom: 1px solid #313244;
  }

  .map-fullscreen-body {
    flex: 1;
    min-height: 500px;
    border-radius: 0 0 10px 10px;
    overflow: hidden;
  }

  .close-btn {
    background: none;
    border: none;
    color: #a6adc8;
    font-size: 1.3rem;
    cursor: pointer;
    padding: 0 4px;
    line-height: 1;
  }

  .close-btn:hover {
    color: #f38ba8;
  }

  @media (max-width: 900px) {
    .tiles-row { grid-template-columns: repeat(3, 1fr); }
    .bars-grid { grid-template-columns: 1fr; }
    .controls { flex-direction: column; align-items: stretch; }
    .filter-inputs { flex-direction: column; }
    .map-container { min-height: 250px; }
  }

  @media (max-width: 560px) {
    .tiles-row { grid-template-columns: 1fr 1fr; }
    .timeline-chart { height: 100px; }
  }
</style>
