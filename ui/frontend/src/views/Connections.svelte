<script lang="ts">
  import { getBackend, getRuntime } from "../lib/wails";

  let connections: any[] = $state([]);
  let searchQuery = $state("");
  let verdictFilter = $state("all");
  let expandedId: number | null = $state(null);

  function matchesFilter(conn: any): boolean {
    if (verdictFilter === "allowed" && conn.verdict !== "ACTION_ALLOW") return false;
    if (verdictFilter === "denied" && conn.verdict !== "ACTION_DENY") return false;
    if (verdictFilter === "pending" && conn.verdict) return false;

    if (!searchQuery) return true;
    const q = searchQuery.toLowerCase();
    const process = (conn.process?.comm ?? "").toLowerCase();
    const path = (conn.process?.path ?? "").toLowerCase();
    const dest = (conn.dst_host || conn.dst_ip || "").toLowerCase();
    const port = String(conn.dst_port ?? "");
    const pid = String(conn.process?.pid ?? "");
    return process.includes(q) || path.includes(q) || dest.includes(q) || port.includes(q) || pid.includes(q);
  }

  let filtered = $derived(connections.filter(matchesFilter));

  async function createRuleFromConn(conn: any, action: string) {
    const backend = getBackend();
    if (!backend) return;
    const process = conn.process?.comm ?? "unknown";
    const dest = conn.dst_host || conn.dst_ip;
    const name = `${action} ${process} to ${dest}`;
    const operator = conn.process?.path ? "process_path" : "dest_host";
    const operand = conn.process?.path || dest;
    try {
      await backend.AddRule(name, action, operator, operand);
    } catch (e) {
      console.error("create rule:", e);
    }
  }

  async function fetchHistory() {
    const api = getBackend();
    if (!api) return;
    try {
      const records = await api.GetConnections(500);
      if (records && records.length > 0) {
        connections = records;
      }
    } catch {
      // daemon not connected yet
    }
  }

  if (typeof window !== "undefined") {
    fetchHistory();

    const rt = getRuntime();
    if (rt) {
      rt.EventsOn("connection:new", (conn: any) => {
        connections = [conn, ...connections.slice(0, 499)];
      });

      rt.EventsOn("daemon:status", (s: any) => {
        if (s.connected) fetchHistory();
      });
    }
  }
</script>

<div class="connections">
  <div class="header">
    <h2>Live Connections</h2>
    <span class="count">{filtered.length} of {connections.length}</span>
  </div>

  <div class="toolbar">
    <input
      class="search"
      type="text"
      placeholder="Filter by process, host, IP, port, or PID..."
      bind:value={searchQuery}
    />
    <select class="verdict-select" bind:value={verdictFilter}>
      <option value="all">All verdicts</option>
      <option value="allowed">Allowed</option>
      <option value="denied">Denied</option>
      <option value="pending">Pending</option>
    </select>
  </div>

  {#if connections.length === 0}
    <div class="empty">
      Waiting for connections from the daemon...
    </div>
  {:else if filtered.length === 0}
    <div class="empty">
      No connections match your filter.
    </div>
  {:else}
    <table>
      <thead>
        <tr>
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
        {#each filtered as conn (conn.id ?? Math.random())}
          <tr class="conn-row" class:expanded={expandedId === conn.id} onclick={() => expandedId = expandedId === conn.id ? null : conn.id}>
            <td class="proto">{conn.protocol}</td>
            <td class="process">{conn.process?.comm ?? "?"}</td>
            <td class="dest">{conn.dst_host || conn.dst_ip}</td>
            <td class="port">{conn.dst_port}</td>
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
              <td colspan="7">
                <div class="detail-grid">
                  <div class="detail-section">
                    <h4>Connection</h4>
                    <div class="detail-item"><span class="detail-label">Protocol</span><span class="detail-value">{conn.protocol}</span></div>
                    <div class="detail-item"><span class="detail-label">Source</span><span class="detail-value mono">{conn.src_ip}:{conn.src_port}</span></div>
                    <div class="detail-item"><span class="detail-label">Destination IP</span><span class="detail-value mono">{conn.dst_ip}</span></div>
                    <div class="detail-item"><span class="detail-label">Destination Host</span><span class="detail-value mono">{conn.dst_host || "—"}</span></div>
                    <div class="detail-item"><span class="detail-label">Destination Port</span><span class="detail-value">{conn.dst_port}</span></div>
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
                  </div>
                </div>
              </td>
            </tr>
          {/if}
        {/each}
      </tbody>
    </table>
  {/if}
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

  .search:focus {
    outline: none;
    border-color: #58a6ff;
  }

  .search::placeholder {
    color: #484f58;
  }

  .verdict-select {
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

  .verdict-select:focus {
    outline: none;
    border-color: #58a6ff;
  }

  .verdict-select option {
    background: #161b22;
    color: #e1e4e8;
  }

  .empty {
    background: #161b22;
    border: 1px dashed #21262d;
    border-radius: 8px;
    padding: 3rem;
    text-align: center;
    color: #8b949e;
  }

  table {
    width: 100%;
    border-collapse: collapse;
  }

  th {
    text-align: left;
    padding: 0.5rem 0.75rem;
    font-size: 0.75rem;
    text-transform: uppercase;
    color: #8b949e;
    border-bottom: 1px solid #21262d;
  }

  td {
    padding: 0.5rem 0.75rem;
    border-bottom: 1px solid #161b22;
    font-size: 0.85rem;
  }

  .conn-row {
    cursor: pointer;
  }

  .conn-row.expanded td {
    background: #161b22;
    border-bottom-color: transparent;
  }

  tr:hover td {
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
</style>
