<script lang="ts">
  import { getBackend, getRuntime } from "../lib/wails";
  import StatCard from "../components/StatCard.svelte";
  import DonutChart from "../components/DonutChart.svelte";
  import TimelineChart from "../components/TimelineChart.svelte";
  import BarChart from "../components/BarChart.svelte";
  import WorldMap from "../components/WorldMap.svelte";
  import Tooltip from "../components/Tooltip.svelte";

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

  // timeline data (last 30 five-minute buckets = 2.5 hours)
  let timelineAllowed: number[] = $state([]);
  let timelineBlocked: number[] = $state([]);
  let timelineLabels: string[] = $state([]);

  // top-N data
  let topApps: [string, number][] = $state([]);
  let topDests: [string, number][] = $state([]);
  let topPorts: [string, number][] = $state([]);

  // all connections for map + aggregation
  let allConnections: any[] = $state([]);
  let recentActivity: any[] = $state([]);
  let uniqueApps = $state(0);
  let uniqueDests = $state(0);
  let appCounts: Map<string, number> = new Map();
  let destCounts: Map<string, number> = new Map();
  let portCounts: Map<string, number> = new Map();
  let hourBuckets: Map<string, { a: number; b: number }> = new Map();

  // extra widgets
  let countryCounts: Map<string, number> = new Map();
  let topCountries: [string, number][] = $state([]);
  let protocolCounts: Map<string, number> = new Map();
  let topProtocols: [string, number][] = $state([]);
  let dnsQueries: any[] = $state([]);
  let blockedAttempts: any[] = $state([]);
  let connRateBuckets: number[] = $state(new Array(30).fill(0));
  let connRateBucket = -1;
  let connRatePrev = -1;
  let maxRate = $derived(Math.max(1, ...connRateBuckets));
  let ipv4Count = $state(0);
  let ipv6Count = $state(0);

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

  function updateConnRate() {
    const now = Math.floor(Date.now() / 10000);
    const total = stats.total;

    if (connRatePrev < 0) {
      connRatePrev = total;
      connRateBucket = now;
      return;
    }

    const delta = Math.max(0, total - connRatePrev);

    if (now !== connRateBucket) {
      const gap = Math.min(now - connRateBucket, 30);
      for (let i = 0; i < gap; i++) {
        connRateBuckets = [...connRateBuckets.slice(1), 0];
      }
      connRateBucket = now;
    }

    connRateBuckets[29] += delta;
    connRateBuckets = [...connRateBuckets];
    connRatePrev = total;
  }

  let pendingConns: any[] = [];
  let batchFlushTimer: ReturnType<typeof setTimeout> | null = null;

  function queueConnection(conn: any) {
    pendingConns.push(conn);
    if (!batchFlushTimer) {
      batchFlushTimer = setTimeout(() => {
        batchFlushTimer = null;
        const batch = pendingConns;
        pendingConns = [];
        if (batch.length > 0) batchLoadConnections(batch);
      }, 200);
    }
  }

  function rebuildTimeline() {
    const nowBucket = Math.floor(Date.now() / 300000);
    const labels: string[] = [];
    const allowed: number[] = [];
    const blocked: number[] = [];
    for (let i = 35; i >= 0; i--) {
      const key = (nowBucket - i).toString();
      const dt = new Date((nowBucket - i) * 300000);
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
        syncUptime(stats.uptime);
        updateSparklines();
        updateConnRate();
      } else {
        connected = false;
      }
    } catch {
      connected = false;
    }
  }

  function waitForBackend(): Promise<any> {
    const api = getBackend();
    if (api) return Promise.resolve(api);
    return new Promise((resolve) => {
      const iv = setInterval(() => {
        const a = getBackend();
        if (a) { clearInterval(iv); resolve(a); }
      }, 200);
    });
  }

  async function loadHistory() {
    try {
      const api = await waitForBackend();
      const connResp = await api.GetConnections(2000);
      const conns = (connResp as any)?.records ?? connResp;
      if (conns && conns.length > 0) {
        batchLoadConnections(conns);
      }
      historyLoaded = true;
      if (blockedAttempts.length === 0 && stats.denied > 0) {
        try {
          const blockedResp = await api.GetConnectionsFiltered(100, 0, "", "", "", 0, "deny", "", "", 0, 0);
          const blocked = (blockedResp as any)?.records ?? blockedResp;
          if (blocked && blocked.length > 0) {
            const newBlocked = blocked.filter((c: any) => !blockedAttempts.some((b: any) => b.id === c.id));
            if (newBlocked.length > 0) batchLoadConnections(newBlocked);
          }
        } catch {}
      }
    } catch (e) {
      console.error("Dashboard loadHistory failed:", e);
      historyLoaded = true;
    }
  }

  function batchLoadConnections(conns: any[]) {
    const localAppCounts = new Map(appCounts);
    const localDestCounts = new Map(destCounts);
    const localPortCounts = new Map(portCounts);
    const localProtocolCounts = new Map(protocolCounts);
    const localHourBuckets = new Map(hourBuckets);
    const localBlocked: any[] = [...blockedAttempts];
    const localDns: any[] = [...dnsQueries];
    const localRecent: any[] = [...recentActivity];
    let localV4 = ipv4Count;
    let localV6 = ipv6Count;

    for (const conn of conns) {
      const proc = conn.process?.comm || conn.process?.path || "unknown";
      localAppCounts.set(proc, (localAppCounts.get(proc) || 0) + 1);

      const dest = conn.dst_host || conn.dst_ip || "unknown";
      localDestCounts.set(dest, (localDestCounts.get(dest) || 0) + 1);

      const port = String(conn.dst_port || "?");
      const portLabel = PORT_NAMES[port] || port;
      localPortCounts.set(portLabel, (localPortCounts.get(portLabel) || 0) + 1);

      const connTime = conn.timestamp_ms ? new Date(conn.timestamp_ms) : new Date();
      const bucketKey = Math.floor(connTime.getTime() / 300000).toString();
      const bucket = localHourBuckets.get(bucketKey) || { a: 0, b: 0 };
      const isBlocked = conn.verdict?.toLowerCase().includes("deny") || conn.verdict?.toLowerCase().includes("drop");
      if (isBlocked) bucket.b++;
      else bucket.a++;
      localHourBuckets.set(bucketKey, bucket);

      const proto = (conn.protocol || "TCP").toUpperCase();
      localProtocolCounts.set(proto, (localProtocolCounts.get(proto) || 0) + 1);

      const ip = conn.dst_ip || conn.src_ip || "";
      if (ip.includes(":")) localV6++;
      else if (ip) localV4++;

      const dstPort = Number(conn.dst_port);
      if (dstPort === 53 || dstPort === 853) {
        localDns.push({ host: dest, process: proc, port: dstPort, time: conn.timestamp_ms });
      }

      if (isBlocked) localBlocked.push(conn);
    }

    // Build allConnections in one spread, capped at 5000
    const combined = [...allConnections, ...conns];
    allConnections = combined.length > 5000 ? combined.slice(-5000) : combined;

    // Prepend new connections to recent activity
    const newRecent = [...conns].reverse();
    recentActivity = [...newRecent, ...localRecent].slice(0, 100);

    appCounts = localAppCounts;
    destCounts = localDestCounts;
    portCounts = localPortCounts;
    protocolCounts = localProtocolCounts;
    hourBuckets = localHourBuckets;
    ipv4Count = localV4;
    ipv6Count = localV6;

    topApps = [...localAppCounts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 8) as [string, number][];
    uniqueApps = localAppCounts.size;
    topDests = [...localDestCounts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 8) as [string, number][];
    uniqueDests = localDestCounts.size;
    topPorts = [...localPortCounts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 8) as [string, number][];
    topProtocols = [...localProtocolCounts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 6) as [string, number][];
    blockedAttempts = localBlocked.slice(-100);
    dnsQueries = localDns.slice(-100);

    rebuildTimeline();
  }

  function rebuildCountries() {
    countryCounts.clear();
    for (const conn of allConnections) {
      const country = conn._country || conn.country;
      if (country) {
        countryCounts.set(country, (countryCounts.get(country) || 0) + 1);
      }
    }
    topCountries = [...countryCounts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 8) as [string, number][];
  }

  // smooth uptime: tick locally every frame between daemon polls
  let localUptime = $state(0);
  let lastUptimeSync = 0;
  let lastUptimeValue = 0;
  let uptimeSynced = false;
  function syncUptime(serverUptime: number) {
    lastUptimeValue = serverUptime;
    lastUptimeSync = Date.now();
    localUptime = serverUptime;
    uptimeSynced = true;
  }

  let dashLoaded = $state(false);
  let historyLoaded = $state(false);

  if (typeof window !== "undefined") {
    waitForBackend().then(() => {
      fetchStats().then(() => {
        if (connected) {
          dashLoaded = true;
          if (!historyLoaded) {
            historyLoaded = true;
            loadHistory();
          }
        }
      });
    });
    setInterval(fetchStats, 5000);
    setInterval(rebuildCountries, 5000);
    setInterval(rebuildTimeline, 10000);
    setInterval(() => {
      if (uptimeSynced) {
        const elapsed = Math.floor((Date.now() - lastUptimeSync) / 1000);
        localUptime = lastUptimeValue + elapsed;
      }
    }, 1000);
    rebuildTimeline();

    const rt = getRuntime();
    if (rt) {
      rt.EventsOn("daemon:status", (s: any) => {
        connected = s.connected;
        if (s.connected) {
          dashLoaded = true;
          if (!historyLoaded) {
            historyLoaded = true;
            loadHistory();
          }
        }
      });

      rt.EventsOn("connection:new", (conn: any) => {
        connected = true;
        queueConnection(conn);
      });

      rt.EventsOn("stats:update", (s: any) => {
        connected = true;
        dashLoaded = true;
        stats = {
          total: s.total ?? 0,
          allowed: s.allowed ?? 0,
          denied: s.denied ?? 0,
          rules: s.rules ?? 0,
          uptime: s.uptime ?? 0,
        };
        syncUptime(stats.uptime);
        updateSparklines();
        updateConnRate();
      });

      rt.EventsOn("daemon:info", (info: any) => {
        if (info.paused !== undefined) paused = info.paused;
      });
    }
  }

  const THREE_HOURS_MS = 3 * 60 * 60 * 1000;
  let dashMapConnections = $derived.by(() => {
    const cutoff = Date.now() - THREE_HOURS_MS;
    return allConnections.filter(c => !c.timestamp_ms || c.timestamp_ms >= cutoff);
  });

  let mapFullscreen = $state(false);
  let expandedPanel: string | null = $state(null);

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

{#if expandedPanel}
  <div class="panel-fullscreen">
    <div class="panel-fullscreen-inner">
      <div class="panel-fullscreen-header">
        <span class="panel-title">{expandedPanel === "activity" ? "Recent Activity" : expandedPanel === "blocked" ? "Blocked Attempts" : "DNS Queries"} ({expandedPanel === "activity" ? recentActivity.length : expandedPanel === "blocked" ? blockedAttempts.length : dnsQueries.length})</span>
        <button class="close-btn" onclick={() => expandedPanel = null}>&times;</button>
      </div>
      <div class="panel-fullscreen-body">
        {#if expandedPanel === "activity"}
          {#each recentActivity as conn}
            {@const isBlocked = conn.verdict?.includes("DENY") || conn.verdict?.includes("deny")}
            <div class="activity-item">
              <span class="activity-dot" class:allowed={!isBlocked} class:denied={isBlocked}></span>
              <span class="activity-process">{conn.process?.comm ?? "?"}</span>
              <span class="activity-arrow">&rarr;</span>
              <span class="activity-dest">{conn.dst_host || conn.dst_ip}:{conn.dst_port}</span>
              {#if conn.timestamp_ms}
                <span class="activity-time">{new Date(conn.timestamp_ms).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false })}</span>
              {/if}
            </div>
          {/each}
        {:else if expandedPanel === "blocked"}
          {#each blockedAttempts as conn}
            <div class="activity-item">
              <span class="activity-dot denied"></span>
              <span class="activity-process">{conn.process?.comm ?? "?"}</span>
              <span class="activity-arrow">&rarr;</span>
              <span class="activity-dest">{conn.dst_host || conn.dst_ip}:{conn.dst_port}</span>
              {#if conn.timestamp_ms}
                <span class="activity-time">{new Date(conn.timestamp_ms).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false })}</span>
              {/if}
            </div>
          {/each}
        {:else}
          {#each dnsQueries as q}
            <div class="activity-item">
              <span class="activity-dot" style:background="#89dceb"></span>
              <span class="activity-process">{q.process}</span>
              <span class="activity-arrow">&rarr;</span>
              <span class="activity-dest">{q.host}:{q.port}</span>
              {#if q.time}
                <span class="activity-time">{new Date(q.time).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false })}</span>
              {/if}
            </div>
          {/each}
        {/if}
      </div>
    </div>
  </div>
{:else if mapFullscreen}
  <div class="panel-fullscreen">
    <div class="panel-fullscreen-inner map-fullscreen-inner">
      <div class="panel-fullscreen-header">
        <span class="panel-title">Network Map &mdash; {dashMapConnections.length} connections (3h)</span>
        <button class="close-btn" onclick={() => mapFullscreen = false}>&times;</button>
      </div>
      <div class="map-fullscreen-body">
        <WorldMap connections={dashMapConnections} fullscreen={true} ontogglefullscreen={() => mapFullscreen = false} />
      </div>
    </div>
  </div>
{:else}
<div class="dashboard">
  <div class="title-row">
    <h2>Dashboard</h2>
    <div class="status-row">
      <span class="status-dot" class:online={connected && !paused} class:paused={connected && paused}></span>
      <span class="status-text" class:online={connected && !paused} class:paused={connected && paused}>
        {!connected ? 'Firewall Disconnected' : paused ? 'Firewall Paused' : 'Application Firewall Active'}
      </span>
    </div>
  </div>

  <div class="stat-row">
    <StatCard title="CONNECTIONS" value={stats.total.toLocaleString()} color="#89b4fa" data={connBuckets} />
    <StatCard title="ALLOWED" value={stats.allowed.toLocaleString()} color="#a6e3a1" data={allowBuckets} />
    <StatCard title="BLOCKED" value={stats.denied.toLocaleString()} color="#f38ba8" data={blockBuckets} />
    <StatCard title="UPTIME" value={formatUptime(localUptime)} color="#fab387" />
  </div>

  <div class="map-charts-row">
    <div class="panel map-panel">
      <div class="panel-header">
        <span class="panel-title">Network Map</span>
      </div>
      <div class="map-section">
        <WorldMap connections={dashMapConnections} fullscreen={false} ontogglefullscreen={() => mapFullscreen = true} />
      </div>
    </div>
    <div class="side-charts">
      <div class="panel timeline-wrap">
        <div class="panel-header">
          <span class="panel-title">Connection Activity</span>
          <div class="timeline-legend">
            <span class="legend-dot" style:background="#a6e3a1"></span> Allowed
            <span class="legend-dot" style:background="#f38ba8"></span> Blocked
          </div>
        </div>
        {#if !historyLoaded}
          <div class="panel-loading"><span class="mini-spinner"></span> Loading activity...</div>
        {:else}
          <TimelineChart allowed={timelineAllowed} blocked={timelineBlocked} labels={timelineLabels} />
        {/if}
      </div>
      <div class="panel donut-wrap">
        {#if !historyLoaded}
          <div class="panel-loading"><span class="mini-spinner"></span> Loading data...</div>
        {:else}
          <DonutChart allowed={stats.allowed} blocked={stats.denied} />
        {/if}
      </div>
    </div>
  </div>

  <div class="bars-row">
    <div class="panel">
      {#if !historyLoaded}
        <div class="panel-loading"><span class="mini-spinner"></span> Loading applications...</div>
      {:else}
        <BarChart title="Top Applications" items={topApps} />
      {/if}
    </div>
    <div class="panel">
      {#if !historyLoaded}
        <div class="panel-loading"><span class="mini-spinner"></span> Loading destinations...</div>
      {:else}
        <BarChart title="Top Destinations" items={topDests} />
      {/if}
    </div>
    <div class="panel">
      {#if !historyLoaded}
        <div class="panel-loading"><span class="mini-spinner"></span> Loading ports...</div>
      {:else}
        <BarChart title="Top Ports" items={topPorts} />
      {/if}
    </div>
  </div>

  <div class="bottom-row">
    <div class="panel activity-panel">
      <div class="panel-header">
        <span class="panel-title">Recent Activity</span>
        <button class="expand-btn" onclick={() => expandedPanel = "activity"} title="Expand">{recentActivity.length} &middot; &#x26F6;</button>
      </div>
      {#if !historyLoaded}
        <div class="empty-hint"><span class="mini-spinner"></span> Loading activity...</div>
      {:else if recentActivity.length === 0}
        <div class="empty-hint">No activity yet</div>
      {:else}
        <div class="activity-scroll">
          {#each recentActivity.slice(0, 10) as conn}
            {@const isBlocked = conn.verdict?.includes("DENY") || conn.verdict?.includes("deny")}
            <div class="activity-item">
              <span class="activity-dot" class:allowed={!isBlocked} class:denied={isBlocked}></span>
              <span class="activity-process">{conn.process?.comm ?? "?"}</span>
              <span class="activity-arrow">&rarr;</span>
              <span class="activity-dest">{conn.dst_host || conn.dst_ip}:{conn.dst_port}</span>
              {#if conn.timestamp_ms}
                <span class="activity-time">{new Date(conn.timestamp_ms).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false })}</span>
              {/if}
            </div>
          {/each}
        </div>
      {/if}
    </div>
    <div class="panel summary-panel">
      <div class="panel-header">
        <span class="panel-title">Summary</span>
      </div>
      <div class="summary-grid">
        <div class="summary-item">
          <span class="summary-value" style:color="#89b4fa">{uniqueApps}</span>
          <Tooltip text="Number of distinct applications that have made network connections since the daemon started">
            <span class="summary-label">Unique Apps</span>
          </Tooltip>
        </div>
        <div class="summary-item">
          <span class="summary-value" style:color="#cba6f7">{uniqueDests}</span>
          <Tooltip text="Number of unique remote servers or IP addresses your applications have connected to">
            <span class="summary-label">Unique Destinations</span>
          </Tooltip>
        </div>
        <div class="summary-item">
          <span class="summary-value" style:color="#a6e3a1">{stats.rules}</span>
          <Tooltip text="Firewall rules that decide whether to allow or block connections. Rules can be created from prompts or added manually.">
            <span class="summary-label">Active Rules</span>
          </Tooltip>
        </div>
        <div class="summary-item">
          <span class="summary-value" style:color="#f9e2af">{stats.total > 0 ? Math.round((stats.denied / stats.total) * 100) : 0}%</span>
          <Tooltip text="Percentage of connection attempts that were blocked by your firewall rules">
            <span class="summary-label">Block Rate</span>
          </Tooltip>
        </div>
        <div class="summary-item">
          <span class="summary-value" style:color="#89dceb">{ipv4Count.toLocaleString()}</span>
          <Tooltip text="IPv4 (Internet Protocol version 4) uses 32-bit addresses like 192.168.1.1. It's the most common protocol for internet traffic today.">
            <span class="summary-label">IPv4 Connections</span>
          </Tooltip>
        </div>
        <div class="summary-item">
          <span class="summary-value" style:color="#f5c2e7">{ipv6Count.toLocaleString()}</span>
          <Tooltip text="IPv6 (Internet Protocol version 6) uses 128-bit addresses like 2001:db8::1. It's the newer protocol designed to replace IPv4 as addresses run out.">
            <span class="summary-label">IPv6 Connections</span>
          </Tooltip>
        </div>
      </div>
    </div>
  </div>

  <div class="extra-row">
    <div class="panel">
      <div class="panel-header">
        <span class="panel-title">Connection Rate</span>
      </div>
      {#if !historyLoaded}
        <div class="panel-loading"><span class="mini-spinner"></span> Loading rate data...</div>
      {:else}
        <div class="rate-chart">
          {#each connRateBuckets as val, i}
            <div class="rate-bar" style:height="{Math.max(2, (val / maxRate) * 100)}%" style:background={val > 0 ? "#89b4fa" : "#313244"} title="{val} conn/10s"></div>
          {/each}
        </div>
        <div class="rate-label">{connRateBuckets[29]} conn/10s &mdash; last 5 min</div>
      {/if}
    </div>
    <div class="panel">
      {#if !historyLoaded}
        <div class="panel-loading"><span class="mini-spinner"></span> Loading protocols...</div>
      {:else}
        <BarChart title="Protocols" items={topProtocols} />
      {/if}
    </div>
    <div class="panel">
      {#if !historyLoaded}
        <div class="panel-loading"><span class="mini-spinner"></span> Loading countries...</div>
      {:else}
        <BarChart title="Top Countries" items={topCountries} />
      {/if}
    </div>
  </div>

  <div class="bottom-row">
    <div class="panel activity-panel">
      <div class="panel-header">
        <span class="panel-title">Blocked Attempts</span>
        <button class="expand-btn" onclick={() => expandedPanel = "blocked"} title="Expand">{blockedAttempts.length} &middot; &#x26F6;</button>
      </div>
      {#if !historyLoaded}
        <div class="empty-hint"><span class="mini-spinner"></span> Loading blocked attempts...</div>
      {:else if blockedAttempts.length === 0}
        <div class="empty-hint">No blocked connections yet</div>
      {:else}
        <div class="activity-scroll">
          {#each blockedAttempts.slice(0, 10) as conn}
            <div class="activity-item">
              <span class="activity-dot denied"></span>
              <span class="activity-process">{conn.process?.comm ?? "?"}</span>
              <span class="activity-arrow">&rarr;</span>
              <span class="activity-dest">{conn.dst_host || conn.dst_ip}:{conn.dst_port}</span>
              {#if conn.timestamp_ms}
                <span class="activity-time">{new Date(conn.timestamp_ms).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false })}</span>
              {/if}
            </div>
          {/each}
        </div>
      {/if}
    </div>
    <div class="panel activity-panel">
      <div class="panel-header">
        <span class="panel-title">DNS Queries</span>
        <button class="expand-btn" onclick={() => expandedPanel = "dns"} title="Expand">{dnsQueries.length} &middot; &#x26F6;</button>
      </div>
      {#if !historyLoaded}
        <div class="empty-hint"><span class="mini-spinner"></span> Loading DNS queries...</div>
      {:else if dnsQueries.length === 0}
        <div class="empty-hint">No DNS traffic observed yet</div>
      {:else}
        <div class="activity-scroll">
          {#each dnsQueries.slice(0, 10) as q}
            <div class="activity-item">
              <span class="activity-dot" style:background="#89dceb"></span>
              <span class="activity-process">{q.process}</span>
              <span class="activity-arrow">&rarr;</span>
              <span class="activity-dest">{q.host}:{q.port}</span>
              {#if q.time}
                <span class="activity-time">{new Date(q.time).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false })}</span>
              {/if}
            </div>
          {/each}
        </div>
      {/if}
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

  .status-row {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-right: 8px;
  }

  .status-dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: #f85149;
    flex-shrink: 0;
  }

  .status-dot.online {
    background: #a6e3a1;
    box-shadow: 0 0 6px rgba(166, 227, 161, 0.5);
  }

  .status-dot.paused {
    background: #f9e2af;
    box-shadow: 0 0 6px rgba(249, 226, 175, 0.5);
  }

  .status-text {
    font-size: 0.72rem;
    color: #585b70;
    font-weight: 500;
  }

  .status-text.online {
    color: #a6e3a1;
  }

  .status-text.paused {
    color: #f9e2af;
  }

  .stat-row {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 8px;
  }

  .panel {
    background: #1e1e2e;
    border: 1px solid #313244;
    border-radius: 8px;
    padding: 12px;
  }

  .panel-title {
    display: block;
    font-size: 0.75rem;
    font-weight: 700;
    color: #cdd6f4;
    margin: 0;
  }

  .panel-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 10px;
  }

  .expand-btn {
    background: none;
    border: 1px solid #313244;
    border-radius: 4px;
    color: #585b70;
    font-size: 0.65rem;
    padding: 2px 6px;
    cursor: pointer;
    margin-bottom: 4px;
  }

  .expand-btn:hover {
    color: #cdd6f4;
    border-color: #45475a;
  }

  .panel-fullscreen {
    position: fixed;
    inset: 0;
    z-index: 100;
    background: rgba(15, 17, 23, 0.92);
    display: flex;
    align-items: center;
    justify-content: center;
  }

  .panel-fullscreen-inner {
    background: #1e1e2e;
    border: 1px solid #313244;
    border-radius: 10px;
    width: 90%;
    max-width: 800px;
    max-height: 85vh;
    display: flex;
    flex-direction: column;
  }

  .panel-fullscreen-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 12px 16px;
    border-bottom: 1px solid #313244;
  }

  .panel-fullscreen-header .panel-title {
    margin-bottom: 0;
    font-size: 0.85rem;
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

  .panel-fullscreen-body {
    overflow-y: auto;
    padding: 8px 12px;
    flex: 1;
  }

  .map-fullscreen-inner {
    width: 94%;
    max-width: 1400px;
    max-height: 92vh;
  }

  .map-fullscreen-body {
    flex: 1;
    min-height: 500px;
    border-radius: 0 0 10px 10px;
    overflow: hidden;
  }

  .map-charts-row {
    display: grid;
    grid-template-columns: 3fr 2fr;
    gap: 10px;
    min-height: 420px;
  }

  .map-panel {
    padding: 10px 10px 0;
    display: flex;
    flex-direction: column;
  }

  .map-section {
    border-radius: 6px;
    overflow: hidden;
    flex: 1;
    min-height: 390px;
  }

  .side-charts {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .timeline-wrap {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }

  .donut-wrap {
    display: flex;
    align-items: center;
    justify-content: center;
  }

  .bars-row {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 10px;
  }

  .bars-row > .panel {
    min-height: 150px;
  }

  .bottom-row {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 10px;
  }

  .bottom-row > .panel {
    min-height: 180px;
    display: flex;
    flex-direction: column;
  }

  .bottom-row > .panel .activity-scroll {
    flex: 1;
  }

  .activity-scroll {
    display: flex;
    flex-direction: column;
    gap: 2px;
    max-height: 280px;
    overflow-y: auto;
    margin-top: 4px;
  }

  .activity-scroll::-webkit-scrollbar {
    width: 4px;
  }

  .activity-scroll::-webkit-scrollbar-track {
    background: transparent;
  }

  .activity-scroll::-webkit-scrollbar-thumb {
    background: #313244;
    border-radius: 2px;
  }

  .activity-item {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 4px 6px;
    border-radius: 4px;
    font-size: 0.78rem;
  }

  .activity-item:hover {
    background: #313244;
  }

  .activity-dot {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    flex-shrink: 0;
  }

  .activity-dot.allowed { background: #a6e3a1; }
  .activity-dot.denied { background: #f38ba8; }

  .activity-process {
    color: #89b4fa;
    font-weight: 600;
    min-width: 70px;
  }

  .activity-arrow {
    color: #45475a;
    font-size: 0.7rem;
  }

  .activity-dest {
    flex: 1;
    color: #a6adc8;
    font-family: "SF Mono", "Fira Code", monospace;
    font-size: 0.72rem;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .activity-time {
    color: #585b70;
    font-size: 0.65rem;
    flex-shrink: 0;
  }

  .empty-hint {
    color: #585b70;
    font-size: 0.8rem;
    padding: 1rem 0;
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }

  .panel-loading {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 0.5rem;
    padding: 2rem 0;
    color: #585b70;
    font-size: 0.8rem;
    flex: 1;
  }

  .mini-spinner {
    display: inline-block;
    width: 14px;
    height: 14px;
    border: 2px solid #21262d;
    border-top-color: #58a6ff;
    border-radius: 50%;
    animation: dash-spin 0.8s linear infinite;
  }

  @keyframes dash-spin {
    to { transform: rotate(360deg); }
  }

  .summary-panel {
    display: flex;
    flex-direction: column;
  }

  .summary-grid {
    display: grid;
    grid-template-columns: 1fr 1fr 1fr;
    gap: 10px;
    flex: 1;
  }

  .summary-item {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 16px 8px;
    background: #181825;
    border-radius: 8px;
    min-height: 80px;
  }

  .summary-value {
    font-size: 1.8rem;
    font-weight: 700;
    line-height: 1.2;
  }

  .summary-label {
    font-size: 0.65rem;
    color: #585b70;
    text-transform: uppercase;
    letter-spacing: 0.03em;
    margin-top: 4px;
  }

  .extra-row {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 10px;
  }

  .extra-row > .panel {
    min-height: 150px;
    display: flex;
    flex-direction: column;
  }

  .timeline-legend {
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

  .rate-chart {
    display: flex;
    align-items: flex-end;
    gap: 2px;
    height: 60px;
    padding: 4px 0;
  }

  .rate-bar {
    flex: 1;
    border-radius: 2px 2px 0 0;
    min-height: 2px;
    transition: height 0.3s;
  }

  .rate-label {
    font-size: 0.65rem;
    color: #585b70;
    text-align: center;
    margin-top: 4px;
  }

  @media (min-width: 1600px) {
    .bars-row { grid-template-columns: repeat(3, 1fr); gap: 14px; }
    .extra-row { grid-template-columns: repeat(3, 1fr); gap: 14px; }
    .bottom-row { grid-template-columns: 1fr 1fr; gap: 14px; }
    .map-charts-row { gap: 14px; }
    .stat-row { gap: 12px; }
  }

  @media (max-width: 900px) {
    .stat-row { grid-template-columns: repeat(2, 1fr); }
    .map-charts-row { grid-template-columns: 1fr; }
    .map-section { min-height: 280px; }
    .bars-row { grid-template-columns: 1fr; }
    .bottom-row { grid-template-columns: 1fr; }
    .extra-row { grid-template-columns: 1fr; }
  }

  @media (max-width: 560px) {
    .stat-row { grid-template-columns: 1fr 1fr; gap: 6px; }
    .map-section { min-height: 200px; }
    .dashboard { gap: 8px; }
    .panel { padding: 8px; }
  }
</style>
