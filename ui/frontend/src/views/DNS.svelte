<script lang="ts">
  import { getBackend, getRuntime } from "../lib/wails";

  type DNSEntry = {
    process: string;
    processPath: string;
    host: string;
    ip: string;
    port: number;
    protocol: string;
    verdict: string;
    timestamp: number;
  };

  let entries: DNSEntry[] = $state([]);
  let searchQuery = $state("");
  let filterType = $state("all");

  let hostCounts: Map<string, number> = new Map();
  let topHosts: [string, number][] = $state([]);
  let processCounts: Map<string, number> = new Map();
  let topProcesses: [string, number][] = $state([]);
  let totalQueries = $state(0);
  let uniqueHosts = $state(0);

  function addEntry(conn: any) {
    const port = Number(conn.dst_port);
    if (port !== 53 && port !== 853) return;

    const entry: DNSEntry = {
      process: conn.process?.comm ?? "unknown",
      processPath: conn.process?.path ?? "",
      host: conn.dst_host || conn.dst_ip || "unknown",
      ip: conn.dst_ip || "",
      port,
      protocol: conn.protocol || "UDP",
      verdict: conn.verdict || "",
      timestamp: conn.timestamp_ms || Date.now(),
    };

    entries = [entry, ...entries.slice(0, 499)];
    totalQueries++;

    hostCounts.set(entry.host, (hostCounts.get(entry.host) || 0) + 1);
    topHosts = [...hostCounts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 10) as [string, number][];
    uniqueHosts = hostCounts.size;

    processCounts.set(entry.process, (processCounts.get(entry.process) || 0) + 1);
    topProcesses = [...processCounts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 10) as [string, number][];
  }

  let filteredEntries = $derived.by(() => {
    let items = entries;
    if (filterType === "dns") items = items.filter(e => e.port === 53);
    else if (filterType === "dot") items = items.filter(e => e.port === 853);
    if (searchQuery) {
      const q = searchQuery.toLowerCase();
      items = items.filter(e =>
        e.host.toLowerCase().includes(q) ||
        e.process.toLowerCase().includes(q) ||
        e.ip.includes(q)
      );
    }
    return items;
  });

  let currentPage = $state(0);
  let pageSize = 100;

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
    const api = await waitForBackend();
    try {
      const resp = await api.GetDNSRecordsFiltered(
        pageSize, currentPage * pageSize,
        "", "", "", searchQuery, 0, 0
      );
      if (resp?.records) {
        entries = [];
        hostCounts.clear();
        processCounts.clear();
        totalQueries = Number(resp.total_queries) || 0;
        for (const r of resp.records as any[]) {
          const entry: DNSEntry = {
            process: r.process || "unknown",
            processPath: r.process_path || "",
            host: r.domain || "unknown",
            ip: (r.ips as string[])?.[0] || "",
            port: r.query_type === "AAAA" ? 53 : 53,
            protocol: r.query_type || "A",
            verdict: "",
            timestamp: r.timestamp_ms || Date.now(),
          };
          entries.push(entry);
          hostCounts.set(entry.host, (hostCounts.get(entry.host) || 0) + 1);
          if (entry.process) processCounts.set(entry.process, (processCounts.get(entry.process) || 0) + 1);
        }
        entries = [...entries];
        topHosts = [...hostCounts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 10) as [string, number][];
        uniqueHosts = hostCounts.size;
        topProcesses = [...processCounts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 10) as [string, number][];
      }
    } catch {
      // fall back to connection-based detection
      try {
        const conns = await api.GetConnections(1000);
        if (conns) {
          for (const c of conns) addEntry(c);
        }
      } catch {}
    }
  }

  let searchTimeout: ReturnType<typeof setTimeout>;
  function onSearchChange() {
    clearTimeout(searchTimeout);
    searchTimeout = setTimeout(() => {
      currentPage = 0;
      loadHistory();
    }, 300);
  }

  function nextPage() { currentPage++; loadHistory(); }
  function prevPage() { if (currentPage > 0) { currentPage--; loadHistory(); } }

  let dnsLoaded = false;
  let dnsRetries = $state(0);
  let dnsStatus = $state("Connecting to daemon...");

  if (typeof window !== "undefined") {
    loadHistory().then(() => { if (entries.length > 0) dnsLoaded = true; else dnsStatus = "Loading DNS records..."; });

    const rt = getRuntime();
    if (rt) {
      rt.EventsOn("connection:new", (conn: any) => {
        addEntry(conn);
      });
      rt.EventsOn("daemon:status", (s: any) => {
        if (s.connected) loadHistory();
      });
      rt.EventsOn("stats:update", () => {
        if (!dnsLoaded) {
          dnsRetries++;
          dnsStatus = dnsRetries <= 1 ? "Connecting to daemon..." : "Loading DNS records...";
          loadHistory().then(() => {
            if (entries.length > 0) dnsLoaded = true;
            else if (dnsRetries > 10) dnsStatus = "No DNS queries recorded yet — waiting for activity...";
          });
        }
      });
    }
  }
</script>

<div class="dns-view" style="display:flex;flex-direction:column;height:100%">
  <div class="header">
    <h2>DNS Traffic</h2>
    <span class="count">{filteredEntries.length} queries</span>
  </div>

  <div class="stats-row">
    <div class="stat-card">
      <span class="stat-value">{totalQueries}</span>
      <span class="stat-label">Total Queries</span>
    </div>
    <div class="stat-card">
      <span class="stat-value">{uniqueHosts}</span>
      <span class="stat-label">Unique Resolvers</span>
    </div>
    <div class="stat-card">
      <span class="stat-value">{entries.filter(e => e.port === 53).length}</span>
      <span class="stat-label">DNS (port 53)</span>
    </div>
    <div class="stat-card">
      <span class="stat-value">{entries.filter(e => e.port === 853).length}</span>
      <span class="stat-label">DoT (port 853)</span>
    </div>
  </div>

  <div class="toolbar">
    <input
      class="search"
      type="text"
      placeholder="Filter by host, process, or IP..."
      bind:value={searchQuery}
      oninput={onSearchChange}
    />
    <select class="filter-select" bind:value={filterType}>
      <option value="all">All</option>
      <option value="dns">DNS (53)</option>
      <option value="dot">DoT (853)</option>
    </select>
  </div>

  <div class="content-row">
    <div class="main-list">
      {#if filteredEntries.length === 0}
        {#if entries.length === 0}
          <div class="empty loading-state">
            <div class="spinner"></div>
            <p class="loading-text">{dnsStatus}</p>
            {#if dnsRetries > 3}
              <p class="loading-hint">The daemon is running — data will appear shortly</p>
            {/if}
          </div>
        {:else}
          <div class="empty">No queries match your filter.</div>
        {/if}
      {:else}
        <table>
          <thead>
            <tr>
              <th>Time</th>
              <th>Process</th>
              <th>Destination</th>
              <th>Port</th>
              <th>Protocol</th>
              <th>Status</th>
            </tr>
          </thead>
          <tbody>
            {#each filteredEntries as entry}
              {@const isBlocked = entry.verdict?.toLowerCase().includes("deny")}
              <tr>
                <td class="time-col">{new Date(entry.timestamp).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false })}</td>
                <td class="process-col" title={entry.processPath}>{entry.process}</td>
                <td class="dest-col">{entry.host}</td>
                <td class="port-col">{entry.port === 853 ? "853 DoT" : "53 DNS"}</td>
                <td class="proto-col">{entry.protocol}</td>
                <td>
                  <span class="verdict-badge" class:allowed={!isBlocked} class:denied={isBlocked}>
                    {isBlocked ? "Blocked" : "Allowed"}
                  </span>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      {/if}
      {#if entries.length >= pageSize || currentPage > 0}
        <div class="pagination">
          <button onclick={prevPage} disabled={currentPage === 0}>Previous</button>
          <span class="page-info">Page {currentPage + 1}</span>
          <button onclick={nextPage} disabled={entries.length < pageSize}>Next</button>
        </div>
      {/if}
    </div>

    <div class="side-panel">
      <div class="side-card">
        <span class="side-title">Top DNS Resolvers</span>
        {#each topHosts as [host, count]}
          <div class="side-row">
            <span class="side-label">{host}</span>
            <span class="side-count">{count}</span>
          </div>
        {/each}
        {#if topHosts.length === 0}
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

  h2 { margin: 0; font-weight: 600; }

  .count { font-size: 0.8rem; color: #8b949e; }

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
    color: #89dceb;
  }

  .stat-label {
    font-size: 0.65rem;
    color: #585b70;
    text-transform: uppercase;
    letter-spacing: 0.03em;
  }

  .toolbar {
    display: flex;
    gap: 0.75rem;
    margin-bottom: 1rem;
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

  .search:focus { outline: none; border-color: #58a6ff; }
  .search::placeholder { color: #484f58; }

  .filter-select {
    background: #161b22;
    border: 1px solid #30363d;
    border-radius: 6px;
    padding: 0.45rem 0.75rem;
    color: #e1e4e8;
    font-size: 0.85rem;
    cursor: pointer;
    -webkit-appearance: none;
    appearance: none;
    background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='12' height='12' viewBox='0 0 12 12'%3E%3Cpath fill='%238b949e' d='M3 5l3 3 3-3'/%3E%3C/svg%3E");
    background-repeat: no-repeat;
    background-position: right 8px center;
    padding-right: 24px;
  }

  .filter-select option { background: #161b22; color: #e1e4e8; }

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

  table { width: 100%; border-collapse: collapse; }

  th {
    text-align: left;
    padding: 0.5rem 0.6rem;
    font-size: 0.7rem;
    text-transform: uppercase;
    color: #8b949e;
    border-bottom: 1px solid #21262d;
    position: sticky;
    top: 0;
    background: #0f1117;
    z-index: 1;
  }

  td {
    padding: 0.4rem 0.6rem;
    border-bottom: 1px solid #161b22;
    font-size: 0.8rem;
  }

  tr:hover td { background: #161b22; }

  .time-col { color: #585b70; font-size: 0.75rem; white-space: nowrap; }
  .process-col { color: #89b4fa; font-weight: 600; }
  .dest-col { font-family: "SF Mono", "Fira Code", monospace; font-size: 0.75rem; }
  .port-col { color: #89dceb; font-size: 0.75rem; }
  .proto-col { color: #8b949e; font-size: 0.75rem; }

  .verdict-badge {
    display: inline-block;
    padding: 0.1rem 0.4rem;
    border-radius: 4px;
    font-size: 0.65rem;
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

  .pagination {
    display: flex;
    justify-content: center;
    align-items: center;
    gap: 0.75rem;
    padding: 0.75rem 0;
  }

  .pagination button {
    background: #161b22;
    border: 1px solid #30363d;
    border-radius: 4px;
    color: #e1e4e8;
    padding: 0.3rem 0.6rem;
    font-size: 0.75rem;
    cursor: pointer;
  }

  .pagination button:hover { border-color: #58a6ff; }
  .pagination button:disabled { opacity: 0.3; cursor: default; }
  .pagination .page-info { font-size: 0.75rem; color: #8b949e; }

  @media (max-width: 900px) {
    .stats-row { grid-template-columns: repeat(2, 1fr); }
    .content-row { grid-template-columns: 1fr; }
  }
</style>
