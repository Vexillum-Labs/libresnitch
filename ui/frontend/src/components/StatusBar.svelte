<script lang="ts">
  import { getRuntime, getBackend } from "../lib/wails";

  let connected = $state(false);
  let paused = $state(false);
  let toggling = $state(false);
  let stats = $state({ total: 0, allowed: 0, denied: 0 });
  let eventsRegistered = false;

  function registerEvents(rt: any) {
    if (eventsRegistered) return;
    eventsRegistered = true;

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

  async function togglePause() {
    if (toggling || !connected) return;
    const api = getBackend();
    if (!api) return;
    toggling = true;
    try {
      await api.SetPaused(!paused);
      paused = !paused;
    } catch {} finally {
      toggling = false;
    }
  }

  if (typeof window !== "undefined") {
    // Poll for runtime availability
    const tryRuntime = () => {
      const rt = getRuntime();
      if (rt) {
        registerEvents(rt);
        return true;
      }
      return false;
    };
    if (!tryRuntime()) {
      const iv = setInterval(() => { if (tryRuntime()) clearInterval(iv); }, 100);
    }

    // Poll daemon status via backend as fallback
    const pollStatus = async () => {
      const api = getBackend();
      if (!api) return;
      try {
        const status = await api.GetDaemonStatus();
        if (status?.connected) {
          connected = true;
          if (status.paused !== undefined) paused = status.paused as boolean;
          stats = {
            total: (status.total as number) ?? 0,
            allowed: (status.allowed as number) ?? 0,
            denied: (status.denied as number) ?? 0,
          };
        }
      } catch {}
    };
    // Initial poll after backend is ready
    const waitBackend = setInterval(() => {
      const api = getBackend();
      if (api) {
        clearInterval(waitBackend);
        pollStatus();
        setInterval(pollStatus, 3000);
      }
    }, 200);
  }
</script>

<div class="status-bar">
  <div class="left">
    {#if connected}
      <button
        class="toggle-btn"
        class:is-paused={paused}
        onclick={togglePause}
        disabled={toggling}
        title={paused ? "Resume firewall" : "Pause firewall"}
      >
        {#if paused}
          <svg viewBox="0 0 16 16" fill="currentColor"><polygon points="4,2 14,8 4,14" /></svg>
        {:else}
          <svg viewBox="0 0 16 16" fill="currentColor"><rect x="3" y="2" width="3.5" height="12" rx="1" /><rect x="9.5" y="2" width="3.5" height="12" rx="1" /></svg>
        {/if}
      </button>
      <span class="divider"></span>
    {/if}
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

  .toggle-btn {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 24px;
    height: 20px;
    padding: 0;
    background: #161b22;
    border: 1px solid #30363d;
    border-radius: 10px;
    color: #8b949e;
    cursor: pointer;
    transition: all 0.15s;
  }

  .toggle-btn:hover {
    color: #f9e2af;
    background: #21262d;
    border-color: rgba(249, 226, 175, 0.4);
  }

  .toggle-btn.is-paused {
    color: #a6e3a1;
    background: rgba(166, 227, 161, 0.1);
    border-color: rgba(166, 227, 161, 0.4);
  }

  .toggle-btn.is-paused:hover {
    color: #b8f0c0;
    background: rgba(166, 227, 161, 0.18);
    border-color: rgba(166, 227, 161, 0.6);
  }

  .toggle-btn:disabled {
    opacity: 0.4;
    cursor: default;
  }

  .toggle-btn svg {
    width: 9px;
    height: 9px;
  }

  .divider {
    width: 1px;
    height: 12px;
    background: #30363d;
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
