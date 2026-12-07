<script lang="ts">
  import { getBackend, getRuntime } from "../lib/wails";

  let stats = $state({ total: 0, allowed: 0, denied: 0, rules: 0, uptime: 0 });
  let connected = $state(false);
  let recentConnections: any[] = $state([]);

  async function fetchStats() {
    const api = getBackend();
    if (!api) return;
    try {
      const s = await api.GetDaemonStatus();
      if (s.connected) {
        connected = true;
        stats = {
          total: (s.total as number) ?? 0,
          allowed: (s.allowed as number) ?? 0,
          denied: (s.denied as number) ?? 0,
          rules: (s.rules as number) ?? 0,
          uptime: (s.uptime as number) ?? 0,
        };
      } else {
        connected = false;
      }
    } catch {
      connected = false;
    }
  }

  if (typeof window !== "undefined") {
    fetchStats();
    setInterval(fetchStats, 2000);

    const rt = getRuntime();
    if (rt) {
      rt.EventsOn("daemon:status", (s: any) => {
        connected = s.connected;
      });

      rt.EventsOn("connection:new", (conn: any) => {
        recentConnections = [conn, ...recentConnections.slice(0, 9)];
      });

      rt.EventsOn("stats:update", (s: any) => {
        stats = {
          total: s.total ?? 0,
          allowed: s.allowed ?? 0,
          denied: s.denied ?? 0,
          rules: s.rules ?? 0,
          uptime: s.uptime ?? 0,
        };
      });
    }
  }

  function formatUptime(seconds: number): string {
    const h = Math.floor(seconds / 3600);
    const m = Math.floor((seconds % 3600) / 60);
    const s = Math.floor(seconds % 60);
    if (h > 0) return `${h}h ${m}m`;
    if (m > 0) return `${m}m ${s}s`;
    return `${s}s`;
  }
</script>

<div class="dashboard">
  <div class="title-row">
    <h2>Dashboard</h2>
    <span class="status" class:online={connected}>
      {connected ? "Daemon connected" : "Daemon disconnected"}
    </span>
  </div>

  <div class="stats-grid">
    <div class="stat-card">
      <span class="stat-value">{stats.total}</span>
      <span class="stat-label">Total Connections</span>
    </div>
    <div class="stat-card allowed">
      <span class="stat-value">{stats.allowed}</span>
      <span class="stat-label">Allowed</span>
    </div>
    <div class="stat-card denied">
      <span class="stat-value">{stats.denied}</span>
      <span class="stat-label">Denied</span>
    </div>
    <div class="stat-card">
      <span class="stat-value">{stats.rules}</span>
      <span class="stat-label">Active Rules</span>
    </div>
  </div>

  {#if connected}
    <div class="uptime">Uptime: {formatUptime(stats.uptime)}</div>
  {/if}

  <div class="section">
    <h3>Recent Activity</h3>
    {#if recentConnections.length === 0}
      <div class="placeholder">
        {#if connected}
          No connections yet — activity will appear here in real time.
        {:else}
          Start the LibreSnitch daemon to see live connections.
        {/if}
      </div>
    {:else}
      <div class="recent-list">
        {#each recentConnections as conn (conn.id)}
          <div class="recent-item">
            <span class="recent-process">{conn.process?.comm ?? "?"}</span>
            <span class="recent-arrow">&rarr;</span>
            <span class="recent-dest">{conn.dst_host || conn.dst_ip}:{conn.dst_port}</span>
            <span class="recent-proto">{conn.protocol}</span>
          </div>
        {/each}
      </div>
    {/if}
  </div>
</div>

<style>
  .title-row {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 1.5rem;
  }

  .title-row h2 {
    margin: 0;
    font-weight: 600;
  }

  .status {
    font-size: 0.8rem;
    padding: 0.25rem 0.75rem;
    border-radius: 12px;
    background: rgba(218, 54, 51, 0.15);
    color: #f85149;
  }

  .status.online {
    background: rgba(35, 134, 54, 0.15);
    color: #3fb950;
  }

  .stats-grid {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 1rem;
    margin-bottom: 1rem;
  }

  .stat-card {
    background: #161b22;
    border: 1px solid #21262d;
    border-radius: 8px;
    padding: 1.25rem;
    text-align: center;
  }

  .stat-value {
    display: block;
    font-size: 2rem;
    font-weight: 700;
    color: #e1e4e8;
  }

  .stat-label {
    display: block;
    font-size: 0.8rem;
    color: #8b949e;
    margin-top: 0.25rem;
  }

  .stat-card.allowed .stat-value {
    color: #3fb950;
  }

  .stat-card.denied .stat-value {
    color: #f85149;
  }

  .uptime {
    text-align: right;
    font-size: 0.8rem;
    color: #8b949e;
    margin-bottom: 2rem;
  }

  .section h3 {
    font-weight: 600;
    margin: 0 0 1rem;
  }

  .placeholder {
    background: #161b22;
    border: 1px dashed #21262d;
    border-radius: 8px;
    padding: 3rem;
    text-align: center;
    color: #8b949e;
  }

  .recent-list {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
  }

  .recent-item {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.5rem 0.75rem;
    background: #161b22;
    border-radius: 6px;
    font-size: 0.85rem;
  }

  .recent-process {
    font-weight: 600;
    min-width: 120px;
  }

  .recent-arrow {
    color: #8b949e;
  }

  .recent-dest {
    font-family: "SF Mono", "Fira Code", monospace;
    font-size: 0.8rem;
    flex: 1;
  }

  .recent-proto {
    color: #58a6ff;
    font-size: 0.75rem;
    font-weight: 600;
  }
</style>
