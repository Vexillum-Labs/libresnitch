<script lang="ts">
  import { getRuntime, getBackend } from "../lib/wails";

  let connected = $state(false);
  let paused = $state(false);
  let toggling = $state(false);
  let stats = $state({ total: 0, allowed: 0, denied: 0 });
  let eventsRegistered = false;

  let dnsEnabled = $state(false);
  let dnsRunning = $state(false);
  let dnsProtocol = $state("");
  let dnsProvider = $state("");

  const dnsPresets: Record<string, { name: string; doh: string; dot: string }> = {
    cloudflare: { name: "Cloudflare", doh: "https://cloudflare-dns.com/dns-query", dot: "1.1.1.1:853" },
    google: { name: "Google", doh: "https://dns.google/dns-query", dot: "8.8.8.8:853" },
    quad9: { name: "Quad9", doh: "https://dns.quad9.net/dns-query", dot: "9.9.9.9:853" },
    surfshark: { name: "Surfshark", doh: "https://dns.surfshark.com/dns-query", dot: "dns.surfshark.com:853" },
    nextdns: { name: "NextDNS", doh: "https://dns.nextdns.io", dot: "dns.nextdns.io:853" },
    mullvad: { name: "Mullvad", doh: "https://dns.mullvad.net/dns-query", dot: "dns.mullvad.net:853" },
    adguard: { name: "AdGuard", doh: "https://dns.adguard-dns.com/dns-query", dot: "dns.adguard-dns.com:853" },
  };

  function matchProvider(protocol: string, upstream: string): string {
    for (const [, preset] of Object.entries(dnsPresets)) {
      if ((protocol === "doh" && upstream === preset.doh) ||
          (protocol === "dot" && upstream === preset.dot)) {
        return preset.name;
      }
    }
    return "Custom";
  }

  function protocolLabel(p: string): string {
    if (p === "doh") return "DoH";
    if (p === "dot") return "DoT";
    if (p === "plain") return "Plain";
    return p.toUpperCase();
  }

  function registerEvents(rt: any) {
    if (eventsRegistered) return;
    eventsRegistered = true;

    rt.EventsOn("daemon:status", (s: any) => {
      connected = s.connected;
      if (s.connected) pollDNS();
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

  async function pollDNS() {
    const api = getBackend();
    if (!api) return;
    try {
      const cfg = await api.GetDNSConfig();
      dnsEnabled = (cfg.enabled as boolean) ?? false;
      dnsRunning = (cfg.running as boolean) ?? false;
      dnsProtocol = (cfg.protocol as string) || "";
      dnsProvider = matchProvider(cfg.protocol as string, cfg.upstream as string);
    } catch {}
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
        } else {
          connected = false;
        }
      } catch {
        connected = false;
      }
    };
    // Initial poll after backend is ready
    const waitBackend = setInterval(() => {
      const api = getBackend();
      if (api) {
        clearInterval(waitBackend);
        pollStatus();
        pollDNS();
        setInterval(pollStatus, 3000);
        setInterval(pollDNS, 10000);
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
      <span class="sep">|</span>
      <span class="dns-status">
        <span class="dns-dot" class:dns-active={dnsEnabled && dnsRunning} class:dns-inactive={!dnsEnabled || !dnsRunning}></span>
        {#if dnsEnabled && dnsRunning}
          <span class="dns-label">{protocolLabel(dnsProtocol)}</span>
          <span class="dns-provider">· {dnsProvider}</span>
        {:else if dnsEnabled}
          <span class="dns-label dns-off">DNS stopped</span>
        {:else}
          <span class="dns-label dns-off">DNS off</span>
        {/if}
      </span>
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

  .dns-status {
    display: flex;
    align-items: center;
    gap: 0.35rem;
  }

  .dns-dot {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    flex-shrink: 0;
  }

  .dns-dot.dns-active {
    background: #89dceb;
    box-shadow: 0 0 4px rgba(137, 220, 235, 0.4);
  }

  .dns-dot.dns-inactive {
    background: #484f58;
  }

  .dns-label {
    color: #89dceb;
    font-weight: 600;
  }

  .dns-label.dns-off {
    color: #585b70;
    font-weight: 400;
  }

  .dns-provider {
    color: #6c7086;
  }
</style>
