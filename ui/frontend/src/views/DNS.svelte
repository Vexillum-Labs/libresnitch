<script lang="ts">
  import { getBackend, getRuntime } from "../lib/wails";
  import Tooltip from "../components/Tooltip.svelte";

  const DNS_EXPLANATIONS: Record<string, string> = {
    "A": "A record — maps a domain name to an IPv4 address (e.g. example.com → 93.184.216.34)",
    "AAAA": "AAAA record — maps a domain name to an IPv6 address (e.g. example.com → 2606:2800:220:1::)",
    "CNAME": "CNAME record — an alias that points one domain to another (e.g. www.example.com → example.com)",
    "MX": "MX record — specifies which mail server handles email for a domain",
    "TXT": "TXT record — holds text data, often used for email verification (SPF, DKIM) and domain ownership proof",
    "NS": "NS record — identifies which DNS servers are authoritative for a domain",
    "PTR": "PTR record — reverse DNS lookup, maps an IP address back to a domain name",
    "SRV": "SRV record — specifies the host and port for specific services (e.g. VoIP, messaging)",
    "SOA": "SOA record — contains administrative info about a DNS zone (primary server, refresh intervals)",
    "HTTPS": "HTTPS record — provides connection info for HTTPS services, including supported protocols and encryption",
    "SVCB": "SVCB record — a general-purpose service binding record, helps clients connect more efficiently",
    "DoT": "DNS-over-TLS — encrypted DNS queries sent over port 853 instead of plain-text port 53",
  };

  type DNSEntry = {
    process: string;
    processPath: string;
    host: string;
    ip: string;
    ips: string[];
    port: number;
    protocol: string;
    queryType: string;
    verdict: string;
    timestamp: number;
    ttl: number;
    latencyMs: number;
  };

  function latencyColor(ms: number): string {
    if (ms <= 0) return "#585b70";
    if (ms < 50) return "#a6e3a1";
    if (ms < 150) return "#f9e2af";
    return "#f38ba8";
  }

  const DISPLAY_LIMIT = 500;

  let entries: DNSEntry[] = $state([]);
  let searchQuery = $state("");
  let filterType = $state("all");

  let hostCounts: Map<string, number> = new Map();
  let topHosts: [string, number][] = $state([]);
  let processCounts: Map<string, number> = new Map();
  let topProcesses: [string, number][] = $state([]);
  let queryTypeCounts: Map<string, number> = new Map();
  let topQueryTypes: [string, number][] = $state([]);
  let totalQueries = $state(0);
  let uniqueHosts = $state(0);
  let now = $state(Date.now());

  function addEntry(conn: any) {
    const port = Number(conn.dst_port);
    if (port !== 53 && port !== 853) return;

    const entry: DNSEntry = {
      process: conn.process?.comm ?? "unknown",
      processPath: conn.process?.path ?? "",
      host: conn.dst_host || conn.dst_ip || "unknown",
      ip: conn.dst_ip || "",
      ips: [conn.dst_ip || ""],
      port,
      protocol: conn.protocol || "UDP",
      queryType: port === 853 ? "DoT" : "A",
      verdict: conn.verdict || "",
      timestamp: conn.timestamp_ms || Date.now(),
      ttl: 0,
      latencyMs: conn.latency_ms || 0,
    };

    entries = [entry, ...entries.slice(0, DISPLAY_LIMIT - 1)];
    totalQueries++;

    hostCounts.set(entry.host, (hostCounts.get(entry.host) || 0) + 1);
    topHosts = [...hostCounts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 10) as [string, number][];
    uniqueHosts = hostCounts.size;

    processCounts.set(entry.process, (processCounts.get(entry.process) || 0) + 1);
    topProcesses = [...processCounts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 10) as [string, number][];

    queryTypeCounts.set(entry.queryType, (queryTypeCounts.get(entry.queryType) || 0) + 1);
    topQueryTypes = [...queryTypeCounts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 10) as [string, number][];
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
        DISPLAY_LIMIT, 0,
        "", "", "", searchQuery, 0, 0
      );
      if (resp?.records) {
        entries = [];
        hostCounts.clear();
        processCounts.clear();
        queryTypeCounts.clear();
        totalQueries = Number(resp.total_queries) || 0;
        for (const r of resp.records as any[]) {
          const entry: DNSEntry = {
            process: r.process || "unknown",
            processPath: r.process_path || "",
            host: r.domain || "unknown",
            ip: (r.ips as string[])?.[0] || "",
            ips: (r.ips as string[]) || [],
            port: 53,
            protocol: "UDP",
            queryType: r.query_type || "A",
            verdict: "",
            timestamp: r.timestamp_ms || Date.now(),
            ttl: r.ttl || 0,
            latencyMs: r.latency_ms || 0,
          };
          entries.push(entry);
          hostCounts.set(entry.host, (hostCounts.get(entry.host) || 0) + 1);
          if (entry.process) processCounts.set(entry.process, (processCounts.get(entry.process) || 0) + 1);
          queryTypeCounts.set(entry.queryType, (queryTypeCounts.get(entry.queryType) || 0) + 1);
        }
        entries = [...entries];
        topHosts = [...hostCounts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 10) as [string, number][];
        uniqueHosts = hostCounts.size;
        topProcesses = [...processCounts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 10) as [string, number][];
        topQueryTypes = [...queryTypeCounts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 10) as [string, number][];
      }
    } catch {
      try {
        const resp = await api.GetConnections(1000);
        const conns = (resp as any)?.records ?? resp;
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
      loadHistory();
    }, 300);
  }

  function timeAgo(ms: number): string {
    const diff = Math.max(0, now - ms);
    const sec = Math.floor(diff / 1000);
    if (sec < 60) return `${sec}s ago`;
    const min = Math.floor(sec / 60);
    if (min < 60) return `${min}m ago`;
    const hr = Math.floor(min / 60);
    return `${hr}h ${min % 60}m ago`;
  }

  function buildSparkline(bucketCount: number = 20): number[] {
    if (entries.length === 0) return new Array(bucketCount).fill(0);
    const times = entries.map(e => e.timestamp).filter(t => t > 0);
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

  let avgLatency = $derived.by(() => {
    const withLatency = entries.filter(e => e.latencyMs > 0);
    if (withLatency.length === 0) return 0;
    return withLatency.reduce((s, e) => s + e.latencyMs, 0) / withLatency.length;
  });

  let sparklineData = $derived(buildSparkline());
  let sparklineMax = $derived(Math.max(1, ...sparklineData));

  let dnsLoaded = false;
  let dnsRetries = $state(0);
  let dnsStatus = $state("Connecting to daemon...");

  if (typeof window !== "undefined") {
    setInterval(() => { now = Date.now(); }, 10000);

    loadHistory().then(() => { if (entries.length > 0) dnsLoaded = true; else dnsStatus = "Loading DNS records..."; });
    const retryInterval = setInterval(() => {
      if (dnsLoaded) { clearInterval(retryInterval); return; }
      loadHistory().then(() => { if (entries.length > 0) { dnsLoaded = true; clearInterval(retryInterval); } });
    }, 1500);

    const tryRegisterEvents = () => {
      const rt = getRuntime();
      if (!rt) return false;
      rt.EventsOn("connection:new", (conn: any) => { addEntry(conn); });
      rt.EventsOn("daemon:status", (s: any) => { if (s.connected) loadHistory(); });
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
      return true;
    };
    if (!tryRegisterEvents()) {
      const iv = setInterval(() => { if (tryRegisterEvents()) clearInterval(iv); }, 100);
    }
  }

  type CryptServer = { name: string; stamp: string; is_default: boolean };
  let cryptStatus: any = $state(null);
  let showCryptPanel = $state(false);
  let cryptName = $state("");
  let cryptStamp = $state("");
  let cryptError = $state("");

  async function loadCryptStatus() {
    const backend = getBackend();
    if (!backend) return;
    try { cryptStatus = await backend.GetDNSCryptStatus(); } catch {}
  }

  async function addCryptServer() {
    const backend = getBackend();
    if (!backend || !cryptName || !cryptStamp) return;
    cryptError = "";
    try {
      const r: any = await backend.AddDNSCryptServer(cryptName, cryptStamp);
      if (!r.ok) { cryptError = r.message; return; }
      cryptName = ""; cryptStamp = "";
      await loadCryptStatus();
    } catch (e: any) { cryptError = e.message; }
  }

  async function removeCryptServer(name: string) {
    const backend = getBackend();
    if (!backend) return;
    try { await backend.RemoveDNSCryptServer(name); } catch {}
    await loadCryptStatus();
  }

  async function setCryptDefault(name: string) {
    const backend = getBackend();
    if (!backend) return;
    try { await backend.SetDNSCryptDefault(name); } catch {}
    await loadCryptStatus();
  }

  async function toggleCrypt() {
    const backend = getBackend();
    if (!backend) return;
    try {
      if (cryptStatus?.running) await backend.StopDNSCrypt();
      else await backend.StartDNSCrypt();
    } catch {}
    await loadCryptStatus();
  }

  if (typeof window !== "undefined") {
    loadCryptStatus();
  }
</script>

<div class="dns-view" style="display:flex;flex-direction:column;height:100%">
  <div class="header">
    <h2>DNS Traffic</h2>
    <div class="header-right">
      <button class="crypt-toggle" onclick={() => showCryptPanel = !showCryptPanel}>
        {showCryptPanel ? "Hide" : "DNSCrypt"} {cryptStatus?.running ? "(Running)" : ""}
      </button>
      <span class="count">Last {filteredEntries.length.toLocaleString()} of {totalQueries.toLocaleString()} &middot; use SQL Console for deeper queries</span>
    </div>
  </div>

  {#if showCryptPanel}
    <div class="crypt-panel">
      <div class="crypt-header">
        <h3>DNSCrypt / Encrypted DNS</h3>
        <button class="crypt-power" class:running={cryptStatus?.running} onclick={toggleCrypt}>
          {cryptStatus?.running ? "Stop" : "Start"}
        </button>
      </div>
      {#if cryptStatus?.running}
        <div class="crypt-status">Listening on {cryptStatus.listen_addr}</div>
      {/if}

      <div class="crypt-servers">
        {#if cryptStatus?.servers?.length > 0}
          {#each cryptStatus.servers as srv}
            <div class="crypt-server" class:default={srv.is_default}>
              <div class="crypt-server-name">
                {srv.name}
                {#if srv.is_default}<span class="crypt-badge">Default</span>{/if}
              </div>
              <div class="crypt-server-stamp mono">{srv.stamp.substring(0, 40)}...</div>
              <div class="crypt-server-actions">
                {#if !srv.is_default}
                  <button class="crypt-action" onclick={() => setCryptDefault(srv.name)}>Set Default</button>
                {/if}
                <button class="crypt-action remove" onclick={() => removeCryptServer(srv.name)}>Remove</button>
              </div>
            </div>
          {/each}
        {:else}
          <div class="crypt-empty">No servers configured. Add a DNSCrypt stamp below.</div>
        {/if}
      </div>

      <div class="crypt-add">
        <input type="text" bind:value={cryptName} placeholder="Server name (e.g. cloudflare)" class="crypt-input" />
        <input type="text" bind:value={cryptStamp} placeholder="sdns://..." class="crypt-input stamp" />
        <button class="crypt-add-btn" onclick={addCryptServer}>Add Server</button>
      </div>
      {#if cryptError}
        <div class="crypt-error">{cryptError}</div>
      {/if}
    </div>
  {/if}

  <div class="stats-row">
    <div class="stat-card">
      <span class="stat-value">{totalQueries}</span>
      <Tooltip text="Total number of DNS lookups your system has made — every time an app needs to find a website's IP address, it creates a DNS query">
        <span class="stat-label">Total Queries</span>
      </Tooltip>
    </div>
    <div class="stat-card">
      <span class="stat-value">{uniqueHosts}</span>
      <Tooltip text="Number of different domain names that have been looked up. A higher number means your apps are connecting to many different servers.">
        <span class="stat-label">Unique Domains</span>
      </Tooltip>
    </div>
    <div class="stat-card">
      <span class="stat-value">{entries.filter(e => e.port === 53).length}</span>
      <Tooltip text="Standard DNS queries on port 53. These are unencrypted — your ISP or network can see which domains you look up.">
        <span class="stat-label">DNS (port 53)</span>
      </Tooltip>
    </div>
    <div class="stat-card">
      <span class="stat-value">{entries.filter(e => e.port === 853).length}</span>
      <Tooltip text="DNS-over-TLS queries on port 853. These are encrypted — your DNS lookups are private and can't be read by your ISP or network.">
        <span class="stat-label">DoT (port 853)</span>
      </Tooltip>
    </div>
    <div class="stat-card">
      <span class="stat-value" style:color={latencyColor(avgLatency)}>
        {avgLatency > 0 ? `${avgLatency.toFixed(0)}ms` : "—"}
      </span>
      <Tooltip text="Average time for DNS queries to get a response from the upstream resolver. Green (<50ms) is fast, yellow (<150ms) is normal, red is slow.">
        <span class="stat-label">Avg Latency</span>
      </Tooltip>
    </div>
  </div>

  <div class="sparkline-panel">
    <span class="sparkline-title">Query Activity</span>
    <div class="sparkline-chart">
      {#each sparklineData as val}
        {@const pct = Math.max(2, (val / sparklineMax) * 100)}
        <div class="spark-bar" style:height="{pct}%" style:background={val > 0 ? "#89dceb" : "#21262d"}></div>
      {/each}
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
    <div class="filter-btns">
      <button class="filter-btn" class:active={filterType === "all"} onclick={() => { filterType = "all"; loadHistory(); }}>All</button>
      <button class="filter-btn" class:active={filterType === "dns"} onclick={() => { filterType = "dns"; loadHistory(); }}>DNS (53)</button>
      <button class="filter-btn dot" class:active={filterType === "dot"} onclick={() => { filterType = "dot"; loadHistory(); }}>DoT (853)</button>
    </div>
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
              <th>Domain</th>
              <th>Resolved IPs</th>
              <th>Type</th>
              <th>Latency</th>
              <th>TTL</th>
              <th>Status</th>
            </tr>
          </thead>
          <tbody>
            {#each filteredEntries as entry}
              {@const isBlocked = entry.verdict?.toLowerCase().includes("deny")}
              {@const age = timeAgo(entry.timestamp)}
              <tr>
                <td class="time-col" title={new Date(entry.timestamp).toLocaleString()}>
                  <div>{new Date(entry.timestamp).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false })}</div>
                  <div class="time-ago">{age}</div>
                </td>
                <td class="process-col" title={entry.processPath}>{entry.process}</td>
                <td class="dest-col">{entry.host}</td>
                <td class="ip-col">{entry.ips.length > 0 ? entry.ips.slice(0, 2).join(", ") : "—"}{entry.ips.length > 2 ? ` +${entry.ips.length - 2}` : ""}</td>
                <td class="type-col">
                  {#if DNS_EXPLANATIONS[entry.queryType]}
                    <Tooltip text={DNS_EXPLANATIONS[entry.queryType]}>
                      <span class="type-label">{entry.queryType}</span>
                    </Tooltip>
                  {:else}
                    {entry.queryType}
                  {/if}
                </td>
                <td class="latency-col" style:color={latencyColor(entry.latencyMs)}>
                  {entry.latencyMs > 0 ? `${entry.latencyMs.toFixed(1)}ms` : "—"}
                </td>
                <td class="ttl-col">{entry.ttl > 0 ? `${entry.ttl}s` : "—"}</td>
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
    </div>

    <div class="side-panel">
      <div class="side-card">
        <span class="side-title">Top Domains</span>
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
      <div class="side-card">
        <span class="side-title">Query Types</span>
        {#each topQueryTypes as [qt, count]}
          <div class="side-row">
            {#if DNS_EXPLANATIONS[qt]}
              <Tooltip text={DNS_EXPLANATIONS[qt]}>
                <span class="side-label">{qt}</span>
              </Tooltip>
            {:else}
              <span class="side-label">{qt}</span>
            {/if}
            <span class="side-count">{count}</span>
          </div>
        {/each}
        {#if topQueryTypes.length === 0}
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
    grid-template-columns: repeat(5, 1fr);
    gap: 8px;
    margin-bottom: 0.75rem;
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

  .sparkline-panel {
    background: #161b22;
    border: 1px solid #21262d;
    border-radius: 8px;
    padding: 8px 10px;
    margin-bottom: 0.75rem;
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
    align-items: center;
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
  .filter-btn.dot.active { background: #89dceb33; color: #89dceb; }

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
    background: #0d1117;
  }

  .main-list::-webkit-scrollbar { width: 4px; }
  .main-list::-webkit-scrollbar-track { background: transparent; }
  .main-list::-webkit-scrollbar-thumb { background: #313244; border-radius: 2px; }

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

  table { width: 100%; border-collapse: separate; border-spacing: 0; }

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
    padding: 0.4rem 0.6rem;
    border-bottom: 1px solid #161b22;
    font-size: 0.8rem;
  }

  tbody tr:hover {
    background: #161b22;
  }

  .time-col { color: #585b70; font-size: 0.75rem; white-space: nowrap; }
  .time-ago { font-size: 0.6rem; color: #45475a; }
  .process-col { color: #89b4fa; font-weight: 600; }
  .dest-col { font-family: "SF Mono", "Fira Code", monospace; font-size: 0.75rem; }
  .ip-col { font-family: "SF Mono", "Fira Code", monospace; font-size: 0.7rem; color: #a6adc8; }
  .type-col { color: #89dceb; font-size: 0.75rem; font-weight: 600; }
  .type-label { border-bottom: 1px dotted #585b70; }
  .latency-col { font-size: 0.75rem; font-weight: 600; font-family: "SF Mono", "Fira Code", monospace; white-space: nowrap; }
  .ttl-col { color: #585b70; font-size: 0.75rem; }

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

  .header-right { display: flex; align-items: center; gap: 1rem; }

  .crypt-toggle {
    background: #21262d;
    border: 1px solid #30363d;
    color: #c9d1d9;
    padding: 0.3rem 0.7rem;
    border-radius: 6px;
    font-size: 0.75rem;
    cursor: pointer;
  }
  .crypt-toggle:hover { background: #30363d; }

  .crypt-panel {
    background: #0d1117;
    border: 1px solid #21262d;
    border-radius: 8px;
    padding: 1rem;
    margin-bottom: 1rem;
  }

  .crypt-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 0.75rem;
  }
  .crypt-header h3 { margin: 0; font-size: 0.95rem; }

  .crypt-power {
    background: #238636;
    color: white;
    border: none;
    border-radius: 6px;
    padding: 0.3rem 0.8rem;
    font-size: 0.8rem;
    font-weight: 600;
    cursor: pointer;
  }
  .crypt-power.running { background: #da3633; }

  .crypt-status {
    font-size: 0.75rem;
    color: #3fb950;
    margin-bottom: 0.75rem;
  }

  .crypt-servers { display: flex; flex-direction: column; gap: 0.5rem; margin-bottom: 0.75rem; }

  .crypt-server {
    background: #161b22;
    border: 1px solid #21262d;
    border-radius: 6px;
    padding: 0.5rem 0.75rem;
  }
  .crypt-server.default { border-color: #238636; }

  .crypt-server-name {
    font-weight: 600;
    font-size: 0.85rem;
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }

  .crypt-badge {
    font-size: 0.6rem;
    background: rgba(35, 134, 54, 0.2);
    color: #3fb950;
    padding: 0.1rem 0.3rem;
    border-radius: 3px;
  }

  .crypt-server-stamp {
    font-size: 0.7rem;
    color: #585b70;
    margin: 0.25rem 0;
  }

  .crypt-server-actions { display: flex; gap: 0.5rem; }

  .crypt-action {
    background: none;
    border: 1px solid #30363d;
    color: #8b949e;
    padding: 0.15rem 0.5rem;
    border-radius: 4px;
    font-size: 0.7rem;
    cursor: pointer;
  }
  .crypt-action:hover { color: #c9d1d9; background: #21262d; }
  .crypt-action.remove:hover { color: #f85149; }

  .crypt-add { display: flex; gap: 0.5rem; align-items: center; }

  .crypt-input {
    background: #0d1117;
    border: 1px solid #30363d;
    color: #c9d1d9;
    padding: 0.4rem 0.5rem;
    border-radius: 4px;
    font-size: 0.8rem;
    flex: 1;
  }
  .crypt-input.stamp { flex: 2; }

  .crypt-add-btn {
    background: #238636;
    color: white;
    border: none;
    border-radius: 4px;
    padding: 0.4rem 0.75rem;
    font-size: 0.8rem;
    font-weight: 600;
    cursor: pointer;
    white-space: nowrap;
  }
  .crypt-add-btn:hover { background: #2ea043; }

  .crypt-error { color: #f85149; font-size: 0.75rem; margin-top: 0.25rem; }
  .crypt-empty { color: #585b70; font-size: 0.8rem; text-align: center; padding: 0.5rem; }

  @media (max-width: 900px) {
    .stats-row { grid-template-columns: repeat(2, 1fr); }
    .content-row { grid-template-columns: 1fr; }
    .crypt-add { flex-direction: column; }
  }
</style>
