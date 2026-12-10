<script lang="ts">
  import { getBackend, getRuntime } from "../lib/wails";

  type Process = {
    comm: string;
    path: string;
    pid: number;
    connections: any[];
  };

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
    const existing = processes.get(key);
    if (existing) {
      existing.connections = [conn, ...existing.connections];
    } else {
      processes.set(key, {
        comm,
        path: conn.process?.path || "—",
        pid: conn.process?.pid ?? 0,
        connections: [conn],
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
      const records = await api.GetConnections(50000);
      if (records && records.length > 0) {
        const localProcs = new Map(processes);
        for (const rec of records) {
          const conn: any = rec.connection ?? rec;
          if ((rec as any).verdict) conn.verdict = (rec as any).verdict;
          const comm = conn.process?.comm || "unknown";
          const path = conn.process?.path || "unknown";
          const key = path !== "unknown" ? path : comm;
          const existing = localProcs.get(key);
          if (existing) {
            existing.connections.push(conn);
          } else {
            localProcs.set(key, {
              comm,
              path: conn.process?.path || "—",
              pid: conn.process?.pid ?? 0,
              connections: [conn],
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
            <div class="process-group">
              <div class="process-header" role="button" tabindex="0" onclick={() => toggle(key)} onkeydown={(e) => { if (e.key === 'Enter') toggle(key); }}>
                <span class="expand">{expanded === key ? "▼" : "▶"}</span>
                <span class="process-name">{proc.comm}</span>
                <span class="process-count">{proc.connections.length}</span>
                <span class="process-path">{proc.path}</span>
                <button class="pcap-btn" title="Export PCAP for this process" onclick={(e) => { e.stopPropagation(); exportProcessPCAP(proc.comm); }}>PCAP</button>
              </div>

              {#if expanded === key}
                {@const grouped = aggregateConnections(proc.connections)}
                <div class="conn-list">
                  {#each grouped as g}
                    <div class="conn-row">
                      <span class="conn-proto">{g.protocol}</span>
                      <span class="conn-dest">{g.dest}</span>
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
    gap: 0.75rem;
    width: 100%;
    padding: 0.65rem 0.75rem;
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
  }

  .process-name {
    font-weight: 600;
    min-width: 120px;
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

  .process-path {
    color: #8b949e;
    font-family: "SF Mono", "Fira Code", monospace;
    font-size: 0.75rem;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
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
