<script lang="ts">
  import { getRuntime } from "../lib/wails";

  let connected = $state(false);
  let paused = $state(false);
  let stats = $state({ total: 0, allowed: 0, denied: 0 });

  const rt = getRuntime();
  if (rt) {
    rt.EventsOn("daemon:status", (s: any) => {
      connected = s.connected;
    });

    rt.EventsOn("stats:update", (s: any) => {
      connected = true;
      stats = { total: s.total, allowed: s.allowed, denied: s.denied };
    });

    rt.EventsOn("connection:new", () => {
      connected = true;
    });

    rt.EventsOn("daemon:info", (info: any) => {
      connected = true;
      if (info.paused !== undefined) {
        paused = info.paused;
      }
    });
  }
</script>

<div class="status-bar">
  <div class="left">
    <span class="dot" class:online={connected && !paused} class:paused={connected && paused}></span>
    <span class="text">
      {#if !connected}
        Daemon disconnected
      {:else if paused}
        Paused — all traffic allowed
      {:else}
        Daemon connected
      {/if}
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

  .dot.paused {
    background: #d29922;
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
