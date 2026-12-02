<script lang="ts">
  let connections: any[] = $state([]);

  if (typeof window !== "undefined" && (window as any).runtime) {
    (window as any).runtime.EventsOn("connection:new", (conn: any) => {
      connections = [conn, ...connections.slice(0, 499)];
    });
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
          <th>PID</th>
        </tr>
      </thead>
      <tbody>
        {#each connections as conn (conn.id)}
          <tr>
            <td class="proto">{conn.protocol}</td>
            <td class="process">{conn.process?.comm ?? "?"}</td>
            <td class="dest">{conn.dst_host || conn.dst_ip}</td>
            <td class="port">{conn.dst_port}</td>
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
</style>
