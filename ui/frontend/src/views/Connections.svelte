<script lang="ts">
  import { getBackend, getRuntime } from "../lib/wails";
  import { appLog } from "../lib/logs";
  import Tooltip from "../components/Tooltip.svelte";

  const PROTOCOL_TIPS: Record<string, string> = {
    "TCP": "TCP (Transmission Control Protocol) — reliable, ordered delivery used by web browsing, email, file transfers. Ensures data arrives complete and in order.",
    "UDP": "UDP (User Datagram Protocol) — fast, lightweight protocol used by DNS, video streaming, gaming. No delivery guarantee, but much lower latency than TCP.",
  };

  const PORT_TIPS: Record<number, string> = {
    443: "HTTPS — encrypted web traffic. Almost all modern websites use this port.",
    80: "HTTP — unencrypted web traffic. Data can be read by anyone on the network.",
    53: "DNS — domain name lookups. Translates names like google.com into IP addresses.",
    22: "SSH — secure remote shell. Used by developers to connect to servers.",
    853: "DNS-over-TLS — encrypted DNS. Keeps your DNS queries private from your ISP.",
    993: "IMAPS — encrypted email (IMAP). Used by email clients to fetch messages securely.",
    587: "SMTP — email sending. The standard port for submitting outgoing email.",
    8080: "HTTP Proxy — alternative web port, often used by development servers or proxies.",
    5353: "mDNS — multicast DNS for local network discovery (finding printers, Chromecasts, etc.)",
    8009: "Chromecast — used by Google Cast devices for media streaming on your local network.",
  };

  const DISPLAY_LIMIT = 500;

  let connections: any[] = $state([]);
  let searchQuery = $state("");
  let verdictFilter = $state("all");
  let protocolFilter = $state("");
  let expandedId: number | null = $state(null);
  let totalCount = $state(0);
  let exporting = $state(false);
  let exportMessage = $state("");

  let destCounts: Map<string, number> = new Map();
  let topDests: [string, number][] = $state([]);
  let processCounts: Map<string, number> = new Map();
  let topProcesses: [string, number][] = $state([]);
  let protocolCounts: Map<string, number> = new Map();
  let topProtocols: [string, number][] = $state([]);
  let totalAllowed = $state(0);
  let totalDenied = $state(0);
  let uniqueDests = $state(0);
  let now = $state(Date.now());
  let lastStatsRebuild = 0;
  let statsRebuildPending = false;

  function timeAgo(ms: number): string {
    const diff = Math.max(0, now - ms);
    const sec = Math.floor(diff / 1000);
    if (sec < 60) return `${sec}s ago`;
    const min = Math.floor(sec / 60);
    if (min < 60) return `${min}m ago`;
    const hr = Math.floor(min / 60);
    return `${hr}h ${min % 60}m ago`;
  }

  function rebuildStatsNow() {
    lastStatsRebuild = Date.now();
    statsRebuildPending = false;
    destCounts.clear();
    processCounts.clear();
    protocolCounts.clear();
    let allowed = 0, denied = 0;
    for (const conn of connections) {
      const dest = conn.dst_host || conn.dst_ip || "unknown";
      destCounts.set(dest, (destCounts.get(dest) || 0) + 1);
      const proc = conn.process?.comm || conn.process?.path || "unknown";
      processCounts.set(proc, (processCounts.get(proc) || 0) + 1);
      const proto = (conn.protocol || "TCP").toUpperCase();
      protocolCounts.set(proto, (protocolCounts.get(proto) || 0) + 1);
      if (conn.verdict === "ACTION_ALLOW") allowed++;
      else if (conn.verdict === "ACTION_DENY") denied++;
    }
    totalAllowed = allowed;
    totalDenied = denied;
    uniqueDests = destCounts.size;
    topDests = [...destCounts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 10) as [string, number][];
    topProcesses = [...processCounts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 10) as [string, number][];
    topProtocols = [...protocolCounts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 6) as [string, number][];
  }

  function rebuildStats() {
    const elapsed = Date.now() - lastStatsRebuild;
    if (elapsed >= 1000) {
      rebuildStatsNow();
    } else if (!statsRebuildPending) {
      statsRebuildPending = true;
      setTimeout(rebuildStatsNow, 1000 - elapsed);
    }
  }

  let hasData = $derived(connections.length > 0);
  let filtersActive = $derived(searchQuery !== "" || verdictFilter !== "all" || protocolFilter !== "");
  let fetchCount = $state(0);

  function buildSparkline(bucketCount: number = 20): number[] {
    if (connections.length === 0) return new Array(bucketCount).fill(0);
    const times = connections.map(c => c.timestamp_ms).filter((t: number) => t > 0);
    if (times.length === 0) return new Array(bucketCount).fill(0);
    const minT = Math.min(...times);
    const maxT = Math.max(...times, Date.now());
    const range = Math.max(maxT - minT, 1);
    const buckets = new Array(bucketCount).fill(0);
    for (const t of times) {
      const idx = Math.min(Math.floor(((t - minT) / range) * bucketCount), bucketCount - 1);
      buckets[idx]++;
    }
    return buckets;
  }
  let sparklineData = $derived(buildSparkline());
  let sparklineMax = $derived(Math.max(1, ...sparklineData));

  async function createRuleFromConn(conn: any, action: string) {
    const backend = getBackend();
    if (!backend) return;
    const process = conn.process?.comm ?? "unknown";
    const dest = conn.dst_host || conn.dst_ip;
    const name = `${action} ${process} to ${dest}`;
    const operator = conn.process?.path ? "process_path" : "dest_host";
    const operand = conn.process?.path || dest;
    try {
      await backend.AddRule(name, action, operator, operand, "always");
    } catch (e) {
      console.error("create rule:", e);
    }
  }

  let dbLoaded = $state(false);

  let daemonConnected = $state(true);

  async function fetchConnections() {
    if (!daemonConnected) return;
    const api = await waitForBackend();
    try {
      const verdict = verdictFilter === "allowed" ? "allow" : verdictFilter === "denied" ? "deny" : "";
      const result = await api.GetConnectionsFiltered(
        DISPLAY_LIMIT, 0,
        "", "", "", 0,
        verdict, protocolFilter, searchQuery, 0, 0
      );
      if (result) {
        const records = result.records || [];
        totalCount = Number(result.total_count) || 0;
        connections = [...records];
        rebuildStats();
        dbLoaded = true;
      }
      fetchCount++;
    } catch (e: any) {
      if (!daemonConnected) return;
      appLog.error("Connections", `fetchConnections failed: ${e?.message ?? e}`);
    }
  }

  let searchTimeout: ReturnType<typeof setTimeout>;
  function onSearchChange() {
    clearTimeout(searchTimeout);
    searchTimeout = setTimeout(() => {
      fetchConnections();
    }, 300);
  }

  function onFilterChange() {
    fetchConnections();
  }

  async function exportPCAP() {
    const api = getBackend();
    if (!api) return;
    exporting = true;
    exportMessage = "";
    try {
      const verdict = verdictFilter === "allowed" ? "allow" : verdictFilter === "denied" ? "deny" : "";
      const result = await api.ExportPCAP("", "", "", 0, verdict, protocolFilter, searchQuery, 0, 0, 10000);
      if (result?.file_path) {
        exportMessage = `Exported ${result.packet_count} packets to ${result.file_path}`;
      }
    } catch (e: any) {
      exportMessage = `Export failed: ${e?.message ?? e}`;
    }
    exporting = false;
    setTimeout(() => exportMessage = "", 5000);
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

  if (typeof window !== "undefined") {
    setInterval(() => { now = Date.now(); }, 10000);

    let eventsReady = false;
    let pendingConns: any[] = [];
    let batchTimer: ReturnType<typeof setTimeout> | null = null;

    const tryRegisterEvents = () => {
      if (eventsReady) return true;
      const rt = getRuntime();
      if (!rt) return false;
      eventsReady = true;

      rt.EventsOn("connection:new", (conn: any) => {
        totalCount++;
        if (filtersActive) return;
        pendingConns.push(conn);
        if (!batchTimer) {
          batchTimer = setTimeout(() => {
            batchTimer = null;
            const batch = pendingConns;
            pendingConns = [];
            connections = [...batch.reverse(), ...connections].slice(0, DISPLAY_LIMIT);
            rebuildStats();
            fetchCount++;
          }, 200);
        }
      });

      rt.EventsOn("daemon:status", (s: any) => {
        daemonConnected = s.connected;
        if (s.connected && !dbLoaded) fetchConnections();
      });

      rt.EventsOn("stats:update", () => {
        if (!dbLoaded && daemonConnected) fetchConnections();
      });

      return true;
    };
    if (!tryRegisterEvents()) {
      const iv = setInterval(() => { if (tryRegisterEvents()) clearInterval(iv); }, 100);
    }

    fetchConnections();
    const retryInterval = setInterval(() => {
      if (dbLoaded || !daemonConnected) { clearInterval(retryInterval); return; }
      fetchConnections();
    }, 1500);
  }
</script>

<div class="connections">
  <div class="header">
    <h2>Live Connections</h2>
    <span class="count">Last {connections.length.toLocaleString()} of {totalCount.toLocaleString()} &middot; use SQL Console for deeper queries</span>
  </div>

  <div class="stats-row">
    <div class="stat-card">
      <span class="stat-value" style:color="#89b4fa">{totalCount.toLocaleString()}</span>
      <span class="stat-label">Total</span>
    </div>
    <div class="stat-card">
      <span class="stat-value" style:color="#a6e3a1">{totalAllowed}</span>
      <span class="stat-label">Allowed</span>
    </div>
    <div class="stat-card">
      <span class="stat-value" style:color="#f38ba8">{totalDenied}</span>
      <span class="stat-label">Denied</span>
    </div>
    <div class="stat-card">
      <span class="stat-value" style:color="#cba6f7">{uniqueDests}</span>
      <span class="stat-label">Unique Destinations</span>
    </div>
  </div>

  <div class="sparkline-panel">
    <span class="sparkline-title">Connection Activity</span>
    <div class="sparkline-chart">
      {#each sparklineData as val}
        {@const pct = Math.max(2, (val / sparklineMax) * 100)}
        <div class="spark-bar" style:height="{pct}%" style:background={val > 0 ? "#89b4fa" : "#21262d"}></div>
      {/each}
    </div>
  </div>

  <div class="toolbar">
    <input
      class="search"
      type="text"
      placeholder="Filter by process, host, IP, port, or PID..."
      bind:value={searchQuery}
      oninput={onSearchChange}
    />
    <div class="filter-btns">
      <button class="filter-btn" class:active={verdictFilter === "all"} onclick={() => { verdictFilter = "all"; onFilterChange(); }}>All</button>
      <button class="filter-btn allowed" class:active={verdictFilter === "allowed"} onclick={() => { verdictFilter = "allowed"; onFilterChange(); }}>Allowed</button>
      <button class="filter-btn denied" class:active={verdictFilter === "denied"} onclick={() => { verdictFilter = "denied"; onFilterChange(); }}>Denied</button>
    </div>
    <div class="filter-btns">
      <button class="filter-btn" class:active={protocolFilter === ""} onclick={() => { protocolFilter = ""; onFilterChange(); }}>All</button>
      <button class="filter-btn" class:active={protocolFilter === "TCP"} onclick={() => { protocolFilter = "TCP"; onFilterChange(); }}>TCP</button>
      <button class="filter-btn" class:active={protocolFilter === "UDP"} onclick={() => { protocolFilter = "UDP"; onFilterChange(); }}>UDP</button>
    </div>
    <button class="export-btn" onclick={exportPCAP} disabled={exporting}>
      {exporting ? "Exporting..." : "Export PCAP"}
    </button>
  </div>
  {#if exportMessage}
    <div class="export-msg" class:error={exportMessage.includes("failed")}>{exportMessage}</div>
  {/if}

  <div class="content-row" style="height: calc(100vh - 320px); min-height: 200px;">
    <div class="main-list">
      {#if hasData}
        <table>
          <thead>
            <tr>
              <th>Time</th>
              <th>Protocol</th>
              <th>Process</th>
              <th>Destination</th>
              <th>Port</th>
              <th>Verdict</th>
              <th>PID</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            {#each connections as conn, idx (conn.id ?? idx)}
              <tr class="conn-row" class:expanded={expandedId === conn.id} onclick={() => expandedId = expandedId === conn.id ? null : conn.id}>
                <td class="time-col">
                  {#if conn.timestamp_ms}
                    <div>{new Date(conn.timestamp_ms).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false })}</div>
                    <div class="time-ago">{timeAgo(conn.timestamp_ms)}</div>
                  {:else}
                    <div>—</div>
                  {/if}
                </td>
                <td class="proto">
                  {#if PROTOCOL_TIPS[conn.protocol]}
                    <Tooltip text={PROTOCOL_TIPS[conn.protocol]}>
                      <span class="tip-label">{conn.protocol}</span>
                    </Tooltip>
                  {:else}
                    {conn.protocol}
                  {/if}
                </td>
                <td class="process">{conn.process?.comm ?? "?"}</td>
                <td class="dest">{conn.dst_host || conn.dst_ip}</td>
                <td class="port">
                  {#if PORT_TIPS[conn.dst_port]}
                    <Tooltip text={PORT_TIPS[conn.dst_port]}>
                      <span class="tip-label">{conn.dst_port}</span>
                    </Tooltip>
                  {:else}
                    {conn.dst_port}
                  {/if}
                </td>
                <td>
                  {#if conn.verdict}
                    <span class="verdict-badge" class:allowed={conn.verdict === "ACTION_ALLOW"} class:denied={conn.verdict === "ACTION_DENY"}>
                      {conn.verdict === "ACTION_ALLOW" ? "Allow" : "Deny"}
                    </span>
                  {:else}
                    <span class="verdict-badge pending">Pending</span>
                  {/if}
                </td>
                <td class="pid">{conn.process?.pid ?? "?"}</td>
                <td class="actions">
                  <button class="action-btn allow-btn" title="Create allow rule" onclick={(e) => { e.stopPropagation(); createRuleFromConn(conn, "allow"); }}>+</button>
                  <button class="action-btn deny-btn" title="Create deny rule" onclick={(e) => { e.stopPropagation(); createRuleFromConn(conn, "deny"); }}>-</button>
                </td>
              </tr>
              {#if expandedId === conn.id}
                <tr class="detail-row">
                  <td colspan="8">
                    <div class="detail-grid">
                      <div class="detail-section">
                        <h4>Connection</h4>
                        <div class="detail-item">
                          <span class="detail-label">Protocol</span>
                          <span class="detail-value">
                            {#if PROTOCOL_TIPS[conn.protocol]}
                              <Tooltip text={PROTOCOL_TIPS[conn.protocol]}>
                                <span class="tip-label">{conn.protocol}</span>
                              </Tooltip>
                            {:else}
                              {conn.protocol}
                            {/if}
                          </span>
                        </div>
                        <div class="detail-item">
                          <Tooltip text="The local IP address and port on your machine that initiated this connection">
                            <span class="detail-label tip-label">Source</span>
                          </Tooltip>
                          <span class="detail-value mono">{conn.src_ip}:{conn.src_port}</span>
                        </div>
                        <div class="detail-item">
                          <Tooltip text={conn.dst_ip?.includes(":") ? "The remote server's IPv6 address — a 128-bit address in the newer internet protocol format" : "The remote server's IPv4 address — a 32-bit numeric address like 93.184.216.34"}>
                            <span class="detail-label tip-label">Destination IP</span>
                          </Tooltip>
                          <span class="detail-value mono">{conn.dst_ip}</span>
                        </div>
                        <div class="detail-item">
                          <Tooltip text="The domain name of the remote server, resolved via DNS. If blank, only the raw IP address was available.">
                            <span class="detail-label tip-label">Destination Host</span>
                          </Tooltip>
                          <span class="detail-value mono">{conn.dst_host || "—"}</span>
                        </div>
                        <div class="detail-item">
                          <span class="detail-label">Destination Port</span>
                          <span class="detail-value">
                            {conn.dst_port}
                            {#if PORT_TIPS[conn.dst_port]}
                              <Tooltip text={PORT_TIPS[conn.dst_port]}>
                                <span class="port-hint">({PORT_TIPS[conn.dst_port].split(" — ")[0]})</span>
                              </Tooltip>
                            {/if}
                          </span>
                        </div>
                        {#if conn.rule_name}
                          <div class="detail-item"><span class="detail-label">Matched Rule</span><span class="detail-value">{conn.rule_name}</span></div>
                        {/if}
                        {#if conn.timestamp_ms}
                          <div class="detail-item"><span class="detail-label">Time</span><span class="detail-value">{new Date(conn.timestamp_ms).toLocaleTimeString()}</span></div>
                        {/if}
                      </div>
                      <div class="detail-section">
                        <h4>Process</h4>
                        <div class="detail-item"><span class="detail-label">Name</span><span class="detail-value">{conn.process?.comm ?? "unknown"}</span></div>
                        <div class="detail-item"><span class="detail-label">PID</span><span class="detail-value">{conn.process?.pid ?? "?"}</span></div>
                        <div class="detail-item"><span class="detail-label">Path</span><span class="detail-value mono">{conn.process?.path || "—"}</span></div>
                        <div class="detail-item"><span class="detail-label">Command</span><span class="detail-value mono">{conn.process?.cmdline || "—"}</span></div>
                        {#if conn.process?.category}
                          <div class="detail-item"><span class="detail-label">Category</span><span class="detail-value"><span class="cat-badge">{conn.process.category}</span></span></div>
                        {/if}
                        {#if conn.process?.app_name}
                          <div class="detail-item"><span class="detail-label">App</span><span class="detail-value">{conn.process.app_name}</span></div>
                        {/if}
                      </div>
                    </div>
                  </td>
                </tr>
              {/if}
            {/each}
          </tbody>
        </table>
      {:else if fetchCount > 0}
        <div class="empty">No connections match your filter.</div>
      {:else}
        <div class="empty loading-state">
          <div class="spinner"></div>
          <p class="loading-text">Loading connections...</p>
          <p class="loading-hint">The daemon is running — data will appear shortly</p>
        </div>
      {/if}
    </div>

    <div class="side-panel">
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
      <div class="side-card">
        <span class="side-title">By Process</span>
        {#each topProcesses as [proc, count]}
          <div class="side-row">
            <span class="side-label">{proc}</span>
            <span class="side-count">{count}</span>
          </div>
        {/each}
        {#if topProcesses.length === 0}
          <div class="side-empty">No data</div>
        {/if}
      </div>
      <div class="side-card">
        <span class="side-title">Protocols</span>
        {#each topProtocols as [proto, count]}
          <div class="side-row">
            <span class="side-label">{proto}</span>
            <span class="side-count">{count}</span>
          </div>
        {/each}
        {#if topProtocols.length === 0}
          <div class="side-empty">No data</div>
        {/if}
      </div>
    </div>
  </div>
</div>

<style>
  .connections {
    display: flex;
    flex-direction: column;
    min-height: 0;
  }

  .header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 0.75rem;
    flex-shrink: 0;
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
    flex-shrink: 0;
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
  }

  .stat-label {
    font-size: 0.65rem;
    color: #585b70;
    text-transform: uppercase;
    letter-spacing: 0.03em;
  }

  .sparkline-panel {
    background: #161b22;
    border: 1px solid #21262d;
    border-radius: 8px;
    padding: 8px 10px;
    margin-bottom: 0.75rem;
    flex-shrink: 0;
  }

  .sparkline-title {
    font-size: 0.65rem;
    font-weight: 700;
    color: #585b70;
    text-transform: uppercase;
    display: block;
    margin-bottom: 4px;
  }

  .sparkline-chart {
    display: flex;
    align-items: flex-end;
    gap: 2px;
    height: 32px;
  }

  .spark-bar {
    flex: 1;
    min-height: 2px;
    border-radius: 1px;
    transition: height 0.2s;
  }

  .toolbar {
    display: flex;
    gap: 0.75rem;
    margin-bottom: 1rem;
    flex-shrink: 0;
  }

  .content-row {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 240px;
    gap: 1rem;
    flex: 1;
    min-height: 0;
    min-width: 0;
    overflow: hidden;
  }

  .main-list {
    overflow: auto;
    min-height: 0;
    min-width: 0;
    background: #0d1117;
  }

  .main-list::-webkit-scrollbar { width: 4px; }
  .main-list::-webkit-scrollbar-track { background: transparent; }
  .main-list::-webkit-scrollbar-thumb { background: #313244; border-radius: 2px; }

  .side-panel {
    display: flex;
    flex-direction: column;
    gap: 10px;
    overflow-y: auto;
    min-height: 0;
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

  .search {
    flex: 1;
    background: #0d1117;
    border: 1px solid #30363d;
    border-radius: 6px;
    padding: 0.45rem 0.75rem;
    color: #e1e4e8;
    font-size: 0.85rem;
  }

  .search:focus {
    outline: none;
    border-color: #58a6ff;
  }

  .search::placeholder {
    color: #484f58;
  }

  .filter-btns {
    display: flex;
    gap: 2px;
    background: #1e1e2e;
    border-radius: 6px;
    padding: 2px;
    border: 1px solid #313244;
  }

  .filter-btn {
    background: transparent;
    color: #6c7086;
    border: none;
    border-radius: 4px;
    padding: 4px 10px;
    font-size: 0.75rem;
    cursor: pointer;
    font-weight: 500;
    white-space: nowrap;
  }

  .filter-btn:hover { background: #313244; color: #cdd6f4; }
  .filter-btn.active { background: #45475a; color: #cdd6f4; }
  .filter-btn.allowed.active { background: #a6e3a133; color: #a6e3a1; }
  .filter-btn.denied.active { background: #f38ba833; color: #f38ba8; }

  .time-col { color: #585b70; font-size: 0.75rem; white-space: nowrap; }
  .time-ago { font-size: 0.6rem; color: #45475a; }

  .empty {
    padding: 3rem;
    text-align: center;
    color: #8b949e;
  }

  .loading-state {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 1rem;
    padding: 4rem 2rem;
    flex: 1;
    min-height: 300px;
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

  table {
    width: 100%;
    border-collapse: separate;
    border-spacing: 0;
    table-layout: fixed;
  }

  th {
    text-align: left;
    padding: 0.6rem 0.75rem;
    font-size: 0.75rem;
    text-transform: uppercase;
    color: #8b949e;
    background: #0d1117;
    position: sticky;
    top: 0;
    z-index: 5;
    border-bottom: 2px solid #21262d;
    box-shadow: 0 -20px 0 20px #0d1117;
  }

  tbody tr {
    background: #0d1117;
  }

  td {
    padding: 0.5rem 0.75rem;
    border-bottom: 1px solid #161b22;
    font-size: 0.85rem;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  tbody tr {
    background: #0d1117;
  }

  .conn-row {
    cursor: pointer;
  }

  .conn-row.expanded td {
    background: #161b22;
    border-bottom-color: transparent;
  }

  tbody tr:hover {
    background: #161b22;
  }

  .detail-row td {
    padding: 0;
    background: #161b22;
    border-bottom: 1px solid #21262d;
  }

  .detail-grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 1.5rem;
    padding: 1rem 1.5rem 1.25rem;
  }

  .detail-section h4 {
    margin: 0 0 0.5rem;
    font-size: 0.75rem;
    text-transform: uppercase;
    color: #8b949e;
    letter-spacing: 0.05em;
  }

  .detail-item {
    display: flex;
    justify-content: space-between;
    padding: 0.2rem 0;
    font-size: 0.8rem;
  }

  .detail-label {
    color: #8b949e;
  }

  .detail-value {
    color: #e1e4e8;
    text-align: right;
    max-width: 60%;
    word-break: break-all;
  }

  .detail-value.mono {
    font-family: "SF Mono", "Fira Code", monospace;
    font-size: 0.75rem;
  }

  .proto {
    color: #58a6ff;
    font-weight: 600;
  }

  .dest {
    font-family: "SF Mono", "Fira Code", monospace;
    font-size: 0.8rem;
  }

  .port {
    color: #8b949e;
  }

  .tip-label {
    border-bottom: 1px dotted #585b70;
  }

  .port-hint {
    color: #585b70;
    font-size: 0.75rem;
    margin-left: 4px;
    border-bottom: 1px dotted #45475a;
  }

  .pid {
    color: #8b949e;
    font-size: 0.8rem;
  }

  .verdict-badge {
    display: inline-block;
    padding: 0.1rem 0.4rem;
    border-radius: 4px;
    font-size: 0.7rem;
    font-weight: 600;
  }

  .verdict-badge.allowed {
    background: rgba(35, 134, 54, 0.2);
    color: #3fb950;
  }

  .verdict-badge.denied {
    background: rgba(218, 54, 51, 0.2);
    color: #f85149;
  }

  .verdict-badge.pending {
    background: rgba(136, 136, 136, 0.15);
    color: #8b949e;
  }

  .actions {
    display: flex;
    gap: 0.25rem;
  }

  .action-btn {
    width: 22px;
    height: 22px;
    border-radius: 4px;
    border: 1px solid #30363d;
    background: none;
    cursor: pointer;
    font-size: 0.8rem;
    font-weight: 700;
    line-height: 1;
    display: flex;
    align-items: center;
    justify-content: center;
    opacity: 0;
    transition: opacity 0.15s;
  }

  tr:hover .action-btn {
    opacity: 1;
  }

  .allow-btn {
    color: #3fb950;
  }

  .allow-btn:hover {
    background: rgba(35, 134, 54, 0.2);
    border-color: #238636;
  }

  .deny-btn {
    color: #f85149;
  }

  .deny-btn:hover {
    background: rgba(218, 54, 51, 0.2);
    border-color: #da3633;
  }

  .export-btn {
    background: #1f6feb;
    color: white;
    border: none;
    border-radius: 6px;
    padding: 0.45rem 0.75rem;
    font-size: 0.8rem;
    font-weight: 600;
    cursor: pointer;
    white-space: nowrap;
  }

  .export-btn:hover { background: #388bfd; }
  .export-btn:disabled { opacity: 0.5; cursor: default; }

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

  .cat-badge {
    display: inline-block;
    font-size: 0.65rem;
    font-weight: 600;
    padding: 0.1rem 0.4rem;
    border-radius: 4px;
    background: rgba(56, 139, 253, 0.15);
    color: #58a6ff;
  }

  @media (max-width: 900px) {
    .stats-row { grid-template-columns: repeat(2, 1fr); }
    .content-row { grid-template-columns: 1fr; }
  }
</style>
