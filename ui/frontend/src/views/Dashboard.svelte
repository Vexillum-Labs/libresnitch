<script lang="ts">
  import { getBackend, getRuntime } from "../lib/wails";
  import StatCard from "../components/StatCard.svelte";
  import DonutChart from "../components/DonutChart.svelte";
  import TimelineChart from "../components/TimelineChart.svelte";
  import BarChart from "../components/BarChart.svelte";
  import WorldMap from "../components/WorldMap.svelte";

  let connected = $state(false);
  let paused = $state(false);
  let stats = $state({ total: 0, allowed: 0, denied: 0, rules: 0, uptime: 0 });

  // sparkline minute buckets (last 60 minutes)
  let connBuckets: number[] = $state(new Array(60).fill(0));
  let allowBuckets: number[] = $state(new Array(60).fill(0));
  let blockBuckets: number[] = $state(new Array(60).fill(0));
  let bucketMinute = -1;
  let prevTotal = -1;
  let prevAllowed = -1;
  let prevDenied = -1;

  // timeline data (24 hours)
  let timelineAllowed: number[] = $state([]);
  let timelineBlocked: number[] = $state([]);
  let timelineLabels: string[] = $state([]);

  // top-N data
  let topApps: [string, number][] = $state([]);
  let topDests: [string, number][] = $state([]);
  let topPorts: [string, number][] = $state([]);

  // all connections for map + aggregation
  let allConnections: any[] = $state([]);
  let appCounts: Map<string, number> = new Map();
  let destCounts: Map<string, number> = new Map();
  let portCounts: Map<string, number> = new Map();
  let hourBuckets: Map<string, { a: number; b: number }> = new Map();

  const PORT_NAMES: Record<string, string> = {
    "443": "443 HTTPS", "80": "80 HTTP", "53": "53 DNS",
    "22": "22 SSH", "993": "993 IMAPS", "587": "587 SMTP",
    "853": "853 DoT", "8443": "8443 HTTPS",
  };

  function updateSparklines() {
    const now = Math.floor(Date.now() / 60000);
    const total = stats.total;
    const allowed = stats.allowed;
    const denied = stats.denied;

    if (prevTotal < 0) {
      prevTotal = total;
      prevAllowed = allowed;
      prevDenied = denied;
      bucketMinute = now;
      return;
    }

    const dc = Math.max(0, total - prevTotal);
    const da = Math.max(0, allowed - prevAllowed);
    const db = Math.max(0, denied - prevDenied);

    if (now !== bucketMinute) {
      connBuckets = [...connBuckets.slice(1), 0];
      allowBuckets = [...allowBuckets.slice(1), 0];
      blockBuckets = [...blockBuckets.slice(1), 0];
      bucketMinute = now;
    }

    connBuckets[59] += dc;
    allowBuckets[59] += da;
    blockBuckets[59] += db;
    connBuckets = [...connBuckets];
    allowBuckets = [...allowBuckets];
    blockBuckets = [...blockBuckets];

    prevTotal = total;
    prevAllowed = allowed;
    prevDenied = denied;
  }

  function trackConnection(conn: any) {
    allConnections = [...allConnections, conn];

    // top apps
    const proc = conn.process?.comm || conn.process?.path || "unknown";
    appCounts.set(proc, (appCounts.get(proc) || 0) + 1);
    topApps = [...appCounts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 8) as [string, number][];

    // top destinations
    const dest = conn.dst_host || conn.dst_ip || "unknown";
    destCounts.set(dest, (destCounts.get(dest) || 0) + 1);
    topDests = [...destCounts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 8) as [string, number][];

    // top ports
    const port = String(conn.dst_port || "?");
    const portLabel = PORT_NAMES[port] || port;
    portCounts.set(portLabel, (portCounts.get(portLabel) || 0) + 1);
    topPorts = [...portCounts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 8) as [string, number][];

    // hourly timeline
    const hour = new Date().toISOString().slice(0, 13);
    const bucket = hourBuckets.get(hour) || { a: 0, b: 0 };
    const isBlocked = conn.verdict?.toLowerCase().includes("deny") || conn.verdict?.toLowerCase().includes("drop");
    if (isBlocked) bucket.b++;
    else bucket.a++;
    hourBuckets.set(hour, bucket);
    rebuildTimeline();
  }

  function rebuildTimeline() {
    const now = new Date();
    now.setMinutes(0, 0, 0);
    const labels: string[] = [];
    const allowed: number[] = [];
    const blocked: number[] = [];
    for (let i = 23; i >= 0; i--) {
      const dt = new Date(now.getTime() - i * 3600000);
      const key = dt.toISOString().slice(0, 13);
      const bucket = hourBuckets.get(key);
      labels.push(dt.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", hour12: false }));
      allowed.push(bucket?.a || 0);
      blocked.push(bucket?.b || 0);
    }
    timelineLabels = labels;
    timelineAllowed = allowed;
    timelineBlocked = blocked;
  }

  async function fetchStats() {
    const api = getBackend();
    if (!api) return;
    try {
      const s = await api.GetDaemonStatus();
      if (s.connected) {
        connected = true;
        stats = {
          total: (s.total as number) ?? 0,
          allowed: (s.allowed as number) ?? 0,
          denied: (s.denied as number) ?? 0,
          rules: (s.rules as number) ?? 0,
          uptime: (s.uptime as number) ?? 0,
        };
        paused = (s.paused as boolean) ?? false;
        updateSparklines();
      } else {
        connected = false;
      }
    } catch {
      connected = false;
    }
  }

  async function loadHistory() {
    const api = getBackend();
    if (!api) return;
    try {
      const conns = await api.GetConnections(500);
      if (conns) {
        for (const c of conns) trackConnection(c);
      }
    } catch {}
  }

  if (typeof window !== "undefined") {
    fetchStats();
    loadHistory();
    setInterval(fetchStats, 2000);
    rebuildTimeline();

    const rt = getRuntime();
    if (rt) {
      rt.EventsOn("daemon:status", (s: any) => {
        connected = s.connected;
        if (s.connected) loadHistory();
      });

      rt.EventsOn("connection:new", (conn: any) => {
        trackConnection(conn);
      });

      rt.EventsOn("stats:update", (s: any) => {
        stats = {
          total: s.total ?? 0,
          allowed: s.allowed ?? 0,
          denied: s.denied ?? 0,
          rules: s.rules ?? 0,
          uptime: s.uptime ?? 0,
        };
        updateSparklines();
      });

      rt.EventsOn("daemon:info", (info: any) => {
        if (info.paused !== undefined) paused = info.paused;
      });
    }
  }

  let mapFullscreen = $state(false);

  async function togglePause() {
    const api = getBackend();
    if (!api) return;
    try {
      await api.SetPaused(!paused);
      paused = !paused;
    } catch {}
  }

  function formatUptime(seconds: number): string {
    const h = Math.floor(seconds / 3600);
    const m = Math.floor((seconds % 3600) / 60);
    const s = Math.floor(seconds % 60);
    if (h > 0) return `${h}h ${m}m ${s}s`;
    if (m > 0) return `${m}m ${s}s`;
    return `${s}s`;
  }
</script>

{#if mapFullscreen}
  <div class="map-fullscreen">
    <WorldMap connections={allConnections} fullscreen={true} ontogglefullscreen={() => mapFullscreen = false} />
  </div>
{:else}
<div class="dashboard">
  <div class="title-row">
    <h2>Dashboard</h2>
    <div class="title-actions">
      {#if connected}
        <button class="pause-btn" class:paused={paused} onclick={togglePause}>
          {paused ? "Resume" : "Pause"}
        </button>
      {/if}
      <span class="status" class:online={connected} class:paused={paused}>
        {#if !connected}Daemon disconnected
        {:else if paused}Paused
        {:else}Active{/if}
      </span>
    </div>
  </div>

  <div class="stat-row">
    <StatCard title="CONNECTIONS" value={stats.total.toLocaleString()} color="#89b4fa" data={connBuckets} />
    <StatCard title="ALLOWED" value={stats.allowed.toLocaleString()} color="#a6e3a1" data={allowBuckets} />
    <StatCard title="BLOCKED" value={stats.denied.toLocaleString()} color="#f38ba8" data={blockBuckets} />
    <StatCard title="UPTIME" value={formatUptime(stats.uptime)} color="#fab387" />
  </div>

  <div class="map-charts-row">
    <div class="map-section">
      <WorldMap connections={allConnections} fullscreen={false} ontogglefullscreen={() => mapFullscreen = true} />
    </div>
    <div class="side-charts">
      <div class="timeline-wrap">
        <TimelineChart allowed={timelineAllowed} blocked={timelineBlocked} labels={timelineLabels} />
      </div>
      <div class="donut-wrap">
        <DonutChart allowed={stats.allowed} blocked={stats.denied} />
      </div>
    </div>
  </div>

  <div class="bars-row">
    <div class="bar-wrap">
      <BarChart title="Top Applications" items={topApps} />
    </div>
    <div class="bar-wrap">
      <BarChart title="Top Destinations" items={topDests} />
    </div>
    <div class="bar-wrap">
      <BarChart title="Top Ports" items={topPorts} />
    </div>
  </div>
</div>
{/if}

<style>
  .dashboard {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .title-row {
    display: flex;
    justify-content: space-between;
    align-items: center;
  }

  .title-row h2 {
    margin: 0;
    font-weight: 600;
    font-size: 1.1rem;
    color: #cdd6f4;
  }

  .title-actions {
    display: flex;
    align-items: center;
    gap: 0.75rem;
  }

  .status {
    font-size: 0.75rem;
    padding: 0.2rem 0.6rem;
    border-radius: 12px;
    background: rgba(218, 54, 51, 0.15);
    color: #f85149;
  }

  .status.online {
    background: rgba(166, 227, 161, 0.15);
    color: #a6e3a1;
  }

  .status.paused {
    background: rgba(249, 226, 175, 0.15);
    color: #f9e2af;
  }

  .pause-btn {
    padding: 0.2rem 0.6rem;
    border-radius: 6px;
    border: 1px solid #45475a;
    background: #313244;
    color: #cdd6f4;
    font-size: 0.75rem;
    cursor: pointer;
  }

  .pause-btn:hover { background: #45475a; }
  .pause-btn.paused { border-color: #a6e3a1; color: #a6e3a1; }

  .stat-row {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 8px;
  }

  .map-fullscreen {
    position: fixed;
    inset: 0;
    z-index: 100;
    background: #0f1117;
  }

  .map-charts-row {
    display: grid;
    grid-template-columns: 3fr 2fr;
    gap: 10px;
    min-height: 420px;
  }

  .map-section {
    border-radius: 8px;
    overflow: hidden;
    border: 1px solid #313244;
    min-height: 420px;
  }

  .side-charts {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .timeline-wrap {
    flex: 1;
    background: #1e1e2e;
    border: 1px solid #313244;
    border-radius: 8px;
    padding: 8px;
    min-height: 0;
  }

  .donut-wrap {
    background: #1e1e2e;
    border: 1px solid #313244;
    border-radius: 8px;
    padding: 8px;
    display: flex;
    align-items: center;
    justify-content: center;
  }

  .bars-row {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 10px;
  }

  .bar-wrap {
    background: #1e1e2e;
    border: 1px solid #313244;
    border-radius: 8px;
    padding: 10px;
  }

  @media (max-width: 900px) {
    .stat-row { grid-template-columns: repeat(2, 1fr); }
    .map-charts-row { grid-template-columns: 1fr; }
    .map-section { min-height: 280px; }
    .bars-row { grid-template-columns: 1fr; }
  }
</style>
