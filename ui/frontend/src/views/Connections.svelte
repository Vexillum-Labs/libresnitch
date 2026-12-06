<script lang="ts">
  let connections: any[] = $state([]);

  async function fetchHistory() {
    const backend = (window as any).go?.app?.App;
    if (!backend) return;
    try {
      const records = await backend.GetConnections(500);
      if (records && records.length > 0) {
        connections = records;
      }
    } catch {
      // daemon not connected yet
    }
  }

  if (typeof window !== "undefined") {
    fetchHistory();

    if ((window as any).runtime) {
      (window as any).runtime.EventsOn("connection:new", (conn: any) => {
        connections = [conn, ...connections.slice(0, 499)];
      });

      (window as any).runtime.EventsOn("daemon:status", (s: any) => {
        if (s.connected) fetchHistory();
      });
    }
  }
</script>

<div class="connections">
  <h2>Live Connections</h2>

  {#if connections.length === 0}
    <div class="empty">
      Waiting for connections from the daemon...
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
        </tr>
      </thead>
      <tbody>
        {#each connections as conn (conn.id ?? Math.random())}
          <tr>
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
          </tr>
        {/each}
      </tbody>
    </table>
  {/if}
</div>

<style>
  h2 {
    margin: 0 0 1rem;
    font-weight: 600;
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

  tr:hover td {
    background: #161b22;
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
</style>
