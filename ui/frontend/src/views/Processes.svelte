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

  function addConnection(conn: any) {
    const key = conn.process?.path ?? conn.process?.comm ?? "unknown";
    const existing = processes.get(key);
    if (existing) {
      existing.connections = [conn, ...existing.connections.slice(0, 99)];
    } else {
      processes.set(key, {
        comm: conn.process?.comm ?? "unknown",
        path: conn.process?.path ?? "—",
        pid: conn.process?.pid ?? 0,
        connections: [conn],
      });
    }
  }

  async function loadHistory() {
    const api = getBackend();
    if (!api) return;
    try {
      const records = await api.GetConnections(500);
      if (records && records.length > 0) {
        for (const rec of records) {
          const conn = rec.connection ?? rec;
          if (rec.verdict) conn.verdict = rec.verdict;
          addConnection(conn);
        }
        processes = new Map(processes);
      }
    } catch {
      // daemon not connected
    }
  }

  if (typeof window !== "undefined") {
    loadHistory();

    const rt = getRuntime();
    if (rt) {
      rt.EventsOn("connection:new", (conn: any) => {
        addConnection(conn);
        processes = new Map(processes);
      });

      rt.EventsOn("daemon:status", (s: any) => {
        if (s.connected) loadHistory();
      });
    }
  }

  function toggle(key: string) {
    expanded = expanded === key ? null : key;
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

<div class="processes">
  <div class="header">
    <h2>Processes</h2>
    <span class="count">{sortedProcesses().length} of {processes.size}</span>
  </div>

  <input
    class="search"
    type="text"
    placeholder="Filter by process name, path, PID, or destination..."
    bind:value={searchQuery}
  />

  {#if processes.size === 0}
    <div class="empty">
      Waiting for connection data from the daemon...
    </div>
  {:else}
    <div class="process-list">
      {#each sortedProcesses() as [key, proc] (key)}
        <div class="process-group">
          <button class="process-header" onclick={() => toggle(key)}>
            <span class="expand">{expanded === key ? "▼" : "▶"}</span>
            <span class="process-name">{proc.comm}</span>
            <span class="process-count">{proc.connections.length}</span>
            <span class="process-path">{proc.path}</span>
          </button>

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
    border: none;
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
</style>
