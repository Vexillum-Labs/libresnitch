<script lang="ts">
  import { getBackend } from "../lib/wails";

  let query = $state("SELECT * FROM connections ORDER BY timestamp_ms DESC LIMIT 50");
  let result: any = $state(null);
  let running = $state(false);
  let error = $state("");
  let elapsed = $state(0);
  let history: { query: string; rows: number; time: number }[] = $state([]);
  let showSchema = $state(true);
  let dbStats: any = $state(null);
  let selectedCell: string | null = $state(null);

  const schemas = [
    {
      table: "connections",
      columns: [
        { name: "id", type: "INTEGER", desc: "Auto-increment primary key" },
        { name: "protocol", type: "TEXT", desc: "TCP or UDP" },
        { name: "src_ip", type: "TEXT", desc: "Source IP address" },
        { name: "src_port", type: "INTEGER", desc: "Source port" },
        { name: "dst_ip", type: "TEXT", desc: "Destination IP" },
        { name: "dst_port", type: "INTEGER", desc: "Destination port" },
        { name: "dst_host", type: "TEXT", desc: "Resolved hostname" },
        { name: "process_name", type: "TEXT", desc: "Process comm name" },
        { name: "process_path", type: "TEXT", desc: "Full binary path" },
        { name: "process_pid", type: "INTEGER", desc: "PID at capture time" },
        { name: "verdict", type: "TEXT", desc: "allow or deny" },
        { name: "rule_name", type: "TEXT", desc: "Matched rule name" },
        { name: "timestamp_ms", type: "INTEGER", desc: "Unix ms timestamp" },
      ],
    },
    {
      table: "dns_queries",
      columns: [
        { name: "id", type: "INTEGER", desc: "Auto-increment primary key" },
        { name: "domain", type: "TEXT", desc: "Queried domain name" },
        { name: "ips", type: "TEXT", desc: "Comma-separated resolved IPs" },
        { name: "query_type", type: "TEXT", desc: "A, AAAA, CNAME, etc." },
        { name: "process", type: "TEXT", desc: "Process that triggered it" },
        { name: "process_path", type: "TEXT", desc: "Full binary path" },
        { name: "ttl", type: "INTEGER", desc: "DNS TTL in seconds" },
        { name: "timestamp_ms", type: "INTEGER", desc: "Unix ms timestamp" },
      ],
    },
    {
      table: "stats_snapshots",
      columns: [
        { name: "id", type: "INTEGER", desc: "Auto-increment primary key" },
        { name: "total_connections", type: "INTEGER", desc: "Total at snapshot" },
        { name: "allowed", type: "INTEGER", desc: "Allowed count" },
        { name: "denied", type: "INTEGER", desc: "Denied count" },
        { name: "active_rules", type: "INTEGER", desc: "Active rule count" },
        { name: "uptime_seconds", type: "REAL", desc: "Daemon uptime" },
        { name: "timestamp_ms", type: "INTEGER", desc: "Unix ms timestamp" },
      ],
    },
  ];

  const quickQueries = [
    { label: "Recent connections", query: "SELECT * FROM connections ORDER BY timestamp_ms DESC LIMIT 100" },
    { label: "Denied connections", query: "SELECT * FROM connections WHERE verdict = 'deny' ORDER BY timestamp_ms DESC LIMIT 100" },
    { label: "Top destinations", query: "SELECT dst_host, dst_ip, dst_port, COUNT(*) as count FROM connections GROUP BY dst_host, dst_ip, dst_port ORDER BY count DESC LIMIT 50" },
    { label: "Top processes", query: "SELECT process_name, process_path, COUNT(*) as total, SUM(CASE WHEN verdict='allow' THEN 1 ELSE 0 END) as allowed, SUM(CASE WHEN verdict='deny' THEN 1 ELSE 0 END) as denied FROM connections GROUP BY process_name, process_path ORDER BY total DESC LIMIT 50" },
    { label: "Recent DNS lookups", query: "SELECT * FROM dns_queries ORDER BY timestamp_ms DESC LIMIT 100" },
    { label: "DNS by domain freq", query: "SELECT domain, COUNT(*) as lookups, GROUP_CONCAT(DISTINCT ips) as resolved_ips FROM dns_queries GROUP BY domain ORDER BY lookups DESC LIMIT 50" },
    { label: "Connections per hour", query: "SELECT datetime(timestamp_ms/1000, 'unixepoch', 'localtime') as hour, COUNT(*) as total FROM connections GROUP BY strftime('%Y-%m-%d %H', datetime(timestamp_ms/1000, 'unixepoch', 'localtime')) ORDER BY hour DESC LIMIT 48" },
    { label: "Table sizes", query: "SELECT 'connections' as tbl, COUNT(*) as rows FROM connections UNION ALL SELECT 'dns_queries', COUNT(*) FROM dns_queries UNION ALL SELECT 'stats_snapshots', COUNT(*) FROM stats_snapshots" },
  ];

  async function runQuery() {
    error = "";
    result = null;
    selectedCell = null;
    if (!query.trim()) return;
    const backend = getBackend();
    if (!backend) { error = "Not connected to daemon"; return; }
    running = true;
    const start = performance.now();
    try {
      const res = await backend.QuerySQL(query, 5000);
      elapsed = Math.round(performance.now() - start);
      if (res.error) {
        error = res.error as string;
      } else {
        result = res;
        history = [{ query: query.trim(), rows: (res.row_count as number) ?? 0, time: elapsed }, ...history.slice(0, 19)];
      }
    } catch (e: any) {
      elapsed = Math.round(performance.now() - start);
      error = e?.message ?? String(e);
    }
    running = false;
  }

  function handleKeydown(e: KeyboardEvent) {
    if ((e.ctrlKey || e.metaKey) && e.key === "Enter") {
      e.preventDefault();
      runQuery();
    }
  }

  function useQuery(q: string) {
    query = q;
    runQuery();
  }

  function insertTableRef(table: string) {
    query = `SELECT * FROM ${table} LIMIT 100`;
  }

  function copyCell(val: string) {
    navigator.clipboard?.writeText(val);
    selectedCell = val;
    setTimeout(() => selectedCell = null, 1000);
  }

  async function loadDBStats() {
    const backend = getBackend();
    if (!backend) return;
    try { dbStats = await backend.GetDBStats(); } catch { dbStats = null; }
  }

  if (typeof window !== "undefined") {
    loadDBStats();
    setInterval(loadDBStats, 15000);
  }
</script>

<div class="console">
  <div class="console-layout">
    <!-- Left sidebar: schema + quick queries -->
    <aside class="sidebar" class:collapsed={!showSchema}>
      <button class="sidebar-toggle" onclick={() => showSchema = !showSchema}>
        {showSchema ? "Schema" : ""}
        <svg viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.5" class="toggle-icon" class:flipped={!showSchema}>
          <path d="M8 3L3 6l5 3" />
        </svg>
      </button>

      {#if showSchema}
        {#if dbStats}
          <div class="db-badge">
            <span class="db-badge-size">{(dbStats.size_mb as number)?.toFixed(1) ?? "?"} MB</span>
            <span class="db-badge-label">/ {dbStats.max_size_mb ?? "?"} MB</span>
          </div>
        {/if}

        <div class="schema-section">
          <span class="section-label">Tables</span>
          {#each schemas as schema}
            <div class="schema-table">
              <button class="table-name" onclick={() => insertTableRef(schema.table)}>
                <svg class="table-icon" viewBox="0 0 14 14" fill="none" stroke="currentColor" stroke-width="1.2">
                  <rect x="1" y="1" width="12" height="12" rx="1.5" />
                  <line x1="1" y1="4.5" x2="13" y2="4.5" />
                  <line x1="5" y1="4.5" x2="5" y2="13" />
                </svg>
                {schema.table}
              </button>
              <div class="column-list">
                {#each schema.columns as col}
                  <div class="col-item" title={col.desc}>
                    <span class="col-name">{col.name}</span>
                    <span class="col-type">{col.type}</span>
                  </div>
                {/each}
              </div>
            </div>
          {/each}
        </div>

        <div class="schema-section">
          <span class="section-label">Quick Queries</span>
          {#each quickQueries as qq}
            <button class="quick-query" onclick={() => useQuery(qq.query)} title={qq.query}>
              {qq.label}
            </button>
          {/each}
        </div>

        {#if history.length > 0}
          <div class="schema-section">
            <span class="section-label">History</span>
            {#each history as h}
              <button class="history-item" onclick={() => useQuery(h.query)} title={h.query}>
                <span class="history-query">{h.query.slice(0, 60)}{h.query.length > 60 ? "..." : ""}</span>
                <span class="history-meta">{h.rows} rows &middot; {h.time}ms</span>
              </button>
            {/each}
          </div>
        {/if}
      {/if}
    </aside>

    <!-- Main area -->
    <div class="main">
      <div class="editor-area">
        <div class="editor-header">
          <h2>SQL Console</h2>
          <span class="editor-hint">Read-only &middot; SELECT, PRAGMA, EXPLAIN</span>
        </div>
        <textarea
          class="editor"
          bind:value={query}
          onkeydown={handleKeydown}
          placeholder="SELECT * FROM connections ORDER BY timestamp_ms DESC LIMIT 50"
          rows="4"
          spellcheck="false"
        ></textarea>
        <div class="editor-toolbar">
          <button class="run-btn" onclick={runQuery} disabled={running}>
            <svg class="run-icon" viewBox="0 0 14 14" fill="currentColor">
              <polygon points="3,1 12,7 3,13" />
            </svg>
            {running ? "Running..." : "Run Query"}
          </button>
          <span class="shortcut">Ctrl + Enter</span>
          {#if result}
            <span class="result-meta">{result.row_count} row{result.row_count !== 1 ? "s" : ""} in {elapsed}ms</span>
          {/if}
        </div>
      </div>

      {#if error}
        <div class="error-panel">
          <svg class="error-icon" viewBox="0 0 16 16" fill="currentColor">
            <circle cx="8" cy="8" r="7" fill="none" stroke="currentColor" stroke-width="1.5" />
            <line x1="8" y1="4.5" x2="8" y2="9" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" />
            <circle cx="8" cy="11.5" r="0.75" />
          </svg>
          <pre class="error-text">{error}</pre>
        </div>
      {/if}

      {#if result && result.columns}
        <div class="results">
          <div class="results-table-wrap">
            <table class="results-table">
              <thead>
                <tr>
                  <th class="row-num">#</th>
                  {#each result.columns as col}
                    <th>{col}</th>
                  {/each}
                </tr>
              </thead>
              <tbody>
                {#each result.rows as row, i}
                  <tr>
                    <td class="row-num">{i + 1}</td>
                    {#each row as val, j}
                      <td
                        class="cell"
                        class:null-val={val === "NULL"}
                        class:num-val={!isNaN(Number(val)) && val !== "NULL" && val !== ""}
                        onclick={() => copyCell(val)}
                        title="Click to copy"
                      >
                        {#if val === "NULL"}
                          <span class="null-tag">NULL</span>
                        {:else if result.columns[j]?.includes("timestamp") && !isNaN(Number(val)) && Number(val) > 1000000000000}
                          <span class="ts-val" title={val}>{new Date(Number(val)).toLocaleString()}</span>
                        {:else}
                          {val}
                        {/if}
                      </td>
                    {/each}
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        </div>
      {:else if !error && !running}
        <div class="empty-state">
          <svg class="empty-icon" viewBox="0 0 48 48" fill="none" stroke="currentColor" stroke-width="1.5">
            <rect x="4" y="6" width="40" height="36" rx="4" />
            <line x1="4" y1="14" x2="44" y2="14" />
            <line x1="4" y1="22" x2="44" y2="22" />
            <line x1="4" y1="30" x2="44" y2="30" />
            <line x1="16" y1="14" x2="16" y2="42" />
            <line x1="30" y1="14" x2="30" y2="42" />
          </svg>
          <p>Write a query and press <kbd>Ctrl+Enter</kbd> to explore your data</p>
          <p class="empty-hint">Or click a quick query in the sidebar to get started</p>
        </div>
      {/if}
    </div>
  </div>
</div>

<style>
  .console {
    display: flex;
    flex-direction: column;
    height: 100%;
    min-height: 0;
  }

  .console-layout {
    display: flex;
    flex: 1;
    min-height: 0;
    min-width: 0;
    gap: 0;
    overflow: hidden;
  }

  /* Sidebar */
  .sidebar {
    width: 260px;
    flex-shrink: 0;
    background: #0d1117;
    border-right: 1px solid #21262d;
    overflow-y: auto;
    padding: 0;
    display: flex;
    flex-direction: column;
    transition: width 0.2s;
  }

  .sidebar.collapsed {
    width: 32px;
  }

  .sidebar::-webkit-scrollbar { width: 3px; }
  .sidebar::-webkit-scrollbar-track { background: transparent; }
  .sidebar::-webkit-scrollbar-thumb { background: #21262d; border-radius: 2px; }

  .sidebar-toggle {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 0.6rem 0.75rem;
    background: none;
    border: none;
    border-bottom: 1px solid #21262d;
    color: #8b949e;
    font-size: 0.7rem;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.05em;
    cursor: pointer;
    width: 100%;
  }

  .sidebar-toggle:hover { color: #cdd6f4; }

  .toggle-icon {
    width: 10px;
    height: 10px;
    transition: transform 0.15s;
  }

  .toggle-icon.flipped { transform: rotate(180deg); }

  .db-badge {
    padding: 0.5rem 0.75rem;
    border-bottom: 1px solid #21262d;
    font-size: 0.7rem;
  }

  .db-badge-size { color: #58a6ff; font-weight: 700; }
  .db-badge-label { color: #585b70; }

  .schema-section {
    padding: 0.5rem 0;
    border-bottom: 1px solid #21262d;
  }

  .section-label {
    display: block;
    padding: 0.25rem 0.75rem;
    font-size: 0.6rem;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.06em;
    color: #585b70;
  }

  .schema-table {
    margin-bottom: 0.25rem;
  }

  .table-name {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    width: 100%;
    padding: 0.3rem 0.75rem;
    background: none;
    border: none;
    color: #58a6ff;
    font-size: 0.75rem;
    font-weight: 600;
    font-family: "SF Mono", "Fira Code", monospace;
    cursor: pointer;
    text-align: left;
  }

  .table-name:hover { background: #161b22; }

  .table-icon {
    width: 12px;
    height: 12px;
    flex-shrink: 0;
    opacity: 0.6;
  }

  .column-list {
    padding: 0 0.75rem 0.25rem 2rem;
  }

  .col-item {
    display: flex;
    justify-content: space-between;
    padding: 0.1rem 0;
    font-size: 0.65rem;
  }

  .col-name {
    color: #a6adc8;
    font-family: "SF Mono", "Fira Code", monospace;
  }

  .col-type {
    color: #45475a;
    font-size: 0.6rem;
  }

  .quick-query {
    display: block;
    width: 100%;
    padding: 0.35rem 0.75rem;
    background: none;
    border: none;
    color: #a6adc8;
    font-size: 0.72rem;
    text-align: left;
    cursor: pointer;
  }

  .quick-query:hover {
    background: #161b22;
    color: #cdd6f4;
  }

  .history-item {
    display: flex;
    flex-direction: column;
    width: 100%;
    padding: 0.3rem 0.75rem;
    background: none;
    border: none;
    text-align: left;
    cursor: pointer;
    gap: 0.1rem;
  }

  .history-item:hover { background: #161b22; }

  .history-query {
    color: #8b949e;
    font-size: 0.65rem;
    font-family: "SF Mono", "Fira Code", monospace;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .history-meta {
    color: #45475a;
    font-size: 0.6rem;
  }

  /* Main area */
  .main {
    flex: 1;
    display: flex;
    flex-direction: column;
    min-height: 0;
    min-width: 0;
    overflow: hidden;
  }

  .editor-area {
    padding: 1rem 1.25rem 0.5rem;
    flex-shrink: 0;
    min-width: 0;
    overflow: hidden;
  }

  .editor-header {
    display: flex;
    align-items: baseline;
    gap: 0.75rem;
    margin-bottom: 0.6rem;
  }

  .editor-header h2 {
    margin: 0;
    font-size: 1.1rem;
    font-weight: 700;
  }

  .editor-hint {
    font-size: 0.7rem;
    color: #585b70;
  }

  .editor {
    width: 100%;
    box-sizing: border-box;
    background: #0d1117;
    border: 1px solid #30363d;
    border-radius: 8px;
    padding: 0.75rem 1rem;
    color: #e1e4e8;
    font-family: "SF Mono", "Fira Code", monospace;
    font-size: 0.82rem;
    line-height: 1.5;
    resize: vertical;
    min-height: 80px;
    max-height: 300px;
  }

  .editor:focus {
    outline: none;
    border-color: #58a6ff;
    box-shadow: 0 0 0 2px rgba(88, 166, 255, 0.15);
  }

  .editor-toolbar {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    margin-top: 0.5rem;
    padding-bottom: 0.5rem;
  }

  .run-btn {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    background: #238636;
    color: white;
    border: none;
    border-radius: 6px;
    padding: 0.45rem 1rem;
    font-size: 0.8rem;
    font-weight: 600;
    cursor: pointer;
    transition: background 0.15s;
  }

  .run-btn:hover { background: #2ea043; }
  .run-btn:disabled { opacity: 0.5; cursor: default; }

  .run-icon {
    width: 10px;
    height: 10px;
  }

  .shortcut {
    font-size: 0.7rem;
    color: #585b70;
    padding: 0.15rem 0.4rem;
    background: #161b22;
    border: 1px solid #21262d;
    border-radius: 4px;
    font-family: "SF Mono", "Fira Code", monospace;
  }

  .result-meta {
    font-size: 0.75rem;
    color: #3fb950;
    margin-left: auto;
  }

  /* Error */
  .error-panel {
    display: flex;
    align-items: flex-start;
    gap: 0.5rem;
    margin: 0 1.25rem;
    padding: 0.6rem 0.75rem;
    background: rgba(218, 54, 51, 0.08);
    border: 1px solid rgba(218, 54, 51, 0.2);
    border-radius: 8px;
    color: #f85149;
  }

  .error-icon {
    width: 16px;
    height: 16px;
    flex-shrink: 0;
    margin-top: 0.1rem;
  }

  .error-text {
    margin: 0;
    font-size: 0.8rem;
    font-family: "SF Mono", "Fira Code", monospace;
    white-space: pre-wrap;
    word-break: break-word;
  }

  /* Results */
  .results {
    flex: 1;
    min-height: 0;
    min-width: 0;
    display: flex;
    flex-direction: column;
    padding: 0 1.25rem 1rem;
    overflow: hidden;
  }

  .results-table-wrap {
    flex: 1;
    overflow: auto;
    border: 1px solid #21262d;
    border-radius: 8px;
    min-height: 0;
    min-width: 0;
    max-width: 100%;
  }

  .results-table-wrap::-webkit-scrollbar { width: 6px; height: 6px; }
  .results-table-wrap::-webkit-scrollbar-track { background: #0d1117; }
  .results-table-wrap::-webkit-scrollbar-thumb { background: #30363d; border-radius: 3px; }

  .results-table {
    width: max-content;
    min-width: 100%;
    border-collapse: collapse;
    font-size: 0.75rem;
    font-family: "SF Mono", "Fira Code", monospace;
  }

  .results-table th {
    text-align: left;
    padding: 0.5rem 0.75rem;
    background: #161b22;
    color: #8b949e;
    font-weight: 700;
    font-size: 0.7rem;
    text-transform: uppercase;
    letter-spacing: 0.03em;
    border-bottom: 2px solid #30363d;
    position: sticky;
    top: 0;
    white-space: nowrap;
    z-index: 1;
  }

  .results-table td {
    padding: 0.4rem 0.75rem;
    border-bottom: 1px solid #161b22;
    color: #e1e4e8;
    white-space: nowrap;
    max-width: 400px;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .results-table tr:hover td {
    background: rgba(88, 166, 255, 0.04);
  }

  .cell {
    cursor: pointer;
    transition: background 0.1s;
  }

  .cell:hover {
    background: rgba(88, 166, 255, 0.1) !important;
  }

  .row-num {
    color: #45475a;
    font-size: 0.65rem;
    text-align: right;
    width: 36px;
    padding-right: 0.5rem !important;
    user-select: none;
  }

  th.row-num {
    text-align: right;
  }

  .null-val { color: #585b70; }
  .null-tag {
    font-size: 0.6rem;
    font-style: italic;
    opacity: 0.6;
  }

  .num-val { color: #fab387; }

  .ts-val {
    color: #89b4fa;
    cursor: help;
  }

  /* Empty state */
  .empty-state {
    flex: 1;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    color: #585b70;
    gap: 0.5rem;
    padding: 3rem;
  }

  .empty-icon {
    width: 48px;
    height: 48px;
    opacity: 0.3;
    margin-bottom: 0.5rem;
  }

  .empty-state p {
    margin: 0;
    font-size: 0.85rem;
  }

  .empty-state kbd {
    background: #161b22;
    border: 1px solid #30363d;
    border-radius: 3px;
    padding: 0.1rem 0.35rem;
    font-family: "SF Mono", "Fira Code", monospace;
    font-size: 0.75rem;
    color: #8b949e;
  }

  .empty-hint {
    font-size: 0.75rem !important;
    color: #45475a !important;
  }
</style>
