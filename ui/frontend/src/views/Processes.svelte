<script lang="ts">
  import { getBackend, getRuntime } from "../lib/wails";
  import Tooltip from "../components/Tooltip.svelte";

  const PROTOCOL_TIPS: Record<string, string> = {
    "TCP": "TCP (Transmission Control Protocol) — reliable, ordered delivery used by web browsing, email, file transfers. Ensures data arrives complete and in order.",
    "UDP": "UDP (User Datagram Protocol) — fast, lightweight protocol used by DNS, video streaming, gaming. No delivery guarantee, but much lower latency than TCP.",
  };

  const PORT_TIPS: Record<number, string> = {
    443: "HTTPS — encrypted web traffic",
    80: "HTTP — unencrypted web traffic",
    53: "DNS — domain name lookups",
    22: "SSH — secure remote shell",
    853: "DNS-over-TLS — encrypted DNS queries",
    993: "IMAPS — encrypted email (IMAP)",
    587: "SMTP — email sending",
    8080: "HTTP Proxy — alternative web port",
    5353: "mDNS — local network discovery",
    8009: "Chromecast — Google Cast streaming",
  };

  function portFromDest(dest: string): number {
    const parts = dest.split(":");
    return Number(parts[parts.length - 1]) || 0;
  }

  type Process = {
    comm: string;
    path: string;
    pid: number;
    connections: any[];
    firstSeen: number;
    lastSeen: number;
  };

  const ACTIVE_THRESHOLD_MS = 5 * 60 * 1000; // 5 minutes

  let processes: Map<string, Process> = $state(new Map());
  let expanded: string | null = $state(null);
  let searchQuery = $state("");

  let totalConnections = $state(0);
  let uniqueDestinations = $state(0);
  let mostActive = $state("—");
  let topByConns: [string, number][] = $state([]);
  let destCounts: Map<string, number> = new Map();
  let topDests: [string, number][] = $state([]);

  function rebuildStats() {
    let total = 0;
    destCounts.clear();
    let maxConns = 0;
    let maxName = "—";
    for (const [, proc] of processes) {
      total += proc.connections.length;
      if (proc.connections.length > maxConns) {
        maxConns = proc.connections.length;
        maxName = proc.comm;
      }
      for (const c of proc.connections) {
        const dest = c.dst_host || c.dst_ip || "unknown";
        destCounts.set(dest, (destCounts.get(dest) || 0) + 1);
      }
    }
    totalConnections = total;
    uniqueDestinations = destCounts.size;
    mostActive = maxName;
    topByConns = [...processes.entries()]
      .map(([, p]) => [p.comm, p.connections.length] as [string, number])
      .sort((a, b) => b[1] - a[1])
      .slice(0, 10);
    topDests = [...destCounts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 10) as [string, number][];
  }

  function addConnection(conn: any) {
    const comm = conn.process?.comm || "unknown";
    const path = conn.process?.path || "unknown";
    const key = path !== "unknown" ? path : comm;
    const ts = conn.timestamp_ms || Date.now();
    const existing = processes.get(key);
    if (existing) {
      existing.connections = [conn, ...existing.connections];
      if (ts < existing.firstSeen) existing.firstSeen = ts;
      if (ts > existing.lastSeen) existing.lastSeen = ts;
      if (conn.process?.pid) existing.pid = conn.process.pid;
    } else {
      processes.set(key, {
        comm,
        path: conn.process?.path || "—",
        pid: conn.process?.pid ?? 0,
        connections: [conn],
        firstSeen: ts,
        lastSeen: ts,
      });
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
      const resp = await api.GetConnections(5000);
      const records = (resp as any)?.records ?? resp;
      if (records && records.length > 0) {
        const localProcs = new Map(processes);
        for (const rec of records) {
          const conn: any = rec.connection ?? rec;
          if ((rec as any).verdict) conn.verdict = (rec as any).verdict;
          const comm = conn.process?.comm || "unknown";
          const path = conn.process?.path || "unknown";
          const key = path !== "unknown" ? path : comm;
          const ts = conn.timestamp_ms || Date.now();
          const existing = localProcs.get(key);
          if (existing) {
            existing.connections.push(conn);
            if (ts < existing.firstSeen) existing.firstSeen = ts;
            if (ts > existing.lastSeen) existing.lastSeen = ts;
            if (conn.process?.pid) existing.pid = conn.process.pid;
          } else {
            localProcs.set(key, {
              comm,
              path: conn.process?.path || "—",
              pid: conn.process?.pid ?? 0,
              connections: [conn],
              firstSeen: ts,
              lastSeen: ts,
            });
          }
        }
        processes = localProcs;
        rebuildStats();
      }
    } catch (e) {
      console.error("Processes loadHistory failed:", e);
    }
  }

  let procLoaded = false;
  let procRetries = $state(0);
  let procStatus = $state("Connecting to daemon...");

  if (typeof window !== "undefined") {
    loadHistory().then(() => { if (processes.size > 0) procLoaded = true; else procStatus = "Loading processes..."; });

    const rt = getRuntime();
    if (rt) {
      rt.EventsOn("connection:new", (conn: any) => {
        addConnection(conn);
        processes = new Map(processes);
        rebuildStats();
      });

      rt.EventsOn("daemon:status", (s: any) => {
        if (s.connected) loadHistory();
      });

      rt.EventsOn("stats:update", () => {
        if (!procLoaded) {
          procRetries++;
          procStatus = procRetries <= 1 ? "Connecting to daemon..." : "Loading processes...";
          loadHistory().then(() => {
            if (processes.size > 0) procLoaded = true;
            else if (procRetries > 10) procStatus = "No connections recorded yet — waiting for activity...";
          });
        }
      });
    }
  }

  let exportMessage = $state("");
  let now = $state(Date.now());
  if (typeof window !== "undefined") {
    setInterval(() => { now = Date.now(); }, 10000);
  }

  function isActive(proc: Process): boolean {
    return (now - proc.lastSeen) < ACTIVE_THRESHOLD_MS;
  }

  function timeAgo(ms: number): string {
    const diff = Math.max(0, now - ms);
    const sec = Math.floor(diff / 1000);
    if (sec < 60) return `${sec}s ago`;
    const min = Math.floor(sec / 60);
    if (min < 60) return `${min}m ago`;
    const hr = Math.floor(min / 60);
    if (hr < 24) return `${hr}h ${min % 60}m ago`;
    const days = Math.floor(hr / 24);
    return `${days}d ago`;
  }

  function formatTime(ms: number): string {
    return new Date(ms).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false });
  }

  function formatDate(ms: number): string {
    return new Date(ms).toLocaleDateString([], { month: "short", day: "numeric" }) + " " + formatTime(ms);
  }

  function buildSparkline(conns: any[], bucketCount: number = 20): number[] {
    if (conns.length === 0) return new Array(bucketCount).fill(0);
    const times = conns.map(c => c.timestamp_ms || 0).filter(t => t > 0);
    if (times.length === 0) return new Array(bucketCount).fill(0);
    const minT = Math.min(...times);
    const maxT = Math.max(...times, now);
    const range = Math.max(maxT - minT, 1);
    const buckets = new Array(bucketCount).fill(0);
    for (const t of times) {
      const idx = Math.min(Math.floor(((t - minT) / range) * bucketCount), bucketCount - 1);
      buckets[idx]++;
    }
    return buckets;
  }

  function toggle(key: string) {
    expanded = expanded === key ? null : key;
  }

  async function exportProcessPCAP(processName: string) {
    const api = getBackend();
    if (!api) return;
    try {
      const result = await api.ExportPCAP(processName, "", "", 0, "", "", "", 0, 0, 10000);
      if (result?.file_path) {
        exportMessage = `Exported ${result.packet_count} packets for ${processName} to ${result.file_path}`;
      }
    } catch (e: any) {
      exportMessage = `Export failed: ${e?.message ?? e}`;
    }
    setTimeout(() => exportMessage = "", 5000);
  }

  function aggregateConnections(conns: any[]): { protocol: string; dest: string; count: number; pid: string }[] {
    const map = new Map<string, { protocol: string; dest: string; count: number; pid: string }>();
    for (const c of conns) {
      const proto = c.protocol || "TCP";
      const dest = `${c.dst_host || c.dst_ip}:${c.dst_port}`;
      const key = `${proto}|${dest}`;
      const existing = map.get(key);
      if (existing) {
        existing.count++;
      } else {
        map.set(key, { protocol: proto, dest, count: 1, pid: String(c.process?.pid ?? "?") });
      }
    }
    return [...map.values()].sort((a, b) => b.count - a.count);
  }

  function sortedProcesses(): [string, Process][] {
    let entries = [...processes.entries()];
    if (searchQuery) {
      const q = searchQuery.toLowerCase();
      entries = entries.filter(([key, proc]) =>
        proc.comm.toLowerCase().includes(q) ||
        proc.path.toLowerCase().includes(q) ||
        String(proc.pid).includes(q) ||
        proc.connections.some(c => (c.dst_host || c.dst_ip || "").toLowerCase().includes(q))
      );
    }
    return entries.sort(
      (a, b) => b[1].connections.length - a[1].connections.length
    );
  }
</script>

<div class="processes" style="display:flex;flex-direction:column;height:100%">
  <div class="header">
    <h2>Processes</h2>
    <span class="count">{sortedProcesses().length} of {processes.size}</span>
  </div>

  <div class="stats-row">
    <div class="stat-card">
      <span class="stat-value" style:color="#89b4fa">{processes.size}</span>
      <span class="stat-label">Total Processes</span>
    </div>
    <div class="stat-card">
      <span class="stat-value" style:color="#a6e3a1">{totalConnections}</span>
      <span class="stat-label">Total Connections</span>
    </div>
    <div class="stat-card">
      <span class="stat-value" style:color="#fab387">{mostActive}</span>
      <span class="stat-label">Most Active</span>
    </div>
    <div class="stat-card">
      <span class="stat-value" style:color="#cba6f7">{uniqueDestinations}</span>
      <span class="stat-label">Unique Destinations</span>
    </div>
  </div>

  <input
    class="search"
    type="text"
    placeholder="Filter by process name, path, PID, or destination..."
    bind:value={searchQuery}
  />
  {#if exportMessage}
    <div class="export-msg" class:error={exportMessage.includes("failed")}>{exportMessage}</div>
  {/if}

  <div class="content-row">
    <div class="main-list">
      {#if processes.size === 0}
        <div class="empty loading-state">
          <div class="spinner"></div>
          <p class="loading-text">{procStatus}</p>
          {#if procRetries > 3}
            <p class="loading-hint">The daemon is running — data will appear shortly</p>
          {/if}
        </div>
      {:else}
        <div class="process-list">
          {#each sortedProcesses() as [key, proc] (key)}
            {@const active = isActive(proc)}
            {@const sparkData = buildSparkline(proc.connections)}
            {@const sparkMax = Math.max(1, ...sparkData)}
            <div class="process-group">
              <div class="process-header" role="button" tabindex="0" onclick={() => toggle(key)} onkeydown={(e) => { if (e.key === 'Enter') toggle(key); }}>
                <span class="expand">{expanded === key ? "▼" : "▶"}</span>
                <span class="status-dot" class:active class:inactive={!active} title={active ? "Active" : "Inactive"}></span>
                <div class="process-info">
                  <div class="process-top-row">
                    <span class="process-name">{proc.comm}</span>
                    <span class="process-count">{proc.connections.length}</span>
                    <span class="process-pid">PID {proc.pid}</span>
                  </div>
                  <div class="process-meta">
                    <span class="process-path">{proc.path}</span>
                    <span class="process-times">
                      {timeAgo(proc.lastSeen)}
                      <span class="time-sep">·</span>
                      First: {formatDate(proc.firstSeen)}
                    </span>
                  </div>
                </div>
                <div class="sparkline" title="Connection activity over time">
                  {#each sparkData as val}
                    <div class="spark-bar" style:height="{Math.max(2, (val / sparkMax) * 100)}%" style:background={val > 0 ? (active ? "#a6e3a1" : "#585b70") : "#21262d"}></div>
                  {/each}
                </div>
                <button class="pcap-btn" title="Export PCAP for this process" onclick={(e) => { e.stopPropagation(); exportProcessPCAP(proc.comm); }}>PCAP</button>
              </div>

              {#if expanded === key}
                {@const grouped = aggregateConnections(proc.connections)}
                <div class="conn-list">
                  {#each grouped as g}
                    {@const port = portFromDest(g.dest)}
                    <div class="conn-row">
                      <span class="conn-proto">
                        {#if PROTOCOL_TIPS[g.protocol]}
                          <Tooltip text={PROTOCOL_TIPS[g.protocol]}>
                            <span class="tip-label">{g.protocol}</span>
                          </Tooltip>
                        {:else}
                          {g.protocol}
                        {/if}
                      </span>
                      <span class="conn-dest">{g.dest}</span>
                      {#if PORT_TIPS[port]}
                        <Tooltip text={PORT_TIPS[port]}>
                          <span class="conn-port-hint">{PORT_TIPS[port].split(" — ")[0]}</span>
                        </Tooltip>
                      {/if}
                      {#if g.count > 1}
                        <span class="conn-count">{g.count}</span>
                      {/if}
                      <span class="conn-pid">PID {g.pid}</span>
                    </div>
                  {/each}
                </div>
              {/if}
            </div>
          {/each}
        </div>
      {/if}
    </div>

    <div class="side-panel">
      <div class="side-card">
        <span class="side-title">Top Processes</span>
        {#each topByConns as [name, count]}
          <div class="side-row">
            <span class="side-label">{name}</span>
            <span class="side-count">{count}</span>
          </div>
        {/each}
        {#if topByConns.length === 0}
          <div class="side-empty">No data</div>
        {/if}
      </div>
      <div class="side-card">
        <span class="side-title">Top Destinations</span>
        {#each topDests as [host, count]}
          <div class="side-row">
            <span class="side-label">{host}</span>
            <span class="side-count">{count}</span>
          </div>
        {/each}
        {#if topDests.length === 0}
          <div class="side-empty">No data</div>
        {/if}
      </div>
    </div>
  </div>
</div>

<style>
  .header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 0.75rem;
  }

  h2 {
    margin: 0;
    font-weight: 600;
  }

  .count {
    font-size: 0.8rem;
    color: #8b949e;
  }

  .stats-row {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 8px;
    margin-bottom: 1rem;
  }

  .stat-card {
    background: #161b22;
    border: 1px solid #21262d;
    border-radius: 8px;
    padding: 0.75rem;
    text-align: center;
  }

  .stat-value {
    display: block;
    font-size: 1.3rem;
    font-weight: 700;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .stat-label {
    font-size: 0.65rem;
    color: #585b70;
    text-transform: uppercase;
    letter-spacing: 0.03em;
  }

  .search {
    width: 100%;
    background: #0d1117;
    border: 1px solid #30363d;
    border-radius: 6px;
    padding: 0.45rem 0.75rem;
    color: #e1e4e8;
    font-size: 0.85rem;
    margin-bottom: 1rem;
  }

  .content-row {
    display: grid;
    grid-template-columns: 1fr 240px;
    gap: 1rem;
    flex: 1;
    min-height: 0;
  }

  .main-list {
    overflow-y: auto;
    min-height: 0;
  }

  .main-list::-webkit-scrollbar { width: 4px; }
  .main-list::-webkit-scrollbar-track { background: transparent; }
  .main-list::-webkit-scrollbar-thumb { background: #313244; border-radius: 2px; }

  .side-panel {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .side-card {
    background: #161b22;
    border: 1px solid #21262d;
    border-radius: 8px;
    padding: 10px;
  }

  .side-title {
    display: block;
    font-size: 0.7rem;
    font-weight: 700;
    color: #cdd6f4;
    margin-bottom: 6px;
    text-transform: uppercase;
  }

  .side-row {
    display: flex;
    justify-content: space-between;
    padding: 2px 0;
    font-size: 0.75rem;
  }

  .side-label {
    color: #a6adc8;
    font-family: "SF Mono", "Fira Code", monospace;
    font-size: 0.7rem;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    flex: 1;
  }

  .side-count {
    color: #585b70;
    font-size: 0.7rem;
    margin-left: 8px;
    flex-shrink: 0;
  }

  .side-empty {
    color: #585b70;
    font-size: 0.75rem;
    padding: 0.5rem 0;
  }

  .search:focus {
    outline: none;
    border-color: #58a6ff;
  }

  .search::placeholder {
    color: #484f58;
  }

  .empty {
    background: #161b22;
    border: 1px dashed #21262d;
    border-radius: 8px;
    padding: 3rem;
    text-align: center;
    color: #8b949e;
  }

  .loading-state {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 1rem;
    padding: 4rem 2rem;
  }

  .spinner {
    width: 32px;
    height: 32px;
    border: 3px solid #21262d;
    border-top-color: #58a6ff;
    border-radius: 50%;
    animation: spin 0.8s linear infinite;
  }

  @keyframes spin {
    to { transform: rotate(360deg); }
  }

  .loading-text {
    margin: 0;
    font-size: 0.9rem;
    color: #c9d1d9;
    animation: pulse 2s ease-in-out infinite;
  }

  @keyframes pulse {
    0%, 100% { opacity: 1; }
    50% { opacity: 0.5; }
  }

  .loading-hint {
    margin: 0;
    font-size: 0.75rem;
    color: #585b70;
  }

  .process-list {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .process-group {
    background: #161b22;
    border-radius: 6px;
    overflow: hidden;
  }

  .process-header {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    width: 100%;
    padding: 0.5rem 0.75rem;
    background: none;
    color: #e1e4e8;
    cursor: pointer;
    text-align: left;
    font-size: 0.85rem;
  }

  .process-header:hover {
    background: #1c2129;
  }

  .expand {
    color: #8b949e;
    font-size: 0.7rem;
    width: 12px;
    flex-shrink: 0;
  }

  .status-dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    flex-shrink: 0;
  }

  .status-dot.active {
    background: #a6e3a1;
    box-shadow: 0 0 4px rgba(166, 227, 161, 0.4);
  }

  .status-dot.inactive {
    background: #585b70;
  }

  .process-info {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .process-top-row {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }

  .process-name {
    font-weight: 600;
  }

  .process-count {
    background: #21262d;
    color: #8b949e;
    padding: 0.1rem 0.4rem;
    border-radius: 10px;
    font-size: 0.7rem;
    min-width: 24px;
    text-align: center;
  }

  .process-pid {
    color: #585b70;
    font-size: 0.65rem;
    font-family: "SF Mono", "Fira Code", monospace;
  }

  .process-meta {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    font-size: 0.7rem;
  }

  .process-path {
    color: #6c7086;
    font-family: "SF Mono", "Fira Code", monospace;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    max-width: 300px;
  }

  .process-times {
    color: #585b70;
    white-space: nowrap;
    flex-shrink: 0;
  }

  .time-sep {
    margin: 0 2px;
    color: #45475a;
  }

  .sparkline {
    display: flex;
    align-items: flex-end;
    gap: 1px;
    width: 80px;
    height: 24px;
    flex-shrink: 0;
  }

  .spark-bar {
    flex: 1;
    min-height: 2px;
    border-radius: 1px;
    transition: height 0.2s;
  }

  .conn-list {
    border-top: 1px solid #21262d;
    padding: 0.25rem 0;
  }

  .conn-row {
    display: flex;
    gap: 0.75rem;
    padding: 0.35rem 0.75rem 0.35rem 2.5rem;
    font-size: 0.8rem;
  }

  .conn-row:hover {
    background: #1c2129;
  }

  .conn-proto {
    color: #58a6ff;
    font-weight: 600;
    min-width: 36px;
  }

  .conn-dest {
    font-family: "SF Mono", "Fira Code", monospace;
    font-size: 0.75rem;
    flex: 1;
  }

  .conn-count {
    background: #313244;
    color: #a6adc8;
    padding: 0.05rem 0.4rem;
    border-radius: 8px;
    font-size: 0.65rem;
    min-width: 20px;
    text-align: center;
  }

  .conn-pid {
    color: #8b949e;
    font-size: 0.75rem;
  }

  .conn-port-hint {
    color: #585b70;
    font-size: 0.65rem;
    border-bottom: 1px dotted #45475a;
  }

  .tip-label {
    border-bottom: 1px dotted #585b70;
  }

  .pcap-btn {
    background: #1f6feb;
    color: white;
    border: none;
    border-radius: 4px;
    padding: 0.15rem 0.5rem;
    font-size: 0.65rem;
    font-weight: 600;
    cursor: pointer;
    opacity: 0;
    transition: opacity 0.15s;
    margin-left: auto;
  }

  .process-header:hover .pcap-btn { opacity: 1; }
  .pcap-btn:hover { background: #388bfd; }

  .export-msg {
    font-size: 0.75rem;
    color: #3fb950;
    margin-bottom: 0.5rem;
    padding: 0.4rem 0.75rem;
    background: rgba(35, 134, 54, 0.1);
    border-radius: 4px;
  }

  .export-msg.error {
    color: #f85149;
    background: rgba(218, 54, 51, 0.1);
  }

  @media (max-width: 900px) {
    .stats-row { grid-template-columns: repeat(2, 1fr); }
    .content-row { grid-template-columns: 1fr; }
  }
</style>
