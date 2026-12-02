<script lang="ts">
  let connected = $state(false);
  let stats = $state({ total: 0, allowed: 0, denied: 0 });

  if (typeof window !== "undefined" && (window as any).runtime) {
    const rt = (window as any).runtime;

    rt.EventsOn("daemon:status", (s: any) => {
      connected = s.connected;
    });

    rt.EventsOn("stats:update", (s: any) => {
      stats = { total: s.total, allowed: s.allowed, denied: s.denied };
    });
  }
</script>

<div class="status-bar">
  <div class="left">
    <span class="dot" class:online={connected}></span>
    <span class="text">
      {connected ? "Daemon connected" : "Daemon disconnected"}
    </span>
  </div>
  <div class="right">
    {#if connected}
      <span class="stat">{stats.total} total</span>
      <span class="sep">|</span>
      <span class="stat allowed">{stats.allowed} allowed</span>
      <span class="sep">|</span>
      <span class="stat denied">{stats.denied} denied</span>
    {/if}
  </div>
</div>

<style>
  .status-bar {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 0.4rem 1rem;
    background: #0d1117;
    border-top: 1px solid #21262d;
    font-size: 0.75rem;
    color: #8b949e;
    flex-shrink: 0;
  }

  .left {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }

  .dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: #da3633;
  }

  .dot.online {
    background: #3fb950;
  }

  .right {
    display: flex;
    gap: 0.5rem;
  }

  .sep {
    color: #30363d;
  }

  .allowed {
    color: #3fb950;
  }

  .denied {
    color: #f85149;
  }
</style>
